package task

import (
	"testing"

	"github.com/liujitcn/kube-kit/health"
	v1 "k8s.io/api/discovery/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// TestServiceEndpoints 验证服务的端点统计区分未观测、已就绪和未就绪端点。
func TestServiceEndpoints(t *testing.T) {
	service := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "v1", "kind": "Service", "metadata": map[string]any{"name": "api", "namespace": "test", "uid": "service-uid"}, "spec": map[string]any{"type": "ClusterIP"}}}
	endpoints := []v1.EndpointSlice{{ObjectMeta: metav1.ObjectMeta{Namespace: "test", Labels: map[string]string{v1.LabelServiceName: "api"}}, Endpoints: []v1.Endpoint{{Conditions: v1.EndpointConditions{Ready: new(true)}}, {Conditions: v1.EndpointConditions{Ready: new(false)}}}}}
	fields := map[string]any{}
	state := networkSummary(service, fields, endpoints)
	if state.Status != health.Degraded || fields["ready_endpoints"] != 1 || fields["endpoint_count"] != 2 {
		t.Fatalf("Service 端点摘要异常: %+v, %+v", state, fields)
	}
	fields = map[string]any{}
	state = networkSummary(service, fields, nil)
	if state.Status != health.Unknown || fields["ready_endpoints"] != nil {
		t.Fatalf("未采集端点不应推断健康状态: %+v, %+v", state, fields)
	}
}
