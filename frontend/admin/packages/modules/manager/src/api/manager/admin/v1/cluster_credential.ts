import request from "@liujitcn/kratos-admin-core/request";
import type { PageClusterCredentialRequest, GetClusterCredentialRequest, DeleteClusterCredentialRequest, ClusterCredential, ClusterCredentialService, PageClusterCredentialResponse, SaveClusterCredentialRequest } from "../../../../rpc/manager/admin/v1/cluster_credential";
import type { Empty } from "../../../../rpc/google/protobuf/empty";

const url = "/v1/admin/manager/cluster-credential";

export const clusterCredentialService: ClusterCredentialService = {
  PageClusterCredential(params) {
    return request<PageClusterCredentialRequest, PageClusterCredentialResponse>({ url, method: "get", params: { tenant_id: params.tenant_id, project_id: params.project_id, keyword: params.keyword, status: params.status, page_num: params.page_num, page_size: params.page_size } });
  },
  GetClusterCredential(params) {
    return request<GetClusterCredentialRequest, ClusterCredential>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "get" });
  },
  SaveClusterCredential(params) {
    return request<SaveClusterCredentialRequest, ClusterCredential>({ url: `${url}/save`, method: "post", data: params });
  },
  DeleteClusterCredential(params) {
    return request<DeleteClusterCredentialRequest, Empty>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "delete" });
  },
};
