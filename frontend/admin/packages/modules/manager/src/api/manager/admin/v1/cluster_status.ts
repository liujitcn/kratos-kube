import request from "@liujitcn/kratos-admin-core/request";
import type { PageClusterStatusRequest, GetClusterStatusRequest, ClusterStatus, ClusterStatusService, GetCapacityRecommendationsRequest, GetCapacityRecommendationsResponse, PageClusterStatusResponse } from "../../../../rpc/manager/admin/v1/cluster_status";

const url = "/v1/admin/manager/cluster-status";

export const clusterStatusService: ClusterStatusService = {
  PageClusterStatus(params) {
    return request<PageClusterStatusRequest, PageClusterStatusResponse>({ url, method: "get", params: { tenant_id: params.tenant_id, project_id: params.project_id, cluster_id: params.cluster_id, page_num: params.page_num, page_size: params.page_size } });
  },
  GetClusterStatus(params) {
    return request<GetClusterStatusRequest, ClusterStatus>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "get" });
  },
  GetCapacityRecommendations(params) {
    return request<GetCapacityRecommendationsRequest, GetCapacityRecommendationsResponse>({ url: "/v1/admin/manager/capacity/recommendations", method: "get", params });
  },
};
