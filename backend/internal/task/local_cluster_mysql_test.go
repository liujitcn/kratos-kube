package task

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/liujitcn/kratos-kit/sdk"
	"github.com/liujitcn/kratos-kit/secretcrypto"
	"github.com/liujitcn/kube-kit/client"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"helm.sh/helm/v3/pkg/chart"
	"helm.sh/helm/v3/pkg/release"
	"helm.sh/helm/v3/pkg/storage/driver"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type clusterTestKey struct{ key []byte }

// Derive 提供用于独立联调库的随机测试密钥。
func (k clusterTestKey) Derive(context.Context, string) ([]byte, error) {
	return k.key, nil
}

// TestLocalClusterMySQL 验证独立测试命名空间内真实集群的凭据、操作及资源采集。
func TestLocalClusterMySQL(t *testing.T) {
	dsn, configPath := os.Getenv("KUBE_TEST_MYSQL"), os.Getenv("KUBE_TEST_KUBECONFIG")
	if dsn == "" || configPath == "" {
		t.Skip("未提供独立 MySQL 和本地 Kubernetes 联调配置")
	}
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal("无法读取联调配置")
	}
	config, err := KubeconfigConnection(raw, "")
	if err != nil {
		t.Fatal(err)
	}
	kube, err := client.New(config)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	namespace := fmt.Sprintf("kratos-kube-e2e-%d", time.Now().UnixNano())
	_, err = kube.Kubernetes.CoreV1().Namespaces().Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}}, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cleanupCancel()
		if cleanupErr := kube.Kubernetes.CoreV1().Namespaces().Delete(cleanup, namespace, metav1.DeleteOptions{}); cleanupErr != nil {
			t.Errorf("联调命名空间清理失败: %v", cleanupErr)
		}
	})
	var db *gorm.DB
	db, err = gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	rand.Read(key)
	sdk.Runtime.SetKey(clusterTestKey{key: key})
	t.Cleanup(func() { sdk.Runtime.SetKey(nil) })
	var encrypted string
	encrypted, err = secretcrypto.EncryptFieldEnvelope(key, "cluster_credential:1:1:1", string(raw))
	if err != nil {
		t.Fatal(err)
	}
	err = db.Table("cluster_credential").Create(map[string]any{"id": 1, "tenant_id": 1, "project_id": 1, "name": "联调凭据", "credential_type": 1, "secret_data": encrypted, "status": 1}).Error
	if err != nil {
		t.Fatal("联调凭据保存失败")
	}
	cluster := clusterRecord{ID: 1, TenantID: 1, ProjectID: 1, CredentialID: 1, AuthType: 1, EventRetentionDays: 30, ChangeRetentionDays: 30}
	err = db.Table("cluster_info").Create(map[string]any{"id": cluster.ID, "tenant_id": cluster.TenantID, "project_id": cluster.ProjectID, "credential_id": cluster.CredentialID, "code": "local-e2e", "name": "本地联调集群", "auth_type": cluster.AuthType, "status": 1}).Error
	if err != nil {
		t.Fatal(err)
	}
	monitor := &MonitorTask{db: db}
	for _, name := range []string{"left", "right"} {
		obj, _, err := ParseCreateManifest(namespace, fmt.Sprintf("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: %s\ndata:\n  key: %s-value\n", name, name))
		if err != nil {
			t.Fatal(err)
		}
		outcome := monitor.CreateManifestOperation(ctx, cluster.ID, obj)
		if outcome.Status != 3 || outcome.UID == "" {
			t.Fatalf("真实集群资源创建失败: %+v", outcome)
		}
	}
	var left, right *corev1.ConfigMap
	left, err = kube.Kubernetes.CoreV1().ConfigMaps(namespace).Get(ctx, "left", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	right, err = kube.Kubernetes.CoreV1().ConfigMaps(namespace).Get(ctx, "right", metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var manifest ResourceManifest
	manifest, err = monitor.ReadResourceManifest(ctx, ManifestTarget{ClusterID: cluster.ID, Version: "v1", Resource: "configmaps", Kind: "ConfigMap", Namespace: namespace, Name: left.Name, UID: string(left.UID)})
	if err != nil || len(manifest.Keys) != 1 || strings.Contains(manifest.YAML, "left-value") {
		t.Fatalf("真实集群清单读取异常: %v", err)
	}
	var diffs []ResourceDifference
	diffs, err = monitor.CompareResources(ctx, CompareTarget{ClusterID: cluster.ID, Kind: "ConfigMap", Namespace: namespace, Name: left.Name, UID: string(left.UID)}, CompareTarget{ClusterID: cluster.ID, Kind: "ConfigMap", Namespace: namespace, Name: right.Name, UID: string(right.UID)})
	if err != nil || len(diffs) != 1 || diffs[0].Change == "" {
		t.Fatalf("真实集群资源对比异常: %v", err)
	}
	storage := driver.NewSecrets(kube.Kubernetes.CoreV1().Secrets(namespace))
	published := &release.Release{
		Name: "helm-check", Namespace: namespace, Version: 1,
		Info:     &release.Info{Status: release.StatusSuperseded},
		Chart:    &chart.Chart{Metadata: &chart.Metadata{Name: "demo", Version: "1.2.3", AppVersion: "2.0.0"}},
		Config:   map[string]any{"password": "helm-test-private-value"},
		Manifest: "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: helm-config\ndata:\n  private: helm-test-private-value\n",
	}
	err = storage.Create("sh.helm.release.v1.helm-check.v1", published)
	if err != nil {
		t.Fatal(err)
	}
	published.Version = 2
	published.Info.Status = release.StatusDeployed
	published.Chart.Metadata.Version = "1.3.0"
	err = storage.Create("sh.helm.release.v1.helm-check.v2", published)
	if err != nil {
		t.Fatal(err)
	}
	var plan resourceWatchPlan
	err = monitor.collect(ctx, cluster, &plan)
	if err != nil {
		t.Logf("采集存在不可用范围: %v", err)
	}
	var count int64
	err = db.Table("resource_info").Where("cluster_id=? AND namespace=? AND kind='ConfigMap' AND api_group='' AND name IN ? AND removed_at IS NULL", cluster.ID, namespace, []string{"left", "right"}).Count(&count).Error
	if err != nil || count != 2 {
		t.Fatalf("实际资源未完成投影: %d, %v", count, err)
	}
	var chartSummary string
	err = db.Table("resource_info").Where("cluster_id=? AND namespace=? AND api_group='helm.storage' AND kind='HelmRelease' AND name=? AND removed_at IS NULL", cluster.ID, namespace, published.Name).Select("summary").Scan(&chartSummary).Error
	if err != nil || chartSummary == "" || strings.Contains(chartSummary, "helm-test-private-value") {
		t.Fatalf("实际 Helm 发布投影异常: %v", err)
	}
	var chartMetadata struct {
		ChartName    string           `json:"chart_name"`
		ChartVersion string           `json:"chart_version"`
		AppVersion   string           `json:"app_version"`
		Revision     string           `json:"revision"`
		History      []map[string]any `json:"version_history"`
	}
	err = json.Unmarshal([]byte(chartSummary), &chartMetadata)
	if err != nil || chartMetadata.ChartName != "demo" || chartMetadata.ChartVersion != "1.3.0" || chartMetadata.AppVersion != "2.0.0" || chartMetadata.Revision != "2" || len(chartMetadata.History) != 2 {
		t.Fatalf("实际 Helm 发布版本投影不完整: %+v, %v", chartMetadata, err)
	}
	manifest, err = monitor.ReadResourceManifest(ctx, ManifestTarget{ClusterID: cluster.ID, Group: "helm.storage", Version: "v1", Resource: "releases", Kind: "HelmRelease", Namespace: namespace, Name: published.Name, UID: helmReleaseUID(namespace, published.Name)})
	if err != nil || manifest.HelmRevision != "2" || !strings.Contains(manifest.HelmValuesYAML, "password") || strings.Contains(manifest.HelmValuesYAML, "helm-test-private-value") || strings.Contains(manifest.YAML, "helm-test-private-value") {
		t.Fatalf("实际 Helm 发布详情异常: %v", err)
	}
	published.Info.Status = release.StatusFailed
	err = storage.Update("sh.helm.release.v1.helm-check.v2", published)
	if err != nil {
		t.Fatal(err)
	}
	err = monitor.collectHelm(ctx, cluster, kube.Kubernetes, config, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var changeCount int64
	err = db.Table("resource_change").Where("cluster_id=? AND resource_uid=? AND health_status=4", cluster.ID, helmReleaseUID(namespace, published.Name)).Count(&changeCount).Error
	if err != nil || changeCount != 1 {
		t.Fatalf("同一 Helm revision 状态更新未记录: %d, %v", changeCount, err)
	}
	var identity string
	err = db.Table("cluster_info").Select("cluster_uid").Where("id=?", cluster.ID).Scan(&identity).Error
	if err != nil || identity == "" {
		t.Fatal("真实集群身份未保存", err)
	}
	index := slices.IndexFunc(plan.collections, func(scope resourceWatchScope) bool {
		return scope.selection.Resource.Kind == "ConfigMap" && scope.selection.Resource.GVR.Group == ""
	})
	if index < 0 || !plan.collections[index].metadataOnly {
		t.Fatal("ConfigMap 未启用元数据监听")
	}
	// 先在真实集群产生完整变更序列，再验证从 List 版本恢复的事件流。
	var observed *corev1.ConfigMap
	observed, err = kube.Kubernetes.CoreV1().ConfigMaps(namespace).Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "watch"}, Data: map[string]string{"private": "watch-private-test-value"}}, metav1.CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	observed.Labels = map[string]string{"app": "watch-updated"}
	observed, err = kube.Kubernetes.CoreV1().ConfigMaps(namespace).Update(ctx, observed, metav1.UpdateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	err = kube.Kubernetes.CoreV1().ConfigMaps(namespace).Delete(ctx, observed.Name, metav1.DeleteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	watchContext, cancelWatch := context.WithTimeout(ctx, 5*time.Second)
	defer cancelWatch()
	err = monitor.watchResourceCollection(watchContext, cluster, plan, plan.collections[index])
	if err != nil {
		t.Fatal(err)
	}
	var changes []int
	err = db.Table("resource_change").Where("cluster_id=? AND resource_uid=?", cluster.ID, string(observed.UID)).Order("id").Pluck("change_type", &changes).Error
	if err != nil || !slices.Equal(changes, []int{1, 2, 3}) {
		t.Fatalf("真实 ConfigMap 增量事件缺失: %v, %v", changes, err)
	}
	var summary string
	err = db.Table("resource_info").Where("cluster_id=? AND uid=? AND removed_at IS NOT NULL", cluster.ID, string(observed.UID)).Select("summary").Scan(&summary).Error
	if err != nil || summary == "" || strings.Contains(summary, "watch-private-test-value") {
		t.Fatal("ConfigMap 元数据投影异常", err)
	}
	if image := os.Getenv("KUBE_TEST_LOG_IMAGE"); image != "" {
		var pod *corev1.Pod
		pod, err = kube.Kubernetes.CoreV1().Pods(namespace).Create(ctx, &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "log-check"},
			Spec: corev1.PodSpec{
				RestartPolicy: corev1.RestartPolicyOnFailure,
				Containers: []corev1.Container{{Name: "app", Image: image, ImagePullPolicy: corev1.PullIfNotPresent,
					Command:      []string{"sh", "-c", "if test -f /state/restarted; then echo current-log; sleep 120; else touch /state/restarted; echo previous-log; exit 1; fi"},
					VolumeMounts: []corev1.VolumeMount{{Name: "state", MountPath: "/state"}}}},
				Volumes: []corev1.Volume{{Name: "state", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}}},
			},
		}, metav1.CreateOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for {
			pod, err = kube.Kubernetes.CoreV1().Pods(namespace).Get(ctx, pod.Name, metav1.GetOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if len(pod.Status.ContainerStatuses) == 1 && pod.Status.ContainerStatuses[0].Ready && pod.Status.ContainerStatuses[0].RestartCount == 1 {
				break
			}
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(time.Second):
			}
		}
		for _, test := range []struct {
			previous bool
			want     string
		}{{false, "current-log"}, {true, "previous-log"}} {
			var containers []string
			var selected, text string
			var truncated bool
			containers, selected, text, truncated, err = monitor.ReadPodLog(ctx, cluster.ID, namespace, pod.Name, string(pod.UID), "app", test.previous)
			if err != nil || !slices.Equal(containers, []string{"app"}) || selected != "app" || !strings.Contains(text, test.want) || truncated {
				t.Fatalf("实际容器日志查询失败 previous=%v: %v", test.previous, err)
			}
		}
	}
}
