import request from "@liujitcn/kratos-admin-core/request";
import type {
  PageDeliveryDriftRequest,
  PageDeliveryDriftResponse,
  PageTrafficEdgeRequest,
  PageTrafficEdgeResponse,
  PageVulnerabilityRequest,
  PageVulnerabilityResponse,
  ClusterInsightService,
} from "../../../../rpc/manager/admin/v1/cluster_insight";

const url = "/v1/admin/manager/insights";

/** 管理端 集群洞察 可选数据源洞察查询接口。 */
export const clusterInsightService: ClusterInsightService = {
  PageTrafficEdge(params) {
    return request<PageTrafficEdgeRequest, PageTrafficEdgeResponse>({
      url: `${url}/traffic`,
      method: "get",
      params: {
        cluster_id: params.cluster_id,
        namespace: params.namespace,
        resource_uid: params.resource_uid,
        source: params.source,
        from_time: params.from_time,
        to_time: params.to_time,
        page_num: params.page_num,
        page_size: params.page_size,
      },
    });
  },
  PageVulnerability(params) {
    return request<PageVulnerabilityRequest, PageVulnerabilityResponse>({
      url: `${url}/vulnerabilities`,
      method: "get",
      params: {
        cluster_id: params.cluster_id,
        namespace: params.namespace,
        resource_uid: params.resource_uid,
        image: params.image,
        severity: params.severity,
        freshness: params.freshness,
        page_num: params.page_num,
        page_size: params.page_size,
      },
    });
  },
  PageDeliveryDrift(params) {
    return request<PageDeliveryDriftRequest, PageDeliveryDriftResponse>({
      url: `${url}/drift`,
      method: "get",
      params: {
        cluster_id: params.cluster_id,
        namespace: params.namespace,
        resource_uid: params.resource_uid,
        source_type: params.source_type,
        drift_status: params.drift_status,
        from_time: params.from_time,
        to_time: params.to_time,
        page_num: params.page_num,
        page_size: params.page_size,
      },
    });
  },
};
