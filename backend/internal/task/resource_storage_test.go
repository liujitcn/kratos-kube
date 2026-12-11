package task

import (
	"testing"

	"github.com/liujitcn/kube-kit/health"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// TestStorageSummary 验证卷绑定身份、容量与存储类扩容能力的投影。
func TestStorageSummary(t *testing.T) {
	claim := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "PersistentVolumeClaim", "metadata": map[string]any{"name": "data", "namespace": "test", "uid": "claim-uid"}, "spec": map[string]any{"volumeName": "volume", "storageClassName": "standard", "resources": map[string]any{"requests": map[string]any{"storage": "20Gi"}}}, "status": map[string]any{"phase": "Bound", "capacity": map[string]any{"storage": "10Gi"}}}}
	volumes := map[string]*corev1.PersistentVolume{"volume": {ObjectMeta: v1.ObjectMeta{Name: "volume"}, Spec: corev1.PersistentVolumeSpec{ClaimRef: &corev1.ObjectReference{Name: "data", Namespace: "test", UID: "claim-uid"}}}}
	classes := map[string]*storagev1.StorageClass{"standard": {AllowVolumeExpansion: new(true)}}
	fields := map[string]any{}
	state := storageSummary(claim, fields, volumes, classes)
	if state.Status != health.Progressing || fields["binding_status"] != "ExpansionPending" || fields["requested_bytes"] != int64(20<<30) || fields["capacity_bytes"] != int64(10<<30) || fields["allow_expansion"] != true {
		t.Fatalf("存储容量投影异常: %+v, %+v", state, fields)
	}
	volumes["volume"].Spec.ClaimRef.UID = "other-uid"
	state = storageSummary(claim, map[string]any{}, volumes, classes)
	if state.Status != health.Unhealthy || state.Reason != "BindingMismatch" {
		t.Fatalf("不同UID的绑定卷应标记为异常: %+v", state)
	}
}
