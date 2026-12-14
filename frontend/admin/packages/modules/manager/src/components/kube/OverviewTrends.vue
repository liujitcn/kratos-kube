<template>
  <section class="overview-panel trends">
    <header>
      <el-icon :size="18" color="var(--el-color-primary)"><DataLine /></el-icon>
      <h3>{{ t("manager.kube.tab.metrics") }}</h3>
      <el-radio-group v-model="hours" size="small">
        <el-radio-button v-for="range in [1, 6, 24]" :key="range" :value="range">{{ range }}h</el-radio-button>
      </el-radio-group>
      <el-button
        link
        :icon="Refresh"
        :aria-label="t('manager.kube.refresh')"
        :title="t('manager.kube.refresh')"
        :loading="loading"
        @click="load"
      />
    </header>
    <div v-if="!series.length" v-loading="loading" class="empty">
      <template v-if="!loading">
        <el-icon :size="22"><DataLine /></el-icon>
        {{ failed ? t("common.message.request_error") : t("manager.kube.no_metrics") }}
      </template>
    </div>
    <div v-else class="charts">
      <div v-for="chart in charts" :key="chart.label" class="chart">
        <div class="chart-title">
          <el-icon><component :is="chart.icon" /></el-icon>{{ chart.label }}
          <strong v-if="chart.last !== undefined" :style="{ color: chart.color }">{{ chart.last.toFixed(2) }}%</strong>
        </div>
        <div v-if="chart.option.series.length" class="plot"><ECharts :option="chart.option" /></div>
        <div v-else class="empty">{{ t("manager.kube.no_metrics") }}</div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent } from "vue";
import { Coin, Cpu, DataLine, Refresh } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import type { ClusterScope } from "./cluster-scope";
import { useMetricTrend } from "./metric-trend";

const ECharts = defineAsyncComponent(() => import("@liujitcn/kratos-admin-core/components/ECharts/index.vue"));
const props = defineProps<{ clusterId: string; scope: ClusterScope }>();
const { loading, failed, hours, series, load } = useMetricTrend(props);
const charts = computed(() =>
  [
    { key: "cpu", label: t("manager.kube.field.cpu_usage_percent"), icon: Cpu, color: "#4986f3" },
    { key: "memory", label: t("manager.kube.field.memory_usage_percent"), icon: Coin, color: "#14b38b" }
  ].map(metric => {
    const lines = series.value.filter(line => line.metric === metric.key);
    const multiple = lines.length > 1;
    const showLegend = multiple || (!props.clusterId && props.scope.clusters.value.length > 1);
    const option = {
      color: [metric.color, "#956be7", "#f2a544", "#e56576", "#43b9cf"],
      grid: { top: showLegend ? 40 : 12, right: 22, bottom: 25, left: 44 },
      legend: {
        show: showLegend,
        top: 0,
        type: "scroll",
        icon: "circle",
        itemWidth: 8,
        itemHeight: 8,
        textStyle: { color: "#909399" }
      },
      tooltip: { trigger: "axis" as const, confine: true, valueFormatter: (value: unknown) => `${Number(value).toFixed(2)}%` },
      xAxis: {
        type: "time" as const,
        splitNumber: 4,
        axisLabel: { color: "#909399", formatter: "{HH}:{mm}", hideOverlap: true },
        axisLine: { show: false },
        axisTick: { show: false }
      },
      yAxis: {
        type: "value" as const,
        splitNumber: 3,
        axisLabel: { color: "#909399", formatter: "{value}%" },
        splitLine: { lineStyle: { color: "rgba(144, 147, 153, 0.2)", type: "dashed" as const } }
      },
      series: lines.map(line => ({
        name: props.scope.clusterMap.value.has(line.cluster_id) ? props.scope.label(line) : line.cluster_name,
        type: "line" as const,
        showSymbol: line.points.length === 1,
        areaStyle: { opacity: multiple ? 0.04 : 0.11 },
        data: line.points.map(point => [Date.parse(point.time), point.value])
      }))
    };
    return { ...metric, last: multiple ? undefined : lines[0]?.points.at(-1)?.value, option };
  })
);
</script>

<style scoped>
header,
.empty,
.chart-title {
  display: flex;
  gap: 10px;
  align-items: center;
}
header {
  padding: 12px 18px;
  border-bottom: 1px solid var(--el-border-color-lighter);
}
h3 {
  margin: 0 auto 0 0;
  font-size: 15px;
}
.empty {
  justify-content: center;
  min-height: 86px;
  font-size: 14px;
  color: var(--el-text-color-secondary);
}
.charts {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  padding: 16px 0;
}
.chart {
  min-width: 0;
  padding: 0 18px;
}
.chart + .chart {
  border-left: 1px solid var(--el-border-color-lighter);
}
.chart-title {
  margin-bottom: 8px;
  font-size: 13px;
  color: var(--el-text-color-regular);
}
.chart-title strong {
  margin-left: auto;
  font-size: 17px;
}
.plot {
  height: 168px;
}

@container (width < 700px) {
  header {
    flex-wrap: wrap;
  }
  .charts {
    grid-template-columns: minmax(0, 1fr);
    gap: 14px;
  }
  .chart + .chart {
    border: none;
  }
}
</style>
