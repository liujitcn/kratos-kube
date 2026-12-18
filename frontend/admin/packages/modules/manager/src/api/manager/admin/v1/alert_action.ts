import request from "@liujitcn/kratos-admin-core/request";
import type { PageAlertActionRequest, GetAlertActionRequest, AlertAction, AlertActionService, PageAlertActionResponse, CreateAlertActionRequest } from "../../../../rpc/manager/admin/v1/alert_action";

const url = "/v1/admin/manager/alert-action";

export const alertActionService: AlertActionService = {
  PageAlertAction(params) {
    return request<PageAlertActionRequest, PageAlertActionResponse>({ url, method: "get", params: { tenant_id: params.tenant_id, project_id: params.project_id, cluster_id: params.cluster_id, alert_id: params.alert_id, page_num: params.page_num, page_size: params.page_size } });
  },
  GetAlertAction(params) {
    return request<GetAlertActionRequest, AlertAction>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "get" });
  },
  CreateAlertAction(params) {
    return request<CreateAlertActionRequest, AlertAction>({ url, method: "post", data: params });
  },
};
