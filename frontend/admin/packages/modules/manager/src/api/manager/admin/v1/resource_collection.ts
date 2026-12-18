import request from "@liujitcn/kratos-admin-core/request";
import type { PageResourceCollectionRequest, GetResourceCollectionRequest, PageResourceCollectionResponse, ResourceCollection, ResourceCollectionService } from "../../../../rpc/manager/admin/v1/resource_collection";

const url = "/v1/admin/manager/resource-collection";

export const resourceCollectionService: ResourceCollectionService = {
  PageResourceCollection(params) {
    return request<PageResourceCollectionRequest, PageResourceCollectionResponse>({ url, method: "get", params: { tenant_id: params.tenant_id, project_id: params.project_id, cluster_id: params.cluster_id, namespace: params.namespace, kind: params.kind, keyword: params.keyword, status: params.status, page_num: params.page_num, page_size: params.page_size } });
  },
  GetResourceCollection(params) {
    return request<GetResourceCollectionRequest, ResourceCollection>({ url: `${url}/${encodeURIComponent(params.id)}`, method: "get" });
  },
};
