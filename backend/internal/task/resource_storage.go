package task

import (
	"github.com/liujitcn/kube-kit/health"
	"github.com/liujitcn/kube-kit/storage"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

// storageSummary 投影卷声明、实际绑定卷和存储类的非敏感容量及状态字段。
func storageSummary(obj *unstructured.Unstructured, fields map[string]any, volumes map[string]*corev1.PersistentVolume, classes map[string]*storagev1.StorageClass) health.Result {
	state := health.Result{Status: health.Unknown}
	switch obj.GetKind() {
	case "PersistentVolumeClaim":
		var value corev1.PersistentVolumeClaim
		if runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &value) != nil {
			return state
		}
		state = health.PVC(&value)
		report := storage.Inspect(&value, volumes[value.Spec.VolumeName])
		fields["storage_class"] = report.StorageClass
		fields["volume_name"] = report.Volume
		fields["access_modes"] = value.Spec.AccessModes
		if requested, ok := value.Spec.Resources.Requests[corev1.ResourceStorage]; ok {
			fields["requested_bytes"] = requested.Value()
		}
		if capacity, ok := value.Status.Capacity[corev1.ResourceStorage]; ok {
			fields["capacity_bytes"] = capacity.Value()
		}
		if volume := volumes[value.Spec.VolumeName]; volume != nil {
			fields["binding_status"] = report.Status
			switch report.Status {
			case "BindingMismatch":
				state = health.Result{Status: health.Unhealthy, Reason: report.Status}
			case "ExpansionPending":
				state = health.Result{Status: health.Progressing, Reason: report.Status}
			}
		}
		if class := classes[report.StorageClass]; class != nil && class.AllowVolumeExpansion != nil {
			fields["allow_expansion"] = *class.AllowVolumeExpansion
		}
	case "PersistentVolume":
		var value corev1.PersistentVolume
		if runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &value) != nil {
			return state
		}
		fields["storage_class"] = value.Spec.StorageClassName
		fields["access_modes"] = value.Spec.AccessModes
		fields["reclaim_policy"] = string(value.Spec.PersistentVolumeReclaimPolicy)
		if value.Spec.ClaimRef != nil {
			fields["claim_name"], fields["claim_namespace"] = value.Spec.ClaimRef.Name, value.Spec.ClaimRef.Namespace
		}
		if capacity, ok := value.Spec.Capacity[corev1.ResourceStorage]; ok {
			fields["capacity_bytes"] = capacity.Value()
		}
		switch value.Status.Phase {
		case corev1.VolumeBound, corev1.VolumeAvailable:
			state = health.Result{Status: health.Healthy, Reason: string(value.Status.Phase)}
		case corev1.VolumePending:
			state = health.Result{Status: health.Progressing, Reason: string(value.Status.Phase)}
		case corev1.VolumeReleased:
			state = health.Result{Status: health.Degraded, Reason: string(value.Status.Phase)}
		case corev1.VolumeFailed:
			state = health.Result{Status: health.Unhealthy, Reason: string(value.Status.Phase)}
		}
	case "StorageClass":
		var value storagev1.StorageClass
		if runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &value) != nil {
			return state
		}
		fields["provisioner"] = value.Provisioner
		if value.AllowVolumeExpansion != nil {
			fields["allow_expansion"] = *value.AllowVolumeExpansion
		}
		if value.ReclaimPolicy != nil {
			fields["reclaim_policy"] = string(*value.ReclaimPolicy)
		}
		if value.VolumeBindingMode != nil {
			fields["volume_binding_mode"] = string(*value.VolumeBindingMode)
		}
	}
	return state
}
