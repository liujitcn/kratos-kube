package task

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation"
	k8syaml "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/yaml"
)

// ParseApplicationManifest 将多文档清单拆为独立的版本资源，统一移除目标命名空间。
func ParseApplicationManifest(manifest string) ([]*unstructured.Unstructured, error) {
	if len(manifest) == 0 || len(manifest) > 4*1024*1024 {
		return nil, fmt.Errorf("应用清单长度无效")
	}
	reader := k8syaml.NewYAMLReader(bufio.NewReader(strings.NewReader(manifest)))
	var resources []*unstructured.Unstructured
	for {
		document, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("无法读取应用清单")
		}
		var encoded []byte
		encoded, err = yaml.YAMLToJSONStrict(document)
		if err != nil {
			return nil, fmt.Errorf("应用资源 YAML 格式无效")
		}
		if string(encoded) == "null" {
			continue
		}
		obj := &unstructured.Unstructured{}
		err = obj.UnmarshalJSON(encoded)
		if err != nil {
			return nil, fmt.Errorf("应用资源格式无效")
		}
		if obj.GetAPIVersion() == "v1" && obj.GetKind() == "List" {
			err = obj.EachListItem(func(item runtime.Object) error {
				resource, ok := item.(*unstructured.Unstructured)
				if !ok || resource.IsList() {
					return fmt.Errorf("不支持嵌套资源列表")
				}
				resources = append(resources, resource)
				return nil
			})
			if err != nil {
				return nil, fmt.Errorf("应用资源列表格式无效")
			}
		} else {
			resources = append(resources, obj)
		}
	}
	if len(resources) == 0 || len(resources) > 200 {
		return nil, fmt.Errorf("应用资源数量无效")
	}
	identities := make(map[string]struct{}, len(resources))
	namespace := ""
	for _, obj := range resources {
		gvk := obj.GroupVersionKind()
		if gvk.Version == "" || gvk.Kind == "" || len(validation.IsDNS1123Subdomain(obj.GetName())) > 0 || obj.GetGenerateName() != "" || obj.GetUID() != "" || obj.GetResourceVersion() != "" || obj.GetDeletionTimestamp() != nil || obj.GetGeneration() != 0 || len(obj.GetManagedFields()) > 0 || len(obj.GetOwnerReferences()) > 0 || !obj.GetCreationTimestamp().Time.IsZero() {
			return nil, fmt.Errorf("应用资源身份无效")
		}
		if _, exists := obj.Object["status"]; exists {
			return nil, fmt.Errorf("应用清单不能包含服务端状态")
		}
		if ns := obj.GetNamespace(); ns != "" {
			if len(validation.IsDNS1123Label(ns)) > 0 || (namespace != "" && namespace != ns) {
				return nil, fmt.Errorf("应用资源命名空间不一致")
			}
			namespace = ns
		}
		identity := gvk.GroupKind().String() + "/" + obj.GetName()
		if _, exists := identities[identity]; exists {
			return nil, fmt.Errorf("应用清单包含重复资源")
		}
		identities[identity] = struct{}{}
		unstructured.RemoveNestedField(obj.Object, "metadata", "namespace")
	}
	return resources, nil
}
