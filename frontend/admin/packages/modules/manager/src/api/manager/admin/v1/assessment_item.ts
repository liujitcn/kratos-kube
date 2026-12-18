import request from "@liujitcn/kratos-admin-core/request";
import type { PageAssessmentItemRequest, GetAssessmentItemRequest, AssessmentItem, AssessmentItemService, PageAssessmentItemResponse } from "../../../../rpc/manager/admin/v1/assessment_item";

const url = "/v1/admin/manager/assessment-item";

export const assessmentItemService: AssessmentItemService = {
  PageAssessmentItem(params) {
    return request<PageAssessmentItemRequest, PageAssessmentItemResponse>({ url, method: "get", params: { tenant_id: params.tenant_id, project_id: params.project_id, cluster_id: params.cluster_id, namespace: params.namespace, kind: params.kind, keyword: params.keyword, category: params.category, assessment_id: params.assessment_id, page_num: params.page_num, page_size: params.page_size } });
  },
  GetAssessmentItem(params) {
    return request<GetAssessmentItemRequest, AssessmentItem>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "get" });
  },
};
