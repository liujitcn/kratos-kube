package task

import (
	"github.com/liujitcn/kube-kit/gitops"
	"github.com/liujitcn/kube-kit/health"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// gitOpsSummary 提取控制器报告的同步历史和资源差异。
func gitOpsSummary(obj *unstructured.Unstructured, fields map[string]any) health.Result {
	info := gitops.Inspect(obj)
	fields["phase"] = info.Sync
	fields["revision"] = info.Revision
	state := health.Result{Status: health.Status(info.Health), Reason: info.Reason}
	if obj.GroupVersionKind().Group == "argoproj.io" {
		if history, found, _ := unstructured.NestedSlice(obj.Object, "status", "history"); found {
			records := make([]map[string]string, 0, len(history))
			for _, item := range history {
				entry, ok := item.(map[string]any)
				if !ok {
					continue
				}
				revision, _, _ := unstructured.NestedString(entry, "revision")
				deployed, _, _ := unstructured.NestedString(entry, "deployedAt")
				if revision != "" && deployed != "" {
					records = append(records, map[string]string{"version": revision, "status": "Succeeded", "created_at": deployed})
				}
			}
			fields["version_history"] = records
		}
		if resources, found, _ := unstructured.NestedSlice(obj.Object, "status", "resources"); found {
			differences := make([]map[string]string, 0)
			for _, item := range resources {
				entry, ok := item.(map[string]any)
				if !ok {
					continue
				}
				status, _, _ := unstructured.NestedString(entry, "status")
				if status != "OutOfSync" && status != "Unknown" {
					continue
				}
				group, _, _ := unstructured.NestedString(entry, "group")
				kind, _, _ := unstructured.NestedString(entry, "kind")
				name, _, _ := unstructured.NestedString(entry, "name")
				namespace, _, _ := unstructured.NestedString(entry, "namespace")
				if kind != "" && name != "" {
					differences = append(differences, map[string]string{"group": group, "kind": kind, "name": name, "namespace": namespace, "status": status})
				}
			}
			fields["drifted_resources"] = differences
		}
		return state
	}
	switch info.Health {
	case "True":
		state.Status = health.Healthy
	case "False":
		state.Status = health.Degraded
	}
	return state
}
