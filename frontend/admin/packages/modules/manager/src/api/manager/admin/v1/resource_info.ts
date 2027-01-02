import request from "@liujitcn/kratos-admin-core/request";
import type { PageResourceInfoRequest, GetNamespaceStatisticsRequest, ReadResourceManifestRequest, GetResourceInfoRequest, PageResourceInfoResponse, OptionResourceNamespaceRequest, OptionResourceNamespaceResponse, ResourceInfo, ResourceInfoService, ReadPodLogRequest, ReadPodLogResponse, CompareResourcesRequest, CompareResourcesResponse, GetNamespaceStatisticsResponse, ReadResourceManifestResponse } from "../../../../rpc/manager/admin/v1/resource_info";

const url = "/v1/admin/manager/resource-info";

export const resourceInfoService: ResourceInfoService = {
  OptionResourceNamespace(params) {
    return request<OptionResourceNamespaceRequest, OptionResourceNamespaceResponse>({ url: `${url}/namespace-option`, method: "get", params });
  },
  PageResourceInfo(params) {
    return request<PageResourceInfoRequest, PageResourceInfoResponse>({ url, method: "get", params: { tenant_id: params.tenant_id, project_id: params.project_id, cluster_id: params.cluster_id, namespace: params.namespace, kind: params.kind, keyword: params.keyword, category: params.category, page_num: params.page_num, page_size: params.page_size, health_statuses: params.health_statuses, related_uid: params.related_uid, api_group: params.api_group, delivery_view: params.delivery_view, certificate_only: params.certificate_only, certificate_status: params.certificate_status, node_ready: params.node_ready, node_schedulable: params.node_schedulable, application_deployment_id: params.application_deployment_id } });
  },
  GetNamespaceStatistics(params) {
    return request<GetNamespaceStatisticsRequest, GetNamespaceStatisticsResponse>({ url: `${url}/${encodeURIComponent(params.id)}/namespace-statistics`, method: "get" });
  },
  ReadResourceManifest(params) {
    return request<ReadResourceManifestRequest, ReadResourceManifestResponse>({ url: `${url}/${encodeURIComponent(params.id)}/manifest`, method: "get" });
  },
  CompareResources(params) {
    return request<CompareResourcesRequest, CompareResourcesResponse>({ url: "/v1/admin/manager/resource-compare", method: "get", params });
  },
  ReadPodLog(params) {
    return request<ReadPodLogRequest, ReadPodLogResponse>({ url: `${url}/${encodeURIComponent(params.id)}/logs`, method: "get", params: { ...params } });
  },
  GetResourceInfo(params) {
    return request<GetResourceInfoRequest, ResourceInfo>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "get" });
  },
};
