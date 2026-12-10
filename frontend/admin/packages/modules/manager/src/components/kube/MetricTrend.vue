<template>
  <section v-loading="loading" class="kube-trends">
    <el-radio-group v-model="hours" @change="load">
      <el-radio-button :value="1">1h</el-radio-button>
      <el-radio-button :value="6">6h</el-radio-button>
      <el-radio-button :value="24">24h</el-radio-button>
    </el-radio-group>
    <el-button @click="load">{{ t('manager.kube.refresh') }}</el-button>
    <el-empty v-if="!loading && series.length === 0" :description="t('manager.kube.no_metrics')" />
    <div v-for="line in series" :key="`${line.cluster_id}:${line.metric}`" class="trend-card">
      <div>{{ line.cluster_name }} · {{ line.metric }}</div>
      <svg v-if="line.points.length > 1" viewBox="0 0 600 150" role="img" :aria-label="line.metric">
        <path d="M 20,130 H 580 M 20,10 V 130" stroke="currentColor" opacity="0.2" fill="none" />
        <polyline :points="plot(line.points.map(p => p.value))" fill="none" stroke="#409eff" stroke-width="2" vector-effect="non-scaling-stroke" />
      </svg>
      <div class="trend-meta"><span>{{ line.points[0]?.time }}</span><strong>{{ line.points.at(-1)?.value.toFixed(2) }}</strong><span>{{ line.points.at(-1)?.time }}</span></div>
    </div>
  </section>
</template>
<script setup lang="ts">
import { onMounted, ref, watch } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
import { metricsService } from '../../api/manager/admin/v1/metrics';
import type { MetricTrend } from '../../rpc/manager/app/v1/metrics';
const props = defineProps<{ clusterId: string; resourceId?: string }>();
const loading = ref(false);
const hours = ref(1);
const series = ref<MetricTrend[]>([]);
let generation = 0;
async function load() {
  const current = ++generation;
  loading.value = true;
  try {
    const result = await metricsService.GetMetricTrend({ cluster_id: props.clusterId, resource_id: props.resourceId ?? '', hours: hours.value });
    if (current === generation) series.value = result.series ?? [];
  } finally { if (current === generation) loading.value = false; }
}
function plot(values: number[]) {
  const low = Math.min(0, ...values), high = Math.max(1, ...values);
  return values.map((value, index) => `${20 + 560 * index / Math.max(values.length - 1, 1)},${130 - 120 * (value - low) / (high - low)}`).join(' ');
}
onMounted(load);
watch(() => [props.clusterId, props.resourceId], load);
</script>
<style scoped>
.kube-trends { min-height: 300px; display: flex; flex-wrap: wrap; gap: 12px; padding: 12px; }
.trend-card { flex: 1 1 440px; min-width: 0; border: 1px solid var(--el-border-color); border-radius: 8px; padding: 16px; }
.trend-card svg { width: 100%; display: block; }
.trend-meta { display: flex; justify-content: space-between; font-size: 12px; color: var(--el-text-color-secondary); }
</style>
