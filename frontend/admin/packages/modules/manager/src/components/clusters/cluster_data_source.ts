import { clusterDataSourceService } from "../../api/manager/admin/v1/cluster_data_source";
import type { TableConfig, Row } from "../shared/types";
import type { SaveClusterDataSourceRequest } from "../../rpc/manager/admin/v1/cluster_data_source";
import { clusterDataSourceForm } from "../shared/forms";

export const clusterDataSourceTable: TableConfig = {
  title: "cluster_data_source",
  fields: ["name", "cluster_id", "source_type", "endpoint", "cluster_scope_type", "connection_status", "status", "last_checked_at"],
  search: ["keyword", "cluster_id"],
  page: async request => {
    const response = await clusterDataSourceService.PageClusterDataSource(request);
    return { items: (response.cluster_data_sources ?? []) as unknown as Row[], total: Number(response.total ?? 0) };
  },
  get: async id => await clusterDataSourceService.GetClusterDataSource({ id }) as unknown as Row,
  edit: {
    ...clusterDataSourceForm,
    permission: "kube:cluster-data-source",
    save: data => clusterDataSourceService.SaveClusterDataSource(data as unknown as SaveClusterDataSourceRequest),
    remove: id => clusterDataSourceService.DeleteClusterDataSource({ id }),
  },
};
