<template>
  <div class="cluster-projects">
    <TenantProjectManager :extra-actions="actions" />
    <ProDrawer v-model="visible" :title="drawerTitle" :size="1400" class="kube-detail-drawer" append-to-body destroy-on-close>
      <el-tabs v-if="selected" v-model="active" class="cluster-tabs">
        <el-tab-pane v-for="tab in tabs" :key="tab.name" :name="tab.name" :label="t(tab.label)" lazy>
          <template v-if="active === tab.name">
            <div v-if="tab.name === 'data_source'" v-loading="loadingCluster" class="cluster-table">
              <KubeTable v-if="clusterId" :config="dataSourceTable" />
              <el-empty v-else-if="!loadingCluster" :description="t(clusterLoadFailed ? 'common.message.request_error' : 'manager.kube.cost_unconfigured')" />
            </div>
            <KubeTable v-else :key="`${selected.tenant_id}:${selected.project_id}:${tab.name}`" :config="tab.config" />
          </template>
        </el-tab-pane>
      </el-tabs>
    </ProDrawer>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { Connection } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import { TenantProjectManager, type TenantProjectAction } from "@liujitcn/kratos-admin-system";
import ProDrawer from "@liujitcn/kratos-admin-core/components/Dialog/ProDrawer.vue";
import KubeTable from "../../components/resources/KubeTable.vue";
import { clusterInfoTable } from "../../components/clusters/cluster_info";
import { clusterCredentialTable } from "../../components/clusters/cluster_credential";
import { clusterDataSourceTable } from "../../components/clusters/cluster_data_source";
import { scopedClusterTable } from "../../components/clusters/scoped-cluster-table";
import { pageRequest, type TableConfig } from "../../components/shared/types";
import { clusterInfoService } from "../../api/manager/admin/v1/cluster_info";

defineOptions({ name: "KubeClusterProjects" });
const { BUTTONS } = useAuthButtons();
const visible = ref(false);
const active = ref("credential");
const selected = ref<{ tenant_id: string; project_id: string; name: string; code: string }>();
const clusterId = ref("");
const loadingCluster = ref(false);
const clusterLoadFailed = ref(false);
const drawerTitle = computed(() => `${selected.value?.name ?? ""} · ${t("manager.kube.tab.cluster_info")}`);
const actions = computed<TenantProjectAction[]>(() => [{
  label: t("manager.kube.tab.cluster_info"), type: "primary", link: true, icon: Connection,
  hidden: () => !BUTTONS.value["kube:cluster:connection"],
  onClick: ({ tenant_id, project_id, project }) => {
    selected.value = { tenant_id: String(tenant_id), project_id: String(project_id), name: project.name, code: project.code };
    active.value = "credential";
    clusterId.value = "";
    visible.value = true;
  },
}]);

const tabs = computed(() => {
  const project = selected.value;
  if (!project) return [];
  const tab = (name: string, label: string, config: TableConfig, fixedFields = {}) => ({ name, label, config: scopedClusterTable(config, project, fixedFields) });
  return [
    tab("credential", "manager.kube.tab.cluster_credential", clusterCredentialTable),
    tab("connection", "manager.kube.tab.cluster_info", clusterInfoTable, { name: project.name, code: project.code }),
    tab("data_source", "manager.kube.tab.cluster_data_source", clusterDataSourceTable),
  ];
});
const dataSourceTable = computed(() => scopedClusterTable(clusterDataSourceTable, selected.value!, { cluster_id: clusterId.value }));

// 数据源必须绑定真实集群 ID，切换到数据源时重新查询以反映刚完成的接入配置。
watch([active, selected, visible], async ([name, project, opened], _, onCleanup) => {
  clusterId.value = "";
  clusterLoadFailed.value = false;
  loadingCluster.value = false;
  if (name !== "data_source" || !project || !opened) return;
  let cancelled = false;
  onCleanup(() => { cancelled = true; });
  loadingCluster.value = true;
  try {
    const result = await clusterInfoService.PageClusterInfo(pageRequest({ tenant_id: project.tenant_id, project_id: project.project_id, page_size: 1 }));
    if (!cancelled) clusterId.value = result.cluster_infos?.[0]?.id ?? "";
  } catch {
    if (!cancelled) clusterLoadFailed.value = true;
  } finally {
    if (!cancelled) loadingCluster.value = false;
  }
});
</script>

<style scoped>
.cluster-projects { height: 100%; min-height: 0; }
.cluster-tabs { display: flex; flex-direction: column; height: 100%; }
.cluster-tabs :deep(.el-tabs__content), .cluster-tabs :deep(.el-tab-pane), .cluster-table { flex: 1; min-height: 0; height: 100%; }
.cluster-tabs :deep(.table-box),
.cluster-tabs :deep(.table-main) { min-height: 0; }
.cluster-tabs :deep(.table-search) { flex-shrink: 0; }
</style>
