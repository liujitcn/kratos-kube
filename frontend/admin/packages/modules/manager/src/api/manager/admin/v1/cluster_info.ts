import request from "@liujitcn/kratos-admin-core/request";
import type { OptionClusterInfoRequest, PageClusterInfoRequest, ListClusterOverviewRequest, ListClusterOverviewResponse, GetClusterInfoRequest, TestClusterConnectionRequest, DeleteClusterInfoRequest, ClusterInfo, ClusterInfoService, PageClusterInfoResponse, OptionClusterInfoResponse, SaveClusterInfoRequest, TestClusterConnectionResponse } from "../../../../rpc/manager/admin/v1/cluster_info";
import type { Empty } from "../../../../rpc/google/protobuf/empty";

const url = "/v1/admin/manager/cluster-info";

export const clusterInfoService: ClusterInfoService = {
  OptionClusterInfo(params) {
    return request<OptionClusterInfoRequest, OptionClusterInfoResponse>({ url: `${url}/option`, method: "get", params });
  },
  PageClusterInfo(params) {
    return request<PageClusterInfoRequest, PageClusterInfoResponse>({ url, method: "get", params: { tenant_id: params.tenant_id, project_id: params.project_id, cluster_id: params.cluster_id, keyword: params.keyword, status: params.status, page_num: params.page_num, page_size: params.page_size } });
  },
  ListClusterOverview(params) {
    return request<ListClusterOverviewRequest, ListClusterOverviewResponse>({ url: "/v1/admin/manager/cluster-overview", method: "get", params });
  },
  GetClusterInfo(params) {
    return request<GetClusterInfoRequest, ClusterInfo>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "get" });
  },
  SaveClusterInfo(params) {
    return request<SaveClusterInfoRequest, ClusterInfo>({ url: `${url}/save`, method: "post", data: params });
  },
  TestClusterConnection(params) {
    return request<TestClusterConnectionRequest, TestClusterConnectionResponse>({ url: `${url}/${encodeURIComponent(params.id)}/test`, method: "post", data: params });
  },
  DeleteClusterInfo(params) {
    return request<DeleteClusterInfoRequest, Empty>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "delete" });
  },
};
