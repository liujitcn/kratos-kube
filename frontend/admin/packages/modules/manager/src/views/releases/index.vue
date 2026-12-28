<template>
  <ApplicationManagement v-if="mode === 'managed'" :initial-application-id="applicationId" />
  <div v-else class="delivery-page">
    <KubeTable :key="view" :config="config" />
    <el-dialog v-model="registerVisible" :title="t('manager.kube.application.register_discovered')" width="520px">
      <el-alert :title="t('manager.kube.application.external_hint')" type="info" :closable="false" />
      <el-form class="kube-field-form" label-position="right" label-width="var(--kube-label-width)" :disabled="registering">
        <el-form-item :label="t('manager.kube.application.name')"><el-input v-model="registration.name" maxlength="100" /></el-form-item>
        <el-form-item :label="t('manager.kube.application.code')"><el-input v-model="registration.code" maxlength="64" /></el-form-item>
      </el-form>
      <template #footer><el-button :icon="Close" @click="registerVisible = false">{{ t('common.action.cancel') }}</el-button><el-button type="primary" :icon="Check" :loading="registering" :disabled="!registration.code || !registration.name" @click="register">{{ t('common.action.save') }}</el-button></template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { Check, CirclePlus, Close } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import KubeTable from "../../components/resources/KubeTable.vue";
import ApplicationManagement from "../../components/applications/ApplicationManagement.vue";
import { deliveryInfoTable } from "../../components/resources/resource_info";
import type { Row } from "../../components/shared/types";
import { clusterServiceService } from "../../api/manager/admin/v1/cluster_service";

defineOptions({ name: "KubeReleases" });

const route = useRoute();
const router = useRouter();
const mode = computed(() => (route.path.endsWith("/managed") ? "managed" : "discovered"));
const view = computed(() => {
  if (route.path.endsWith("/helm")) return "helm";
  if (route.path.endsWith("/gitops")) return "gitops";
  if (route.path.endsWith("/manifest")) return "manifest";
  return "all";
});
const applicationId = computed(() => String(route.query.application_id ?? ""));
const registerVisible = ref(false);
const registering = ref(false);
const registration = reactive({ resource_id: "", code: "", name: "" });
const config = computed(() => ({
  ...deliveryInfoTable,
  fields: view.value === "all" ? deliveryInfoTable.fields.map(field => field === "delivery_source" ? "delivery_method" : field) : deliveryInfoTable.fields,
  filters: { delivery_view: view.value },
  rowActions: [{
    key: "kube:application:save",
    label: "manager.kube.application.register_discovered",
    icon: CirclePlus,
    visible: (row: Row) => Boolean(row.namespace && !row.removed_at),
    run: async (row: Row) => {
      Object.assign(registration, { resource_id: row.id, code: `external-${row.id}`, name: String(row.name).slice(0, 100) });
      registerVisible.value = true;
    }
  }]
}));

/** 将发现的资源登记为平台应用，并跳转到应用管理菜单。 */
async function register() {
  registering.value = true;
  try {
    const detail = await clusterServiceService.RegisterDiscoveredClusterService(registration);
    registerVisible.value = false;
    await router.push({ path: "/manager/releases/managed", query: { application_id: detail.application?.id ?? "" } });
  } finally {
    registering.value = false;
  }
}
</script>

<style scoped>
.delivery-page { height: 100%; min-height: 0; }
</style>
