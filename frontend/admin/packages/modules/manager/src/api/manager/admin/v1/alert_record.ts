import request from "@liujitcn/kratos-admin-core/request";
import type { PageAlertRecordRequest, GetAlertRecordRequest, AlertRecord, AlertRecordService, PageAlertRecordResponse } from "../../../../rpc/manager/admin/v1/alert_record";

const url = "/v1/admin/manager/alert-record";

export const alertRecordService: AlertRecordService = {
  PageAlertRecord(params) {
    return request<PageAlertRecordRequest, PageAlertRecordResponse>({ url, method: "get", params: { tenant_id: params.tenant_id, project_id: params.project_id, cluster_id: params.cluster_id, namespace: params.namespace, kind: params.kind, keyword: params.keyword, status: params.status, page_num: params.page_num, page_size: params.page_size, resource_uid: params.resource_uid, severity: params.severity, api_group: params.api_group } });
  },
  GetAlertRecord(params) {
    return request<GetAlertRecordRequest, AlertRecord>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "get" });
  },
};
