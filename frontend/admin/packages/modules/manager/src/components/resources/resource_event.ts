import { resourceEventService } from "../../api/manager/admin/v1/resource_event";
import type { TableConfig, Row } from "../shared/types";

export const resourceEventTable: TableConfig = {
  title: "resource_event",
  fields: ["name", "kind", "cluster_id", "namespace", "event_type", "reason", "event_count", "last_occurred_at"],
  search: ["keyword", "cluster_id", "namespace", "kind"],
  page: async request => {
    const response = await resourceEventService.PageResourceEvent(request);
    return { items: (response.resource_events ?? []) as unknown as Row[], total: Number(response.total ?? 0) };
  },
  get: async id => await resourceEventService.GetResourceEvent({ id }) as unknown as Row,
};
