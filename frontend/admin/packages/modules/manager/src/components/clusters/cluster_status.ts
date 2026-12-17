import { clusterStatusService } from "../../api/manager/admin/v1/cluster_status";
import type { TableConfig, Row } from "../shared/types";

export const clusterStatusTable: TableConfig = {
  title: "cluster_status",
  fields: ["cluster_id", "connection_status", "health_status", "kube_version", "platform", "last_synced_at", "error_message"],
  search: ["keyword", "cluster_id"],
  page: async request => {
    const response = await clusterStatusService.PageClusterStatus(request);
    return { items: (response.cluster_statuses ?? []) as unknown as Row[], total: Number(response.total ?? 0) };
  },
  get: async id => await clusterStatusService.GetClusterStatus({ id }) as unknown as Row,
};
