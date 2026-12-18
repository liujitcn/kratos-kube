import request from "@liujitcn/kratos-admin-core/request";
import type { PageAlertRuleRequest, GetAlertRuleRequest, DeleteAlertRuleRequest, AlertRule, AlertRuleService, PageAlertRuleResponse, SaveAlertRuleRequest } from "../../../../rpc/manager/admin/v1/alert_rule";

import type { Empty } from "../../../../rpc/google/protobuf/empty";

const url = "/v1/admin/manager/alert-rule";

export const alertRuleService: AlertRuleService = {
  PageAlertRule(params) {
    return request<PageAlertRuleRequest, PageAlertRuleResponse>({ url, method: "get", params: { tenant_id: params.tenant_id, project_id: params.project_id, cluster_id: params.cluster_id, namespace: params.namespace, keyword: params.keyword, status: params.status, page_num: params.page_num, page_size: params.page_size } });
  },
  GetAlertRule(params) {
    return request<GetAlertRuleRequest, AlertRule>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "get" });
  },
  SaveAlertRule(params) {
    return request<SaveAlertRuleRequest, AlertRule>({ url: `${url}/save`, method: "post", data: params });
  },
  DeleteAlertRule(params) {
    return request<DeleteAlertRuleRequest, Empty>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "delete" });
  },
};
