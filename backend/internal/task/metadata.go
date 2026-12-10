package task

import (
	"context"
	"fmt"

	"github.com/liujitcn/kube-kit/inventory"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/metadata"
)

// readResourceMetadata 仅读取资源身份及版本，不采集配置内容或任意注解。
func readResourceMetadata(ctx context.Context, reader metadata.Interface, selection inventory.Selection) inventory.Collection {
	result := inventory.Collection{Selection: selection}
	options := metav1.ListOptions{Limit: 250}
	var observedVersion string
	for {
		page, err := reader.Resource(selection.Resource.GVR).Namespace("").List(ctx, options)
		if err != nil {
			result.Err = err
			return result
		}
		if options.Continue == "" {
			observedVersion = page.ResourceVersion
		} else if page.ResourceVersion != observedVersion {
			result.Err = fmt.Errorf("资源元数据分页版本发生变化")
			return result
		}
		for _, item := range page.Items {
			result.Items = append(result.Items, resourceMetadataObject(selection.Resource, &item))
		}
		if page.Continue == "" {
			result.ResourceVersion = page.ResourceVersion
			return result
		}
		if page.Continue == options.Continue {
			result.Err = fmt.Errorf("资源元数据分页未推进")
			return result
		}
		options.Continue = page.Continue
	}
}

// resourceMetadataObject 将元数据读取及监听事件统一为安全的资源投影对象。
func resourceMetadataObject(resource inventory.Resource, item *metav1.PartialObjectMetadata) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{}
	obj.SetAPIVersion(resource.GVR.GroupVersion().String())
	obj.SetKind(resource.Kind)
	obj.SetName(item.Name)
	obj.SetNamespace(item.Namespace)
	obj.SetUID(item.UID)
	obj.SetResourceVersion(item.ResourceVersion)
	obj.SetCreationTimestamp(item.CreationTimestamp)
	obj.SetLabels(resourceLabels(item.Labels))
	obj.SetOwnerReferences(item.OwnerReferences)
	return obj
}

// resourceLabels 只保留应用标识所需的标准标签。
func resourceLabels(labels map[string]string) map[string]string {
	result := make(map[string]string)
	for _, key := range []string{"app", "app.kubernetes.io/name", "app.kubernetes.io/instance", "app.kubernetes.io/version", "app.kubernetes.io/component", "app.kubernetes.io/part-of", "app.kubernetes.io/managed-by", applicationIDLabel, applicationDeploymentLabel} {
		if value, exists := labels[key]; exists {
			result[key] = value
		}
	}
	return result
}

var monitorMetadataSelections = []inventory.Selection{
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Version: "v1", Resource: "configmaps"}, Kind: "ConfigMap", Namespaced: true}},
	{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Version: "v1", Resource: "secrets"}, Kind: "Secret", Namespaced: true}},
}
