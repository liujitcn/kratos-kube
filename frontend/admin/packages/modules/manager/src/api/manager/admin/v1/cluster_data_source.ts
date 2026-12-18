import request from "@liujitcn/kratos-admin-core/request";
import type { PageClusterDataSourceRequest, GetClusterDataSourceRequest, DeleteClusterDataSourceRequest, ClusterDataSource, ClusterDataSourceService, PageClusterDataSourceResponse, QueryClusterCostRequest, QueryClusterCostResponse, SaveClusterDataSourceRequest } from "../../../../rpc/manager/admin/v1/cluster_data_source";
import type { Empty } from "../../../../rpc/google/protobuf/empty";

const url = "/v1/admin/manager/cluster-data-source";

export const clusterDataSourceService: ClusterDataSourceService = {
  PageClusterDataSource(params) {
    return request<PageClusterDataSourceRequest, PageClusterDataSourceResponse>({ url, method: "get", params: { tenant_id: params.tenant_id, project_id: params.project_id, cluster_id: params.cluster_id, keyword: params.keyword, status: params.status, page_num: params.page_num, page_size: params.page_size } });
  },
  QueryClusterCost(params) {
    return request<QueryClusterCostRequest, QueryClusterCostResponse>({ url: "/v1/admin/manager/cluster-cost", method: "get", params });
  },
  GetClusterDataSource(params) {
    return request<GetClusterDataSourceRequest, ClusterDataSource>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "get" });
  },
  SaveClusterDataSource(params) {
    return request<SaveClusterDataSourceRequest, ClusterDataSource>({ url: `${url}/save`, method: "post", data: params });
  },
  DeleteClusterDataSource(params) {
    return request<DeleteClusterDataSourceRequest, Empty>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "delete" });
  },
};
