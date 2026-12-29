package admin

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-kit/auth/authn/engine"
	"github.com/liujitcn/kratos-kit/auth/data"
	kitgorm "github.com/liujitcn/kratos-kit/database/gorm"
	"github.com/liujitcn/kratos-kit/sdk"
	"github.com/liujitcn/kratos-kit/secretcrypto"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	kubeData "github.com/liujitcn/kratos-kube/backend/internal/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kube/backend/internal/data/testutil"
	"github.com/liujitcn/kratos-kube/backend/internal/task"

	"github.com/liujitcn/kube-kit/client"
	"gorm.io/driver/mysql"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/rest"
)

// TestExternalApplicationSnapshots 验证 Helm 清单拆分及同名资源的命名空间身份。
func TestExternalApplicationSnapshots(t *testing.T) {
	manifest := `apiVersion: v1
kind: ConfigMap
metadata:
  name: example
  namespace: primary
  uid: stale-uid
data:
  key: "******"
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: example
  namespace: secondary
`
	objects, err := externalSnapshotResources(&adminv1.ResourceInfo{Name: "release", Namespace: "primary"}, manifest, "helm", "2")
	if err != nil || len(objects) != 3 {
		t.Fatalf("Helm 独立资源快照错误：%v", err)
	}
	if objects[0].GetKind() != "HelmRelease" || objects[0].GetAnnotations()["kratos-kube.io/source-revision"] != "2" || objects[1].GetUID() != "" || applicationResourceIdentity(objects[1]) == applicationResourceIdentity(objects[2]) {
		t.Fatal("外部资源来源或命名空间身份无效")
	}
}

