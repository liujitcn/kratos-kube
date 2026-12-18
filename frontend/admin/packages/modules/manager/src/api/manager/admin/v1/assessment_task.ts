import request from "@liujitcn/kratos-admin-core/request";
import type { PageAssessmentTaskRequest, GetAssessmentTaskRequest, AssessmentTask, AssessmentTaskService, PageAssessmentTaskResponse, RunAssessmentRequest } from "../../../../rpc/manager/admin/v1/assessment_task";

const url = "/v1/admin/manager/assessment-task";

export const assessmentTaskService: AssessmentTaskService = {
  PageAssessmentTask(params) {
    return request<PageAssessmentTaskRequest, PageAssessmentTaskResponse>({ url, method: "get", params: { tenant_id: params.tenant_id, project_id: params.project_id, cluster_id: params.cluster_id, namespace: params.namespace, kind: params.kind, keyword: params.keyword, status: params.status, page_num: params.page_num, page_size: params.page_size } });
  },
  RunAssessment(params) {
    return request<RunAssessmentRequest, AssessmentTask>({ url: `${url}/run`, method: "post", data: params });
  },
  GetAssessmentTask(params) {
    return request<GetAssessmentTaskRequest, AssessmentTask>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "get" });
  },
};
