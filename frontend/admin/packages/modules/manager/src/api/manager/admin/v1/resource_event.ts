import request from "@liujitcn/kratos-admin-core/request";
import type { PageResourceEventRequest, GetResourceEventRequest, PageResourceEventResponse, ResourceEvent, ResourceEventService } from "../../../../rpc/manager/admin/v1/resource_event";

const url = "/v1/admin/manager/resource-event";

export const resourceEventService: ResourceEventService = {
  PageResourceEvent(params) {
    return request<PageResourceEventRequest, PageResourceEventResponse>({ url, method: "get", params: { tenant_id: params.tenant_id, project_id: params.project_id, cluster_id: params.cluster_id, namespace: params.namespace, kind: params.kind, keyword: params.keyword, page_num: params.page_num, page_size: params.page_size, resource_uid: params.resource_uid, api_group: params.api_group, event_type: params.event_type } });
  },
  GetResourceEvent(params) {
    return request<GetResourceEventRequest, ResourceEvent>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "get" });
  },
};
