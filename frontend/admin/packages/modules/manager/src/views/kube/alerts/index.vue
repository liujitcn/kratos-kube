<template>
  <el-tabs v-model="active" class="kube-tabs">
    <el-tab-pane name="alert_record" :label="t('manager.kube.tab.alert_record')" lazy><KubeTable v-if="active === 'alert_record'" :config="alertRecordTable" /></el-tab-pane>
    <el-tab-pane name="alert_rule" :label="t('manager.kube.tab.alert_rule')" lazy><KubeTable v-if="active === 'alert_rule'" :config="alertRuleTable" /></el-tab-pane>
    <el-tab-pane name="alert_action" :label="t('manager.kube.tab.alert_action')" lazy><KubeTable v-if="active === 'alert_action'" :config="alertActionTable" /></el-tab-pane>
  </el-tabs>
</template>

<script setup lang="ts">
import { ref } from "vue";
import { t } from "@liujitcn/kratos-admin-core";
import KubeTable from "../../../components/resources/KubeTable.vue";
import { alertRecordTable } from "../../../components/alerts/alert_record";
import { alertRuleTable } from "../../../components/alerts/alert_rule";
import { alertActionTable } from "../../../components/alerts/alert_action";

defineOptions({ name: "KubeAlerts" });
const active = ref("alert_record");
</script>

<style scoped>
.kube-tabs { display: flex; flex-direction: column; height: 100%; }
.kube-tabs :deep(.el-tabs__content), .kube-tabs :deep(.el-tab-pane) { flex: 1; min-height: 0; height: 100%; }
</style>