// TestApplicationVersionMySQL 验证真实数据库内应用导入、版本冻结、敏感配置及项目权限。
func TestApplicationVersionMySQL(t *testing.T) {
	dsn := os.Getenv("KUBE_APPLICATION_TEST_MYSQL")
	if dsn == "" {
		t.Skip("未配置独立应用测试库")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sdk.Runtime.SetKey(testCredentialKey{})
	t.Cleanup(func() { sdk.Runtime.SetKey(nil) })
	identity := &data.UserTokenPayload{UserId: 100, TenantId: 21, TenantCode: "test", UserName: "test", RoleCode: "test", TenantProjects: []data.TenantProjectScope{{TenantId: 21, ProjectId: []int64{42}}}}
	ctx := engine.ContextWithAuthClaims(t.Context(), identity.MakeAuthClaims())
	repos, platform := testutil.NewRepositories(t, db)
	app := NewClusterServiceCase(&biz.BaseCase{}, repos.ClusterService, repos.ClusterServiceVersion, repos.ClusterServiceConfig, repos.ClusterServiceDeployment, repos.ClusterInfo, repos.Tx, platform, repos.OperationRecord, nil, nil)
	manifest := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: demo\ndata:\n  mode: old\n---\napiVersion: v1\nkind: Secret\nmetadata:\n  name: secret\nstringData:\n  key: example-private-value\n"
	created, err := app.SaveClusterService(ctx, &adminv1.SaveClusterServiceRequest{TenantId: "21", ProjectId: "42", Code: "demo", Name: "Demo", Status: 1, InitialVersion: "v1", ManifestContentSecret: manifest})
	if err != nil {
		t.Fatal(err)
	}
	var detail *adminv1.ClusterServiceDetail
	detail, err = app.GetClusterService(ctx, &adminv1.GetClusterServiceRequest{Id: created.Id})
	if err != nil || len(detail.GetVersions()) != 1 {
		t.Fatalf("未生成初始草稿: %v", err)
	}
	v1 := detail.Versions[0]
	var snapshot *adminv1.ClusterServiceVersionDetail
	snapshot, err = app.GetClusterServiceVersion(ctx, &adminv1.GetClusterServiceVersionRequest{Id: v1.Id})
	if err != nil || len(snapshot.GetResources()) != 2 {
		t.Fatalf("未拆分资源: %v", err)
	}
	var configs []models.ClusterServiceConfig
	err = db.Where("cluster_service_version_id=?", v1.Id).Find(&configs).Error
	if err != nil || len(configs) != 2 {
		t.Fatalf("资源快照异常: %v", err)
	}
	for _, row := range configs {
		if strings.Contains(row.Manifest, "example-private-value") || strings.Contains(row.Manifest, "mode: old") {
			t.Fatal("资源清单未加密")
		}
	}
	for _, row := range snapshot.Resources {
		if row.Kind == "Secret" && (!row.Sensitive || strings.Contains(row.Manifest, "example-private-value")) {
			t.Fatal("敏感资源未脱敏")
		}
	}
	_, err = app.PublishClusterServiceVersion(ctx, &adminv1.GetClusterServiceVersionRequest{Id: v1.Id, ExpectedDigest: v1.Digest})
	if err != nil {
		t.Fatal(err)
	}
	_, err = app.SaveClusterServiceVersion(ctx, &adminv1.SaveClusterServiceVersionRequest{ClusterServiceId: created.Id, Version: "v2", BaseVersionId: v1.Id})
	if err == nil {
		t.Fatal("复制版本绕过了集群预检")
	}
	identity.TenantProjects = []data.TenantProjectScope{{TenantId: 21, ProjectId: []int64{43}}}
	unauthorized := engine.ContextWithAuthClaims(t.Context(), identity.MakeAuthClaims())
	_, err = app.GetClusterServiceVersion(unauthorized, &adminv1.GetClusterServiceVersionRequest{Id: v1.Id})
	if err == nil {
		t.Fatal("跨项目读取成功")
	}
}

// TestApplicationDeliveryMySQLKubernetes 验证数据库与真实集群之间的应用发布及外部来源登记。
func TestApplicationDeliveryMySQLKubernetes(t *testing.T) {
	dsn, path := os.Getenv("KUBE_APPLICATION_TEST_MYSQL"), os.Getenv("KUBE_TEST_KUBECONFIG")
	if dsn == "" || path == "" {
		t.Skip("未配置独立数据库或集群")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	var raw []byte
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatal("读取联调配置失败")
	}
	var config *rest.Config
	config, err = task.KubeconfigConnection(raw, "")
	if err != nil {
		t.Fatal(err)
	}
	var kube *client.Client
	kube, err = client.New(config)
	if err != nil {
		t.Fatal(err)
	}
	sdk.Runtime.SetKey(testCredentialKey{})
	t.Cleanup(func() { sdk.Runtime.SetKey(nil) })
	identity := &data.UserTokenPayload{UserId: 100, TenantId: 21, TenantCode: "test", UserName: "test", RoleCode: "test", TenantProjects: []data.TenantProjectScope{{TenantId: 21, ProjectId: []int64{42}}}}
	ctx := engine.ContextWithAuthClaims(t.Context(), identity.MakeAuthClaims())
	namespace := fmt.Sprintf("app-biz-e2e-%d", time.Now().UnixNano())
	_, err = kube.Kubernetes.CoreV1().Namespaces().Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}}, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if cleanupErr := kube.Kubernetes.CoreV1().Namespaces().Delete(cleanup, namespace, metav1.DeleteOptions{}); cleanupErr != nil {
			t.Error(cleanupErr)
		}
	})
	repos, platform := testutil.NewRepositories(t, db)
	base := &biz.BaseCase{}
	credentials := NewClusterCredentialCase(base, repos.ClusterCredential, repos.ClusterDataSource, repos.ClusterInfo, repos.Tx, platform)
	var credential *adminv1.ClusterCredential
	credential, err = credentials.SaveClusterCredential(ctx, &adminv1.SaveClusterCredentialRequest{TenantId: "21", ProjectId: "42", Name: "application-e2e", CredentialType: 1, CredentialContentSecret: string(raw), Status: 1})
	if err != nil {
		t.Fatal("保存联调凭据失败")
	}
	clusters := NewClusterInfoCase(base, repos.AlertRecord, repos.ClusterCredential, repos.ClusterInfo, repos.ClusterStatus, repos.Tx, platform)
	var cluster *adminv1.ClusterInfo
	cluster, err = clusters.SaveClusterInfo(ctx, &adminv1.SaveClusterInfoRequest{TenantId: "21", ProjectId: "42", Code: "application-e2e", Name: "Application E2E", AuthType: 1, CredentialId: credential.Id, EventRetentionDays: 30, ChangeRetentionDays: 30, Status: 1})
	if err != nil {
		t.Fatal(err)
	}
	monitor := task.NewMonitorTask(map[string]*kitgorm.Client{kitgorm.DefaultClientName: {DB: db}})
	resources := NewResourceInfoCase(base, repos.ClusterInfo, repos.ResourceInfo, monitor)
	app := NewClusterServiceCase(base, repos.ClusterService, repos.ClusterServiceVersion, repos.ClusterServiceConfig, repos.ClusterServiceDeployment, repos.ClusterInfo, repos.Tx, platform, repos.OperationRecord, monitor, resources)
	var application *adminv1.ClusterService
	application, err = app.SaveClusterService(ctx, &adminv1.SaveClusterServiceRequest{TenantId: "21", ProjectId: "42", Code: "delivery-demo", Name: "Delivery Demo", Status: 1, InitialVersion: "v1", ManifestContentSecret: "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: managed\ndata:\n  key: one\n"})
	if err != nil {
		t.Fatal(err)
	}
	var detail *adminv1.ClusterServiceDetail
	detail, err = app.GetClusterService(ctx, &adminv1.GetClusterServiceRequest{Id: application.Id})
	if err != nil {
		t.Fatal(err)
	}
	var version *adminv1.ClusterServiceVersion
	version, err = app.PublishClusterServiceVersion(ctx, &adminv1.GetClusterServiceVersionRequest{Id: detail.Versions[0].Id, ExpectedDigest: detail.Versions[0].Digest})
	if err != nil {
		t.Fatal(err)
	}
	req := &adminv1.ClusterServiceReleaseRequest{ClusterServiceId: application.Id, ClusterId: cluster.Id, Namespace: namespace, VersionId: version.Id, Action: "deploy", OperationKey: "application-e2e-deploy"}
	var preview *adminv1.ClusterServiceReleaseResult
	preview, err = app.PreviewClusterServiceRelease(ctx, req)
	if err != nil || preview.GetStatus() != 3 {
		t.Fatalf("发布预检异常：%v, %v", preview, err)
	}
	req.ExpectedPlanDigest = preview.PlanDigest
	var result *adminv1.ClusterServiceReleaseResult
	result, err = app.RunClusterServiceRelease(ctx, req)
	if err != nil || result.GetStatus() != 2 || result.OperationId == "" {
		t.Fatalf("发布受理异常：%v, %v", result, err)
	}
	app.WaitForReleases()
	var replay *adminv1.ClusterServiceReleaseResult
	replay, err = app.RunClusterServiceRelease(ctx, req)
	if err != nil || replay.GetOperationId() != result.OperationId || replay.Status != 3 || replay.CurrentVersionId != version.Id {
		t.Fatalf("发布幂等异常：%v", err)
	}
	copyRequest := &adminv1.SaveClusterServiceVersionRequest{ClusterServiceId: application.Id, Version: "v2", BaseVersionId: version.Id, ClusterId: cluster.Id, Namespace: namespace, PreviewOnly: true}
	var copied *adminv1.ClusterServiceVersion
	copied, err = app.SaveClusterServiceVersion(ctx, copyRequest)
	if err != nil || copied.GetPreview().GetStatus() != 3 || copied.Preview.PlanDigest == "" {
		t.Fatalf("部署后复制版本预检异常：%v, %v", copied, err)
	}
	copyRequest.PreviewOnly, copyRequest.ExpectedPlanDigest = false, copied.Preview.PlanDigest
	copied, err = app.SaveClusterServiceVersion(ctx, copyRequest)
	if err != nil || copied.GetDigest() != version.Digest {
		t.Fatalf("版本复制异常：%v", err)
	}
	var difference *adminv1.CompareClusterServiceVersionResponse
	difference, err = app.CompareClusterServiceVersion(ctx, &adminv1.CompareClusterServiceVersionRequest{SourceId: version.Id, TargetId: copied.Id})
	if err != nil || len(difference.GetDifferences()) != 0 {
		t.Fatalf("相同快照出现差异：%v", err)
	}
	// 模拟执行进程退出后未写入最终结果的持久化状态，重放应返回待核对。
	err = db.Table("operation_record").Where("id=?", parseApplicationID(result.OperationId)).Updates(map[string]any{"status": 2, "completed_at": nil, "result": "[]"}).Error
	if err != nil {
		t.Fatal(err)
	}
	err = db.Table("cluster_service_deployment").Where("id=?", parseApplicationID(result.DeploymentId)).Updates(map[string]any{"status": 2, "updated_at": time.Now().Add(-6 * time.Minute)}).Error
	if err != nil {
		t.Fatal(err)
	}
	replay, err = app.RunClusterServiceRelease(ctx, req)
	if err != nil || replay.GetStatus() != 6 || replay.GetOperationId() != result.OperationId {
		t.Fatalf("超时发布重放异常：%v, %v", replay, err)
	}
	var expired models.ClusterServiceDeployment
	err = db.Where("id=?", parseApplicationID(result.DeploymentId)).Take(&expired).Error
	if err != nil || expired.Status != 5 || expired.CurrentVersionID != parseApplicationID(version.Id) {
		t.Fatalf("发布超时修改了已确认版本：%+v, %v", expired, err)
	}

	var actual *corev1.ConfigMap
	actual, err = kube.Kubernetes.CoreV1().ConfigMaps(namespace).Get(ctx, "managed", metav1.GetOptions{})
	if err != nil || actual.Data["key"] != "one" {
		t.Fatalf("实际资源异常：%v", err)
	}
	var external *corev1.ConfigMap
	external, err = kube.Kubernetes.CoreV1().ConfigMaps(namespace).Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "external"}, Data: map[string]string{"mode": "private-sample"}}, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var labels []byte
	labels, err = json.Marshal(actual.Labels)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []*corev1.ConfigMap{actual, external} {
		encoded := "{}"
		if item == actual {
			encoded = string(labels)
		}
		err = db.Table("resource_info").Create(map[string]any{"tenant_id": 21, "cluster_id": parseApplicationID(cluster.Id), "api_group": "", "api_version": "v1", "api_resource": "configmaps", "kind": "ConfigMap", "namespace": namespace, "name": item.Name, "uid": string(item.UID), "resource_version": item.ResourceVersion, "category": 6, "health_status": 1, "labels": encoded, "summary": "{}", "observed_at": time.Now()}).Error
		if err != nil {
			t.Fatal(err)
		}
	}
	ns := namespace
	var page *adminv1.PageResourceInfoResponse
	page, err = resources.PageResourceInfo(ctx, &adminv1.PageResourceInfoRequest{ClusterId: cluster.Id, Namespace: &ns, ApplicationDeploymentId: &result.DeploymentId, PageNum: 1, PageSize: 20})
	if err != nil || page.GetTotal() != 1 || page.ResourceInfos[0].Name != "managed" {
		t.Fatalf("运行资源过滤异常：%v", err)
	}
	var source models.ResourceInfo
	err = db.Where("uid=?", string(external.UID)).Take(&source).Error
	if err != nil {
		t.Fatal(err)
	}
	var adopted *adminv1.ClusterServiceDetail
	adopted, err = app.RegisterDiscoveredClusterService(ctx, &adminv1.RegisterDiscoveredClusterServiceRequest{ResourceId: fmt.Sprint(source.ID), Code: "external-demo", Name: "External Demo"})
	if err != nil || adopted.GetApplication().GetSource() != "observed" || len(adopted.GetDeployments()) != 1 {
		t.Fatalf("登记外部资源异常：%v", err)
	}
	before := adopted.Deployments[0].CurrentVersionId
	external.Data["mode"] = "changed-sample"
	_, err = kube.Kubernetes.CoreV1().ConfigMaps(namespace).Update(ctx, external, metav1.UpdateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var updated *adminv1.ClusterServiceDetail
	updated, err = app.SyncDiscoveredClusterService(ctx, &adminv1.GetClusterServiceRequest{Id: adopted.Application.Id})
	if err != nil || updated.Deployments[0].CurrentVersionId == before {
		t.Fatalf("同步来源版本异常：%v", err)
	}
	_, err = app.PreviewClusterServiceRelease(ctx, &adminv1.ClusterServiceReleaseRequest{ClusterServiceId: adopted.Application.Id, ClusterId: cluster.Id, Namespace: namespace, Action: "uninstall"})
	if err == nil {
		t.Fatal("外部应用允许平台卸载")
	}
	_, err = app.DeleteClusterService(ctx, &adminv1.GetClusterServiceRequest{Id: adopted.Application.Id})
	if err != nil {
		t.Fatal(err)
	}
	_, err = kube.Kubernetes.CoreV1().ConfigMaps(namespace).Get(ctx, "external", metav1.GetOptions{})
	if err != nil {
		t.Fatal("解除纳管后外部资源丢失")
	}
	// 使用真实 Kubernetes Secret 作为 Helm 存储记录，验证版本资源列表和脱敏。
	helmName := "example-release"
	helmUID := fmt.Sprintf("helm-%x", sha256.Sum256([]byte(namespace+"/"+helmName)))
	helmManifest := "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: config\ndata:\n  password: private-sample\n---\napiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: app\nspec:\n  template:\n    spec:\n      containers:\n      - name: app\n        env:\n        - name: TOKEN\n          value: private-token\n"
	var helmRecord []byte
	helmRecord, err = json.Marshal(map[string]any{"name": helmName, "namespace": namespace, "version": 1, "manifest": helmManifest})
	if err != nil {
		t.Fatal(err)
	}
	_, err = kube.Kubernetes.CoreV1().Secrets(namespace).Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "sh.helm.release.v1." + helmName + ".v1", Labels: map[string]string{"owner": "helm", "name": helmName, "version": "1", "status": "deployed"}}, Type: corev1.SecretType("helm.sh/release.v1"), Data: map[string][]byte{"release": []byte(base64.StdEncoding.EncodeToString(helmRecord))}}, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	err = db.Table("resource_info").Create(map[string]any{"tenant_id": 21, "cluster_id": parseApplicationID(cluster.Id), "api_group": "helm.storage", "api_version": "v1", "api_resource": "releases", "kind": "HelmRelease", "namespace": namespace, "name": helmName, "uid": helmUID, "resource_version": "1", "category": 7, "health_status": 1, "labels": "{}", "summary": "{}", "observed_at": time.Now()}).Error
	if err != nil {
		t.Fatal(err)
	}
	source = models.ResourceInfo{}
	err = db.Where("uid=?", helmUID).Take(&source).Error
	if err != nil {
		t.Fatal(err)
	}
	adopted, err = app.RegisterDiscoveredClusterService(ctx, &adminv1.RegisterDiscoveredClusterServiceRequest{ResourceId: fmt.Sprint(source.ID), Code: "helm-example", Name: "Helm Example"})
	if err != nil || adopted.GetApplication().GetSource() != "helm" || len(adopted.GetVersions()) != 1 {
		t.Fatalf("Helm 纳管异常：%v", err)
	}
	var snapshot *adminv1.ClusterServiceVersionDetail
	snapshot, err = app.GetClusterServiceVersion(ctx, &adminv1.GetClusterServiceVersionRequest{Id: adopted.Versions[0].Id})
	if err != nil || len(snapshot.GetResources()) != 3 {
		t.Fatalf("Helm 版本未保存全部独立资源：%v", err)
	}
	for _, item := range snapshot.Resources {
		if strings.Contains(item.Manifest, "private-sample") || strings.Contains(item.Manifest, "private-token") {
			t.Fatal("Helm 快照泄露原有敏感配置")
		}
	}
}

