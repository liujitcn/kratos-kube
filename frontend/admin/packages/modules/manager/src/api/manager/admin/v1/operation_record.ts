import request from "@liujitcn/kratos-admin-core/request";
import type { PageOperationRecordRequest, GetOperationRecordRequest, CreateManifestRequest, OperationRecord, OperationRecordService, PageOperationRecordResponse, RunWorkloadOperationRequest } from "../../../../rpc/manager/admin/v1/operation_record";

const url = "/v1/admin/manager/operation-record";

export const operationRecordService: OperationRecordService = {
  PageOperationRecord(params) {
    return request<PageOperationRecordRequest, PageOperationRecordResponse>({ url, method: "get", params: { tenant_id: params.tenant_id, project_id: params.project_id, cluster_id: params.cluster_id, namespace: params.namespace, kind: params.kind, keyword: params.keyword, status: params.status, page_num: params.page_num, page_size: params.page_size } });
  },
  CreateManifest(params) {
    return request<CreateManifestRequest, OperationRecord>({ url: `${url}/manifest`, method: "post", data: params });
  },
  RunWorkloadOperation(params) {
    return request<RunWorkloadOperationRequest, OperationRecord>({ url: `${url}/workload`, method: "post", data: params });
  },
  GetOperationRecord(params) {
    return request<GetOperationRecordRequest, OperationRecord>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "get" });
  },
};
