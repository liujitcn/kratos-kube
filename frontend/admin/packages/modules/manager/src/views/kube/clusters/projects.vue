<template>
  <TenantProjectManager :extra-actions="actions" />
  <el-dialog v-model="visible" :title="selected?.name" width="min(1200px, 95vw)" destroy-on-close>
    <el-tabs v-if="selected" v-model="active">
      <el-tab-pane name="credential" :label="t('manager.kube.tab.cluster_credential')" lazy>
        <KubeTable :key="selected.project_id" :config="credentialTable" />
      </el-tab-pane>
      <el-tab-pane name="connection" :label="t('manager.kube.tab.cluster_info')" lazy>
        <KubeTable :key="selected.project_id" :config="connectionTable" />
      </el-tab-pane>
    </el-tabs>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import { TenantProjectManager, type TenantProjectAction } from "@liujitcn/kratos-admin-system";
import KubeTable from "../../../components/kube/KubeTable.vue";
import { clusterInfoTable } from "../../../components/kube/cluster_info";
import { clusterCredentialTable } from "../../../components/kube/cluster_credential";
import type { TableConfig } from "../../../components/kube/types";

defineOptions({ name: "KubeClusterProjects" });
const visible = ref(false);
const active = ref("credential");
const selected = ref<{ tenant_id: string; project_id: string; name: string; code: string }>();
const actions: TenantProjectAction[] = [{
  label: t("manager.kube.tab.cluster_info"), type: "primary", link: true,
  onClick: ({ tenant_id, project_id, project }) => {
    selected.value = { tenant_id: String(tenant_id), project_id: String(project_id), name: project.name, code: project.code };
    active.value = "credential";
    visible.value = true;
  },
}];

// 将配置表限制在当前集群的授权范围内，并使用项目基础信息作为默认值。
function scopedTable(config: TableConfig, connection = false): TableConfig {
  if (!selected.value || !config.edit) return config;
  const { tenant_id, project_id, name, code } = selected.value;
  const owner = { tenant_id, project_id };
  const defaults = connection ? { ...owner, name, code } : owner;
  const edit = config.edit;
  return {
    ...config,
    filters: { ...config.filters, ...owner },
    edit: {
      ...edit,
      defaults: { ...edit.defaults, ...defaults },
      fields: edit.fields.filter(field => !(field.prop in defaults)),
      save: form => edit.save({ ...form, ...defaults }),
      prepare: row => ({ ...(edit.prepare?.(row) ?? row), ...defaults }),
    },
  };
}
const credentialTable = computed(() => scopedTable(clusterCredentialTable));
const connectionTable = computed(() => scopedTable(clusterInfoTable, true));
</script>
