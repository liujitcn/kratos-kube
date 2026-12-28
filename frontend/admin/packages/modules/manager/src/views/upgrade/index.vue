<template>
  <div v-if="!isItemsView" class="upgrade-page">
    <el-card shadow="never" class="admin-page-card" v-if="BUTTONS['kube:assessment:run']">
      <el-space wrap>
        <ClusterScopeSelect v-model="cluster" :scope="scope" :allowed-ids="clusters.map(item => item.id)" style="width: 250px" />
        <el-input v-model="version" placeholder="v1.38.0" style="width: 180px" />
        <el-button type="primary" :icon="DataAnalysis" :loading="running" :disabled="!cluster || !version" @click="run">{{ t('manager.kube.run_assessment') }}</el-button>
      </el-space>
    </el-card>
    <KubeTable :config="assessmentTaskTable" />
  </div>
  <div v-else class="upgrade-page">
    <KubeTable :key="assessmentId" :config="items" />
  </div>
</template>
<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { ElMessage } from 'element-plus';
import { DataAnalysis } from '@element-plus/icons-vue';
import { t } from '@liujitcn/kratos-admin-core';
import { useAuthButtons } from '@liujitcn/kratos-admin-core/auth';
import KubeTable from '../../components/resources/KubeTable.vue';
import ClusterScopeSelect from '../../components/clusters/ClusterScopeSelect.vue';
import { useClusterScope } from '../../components/clusters/cluster-scope';
import { assessmentTaskTable } from '../../components/operations/assessment_task';
import { assessmentItemTable } from '../../components/operations/assessment_item';
import { assessmentTaskService } from '../../api/manager/admin/v1/assessment_task';
import { clusterInfoService } from '../../api/manager/admin/v1/cluster_info';
import type { ClusterInfo } from '../../rpc/manager/admin/v1/cluster_info';
import { pageRequest } from '../../components/shared/types';
import { useRoute, useRouter } from 'vue-router';
defineOptions({ name: 'KubeUpgrade' });
const { BUTTONS } = useAuthButtons();
const route = useRoute();
const router = useRouter();
const isItemsView = computed(() => route.path.endsWith('/items'));
const clusters = ref<ClusterInfo[]>([]);
const cluster = ref('');
const scope = useClusterScope();
onMounted(() => scope.load());
const version = ref('');
const running = ref(false);
const assessmentId = computed(() => String(route.query.assessment_id ?? ''));
const items = computed(() => ({ ...assessmentItemTable, filters: { assessment_id: assessmentId.value } }));
/** 提交升级评估并在成功后展开结果。 */
async function run() {
  running.value = true;
  try {
    const result = await assessmentTaskService.RunAssessment({ cluster_id: cluster.value, assessment_type: 1, target_version: version.value, resource_id: '' });
    if (Number(result.status) === 3) {
      ElMessage.success(t('common.message.success'));
      await router.push({ path: '/manager/upgrade/items', query: { assessment_id: result.id } });
    }
    else ElMessage.error(result.error_message);
  } finally { running.value = false; }
}
onMounted(async () => { clusters.value = (await clusterInfoService.PageClusterInfo(pageRequest({ page_size: 100, status: 1 }))).cluster_infos ?? []; });
</script>
<style scoped>
.upgrade-page { display: flex; flex-direction: column; gap: 12px; height: 100%; }
</style>
