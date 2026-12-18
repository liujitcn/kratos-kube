<template>
  <KubeTable :key="activeTableKey" :config="activeTableConfig" />
</template>

<script setup lang="ts">
import { computed } from "vue";
import { useRoute } from "vue-router";
import KubeTable from "../../components/resources/KubeTable.vue";
import { alertActionTable } from "../../components/alerts/alert_action";
import { alertRecordTable } from "../../components/alerts/alert_record";
import { alertRuleTable } from "../../components/alerts/alert_rule";
import type { TableConfig } from "../../components/shared/types";

defineOptions({ name: "KubeAlerts" });

type AlertTableKey = "alert_record" | "alert_rule" | "alert_action";

const route = useRoute();
const tableConfigs: Record<AlertTableKey, TableConfig> = {
  alert_record: alertRecordTable,
  alert_rule: alertRuleTable,
  alert_action: alertActionTable
};
const activeTableKey = computed<AlertTableKey>(() => {
  if (route.path.endsWith("/rules")) return "alert_rule";
  if (route.path.endsWith("/actions")) return "alert_action";
  return "alert_record";
});
const activeTableConfig = computed(() => tableConfigs[activeTableKey.value]);
</script>
