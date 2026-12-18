import request from "@liujitcn/kratos-admin-core/request";
import type { ExportIssueContextRequest, GetIssueContextRequest, GetIssueRequest, Issue, IssueContext, IssueContextExport, IssueService, PageIssueRequest, PageIssueResponse, UpdateIssueHandlingRequest } from "../../../../rpc/manager/admin/v1/issue";

const url = "/v1/admin/manager/issues";

export const issueService: IssueService = {
  PageIssue(params) {
    return request<PageIssueRequest, PageIssueResponse>({ url, method: "get", params: {
      tenant_id: params.tenant_id,
      project_id: params.project_id,
      cluster_id: params.cluster_id,
      namespace: params.namespace,
      kind: params.kind,
      keyword: params.keyword,
      category: params.category,
      severity: params.severity,
      lifecycle_status: params.lifecycle_status,
      page_num: params.page_num,
      page_size: params.page_size,
    } });
  },
  GetIssue(params) {
    return request<GetIssueRequest, Issue>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "get" });
  },
  GetIssueContext(params) {
    return request<GetIssueContextRequest, IssueContext>({ url: `${url}/${encodeURIComponent(params.id)}/context`, method: "get", params: {
      max_items: params.max_items,
      max_bytes: params.max_bytes,
      time_window_seconds: params.time_window_seconds,
      resource_kinds: params.resource_kinds,
    } });
  },
  ExportIssueContext(params) {
    return request<ExportIssueContextRequest, IssueContextExport>({ url: `${url}/${encodeURIComponent(params.id)}/context/export`, method: "get", params: {
      format: params.format,
      max_items: params.max_items,
      max_bytes: params.max_bytes,
      time_window_seconds: params.time_window_seconds,
      resource_kinds: params.resource_kinds,
    } });
  },
  UpdateIssueHandling(params) {
    return request<UpdateIssueHandlingRequest, Issue>({ url: `${url}/${encodeURIComponent(params.id)}/handling`, method: "post", data: {
      id: params.id,
      status: params.status,
      reason: params.reason,
    } });
  },
};
