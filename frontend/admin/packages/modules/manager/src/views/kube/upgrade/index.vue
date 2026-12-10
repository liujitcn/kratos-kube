<template>
  <div class="upgrade-page">
    <el-card shadow="never" v-if="BUTTONS['kube:assessment:run']">
      <el-space wrap>
        <ClusterScopeSelect v-model="cluster" :scope="scope" :allowed-ids="clusters.map(item => item.id)" style="width: 250px" />
        <el-input v-model="version" placeholder="v1.38.0" style="width: 180px" />
        <el-button type="primary" :loading="running" :disabled="!cluster || !version" @click="run">{{ t('manager.kube.run_assessment') }}</el-button>
      </el-space>
    </el-card>
    <el-tabs v-model="active" class="kube-tabs">
      <el-tab-pane name="assessment_task" :label="t('manager.kube.tab.assessment_task')" lazy><KubeTable v-if="active === 'assessment_task'" :key="revision" :config="assessmentTaskTable" /></el-tab-pane>
      <el-tab-pane name="assessment_item" :label="t('manager.kube.tab.assessment_item')" lazy><KubeTable v-if="active === 'assessment_item'" :config="items" /></el-tab-pane>
    </el-tabs>
  </div>
</template>
<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { ElMessage } from 'element-plus';
import { t } from '@liujitcn/kratos-admin-core';
import { useAuthButtons } from '@liujitcn/kratos-admin-core/auth';
import KubeTable from '../../../components/kube/KubeTable.vue';
import ClusterScopeSelect from '../../../components/kube/ClusterScopeSelect.vue';
import { useClusterScope } from '../../../components/kube/cluster-scope';
import { assessmentTaskTable } from '../../../components/kube/assessment_task';
import { assessmentItemTable } from '../../../components/kube/assessment_item';
import { assessmentTaskService } from '../../../api/manager/admin/v1/assessment_task';
import { clusterInfoService } from '../../../api/manager/admin/v1/cluster_info';
import type { ClusterInfo } from '../../../rpc/manager/admin/v1/cluster_info';
import { pageRequest } from '../../../components/kube/types';
defineOptions({ name: 'KubeUpgrade' });
const { BUTTONS } = useAuthButtons();
const active = ref('assessment_task');
const clusters = ref<ClusterInfo[]>([]);
const cluster = ref('');
const scope = useClusterScope();
onMounted(() => scope.load());
const version = ref('');
const running = ref(false);
const revision = ref(0);
const assessmentId = ref('');
const items = computed(() => ({ ...assessmentItemTable, filters: { assessment_id: assessmentId.value } }));
async function run() {
  running.value = true;
  try {
    const result = await assessmentTaskService.RunAssessment({ cluster_id: cluster.value, assessment_type: 1, target_version: version.value, resource_id: '' });
    assessmentId.value = result.id;
    revision.value++;
    if (Number(result.status) === 3) { ElMessage.success(t('common.message.success')); active.value = 'assessment_item'; }
    else ElMessage.error(result.error_message);
  } finally { running.value = false; }
}
onMounted(async () => { clusters.value = (await clusterInfoService.PageClusterInfo(pageRequest({ page_size: 100, status: 1 }))).cluster_infos ?? []; });
</script>
<style scoped>
.upgrade-page { display: flex; flex-direction: column; gap: 12px; height: 100%; }
.kube-tabs { display: flex; flex-direction: column; min-height: 0; flex: 1; }
.kube-tabs :deep(.el-tabs__content), .kube-tabs :deep(.el-tab-pane) { flex: 1; min-height: 0; height: 100%; }
</style>
