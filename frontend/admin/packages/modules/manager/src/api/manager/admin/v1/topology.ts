import request from "@liujitcn/kratos-admin-core/request";
import type { GetTopologyRequest, GetTopologyResponse, TopologyService } from "../../../../rpc/manager/admin/v1/topology";

const url = "/v1/admin/manager/topology";

/** 管理端结构拓扑查询接口。 */
export const topologyService: TopologyService = {
  GetTopology(params) {
    return request<GetTopologyRequest, GetTopologyResponse>({
      url,
      method: "get",
      params: {
        cluster_id: params.cluster_id,
        resource_uid: params.resource_uid,
        max_items: params.max_items,
      },
    });
  },
};
