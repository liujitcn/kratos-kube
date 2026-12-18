package task

import (
	"github.com/liujitcn/kube-kit/health"
	"github.com/liujitcn/kube-kit/serving"
	v1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
)

// networkSummary 投影网络资源及已观测的端点状态。
func networkSummary(obj *unstructured.Unstructured, fields map[string]any, endpoints []discoveryv1.EndpointSlice) health.Result {
	state := health.Result{Status: health.Unknown}
	switch obj.GetKind() {
	case "Service":
		var value v1.Service
		if runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &value) != nil {
			return state
		}
		fields["service_type"] = string(value.Spec.Type)
		if len(value.Spec.Selector) > 0 {
			fields["service_selector"] = value.Spec.Selector
		}
		ports := make([]map[string]any, 0, len(value.Spec.Ports))
		for _, port := range value.Spec.Ports {
			ports = append(ports, map[string]any{"name": port.Name, "port": port.Port, "protocol": string(port.Protocol), "target_port": port.TargetPort.String()})
		}
		fields["ports"] = ports
		if endpoints == nil {
			return state
		}
		report := serving.Inspect(&value, endpoints)
		if report.SliceCount > 0 {
			fields["endpoint_count"], fields["ready_endpoints"] = report.Total, report.Ready
			fields["not_ready_endpoints"], fields["unknown_endpoints"] = report.NotReady, report.Unknown
			fields["terminating_endpoints"] = report.Terminating
		}
		state.Reason = report.Status
		switch report.Status {
		case "Ready", "ExternalName":
			state.Status = health.Healthy
		case "Degraded":
			state.Status = health.Degraded
		case "NoEndpoints", "NotReady":
			state.Status = health.Unhealthy
		}
	case "EndpointSlice":
		var value discoveryv1.EndpointSlice
		if runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &value) != nil {
			return state
		}
		fields["service_name"] = value.Labels[discoveryv1.LabelServiceName]
		fields["address_type"] = string(value.AddressType)
		entries := make([]map[string]any, 0, len(value.Endpoints))
		ready, notReady, unknown, terminating := 0, 0, 0, 0
		for _, endpoint := range value.Endpoints {
			entry := map[string]any{"addresses": endpoint.Addresses}
			if endpoint.TargetRef != nil {
				entry["name"] = endpoint.TargetRef.Name
			}
			switch {
			case endpoint.Conditions.Terminating != nil && *endpoint.Conditions.Terminating:
				entry["status"] = "Terminating"
				terminating++
			case endpoint.Conditions.Ready == nil:
				entry["status"] = "Unknown"
				unknown++
			case *endpoint.Conditions.Ready:
				entry["status"] = "Ready"
				ready++
			default:
				entry["status"] = "NotReady"
				notReady++
			}
			entries = append(entries, entry)
		}
		fields["endpoints"] = entries
		fields["ports"] = value.Ports
		fields["endpoint_count"], fields["ready_endpoints"] = len(entries), ready
		fields["not_ready_endpoints"], fields["unknown_endpoints"], fields["terminating_endpoints"] = notReady, unknown, terminating
		if len(entries) > 0 && ready == len(entries) {
			state = health.Result{Status: health.Healthy, Reason: "Ready"}
		} else if ready > 0 {
			state = health.Result{Status: health.Degraded, Reason: "Degraded"}
		} else if notReady > 0 && unknown == 0 {
			state = health.Result{Status: health.Unhealthy, Reason: "NotReady"}
		}
	case "Ingress":
		var value networkingv1.Ingress
		if runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &value) != nil {
			return state
		}
		hosts := make([]string, 0, len(value.Spec.Rules))
		backends := make([]map[string]any, 0)
		appendBackend := func(host string, path string, backend networkingv1.IngressBackend) {
			if backend.Service == nil || backend.Service.Name == "" {
				return
			}
			backends = append(backends, map[string]any{
				"service_name":      backend.Service.Name,
				"service_namespace": obj.GetNamespace(),
				"host":              host,
				"path":              path,
			})
		}
		if value.Spec.DefaultBackend != nil {
			appendBackend("", "", *value.Spec.DefaultBackend)
		}
		for _, rule := range value.Spec.Rules {
			hosts = append(hosts, rule.Host)
			if rule.HTTP == nil {
				continue
			}
			for _, path := range rule.HTTP.Paths {
				appendBackend(rule.Host, path.Path, path.Backend)
			}
		}
		fields["hosts"] = hosts
		if len(backends) > 0 {
			fields["ingress_backends"] = backends
		}
	case "Gateway":
		report := serving.InspectGateway(obj)
		fields["gateway_class"] = report.Class
		fields["addresses"] = report.Addresses
		listeners := make([]map[string]any, 0, len(report.Listeners))
		for _, listener := range report.Listeners {
			listeners = append(listeners, map[string]any{"name": listener.Name, "protocol": listener.Protocol, "host": listener.Hostname, "port": listener.Port, "attached_routes": listener.AttachedRoutes})
		}
		fields["listeners"] = listeners
	}
	return state
}