// TestApplicationVersionPreview 验证版本预检、编辑、异步发布和幂等查询。
func TestApplicationVersionPreview(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/preview.db"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	prepareApplicationAccess(t, db)
	for _, sql := range []string{
		"CREATE TABLE base_tenant_project (id INTEGER, tenant_id INTEGER, status INTEGER, deleted_at INTEGER)",
		"INSERT INTO base_tenant_project VALUES (42,21,1,0)",
		"CREATE TABLE cluster_service (id INTEGER PRIMARY KEY, tenant_id INTEGER, project_id INTEGER, source TEXT, status INTEGER, deleted_at INTEGER, code, name, remark, created_by, updated_by, created_at, updated_at)",
		"INSERT INTO cluster_service (id, tenant_id, project_id, source, status, deleted_at) VALUES (1,21,42,'manual',1,0)",
		"CREATE TABLE cluster_service_version (id INTEGER PRIMARY KEY, cluster_service_id INTEGER, version TEXT, remark TEXT, digest TEXT, status INTEGER, published_at DATETIME, created_by INTEGER, updated_by INTEGER, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME, deleted_at INTEGER DEFAULT 0)",
		"CREATE TABLE cluster_service_config (id INTEGER PRIMARY KEY, cluster_service_version_id INTEGER, api_version TEXT, api_group TEXT, kind TEXT, name TEXT, identity_hash TEXT, manifest TEXT, sort INTEGER, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)",
		"CREATE TABLE cluster_info (id INTEGER PRIMARY KEY, tenant_id INTEGER, project_id INTEGER, code, name, environment, region, auth_type INTEGER, credential_id INTEGER, context_name, api_server, cluster_uid, labels, event_retention_days, change_retention_days, remark, sort, status INTEGER, created_by, updated_by, created_at, updated_at, deleted_at INTEGER)",
		"INSERT INTO cluster_info (id,tenant_id,project_id,auth_type,credential_id,cluster_uid,status,deleted_at) VALUES (2,21,42,1,3,'test',1,0)",
		"CREATE TABLE cluster_credential (id INTEGER, tenant_id INTEGER, project_id INTEGER, credential_type INTEGER, secret_data TEXT, status INTEGER, deleted_at INTEGER)",
	} {
		if err = db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	sdk.Runtime.SetKey(testCredentialKey{})
	t.Cleanup(func() { sdk.Runtime.SetKey(nil) })
	identity := &data.UserTokenPayload{UserId: 100, TenantId: 21, TenantCode: "test", UserName: "test", RoleCode: "test", TenantProjects: []data.TenantProjectScope{{TenantId: 21, ProjectId: []int64{42}}}}
	ctx := engine.ContextWithAuthClaims(t.Context(), identity.MakeAuthClaims())
	var reject atomic.Bool
	raw := previewClusterConfig(t, &reject)
	var encrypted string
	encrypted, err = secretcrypto.EncryptFieldEnvelope(make([]byte, 32), "cluster_credential:21:42:3", raw)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Exec("INSERT INTO cluster_credential VALUES (3,21,42,1,?,1,0)", encrypted).Error; err != nil {
		t.Fatal(err)
	}
	repos, platform := testutil.NewRepositories(t, db)
	monitor := task.NewMonitorTask(map[string]*kitgorm.Client{kitgorm.DefaultClientName: {DB: db}})
	app := NewClusterServiceCase(&biz.BaseCase{}, repos.ClusterService, repos.ClusterServiceVersion, repos.ClusterServiceConfig, repos.ClusterServiceDeployment, repos.ClusterInfo, repos.Tx, platform, repos.OperationRecord, monitor, nil)
	request := &adminv1.SaveClusterServiceVersionRequest{ClusterServiceId: "1", ClusterId: "2", Namespace: "demo", Version: "v1", ReplaceResources: true, ManifestContentSecret: "apiVersion: v1\nkind: Secret\nmetadata:\n  name: keep\nstringData:\n  key: retained-value\n"}
	_, err = app.SaveClusterServiceVersion(ctx, request)
	if err == nil {
		t.Fatal("未预检的版本可以保存")
	}
	request.PreviewOnly = true
	if err = db.Exec("UPDATE base_role SET menus='[1]'").Error; err != nil {
		t.Fatal(err)
	}
	if _, err = app.SaveClusterServiceVersion(ctx, request); kratoserrors.Code(err) != http.StatusForbidden {
		t.Fatalf("缺少部署权限仍可预检版本: %v", err)
	}
	if err = db.Exec("UPDATE base_role SET menus='[1,2]'").Error; err != nil {
		t.Fatal(err)
	}
	var result *adminv1.ClusterServiceVersion
	result, err = app.SaveClusterServiceVersion(ctx, request)
	if err != nil || result.GetPreview().GetStatus() != 3 || result.Preview.PlanDigest == "" {
		t.Fatalf("新建预检失败：%v %v", result, err)
	}
	request.PreviewOnly, request.ExpectedPlanDigest = false, result.Preview.PlanDigest
	result, err = app.SaveClusterServiceVersion(ctx, request)
	if err != nil || result.GetId() == "" {
		t.Fatalf("预检后保存失败：%v", err)
	}
	var base *adminv1.ClusterServiceVersion
	base, err = app.PublishClusterServiceVersion(ctx, &adminv1.GetClusterServiceVersionRequest{Id: result.Id, ExpectedDigest: result.Digest})
	if err != nil {
		t.Fatal(err)
	}
	request.Id, request.ExpectedDigest, request.PreviewOnly = base.Id, base.Digest, true
	if _, err = app.SaveClusterServiceVersion(ctx, request); err == nil {
		t.Fatal("已发布版本仍可编辑")
	}
	if err = db.Exec("INSERT INTO cluster_service_deployment VALUES (5,1,2,'demo',?,?,7,3,?,CURRENT_TIMESTAMP,100)", base.Id, base.Id, `[{"api_version":"v1","kind":"ConfigMap","name":"removed"}]`).Error; err != nil {
		t.Fatal(err)
	}
	var original models.ClusterServiceConfig
	if err = db.First(&original).Error; err != nil {
		t.Fatal(err)
	}
	request = &adminv1.SaveClusterServiceVersionRequest{
		ClusterServiceId: "1", ClusterId: "2", Namespace: "demo", Version: "v2", BaseVersionId: base.Id, PreviewOnly: true, ReplaceResources: true,
		RetainedResourceHashes: []string{original.IdentityHash}, ManifestContentSecret: "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: added\n",
	}
	reject.Store(true)
	result, err = app.SaveClusterServiceVersion(ctx, request)
	if err != nil || result.GetPreview().GetStatus() != 4 || result.Preview.PlanDigest != "" || len(result.Preview.Items) != 3 || strings.Contains(result.String(), "retained-value") {
		t.Fatalf("失败预检的资源、摘要或脱敏异常：%v %v", result, err)
	}
	reject.Store(false)
	result, err = app.SaveClusterServiceVersion(ctx, request)
	if err != nil || result.GetPreview().GetStatus() != 3 || len(result.Preview.Items) != 3 || result.Preview.PlanDigest == "" {
		t.Fatalf("复制版本预检失败：%v %v", result, err)
	}
	request.PreviewOnly, request.ExpectedPlanDigest = false, result.Preview.PlanDigest
	request.Namespace = "other"
	if _, err = app.SaveClusterServiceVersion(ctx, request); err == nil {
		t.Fatal("修改目标后仍可以保存")
	}
	request.Namespace, request.Version = "demo", "v3"
	if _, err = app.SaveClusterServiceVersion(ctx, request); err == nil {
		t.Fatal("修改版本后仍可以保存")
	}
	request.Version = "v2"
	reject.Store(true)
	if _, err = app.SaveClusterServiceVersion(ctx, request); err == nil {
		t.Fatal("集群复检失败仍可以保存")
	}
	var count int64
	if err = db.Model(&models.ClusterServiceVersion{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("预检或失败的保存写入了版本：%d %v", count, err)
	}
	reject.Store(false)
	result, err = app.SaveClusterServiceVersion(ctx, request)
	if err != nil || result.GetStatus() != 1 || result.Id == base.Id {
		t.Fatalf("复制版本保存异常：%v %v", result, err)
	}
	request.Id, request.ExpectedDigest, request.BaseVersionId = result.Id, result.Digest, ""
	request.PreviewOnly, request.ExpectedPlanDigest = true, ""
	result, err = app.SaveClusterServiceVersion(ctx, request)
	if err != nil || result.GetPreview().GetStatus() != 3 {
		t.Fatalf("编辑预检失败：%v %v", result, err)
	}
	request.PreviewOnly, request.ExpectedPlanDigest = false, result.Preview.PlanDigest
	request.ManifestContentSecret += "data:\n  value: changed\n"
	if _, err = app.SaveClusterServiceVersion(ctx, request); err == nil {
		t.Fatal("资源修改后仍可以使用旧摘要")
	}
	request.PreviewOnly, request.RetainedResourceHashes, request.ManifestContentSecret = true, nil, ""
	if _, err = app.SaveClusterServiceVersion(ctx, request); err == nil {
		t.Fatal("空资源版本通过预检")
	}

	// 已受理的发布不依赖 HTTP 请求存活，使用同一操作标识查询到后台复检的最终结果。
	release := &adminv1.ClusterServiceReleaseRequest{ClusterServiceId: "1", ClusterId: "2", Namespace: "demo", VersionId: base.Id, Action: "upgrade", OperationKey: "async-release-preview"}
	var operation *adminv1.ClusterServiceReleaseResult
	operation, err = app.PreviewClusterServiceRelease(ctx, release)
	if err != nil || operation.GetStatus() != 3 {
		t.Fatalf("发布预检失败: %v %v", operation, err)
	}
	release.ExpectedPlanDigest = operation.PlanDigest
	reject.Store(true)
	submitCtx, cancel := context.WithCancel(ctx)
	operation, err = app.RunClusterServiceRelease(submitCtx, release)
	cancel()
	app.WaitForReleases()
	if err != nil || operation.GetStatus() != 2 || operation.OperationId == "" {
		t.Fatalf("发布未返回执行中的操作: %v %v", operation, err)
	}
	reject.Store(false)
	var replay *adminv1.ClusterServiceReleaseResult
	replay, err = app.RunClusterServiceRelease(ctx, release)
	if err != nil || replay.GetOperationId() != operation.OperationId || replay.Status != 4 || len(replay.Items) == 0 || replay.Items[0].Status != "failed" {
		t.Fatalf("未返回同一操作的最终结果: %v %v", replay, err)
	}
	if err = db.Model(&models.OperationRecord{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("重复执行发布: %d %v", count, err)
	}
}

// previewClusterConfig 提供本地 Kubernetes API，断言预览和保存全程仅发送模拟写入请求。
func previewClusterConfig(t *testing.T, reject *atomic.Bool) string {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var response string
		var err error
		switch r.URL.Path {
		case "/api":
			response = `{"kind":"APIVersions","apiVersion":"v1","versions":["v1"]}`
		case "/apis":
			response = `{"kind":"APIGroupList","apiVersion":"v1","groups":[]}`
		case "/api/v1":
			response = `{"kind":"APIResourceList","apiVersion":"v1","groupVersion":"v1","resources":[{"name":"secrets","kind":"Secret","namespaced":true},{"name":"configmaps","kind":"ConfigMap","namespaced":true}]}`
		case "/api/v1/namespaces/kube-system", "/api/v1/namespaces/demo":
			response = `{"kind":"Namespace","apiVersion":"v1","metadata":{"name":"demo","uid":"test"}}`
		case "/api/v1/namespaces/demo/secrets", "/api/v1/namespaces/demo/configmaps":
			if r.Method != http.MethodPost || r.URL.Query().Get("dryRun") != "All" {
				t.Error("预览执行了实际写入")
			}
			var payload []byte
			payload, err = io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
				return
			}
			response = string(payload)
			if strings.HasSuffix(r.URL.Path, "/secrets") && !strings.Contains(response, base64.StdEncoding.EncodeToString([]byte("retained-value"))) {
				t.Error("未使用保留的 Secret 原文")
			}
			if reject.Load() {
				w.WriteHeader(http.StatusUnprocessableEntity)
				response = `{"kind":"Status","apiVersion":"v1","status":"Failure","reason":"Invalid","code":422}`
			}
		default:
			if r.Method != http.MethodGet {
				t.Errorf("意外的集群请求：%s %s", r.Method, r.URL.Path)
			}
			w.WriteHeader(http.StatusNotFound)
			response = `{"kind":"Status","apiVersion":"v1","status":"Failure","reason":"NotFound","code":404}`
		}
		if _, err = io.WriteString(w, response); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	return fmt.Sprintf("apiVersion: v1\nkind: Config\ncurrent-context: test\nclusters:\n- name: test\n  cluster:\n    server: %s\n    certificate-authority-data: %s\ncontexts:\n- name: test\n  context:\n    cluster: test\n    user: test\nusers:\n- name: test\n  user: {}\n", server.URL, base64.StdEncoding.EncodeToString(ca))
}

// TestUpgradeVersionHistory 验证候选冻结、窗口边界、独立工作负载版本与重启后的升级、回滚及人工修复。
func TestUpgradeVersionHistory(t *testing.T) {
	t.Run("升级成功", func(t *testing.T) { testUpgradeHistory(t, "succeeded") })
	t.Run("自动回滚", func(t *testing.T) { testUpgradeHistory(t, "rolled_back") })
	t.Run("人工修复", func(t *testing.T) { testUpgradeHistory(t, "unknown") })
}

// testUpgradeHistory 使用模拟集群和临时数据库跑完审批、镜像更新和重启后的部署核对。
func testUpgradeHistory(t *testing.T, outcome string) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/upgrade.db"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	prepareApplicationAccess(t, db)
	for _, statement := range []string{
		"CREATE TABLE base_tenant_project (id INTEGER, tenant_id INTEGER, status INTEGER, deleted_at INTEGER)",
		"INSERT INTO base_tenant_project VALUES (42,21,1,0)",
		"CREATE TABLE cluster_service (id INTEGER PRIMARY KEY, tenant_id INTEGER, project_id INTEGER, name TEXT,code TEXT,remark TEXT,source TEXT,status INTEGER,created_by INTEGER,updated_by INTEGER,created_at DATETIME,updated_at DATETIME,deleted_at INTEGER)",
		"INSERT INTO cluster_service (id,tenant_id,project_id,name,source,status,deleted_at) VALUES(1,21,42,'demo','manual',1,0)",
		"CREATE TABLE cluster_service_version (id INTEGER PRIMARY KEY, cluster_service_id INTEGER, version TEXT, remark TEXT, digest TEXT, status INTEGER, published_at DATETIME, created_by INTEGER, updated_by INTEGER, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME, deleted_at INTEGER DEFAULT 0, UNIQUE(cluster_service_id,version))",
		"CREATE TABLE cluster_service_config (id INTEGER PRIMARY KEY, cluster_service_version_id INTEGER, api_version TEXT, api_group TEXT, kind TEXT, name TEXT, identity_hash TEXT, manifest TEXT, sort INTEGER, created_at DATETIME DEFAULT CURRENT_TIMESTAMP, updated_at DATETIME DEFAULT CURRENT_TIMESTAMP)",
		`INSERT INTO cluster_service_deployment VALUES (5,1,2,'demo',1,1,7,3,'[{"api_version":"apps/v1","kind":"Deployment","name":"app","version":"release-0"},{"api_version":"apps/v1","kind":"Deployment","name":"other","version":"release-A"}]',CURRENT_TIMESTAMP,100)`,
		"CREATE TABLE cluster_info (id INTEGER PRIMARY KEY, tenant_id INTEGER, project_id INTEGER, code, name, environment, region, auth_type INTEGER, credential_id INTEGER, context_name, api_server, cluster_uid, labels, event_retention_days, change_retention_days, remark, sort, status INTEGER, created_by, updated_by, created_at, updated_at, deleted_at INTEGER)",
		"INSERT INTO cluster_info (id,tenant_id,project_id,auth_type,cluster_uid,status,deleted_at) VALUES (2,21,42,2,'test',1,0)",
	} {
		if err = db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	sdk.Runtime.SetKey(testCredentialKey{})
	t.Cleanup(func() { sdk.Runtime.SetKey(nil) })
	repos, platform := testutil.NewRepositories(t, db)
	app := NewClusterServiceCase(&biz.BaseCase{}, repos.ClusterService, repos.ClusterServiceVersion, repos.ClusterServiceConfig, repos.ClusterServiceDeployment, repos.ClusterInfo, repos.Tx, platform, repos.OperationRecord, nil, nil)
	identity := &data.UserTokenPayload{UserId: 100, TenantId: 21, TenantCode: "demo", RoleCode: "operator", TenantProjects: []data.TenantProjectScope{{TenantId: 21, ProjectId: []int64{42}}}}
	ctx := engine.ContextWithAuthClaims(t.Context(), identity.MakeAuthClaims())
	var objects []*unstructured.Unstructured
	objects, err = task.ParseApplicationManifest(`apiVersion: apps/v1
kind: Deployment
metadata:
  name: app
spec:
  template:
    spec:
      containers:
      - name: server
        image: registry.test/team/app:1.2.0
      - name: sidecar
        image: other:2
---
apiVersion: v1
kind: Secret
metadata:
  name: config
stringData:
  password: private-test-value
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: other
spec:
  template:
    spec:
      containers:
      - name: server
        image: registry.test/team/app:1.2.0
`)
	if err != nil {
		t.Fatal(err)
	}
	base := &models.ClusterServiceVersion{ClusterServiceID: 1, Version: "release-A", Status: 2, PublishedAt: new(time.Now())}
	if _, err = app.saveApplicationResourceVersion(ctx, base, objects); err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/registry.json"
	if err = os.WriteFile(path, []byte(`{"projects":{"21/42":{"registry.test/team/app":{}}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KUBE_UPGRADE_CONFIG", path)
	policy := &adminv1.ClusterServiceUpgradePolicy{Enabled: true, Workload: "app", Container: "server", Scope: "patch", IntervalMinutes: 10, TimeoutSeconds: 300, Manual: true, Rollback: true, WindowStart: "01:00", WindowEnd: "02:00"}
	req := &adminv1.ClusterServiceReleaseRequest{ClusterServiceId: "1", ClusterId: "2", Namespace: "demo", VersionId: "1", Action: "auto_config", OperationKey: "auto-config-history-test", AutoUpgrade: policy}
	// 旧角色保留手动发布能力，但未授权新按钮时不能配置自动升级。
	if _, err = app.PreviewClusterServiceRelease(ctx, req); kratoserrors.Code(err) != http.StatusForbidden {
		t.Fatalf("缺少自动升级权限仍可预检: %v", err)
	}
	if err = db.Exec("UPDATE base_role SET menus='[1,2,3]'").Error; err != nil {
		t.Fatal(err)
	}
	var preview *adminv1.ClusterServiceReleaseResult
	preview, err = app.PreviewClusterServiceRelease(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	req.ExpectedPlanDigest = preview.PlanDigest
	if err = db.Exec("UPDATE base_menu SET status=2 WHERE id=3").Error; err != nil {
		t.Fatal(err)
	}
	if _, err = app.RunClusterServiceRelease(ctx, req); kratoserrors.Code(err) != http.StatusForbidden {
		t.Fatalf("预检后禁用自动升级按钮仍可执行: %v", err)
	}
	if err = db.Exec("UPDATE base_menu SET status=1 WHERE id=3").Error; err != nil {
		t.Fatal(err)
	}
	policy.Scope = "major"
	if _, err = app.RunClusterServiceRelease(ctx, req); err == nil {
		t.Fatal("预检后篡改策略未被拒绝")
	}
	policy.Scope = "patch"
	for range 2 {
		if _, err = app.RunClusterServiceRelease(ctx, req); err != nil {
			t.Fatal(err)
		}
	}
	var state kubeData.ApplicationUpgrade
	if err = db.First(&state).Error; err != nil {
		t.Fatal(err)
	}
	image := "registry.test/team/app:1.2.1@sha256:" + strings.Repeat("a", 64)
	for range 2 {
		if err = app.saveUpgradeCandidate(ctx, &state, policy, "1.2.1", image); err != nil {
			t.Fatal(err)
		}
	}
	var count int64
	if err = db.Model(&models.ClusterServiceVersion{}).Count(&count).Error; err != nil || count != 2 || state.Phase != "pending" || state.CandidateVersionID != 2 {
		t.Fatalf("未复用候选版本 %d %+v %v", count, state, err)
	}
	var snapshots []applicationResourceSnapshot
	snapshots, err = app.loadApplicationResources(ctx, 2)
	if err != nil || len(snapshots) != 3 || !strings.Contains(string(snapshots[0].raw), image) || !strings.Contains(string(snapshots[0].raw), "other:2") || !strings.Contains(string(snapshots[1].raw), "private-test-value") || strings.Contains(snapshots[1].row.Manifest, "private-test-value") {
		t.Fatalf("候选快照或加密资源有误 %v", err)
	}
	snapshots, err = app.loadApplicationResources(ctx, 1)
	if err != nil || strings.Contains(string(snapshots[0].raw), image) {
		t.Fatal("基础版本被改写")
	}
	// 待确认状态即使过了检测时间，也不能再次访问仓库或改变审批的修订号。
	frozen := state.Revision
	if err = db.Exec("UPDATE cluster_service_upgrade SET next_check_at=?", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if err = app.RunDueUpgrades(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err = db.First(&state).Error; err != nil || state.Phase != "pending" || state.Revision != frozen || state.CandidateVersionID != 2 {
		t.Fatalf("定时检测替换了待审批候选: %+v %v", state, err)
	}
	req.Action, req.VersionId, req.AutoUpgrade, req.PolicyRevision, req.OperationKey = "auto_approve", "2", nil, new(applicationOptionalID(state.Revision)), "auto-approve-history-test"
	preview, err = app.PreviewClusterServiceRelease(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	req.ExpectedPlanDigest = preview.PlanDigest
	if _, err = app.RunClusterServiceRelease(ctx, req); err != nil {
		t.Fatal(err)
	}
	if err = db.First(&state).Error; err != nil || state.Phase != "approved" {
		t.Fatal("审批未绑定候选版本")
	}
	for _, menus := range []string{"[2,3]", "[1,3]", "[1,2]"} {
		if err = db.Exec("UPDATE base_role SET menus=?", menus).Error; err != nil {
			t.Fatal(err)
		}
		if _, err = platform.ApplicationAccess(ctx, 100, 21, 42, 42, true); kratoserrors.Code(err) != http.StatusForbidden {
			t.Fatalf("角色只有 %s 时未拒绝自动升级: %v", menus, err)
		}
	}
	// 首次预检跨过窗口结束时间，下次窗口重新分配操作标识。
	initialKey := fmt.Sprintf("kube-upgrade-5-%d", state.Revision)
	operationKey := fmt.Sprintf("kube-upgrade-5-%d", state.Revision+2)
	var writes, previews atomic.Int32
	var readFailed atomic.Bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var response string
		var err error
		switch r.URL.Path {
		case "/api/v1/namespaces/kube-system":
			response = `{"kind":"Namespace","apiVersion":"v1","metadata":{"name":"kube-system","uid":"test"}}`
		case "/apis/apps/v1/namespaces/demo/deployments/app":
			if r.Method == http.MethodPatch {
				var patch []struct{ Op, Path, Value string }
				if err = json.NewDecoder(r.Body).Decode(&patch); err != nil || len(patch) != 5 {
					t.Errorf("镜像更新请求无效: %v", err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				wantVersion, wantImage, wantOperation := "1.2.1", image, operationKey
				if r.URL.Query().Get("dryRun") == "All" {
					if previews.Add(1) == 1 {
						wantOperation = initialKey
					}
				} else if writes.Add(1) == 2 {
					wantVersion, wantImage, wantOperation = "release-0", "registry.test/team/app:1.2.0", operationKey+"-rollback"
				}
				if patch[0].Value != "abc" || patch[1].Value != "42" || patch[2].Path != "/spec/template/spec/containers/0/image" || patch[2].Value != wantImage || patch[3].Value != wantVersion || patch[4].Value != wantOperation {
					t.Errorf("镜像或版本更新错误: %+v", patch)
				}
			} else if r.Method != http.MethodGet {
				t.Errorf("意外的部署请求: %s", r.Method)
			} else if writes.Load() > 0 && !readFailed.Swap(true) {
				w.WriteHeader(http.StatusServiceUnavailable)
				response = `{"kind":"Status","apiVersion":"v1","status":"Failure","reason":"ServiceUnavailable","code":503}`
				break
			}
			operation, version, liveImage := "", "release-0", "registry.test/team/app:1.2.0"
			conditions := "[]"
			switch writes.Load() {
			case 1:
				operation, version, liveImage = operationKey, "1.2.1", image
				switch outcome {
				case "unknown":
					// 平台重启前，运维已通过 kubectl set image 恢复服务。
					liveImage = "registry.test/team/app:1.2.2"
				case "rolled_back":
					conditions = `[{"type":"Progressing","status":"False","reason":"ProgressDeadlineExceeded"}]`
				}
			case 2:
				operation = operationKey + "-rollback"
			}
			response = fmt.Sprintf(`{"kind":"Deployment","apiVersion":"apps/v1","metadata":{"name":"app","namespace":"demo","resourceVersion":"42","generation":2,"uid":"abc","labels":{"kratos-kube.io/deployment-id":"5"},"annotations":{"kratos-kube.io/application-version":"%s","kratos-kube.io/upgrade-operation":"%s"}},"spec":{"replicas":1,"strategy":{"type":"RollingUpdate"},"template":{"spec":{"containers":[{"name":"server","image":"%s","readinessProbe":{"tcpSocket":{"port":80}}}]}}},"status":{"observedGeneration":2,"replicas":1,"updatedReplicas":1,"readyReplicas":1,"availableReplicas":1,"conditions":%s}}`, version, operation, liveImage, conditions)
		default:
			t.Errorf("意外请求 %s", r.URL.Path)
			w.WriteHeader(404)
		}
		if _, err = io.WriteString(w, response); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	config := fmt.Sprintf("apiVersion: v1\nkind: Config\ncurrent-context: test\nclusters:\n- name: test\n  cluster:\n    server: %s\n    certificate-authority-data: %s\ncontexts:\n- name: test\n  context:\n    cluster: test\n    user: test\nusers:\n- name: test\n  user: {}\n", server.URL, base64.StdEncoding.EncodeToString(ca))
	var encrypted string
	encrypted, err = secretcrypto.EncryptFieldEnvelope(make([]byte, 32), "cluster_credential:21:42:3", config)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Exec("CREATE TABLE cluster_credential (id INTEGER, tenant_id INTEGER, project_id INTEGER, credential_type INTEGER, secret_data TEXT, status INTEGER, deleted_at INTEGER)").Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Exec("INSERT INTO cluster_credential VALUES(3,21,42,1,?,1,0)", encrypted).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Exec("UPDATE cluster_info SET auth_type=1,credential_id=3").Error; err != nil {
		t.Fatal(err)
	}
	app.monitor = task.NewMonitorTask(map[string]*kitgorm.Client{kitgorm.DefaultClientName: {DB: db}})
	// 已审批但尚未执行的升级也必须在调度时重新校验按钮权限。
	if err = app.RunDueUpgrades(t.Context()); kratoserrors.Code(err) != http.StatusForbidden || writes.Load() != 0 || previews.Load() != 0 {
		t.Fatalf("撤销自动升级权限后仍触发了集群操作: %v", err)
	}
	if err = db.Exec("UPDATE base_role SET menus='[1,2,3]'").Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Exec("UPDATE cluster_service_upgrade SET next_check_at=?", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	inside := time.Date(2026, 12, 29, 1, 59, 59, 0, time.Local)
	app.upgradeNow = func() time.Time {
		if previews.Load() == 1 {
			return inside.Add(time.Second)
		}
		return inside
	}
	if err = app.RunDueUpgrades(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err = db.First(&state).Error; err != nil || !state.Enabled || state.Phase != "approved" || state.OperationID != 0 || state.CandidateVersionID != 2 || writes.Load() != 0 || previews.Load() != 1 {
		t.Fatalf("越过窗口后没有恢复已审批候选: %+v %v", state, err)
	}
	app.upgradeNow = func() time.Time { return inside }
	if err = db.Exec("UPDATE cluster_service_upgrade SET next_check_at=?", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if err = app.RunDueUpgrades(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err = db.First(&state).Error; err != nil || state.Phase != "running" || writes.Load() != 1 || previews.Load() != 2 {
		t.Fatalf("未按预期更新 Deployment %+v %v", state, err)
	}
	if err = app.expireApplicationRelease(ctx, &models.ClusterServiceDeployment{ID: 5, OperationID: state.OperationID}); err == nil {
		t.Fatal("未保护执行中的自动升级")
	}
	if err = db.Exec("UPDATE cluster_service_upgrade SET next_check_at=?", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	restarted := NewClusterServiceCase(&biz.BaseCase{}, repos.ClusterService, repos.ClusterServiceVersion, repos.ClusterServiceConfig, repos.ClusterServiceDeployment, repos.ClusterInfo, repos.Tx, platform, repos.OperationRecord, app.monitor, nil)
	if err = restarted.RunDueUpgrades(t.Context()); err == nil || !readFailed.Load() {
		t.Fatal("未检测到读取工作负载时的临时错误")
	}
	if err = db.First(&state).Error; err != nil || !state.Enabled || state.Plan == "" || state.Phase != "running" || state.OperationID == 0 {
		t.Fatalf("临时错误丢失了执行计划: %+v %v", state, err)
	}
	if err = db.Exec("UPDATE cluster_service_upgrade SET next_check_at=?", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if err = restarted.RunDueUpgrades(t.Context()); err != nil {
		t.Fatal(err)
	}
	switch outcome {
	case "unknown":
		if err = db.First(&state).Error; err != nil || writes.Load() != 1 || state.Enabled || state.Phase != "unknown" || state.OperationID != 0 || state.BaseVersionID != 1 {
			t.Fatalf("人工修复后未暂停升级并保留基线: %+v %v", state, err)
		}
		var current models.ClusterServiceDeployment
		if err = db.First(&current).Error; err != nil || current.Status != 5 || current.CurrentVersionID != 1 || current.DesiredVersionID != 2 {
			t.Fatalf("人工恢复的镜像被误认为发布成功: %+v %v", current, err)
		}
		var record models.OperationRecord
		if err = db.First(&record, current.OperationID).Error; err != nil || record.Status != 6 || record.Action != "auto_upgrade" {
			t.Fatalf("人工恢复后未保留待核对的升级记录: %+v %v", record, err)
		}
		return
	case "succeeded":
		if err = db.First(&state).Error; err != nil || writes.Load() != 1 || state.Phase != "succeeded" || state.BaseVersionID != 2 {
			t.Fatalf("未能确认升级成功: %+v %v", state, err)
		}
		var current models.ClusterServiceDeployment
		if err = db.First(&current).Error; err != nil {
			t.Fatal(err)
		}
		var refs []task.ApplicationResourceRef
		if err = json.Unmarshal([]byte(current.ManagedResources), &refs); err != nil || len(refs) != 2 || refs[0].Version != "1.2.1" || refs[1].Version != "release-A" {
			t.Fatalf("未独立维护两个工作负载的版本: %+v %v", refs, err)
		}
		return
	}
	if err = db.First(&state).Error; err != nil || writes.Load() != 2 || state.Phase != "running" || !strings.Contains(state.Plan, `"RollingBack":true`) {
		t.Fatalf("未记录正在回滚的部署: %+v %v", state, err)
	}
	if err = db.Exec("UPDATE cluster_service_upgrade SET next_check_at=?", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if err = app.RunDueUpgrades(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err = db.First(&state).Error; err != nil || writes.Load() != 2 || state.Phase != "rolled_back" {
		t.Fatalf("重启后重复更新镜像或未确认回滚 %+v %v", state, err)
	}
	var deployment models.ClusterServiceDeployment
	if err = db.First(&deployment).Error; err != nil || deployment.CurrentVersionID != 1 || deployment.DesiredVersionID != 1 || deployment.Status != 3 || state.Enabled {
		t.Fatalf("回滚状态异常 %+v %v", deployment, err)
	}
	var history []*models.OperationRecord
	err = db.Where("action IN ? AND status<>5", []string{"auto_upgrade", "auto_rollback"}).Order("id").Find(&history).Error
	if err != nil || len(history) != 2 || history[0].Status != 4 || history[0].ApplicationVersionID != 2 || history[1].Status != 3 || history[1].ApplicationVersionID != 1 {
		t.Fatalf("缺少升级或回滚记录 %v %v", history, err)
	}
	if err = db.Model(&models.ClusterServiceVersion{}).Where("status=2").Count(&count).Error; err != nil || count != 2 {
		t.Fatal("回滚后版本记录丢失")
	}
}

// TestApplicationAccess 校验平台管理员按钮权限和租户、岗位、部门的有效项目范围。
func TestApplicationAccess(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(t.TempDir()+"/access.db"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	prepareApplicationAccess(t, db)
	_, platform := testutil.NewRepositories(t, db)
	for _, tc := range []struct {
		name, statement string
		allowed         bool
	}{
		{"平台管理员缺少按钮", "UPDATE base_tenant SET code='0000'; UPDATE base_role SET code='admin',menus='[1,3]'", false},
		{"平台管理员全部按钮", "UPDATE base_role SET menus='[1,2,3]'", true},
		{"平台超级管理员", "UPDATE base_role SET code='super',menus='[]'", true},
		{"普通租户同名角色", "UPDATE base_tenant SET code='demo'; UPDATE base_tenant_project_grant SET project_id='[0]'", false},
		{"只授权应用项目", "UPDATE base_tenant_project_grant SET project_id='[42]'; UPDATE base_role SET code='operator',menus='[1,2,3]'", false},
		{"岗位授权集群项目", "INSERT INTO base_tenant_project_grant VALUES(21,1,31,'[43]')", true},
		{"岗位已停用", "UPDATE base_post SET status=2", false},
		{"租户管理员无显式授权", "DELETE FROM base_tenant_project_grant; UPDATE base_role SET code='tenant'", true},
		{"部门已停用", "UPDATE base_dept SET status=2", false},
		{"角色属于其他租户", "UPDATE base_dept SET status=1; UPDATE base_role SET tenant_id=22", false},
		{"混合全部项目和单个项目", "UPDATE base_role SET tenant_id=21,code='operator'; INSERT INTO base_tenant_project_grant VALUES(21,4,100,'[0,42]')", false},
	} {
		if err = db.Exec(tc.statement).Error; err != nil {
			t.Fatal(err)
		}
		_, err = platform.ApplicationAccess(t.Context(), 100, 21, 42, 43, true)
		if (err == nil) != tc.allowed || err != nil && kratoserrors.Code(err) != http.StatusForbidden {
			t.Fatalf("%s 期望允许=%t, 错误 %v", tc.name, tc.allowed, err)
		}
	}
}

// prepareApplicationAccess 在临时库准备版本预检和自动升级共用的授权数据。
func prepareApplicationAccess(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := db.AutoMigrate(&kubeData.ApplicationUpgrade{}); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		"CREATE TABLE cluster_service_deployment (id INTEGER PRIMARY KEY, cluster_service_id INTEGER, cluster_id INTEGER, namespace TEXT, current_version_id INTEGER, desired_version_id INTEGER, operation_id INTEGER, status INTEGER, managed_resources TEXT, updated_at DATETIME,updated_by INTEGER)",
		"CREATE TABLE operation_record (id INTEGER PRIMARY KEY,tenant_id INTEGER,cluster_id INTEGER,operation_key TEXT UNIQUE,request_hash TEXT,request_id TEXT,trace_id TEXT,operation_log_id INTEGER,target_type INTEGER,resource_id INTEGER,resource_uid TEXT,api_group TEXT,kind TEXT,namespace TEXT,name TEXT,application_deployment_id INTEGER,application_version_id INTEGER,action TEXT,expected_version TEXT,params TEXT,result TEXT,error_message TEXT,status INTEGER,created_by INTEGER,updated_by INTEGER,started_at DATETIME,completed_at DATETIME,created_at DATETIME DEFAULT CURRENT_TIMESTAMP,updated_at DATETIME)",
		"CREATE TABLE base_tenant (id INTEGER,code TEXT,status INTEGER,deleted_at INTEGER)",
		"INSERT INTO base_tenant VALUES (21,'demo',1,0)",
		"CREATE TABLE base_user (id INTEGER,tenant_id INTEGER, role_id INTEGER, post_id INTEGER, dept_id INTEGER, status INTEGER,deleted_at INTEGER)",
		"INSERT INTO base_user VALUES (100,21,10,31,32,1,0)",
		"CREATE TABLE base_role (id INTEGER,tenant_id INTEGER,code TEXT,menus TEXT,status INTEGER,deleted_at INTEGER)",
		"INSERT INTO base_role VALUES(10,21,'operator','[1,2]',1,0)",
		"CREATE TABLE base_menu(id INTEGER,type INTEGER,path TEXT,status INTEGER,deleted_at INTEGER)",
		"INSERT INTO base_menu VALUES(1,3,'kube:application:version',1,0),(2,3,'kube:operation:deploy',1,0),(3,3,'kube:application:auto-upgrade',1,0)",
		"CREATE TABLE base_tenant_project_grant (tenant_id INTEGER,subject_type INTEGER,subject_id INTEGER,project_id TEXT)",
		"INSERT INTO base_tenant_project_grant VALUES(21,4,100,'[42]')",
		"CREATE TABLE base_dept (id INTEGER,tenant_id INTEGER,status INTEGER,deleted_at INTEGER)",
		"INSERT INTO base_dept VALUES(32,21,1,0)",
		"CREATE TABLE base_post (id INTEGER,tenant_id INTEGER,status INTEGER,deleted_at INTEGER)",
		"INSERT INTO base_post VALUES(31,21,1,0)",
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
}
