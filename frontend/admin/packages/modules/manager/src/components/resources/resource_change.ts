import { resourceChangeService } from "../../api/manager/admin/v1/resource_change";
import type { TableConfig, Row } from "../shared/types";

export const resourceChangeTable: TableConfig = {
  title: "resource_change",
  fields: ["name", "kind", "cluster_id", "namespace", "change_type", "change_category", "health_status", "observed_at"],
  search: ["keyword", "cluster_id", "namespace", "kind"],
  page: async request => {
    const response = await resourceChangeService.PageResourceChange(request);
    return { items: (response.resource_changes ?? []) as unknown as Row[], total: Number(response.total ?? 0) };
  },
  get: async id => await resourceChangeService.GetResourceChange({ id }) as unknown as Row,
};
