package task

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"github.com/liujitcn/kratos-core/errorsx"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// CompareTarget 记录已授权的活动资源身份。
type CompareTarget struct {
	ClusterID                  int64
	Kind, Namespace, Name, UID string
}

// ResourceDifference 表示字段差异，敏感配置值仅返回变更状态。
type ResourceDifference struct {
	Field, Left, Right, Change string
}

// CompareResources 读取两侧当前资源并验证 UID 后计算差异。
func (s *MonitorTask) CompareResources(ctx context.Context, left, right CompareTarget) ([]ResourceDifference, error) {
	if left.Kind != right.Kind || (left.Kind != "ConfigMap" && left.Kind != "Service") {
		return nil, fmt.Errorf("仅支持同类型 ConfigMap 或 Service 对比")
	}
	a, err := s.readCompareResource(ctx, left)
	if err != nil {
		return nil, err
	}
	var b *unstructured.Unstructured
	b, err = s.readCompareResource(ctx, right)
	if err != nil {
		return nil, err
	}
	return resourceDifferences(a, b)
}

// readCompareResource 获取受限的资源类型并检查实际集群和资源身份。
func (s *MonitorTask) readCompareResource(ctx context.Context, target CompareTarget) (*unstructured.Unstructured, error) {
	kube, _, err := s.liveReadClient(ctx, target.ClusterID)
	if err != nil {
		return nil, err
	}
	resourceName := "services"
	if target.Kind == "ConfigMap" {
		resourceName = "configmaps"
	}
	var obj *unstructured.Unstructured
	obj, err = kube.Dynamic.Resource(schema.GroupVersionResource{Version: "v1", Resource: resourceName}).Namespace(target.Namespace).Get(ctx, target.Name, v1.GetOptions{})
	if err != nil {
		return nil, clusterReadError(err)
	}
	if string(obj.GetUID()) != target.UID {
		return nil, errorsx.Conflict("资源索引已变化，请刷新后重试")
	}
	return obj, nil
}

// resourceDifferences 对配置项返回变更类型，Service 则显示非敏感规格字段差异。
func resourceDifferences(left, right *unstructured.Unstructured) ([]ResourceDifference, error) {
	result := []ResourceDifference{}
	if left.GetKind() == "ConfigMap" {
		for _, field := range []string{"data", "binaryData"} {
			a, _, err := unstructured.NestedStringMap(left.Object, field)
			if err != nil {
				return nil, err
			}
			var b map[string]string
			b, _, err = unstructured.NestedStringMap(right.Object, field)
			if err != nil {
				return nil, err
			}
			keys := make(map[string]string, len(a)+len(b))
			maps.Copy(keys, a)
			maps.Copy(keys, b)
			for _, key := range slices.Sorted(maps.Keys(keys)) {
				av, hasA := a[key]
				bv, hasB := b[key]
				if hasA && hasB && av == bv {
					continue
				}
				change := "modified"
				if !hasA {
					change = "added"
				} else if !hasB {
					change = "removed"
				}
				result = append(result, ResourceDifference{Field: field + "." + key, Change: change})
			}
		}
		return result, nil
	}
	for _, field := range []string{"type", "ports", "selector"} {
		a, _, err := unstructured.NestedFieldNoCopy(left.Object, "spec", field)
		if err != nil {
			return nil, err
		}
		var b any
		b, _, err = unstructured.NestedFieldNoCopy(right.Object, "spec", field)
		if err != nil {
			return nil, err
		}
		if reflect.DeepEqual(a, b) {
			continue
		}
		var av, bv []byte
		av, err = json.Marshal(a)
		if err != nil {
			return nil, err
		}
		bv, err = json.Marshal(b)
		if err != nil {
			return nil, err
		}
		result = append(result, ResourceDifference{Field: "spec." + field, Left: string(av), Right: string(bv), Change: "modified"})
	}
	return result, nil
}
