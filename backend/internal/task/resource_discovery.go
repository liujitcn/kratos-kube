package task

import (
	"context"
	"slices"
	"sync"

	"github.com/liujitcn/kube-kit/inventory"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/metadata"
)

// customResourceSelections 依据已建立的 CRD 选择一个可服务版本，避免同一对象跨版本重复采集。
func customResourceSelections(definitions []*unstructured.Unstructured, known []inventory.Selection) []inventory.Selection {
	seen := make(map[schema.GroupKind]bool)
	for _, selection := range known {
		seen[schema.GroupKind{Group: selection.Resource.GVR.Group, Kind: selection.Resource.Kind}] = true
	}
	var result []inventory.Selection
	for _, definition := range definitions {
		group, _, _ := unstructured.NestedString(definition.Object, "spec", "group")
		kind, _, _ := unstructured.NestedString(definition.Object, "spec", "names", "kind")
		plural, _, _ := unstructured.NestedString(definition.Object, "spec", "names", "plural")
		scope, _, _ := unstructured.NestedString(definition.Object, "spec", "scope")
		identity := schema.GroupKind{Group: group, Kind: kind}
		if group == "" || kind == "" || plural == "" || (scope != "Namespaced" && scope != "Cluster") || seen[identity] {
			continue
		}
		conditions, _, _ := unstructured.NestedSlice(definition.Object, "status", "conditions")
		if !slices.ContainsFunc(conditions, func(value any) bool {
			condition, ok := value.(map[string]any)
			return ok && condition["type"] == "Established" && condition["status"] == "True"
		}) {
			continue
		}
		versions, _, _ := unstructured.NestedSlice(definition.Object, "spec", "versions")
		selected := ""
		for _, value := range versions {
			version, ok := value.(map[string]any)
			if !ok || version["served"] != true {
				continue
			}
			name, _ := version["name"].(string)
			if name == "" {
				continue
			}
			if selected == "" {
				selected = name
			}
			if version["storage"] == true {
				selected = name
				break
			}
		}
		if selected == "" {
			continue
		}
		seen[identity] = true
		result = append(result, inventory.Selection{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: group, Version: selected, Resource: plural}, Kind: kind, Namespaced: scope == "Namespaced"}})
	}
	return result
}

// readCustomResourceCollections 以有限并发采集自定义资源元数据，逐个保留覆盖状态。
func readCustomResourceCollections(ctx context.Context, reader metadata.Interface, selections []inventory.Selection) []inventory.Collection {
	results := make([]inventory.Collection, len(selections))
	jobs := make(chan int)
	var workers sync.WaitGroup
	for range min(3, len(selections)) {
		workers.Go(func() {
			for index := range jobs {
				results[index] = readResourceMetadata(ctx, reader, selections[index])
			}
		})
	}
	for index, selection := range selections {
		select {
		case jobs <- index:
		case <-ctx.Done():
			results[index] = inventory.Collection{Selection: selection, Err: ctx.Err()}
		}
	}
	close(jobs)
	workers.Wait()
	return results
}
