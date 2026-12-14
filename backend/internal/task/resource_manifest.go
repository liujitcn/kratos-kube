package task

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/liujitcn/kratos-core/errorsx"
	"github.com/liujitcn/kube-kit/gitops"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/yaml"
)

// ManifestTarget 描述由资源索引授权解析出的实时清单读取目标。
type ManifestTarget struct {
	ClusterID                                            int64
	Group, Version, Resource, Kind, Namespace, Name, UID string
}

// ConfigKey 描述配置资源的键及来源。
type ConfigKey struct{ Key, Source string }

// SchemaField 描述自定义资源版本的字段结构。
type SchemaField struct{ Version, Field, Type string }

// ResourceManifest 提供可以安全显示的清单和专属配置结构。
type ResourceManifest struct {
	YAML                 string
	HelmValuesYAML       string
	HelmRevision         string
	SourceRevision       string
	ManagedByApplication bool
	Keys                 []ConfigKey
	Fields               []SchemaField
	Versions             []string
	Scope, Group, Kind   string
}

// ReadResourceManifest 读取授权资源的当前身份，脱敏配置及CRD字段结构。
func (s *MonitorTask) ReadResourceManifest(ctx context.Context, target ManifestTarget) (ResourceManifest, error) {
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	kube, config, err := s.liveReadClient(ctx, target.ClusterID)
	if err != nil {
		return ResourceManifest{}, err
	}
	if target.Group == "helm.storage" {
		return readHelmDetail(ctx, kube, config, target)
	}
	var obj *unstructured.Unstructured
	obj, err = kube.Dynamic.Resource(schema.GroupVersionResource{Group: target.Group, Version: target.Version, Resource: target.Resource}).Namespace(target.Namespace).Get(ctx, target.Name, v1.GetOptions{})
	if err != nil {
		return ResourceManifest{}, clusterReadError(err)
	}
	if string(obj.GetUID()) != target.UID || obj.GetKind() != target.Kind {
		return ResourceManifest{}, errorsx.Conflict("资源索引已变化，请刷新后重试")
	}
	var result ResourceManifest
	result, err = manifestProjection(obj)
	if err != nil {
		return result, err
	}
	result.SourceRevision = obj.GetResourceVersion()
	result.ManagedByApplication = obj.GetLabels()[applicationDeploymentLabel] != ""
	switch obj.GroupVersionKind().Group {
	case "argoproj.io", "kustomize.toolkit.fluxcd.io", "helm.toolkit.fluxcd.io":
		result.SourceRevision = gitops.Inspect(obj).Revision
	}
	return result, nil
}

// manifestProjection 只返回资源身份、脱敏配置键和CRD字段类型。
func manifestProjection(obj *unstructured.Unstructured) (ResourceManifest, error) {
	result := ResourceManifest{}
	metadata := map[string]any{"name": obj.GetName(), "uid": string(obj.GetUID()), "resourceVersion": obj.GetResourceVersion()}
	if obj.GetNamespace() != "" {
		metadata["namespace"] = obj.GetNamespace()
	}
	manifest := map[string]any{"apiVersion": obj.GetAPIVersion(), "kind": obj.GetKind(), "metadata": metadata}
	if obj.GroupVersionKind().Group == "" && (obj.GetKind() == "ConfigMap" || obj.GetKind() == "Secret") {
		if value, found, _ := unstructured.NestedString(obj.Object, "type"); found {
			manifest["type"] = value
		}
		for _, source := range []string{"data", "binaryData"} {
			values, _, err := unstructured.NestedMap(obj.Object, source)
			if err != nil {
				return result, err
			}
			if len(values) == 0 {
				continue
			}
			masked := make(map[string]string, len(values))
			for _, key := range slices.Sorted(maps.Keys(values)) {
				masked[key] = "******"
				result.Keys = append(result.Keys, ConfigKey{Key: key, Source: source})
			}
			manifest[source] = masked
		}
	}
	if obj.GroupVersionKind().Group == "apiextensions.k8s.io" && obj.GetKind() == "CustomResourceDefinition" {
		result.Scope, _, _ = unstructured.NestedString(obj.Object, "spec", "scope")
		result.Group, _, _ = unstructured.NestedString(obj.Object, "spec", "group")
		result.Kind, _, _ = unstructured.NestedString(obj.Object, "spec", "names", "kind")
		versions, _, err := unstructured.NestedSlice(obj.Object, "spec", "versions")
		if err != nil {
			return result, err
		}
		for _, item := range versions {
			version, ok := item.(map[string]any)
			if !ok {
				continue
			}
			served, _, _ := unstructured.NestedBool(version, "served")
			if !served {
				continue
			}
			name, _, _ := unstructured.NestedString(version, "name")
			result.Versions = append(result.Versions, name)
			properties, _, _ := unstructured.NestedMap(version, "schema", "openAPIV3Schema", "properties")
			for _, field := range slices.Sorted(maps.Keys(properties)) {
				if definition, ok := properties[field].(map[string]any); ok {
					kind, _, _ := unstructured.NestedString(definition, "type")
					result.Fields = append(result.Fields, SchemaField{Version: name, Field: field, Type: kind})
				}
			}
		}
		safeVersions := make([]map[string]any, 0, len(result.Versions))
		for _, version := range result.Versions {
			safeVersions = append(safeVersions, map[string]any{"name": version, "served": true})
		}
		manifest["spec"] = map[string]any{"group": result.Group, "scope": result.Scope, "names": map[string]string{"kind": result.Kind}, "versions": safeVersions}
	}
	data, err := yaml.Marshal(manifest)
	if err != nil {
		return result, err
	}
	result.YAML = string(data)
	return result, nil
}
