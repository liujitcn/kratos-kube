<template>
  <section v-loading="loading" class="kube-trends">
    <el-space wrap :size="12">
      <el-radio-group v-model="hours">
        <el-radio-button :value="1">1h</el-radio-button>
        <el-radio-button :value="6">6h</el-radio-button>
        <el-radio-button :value="24">24h</el-radio-button>
      </el-radio-group>
    </el-space>
    <div v-if="displaySeries.length" class="trend-charts">
      <div v-for="line in displaySeries" :key="`${line.cluster_id}:${line.metric}`" class="trend-card">
        <div>{{ line.cluster_name }} · {{ line.metric }}</div>
        <svg v-if="line.points.length > 1" viewBox="0 0 600 150" role="img" :aria-label="line.metric">
          <path d="M 20,130 H 580 M 20,10 V 130" stroke="currentColor" opacity="0.2" fill="none" />
          <polyline :points="plot(line.points.map(p => p.value))" fill="none" stroke="#409eff" stroke-width="2" vector-effect="non-scaling-stroke" />
        </svg>
        <div class="trend-meta">
          <span>{{ displayTime(line.points[0]?.time) }}</span>
          <strong>{{ line.points.at(-1)?.value.toFixed(2) }}</strong>
          <span>{{ displayTime(line.points.at(-1)?.time) }}</span>
        </div>
      </div>
    </div>
    <el-empty v-else-if="!loading" :image-size="96" :description="failed ? t('common.message.request_error') : t('manager.kube.no_metrics')" />
  </section>
</template>
<script setup lang="ts">
import { computed } from 'vue';
import { displayTime } from '../shared/display-fields';
import { t } from '@liujitcn/kratos-admin-core';
import { useMetricTrend } from './metric-trend';
import type { MetricTrend as MetricTrendSeries } from '../../rpc/manager/app/v1/metrics';
const props = defineProps<{ clusterId: string; resourceId?: string; fallbackSeries?: MetricTrendSeries[] }>();
const { loading, failed, hours, series } = useMetricTrend(props);
const displaySeries = computed(() => {
  if (series.value.length || loading.value) return series.value;
  const fallback = props.fallbackSeries ?? [];
  return props.clusterId ? fallback.filter(line => line.cluster_id === props.clusterId) : fallback;
});
function plot(values: number[]) {
  const low = Math.min(0, ...values), high = Math.max(1, ...values);
  return values.map((value, index) => `${20 + 560 * index / Math.max(values.length - 1, 1)},${130 - 120 * (value - low) / (high - low)}`).join(' ');
}
</script>
<style scoped>
.kube-trends {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-height: 300px;
  padding-block: 12px;
}
.trend-charts {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
}
.trend-card {
  flex: 1 1 440px;
  min-width: 0;
  padding: 16px;
  border: 1px solid var(--el-border-color);
  border-radius: 8px;
}
.trend-card svg {
  display: block;
  width: 100%;
}
.trend-meta {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
</style>
