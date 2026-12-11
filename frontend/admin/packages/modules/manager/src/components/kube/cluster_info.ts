import { defineAsyncComponent } from "vue";
import { ElMessageBox } from "element-plus";
import { t } from "@liujitcn/kratos-admin-core";
import { clusterInfoService } from "../../api/manager/admin/v1/cluster_info";
import type { TableConfig, Row } from "./types";
import type { SaveClusterInfoRequest } from "../../rpc/manager/admin/v1/cluster_info";
import { clusterInfoForm } from "./forms";

export const clusterInfoTable: TableConfig = {
  title: "cluster_info",
  detailComponent: defineAsyncComponent(() => import("./ClusterDetail.vue")),
  fields: ["name", "environment", "kube_version", "node_ready", "pod_count", "namespace_count", "collection_coverage", "connection_status", "health_status", "status", "observed_at"],
  search: ["keyword"],
  page: async request => {
    const response = await clusterInfoService.PageClusterInfo(request);
    const overviews = new Map((response.overviews ?? []).map(overview => [overview.id, overview]));
    const items = (response.cluster_infos ?? []).map(cluster => {
      const overview = overviews.get(cluster.id);
      return {
        ...cluster, ...overview,
        node_ready: overview ? `${overview.ready_node_count ?? 0}/${overview.node_count ?? 0}` : '',
        kube_version: overview?.kube_version || (!overview?.observed_at ? t("manager.kube.cluster_not_observed") : ""),
        collection_coverage: overview ? `${overview.collection_synced_count ?? 0}/${overview.collection_total_count ?? 0}` : '',
      };
    });
    return { items, total: Number(response.total ?? 0) };
  },
  get: async id => await clusterInfoService.GetClusterInfo({ id }) as unknown as Row,
  rowActions: [{ key: "kube:cluster-info:test", label: "manager.kube.connection_test", run: async row => {
    const result = await clusterInfoService.TestClusterConnection({ id: row.id });
    await ElMessageBox.alert(result.error_message || `${t("manager.kube.field.kube_version")} ${result.kube_version}`, t("manager.kube.connection_test"), { type: Number(result.connection_status) === 2 ? "success" : "error" });
  } }],
  edit: {
    ...clusterInfoForm,
    permission: "kube:cluster-info",
    save: data => clusterInfoService.SaveClusterInfo({ ...data, ...(Number(data.auth_type) === 2 ? { credential_id: "", context_name: "" } : {}) } as unknown as SaveClusterInfoRequest),
    remove: id => clusterInfoService.DeleteClusterInfo({ id }),
  },
};
