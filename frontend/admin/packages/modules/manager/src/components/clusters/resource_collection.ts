import { resourceCollectionService } from "../../api/manager/admin/v1/resource_collection";
import type { TableConfig, Row } from "../shared/types";

export const resourceCollectionTable: TableConfig = {
  title: "resource_collection",
  fields: ["kind", "api_group", "cluster_id", "namespace", "scope_type", "status", "last_synced_at", "error_message"],
  search: ["keyword", "cluster_id", "namespace", "kind"],
  page: async request => {
    const response = await resourceCollectionService.PageResourceCollection(request);
    return { items: (response.resource_collections ?? []) as unknown as Row[], total: Number(response.total ?? 0) };
  },
  get: async id => await resourceCollectionService.GetResourceCollection({ id }) as unknown as Row,
};
