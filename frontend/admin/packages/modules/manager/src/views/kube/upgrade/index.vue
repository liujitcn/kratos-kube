<template>
  <div class="upgrade-page">
    <el-card shadow="never" v-if="BUTTONS['kube:assessment:run']">
      <el-space wrap>
        <ClusterScopeSelect v-model="cluster" :scope="scope" :allowed-ids="clusters.map(item => item.id)" style="width: 250px" />
        <el-input v-model="version" placeholder="v1.38.0" style="width: 180px" />
        <el-button type="primary" :loading="running" :disabled="!cluster || !version" @click="run">{{ t('manager.kube.run_assessment') }}</el-button>
      </el-space>
    </el-card>
    <div class="assessment-header">
      <strong>{{ t('manager.kube.tab.assessment_task') }}</strong>
      <el-button type="primary" link @click="openItems('')">{{ t('manager.kube.tab.assessment_item') }}</el-button>
    </div>
    <KubeTable :key="revision" :config="assessmentTaskTable" />
    <ProDrawer
      v-model="itemsVisible"
      :title="t('manager.kube.tab.assessment_item')"
      :size="1100"
      class="kube-detail-drawer"
      append-to-body
      destroy-on-close
    >
      <KubeTable :key="assessmentId" class="no-card" :config="items" />
    </ProDrawer>
  </div>
</template>
<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { ElMessage } from 'element-plus';
import { t } from '@liujitcn/kratos-admin-core';
import { useAuthButtons } from '@liujitcn/kratos-admin-core/auth';
import KubeTable from '../../../components/resources/KubeTable.vue';
import ProDrawer from '@liujitcn/kratos-admin-core/components/Dialog/ProDrawer.vue';
import ClusterScopeSelect from '../../../components/clusters/ClusterScopeSelect.vue';
import { useClusterScope } from '../../../components/clusters/cluster-scope';
import { assessmentTaskTable } from '../../../components/operations/assessment_task';
import { assessmentItemTable } from '../../../components/operations/assessment_item';
import { assessmentTaskService } from '../../../api/manager/admin/v1/assessment_task';
import { clusterInfoService } from '../../../api/manager/admin/v1/cluster_info';
import type { ClusterInfo } from '../../../rpc/manager/admin/v1/cluster_info';
import { pageRequest } from '../../../components/shared/types';
defineOptions({ name: 'KubeUpgrade' });
const { BUTTONS } = useAuthButtons();
const itemsVisible = ref(false);
const clusters = ref<ClusterInfo[]>([]);
const cluster = ref('');
const scope = useClusterScope();
onMounted(() => scope.load());
const version = ref('');
const running = ref(false);
const revision = ref(0);
const assessmentId = ref('');
const items = computed(() => ({ ...assessmentItemTable, filters: { assessment_id: assessmentId.value } }));
/** 手动查看全部明细，执行完成时只展示本次任务的明细。 */
function openItems(id: string) {
  assessmentId.value = id;
  itemsVisible.value = true;
}
/** 提交升级评估并在成功后展开结果。 */
async function run() {
  running.value = true;
  try {
    const result = await assessmentTaskService.RunAssessment({ cluster_id: cluster.value, assessment_type: 1, target_version: version.value, resource_id: '' });
    revision.value++;
    if (Number(result.status) === 3) { ElMessage.success(t('common.message.success')); openItems(result.id); }
    else ElMessage.error(result.error_message);
  } finally { running.value = false; }
}
onMounted(async () => { clusters.value = (await clusterInfoService.PageClusterInfo(pageRequest({ page_size: 100, status: 1 }))).cluster_infos ?? []; });
</script>
<style scoped>
.upgrade-page { display: flex; flex-direction: column; gap: 12px; height: 100%; }
.assessment-header { display: flex; align-items: center; justify-content: space-between; }
</style>
