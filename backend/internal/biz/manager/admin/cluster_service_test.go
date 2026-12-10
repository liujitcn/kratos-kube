package admin

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-kit/auth/authn/engine"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	kitgorm "github.com/liujitcn/kratos-kit/database/gorm"
	"github.com/liujitcn/kratos-kit/sdk"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kube/backend/internal/data/testutil"
	"github.com/liujitcn/kratos-kube/backend/internal/task"
	"github.com/liujitcn/kube-kit/client"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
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

// TestApplicationVersionMySQL 验证真实数据库内应用导入、版本冻结、复制、敏感配置及项目权限。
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
	identity := &authdata.UserTokenPayload{UserId: 100, TenantId: 21, TenantCode: "test", UserName: "test", RoleCode: "test", TenantProjects: []authdata.TenantProjectScope{{TenantId: 21, ProjectId: []int64{42}}}}
	ctx := engine.ContextWithAuthClaims(t.Context(), identity.MakeAuthClaims())
	repos, platform := testutil.NewRepositories(t, db)
	app := NewClusterServiceCase(&biz.BaseCase{}, repos.ClusterService, repos.ClusterServiceVersion, repos.ClusterServiceConfig, repos.ClusterServiceDeployment, repos.ClusterInfo, repos.Tx, platform)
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
	_, err = app.SaveClusterServiceVersion(ctx, &adminv1.SaveClusterServiceVersionRequest{Id: v1.Id, ClusterServiceId: created.Id, Version: "v1", ExpectedDigest: v1.Digest, ReplaceResources: true})
	if err == nil {
		t.Fatal("已发布版本仍可编辑")
	}
	var v2 *adminv1.ClusterServiceVersion
	v2, err = app.SaveClusterServiceVersion(ctx, &adminv1.SaveClusterServiceVersionRequest{ClusterServiceId: created.Id, Version: "v2", BaseVersionId: v1.Id})
	if err != nil || v2.GetDigest() != v1.Digest {
		t.Fatalf("版本复制异常: %v", err)
	}
	var difference *adminv1.CompareClusterServiceVersionResponse
	difference, err = app.CompareClusterServiceVersion(ctx, &adminv1.CompareClusterServiceVersionRequest{SourceId: v1.Id, TargetId: v2.Id})
	if err != nil || len(difference.GetDifferences()) != 0 {
		t.Fatalf("相同快照出现差异: %v", err)
	}
	identity.TenantProjects = []authdata.TenantProjectScope{{TenantId: 21, ProjectId: []int64{43}}}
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
	identity := &authdata.UserTokenPayload{UserId: 100, TenantId: 21, TenantCode: "test", UserName: "test", RoleCode: "test", TenantProjects: []authdata.TenantProjectScope{{TenantId: 21, ProjectId: []int64{42}}}}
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
	app := NewClusterServiceCase(base, repos.ClusterService, repos.ClusterServiceVersion, repos.ClusterServiceConfig, repos.ClusterServiceDeployment, repos.ClusterInfo, repos.Tx, platform)
	resources := NewResourceInfoCase(base, repos.ClusterInfo, repos.ResourceInfo, monitor)
	delivery := NewClusterServiceDeliveryCase(app, repos.OperationRecord, monitor, resources)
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
	preview, err = delivery.PreviewClusterServiceRelease(ctx, req)
	if err != nil || preview.GetStatus() != 3 {
		t.Fatalf("发布预检异常：%v, %v", preview, err)
	}
	req.ExpectedPlanDigest = preview.PlanDigest
	var result *adminv1.ClusterServiceReleaseResult
	result, err = delivery.RunClusterServiceRelease(ctx, req)
	if err != nil || result.GetStatus() != 3 || result.CurrentVersionId != version.Id {
		t.Fatalf("发布异常：%v, %v", result, err)
	}
	var replay *adminv1.ClusterServiceReleaseResult
	replay, err = delivery.RunClusterServiceRelease(ctx, req)
	if err != nil || replay.GetOperationId() != result.OperationId {
		t.Fatalf("发布幂等异常：%v", err)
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
	replay, err = delivery.RunClusterServiceRelease(ctx, req)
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
	adopted, err = delivery.RegisterDiscoveredClusterService(ctx, &adminv1.RegisterDiscoveredClusterServiceRequest{ResourceId: fmt.Sprint(source.ID), Code: "external-demo", Name: "External Demo"})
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
	updated, err = delivery.SyncDiscoveredClusterService(ctx, &adminv1.GetClusterServiceRequest{Id: adopted.Application.Id})
	if err != nil || updated.Deployments[0].CurrentVersionId == before {
		t.Fatalf("同步来源版本异常：%v", err)
	}
	_, err = delivery.PreviewClusterServiceRelease(ctx, &adminv1.ClusterServiceReleaseRequest{ClusterServiceId: adopted.Application.Id, ClusterId: cluster.Id, Namespace: namespace, Action: "uninstall"})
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
	adopted, err = delivery.RegisterDiscoveredClusterService(ctx, &adminv1.RegisterDiscoveredClusterServiceRequest{ResourceId: fmt.Sprint(source.ID), Code: "helm-example", Name: "Helm Example"})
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
