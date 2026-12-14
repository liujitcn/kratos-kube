<template>
  <div v-loading="loading" class="overview-page">
    <template v-if="visible.length">
      <section class="overview-panel">
        <div class="summary-main">
          <div class="identity">
            <h2>
              <el-icon class="cluster-icon" :size="21"><Connection /></el-icon>
              <span class="cluster-name" :title="title">{{ title }}</span>
              <el-button
                link
                :icon="Refresh"
                :title="t('manager.kube.refresh')"
                :aria-label="t('manager.kube.refresh')"
                @click="reload"
              />
            </h2>
            <div v-if="clusters.length > 1 && scope.clusters.value.length" class="selector">
              <ClusterScopeSelect v-model="clusterId" :scope="scope" :allowed-ids="clusters.map(item => item.id)" />
            </div>
            <el-button v-else-if="clusters.length > 1 && clusterId" link type="primary" @click="clusterId = ''">
              {{ t("manager.kube.overview_all") }}
            </el-button>
            <div class="attributes">
              <el-tag v-if="single" size="small" :type="Number(single.connection_status) === 2 ? 'success' : 'warning'">
                {{ enumLabel("cluster_info", "connection_status", single.connection_status) }}
              </el-tag>
              <el-tag v-for="status in healthCounts" :key="status.code" :type="status.tone" size="small">
                {{ enumLabel("cluster_info", "health_status", status.code) }} <b v-if="!single">{{ status.count }}</b>
              </el-tag>
            </div>
            <template v-if="single">
              <div v-if="single.kube_version || single.environment || single.region" class="attributes">
                {{ [single.kube_version, single.environment, single.region].filter(Boolean).join(" · ") }}
              </div>
              <div class="observed" :title="t('manager.kube.field.observed_at')">
                <el-icon><Clock /></el-icon>{{ single.observed_at || t("manager.kube.cluster_not_observed") }}
              </div>
            </template>
          </div>
          <div class="gauges">
            <div v-for="gauge in gauges" :key="gauge.label" class="gauge">
              <el-progress
                type="circle"
                :width="86"
                :stroke-width="7"
                stroke-linecap="butt"
                :percentage="gauge.percentage"
                color="var(--ready)"
                :class="{ partial: gauge.current < gauge.total }"
                :aria-label="gauge.label"
              >
                <strong>{{ gauge.total ? `${gauge.percentage}%` : "—" }}</strong>
              </el-progress>
              <span>{{ gauge.label }}</span>
              <small v-if="gauge.total"
                ><b>{{ gauge.current }}</b> / {{ gauge.total }}</small
              >
              <small v-else>{{ t("manager.kube.cluster_not_observed") }}</small>
            </div>
          </div>
          <div class="resources">
            <div v-if="single" class="usage">
              <div v-for="item in resources" :key="item.label" class="usage-item">
                <div class="usage-name">
                  <el-icon><component :is="item.icon" /></el-icon>{{ item.label }}
                </div>
                <span>{{ t("manager.kube.node.used") }}</span><UsageValue :value="percent(single[item.used])" />
                <span>{{ t("manager.kube.node.requested") }}</span><UsageValue
                  class="requested"
                  :value="percent(single[item.requested])"
                />
              </div>
            </div>
            <template v-else>
              <div class="resource-grid resource-labels">
                <span>{{ t("manager.kube.field.cluster_id") }}</span>
                <span v-for="item in resources" :key="item.label"
                  ><el-icon><component :is="item.icon" /></el-icon>{{ item.label }}</span
                >
              </div>
              <div class="resource-list">
                <button
                  v-for="cluster in visible"
                  :key="cluster.id"
                  type="button"
                  class="resource-grid"
                  @click="clusterId = cluster.id"
                >
                  <span class="cluster-name" :title="cluster.label">
                    <i :class="{ online: Number(cluster.connection_status) === 2 }" />{{ cluster.label }}
                  </span>
                  <UsageValue v-for="item in resources" :key="item.used" :value="percent(cluster[item.used])" />
                </button>
              </div>
            </template>
          </div>
        </div>
        <div class="inventory">
          <div v-for="item in inventory" :key="item.label">
            <el-icon :color="item.color" :size="18"><component :is="item.icon" /></el-icon>
            <strong>{{ item.value }}</strong><span>{{ item.label }}</span>
          </div>
        </div>
      </section>
      <div :key="`${activeId}:${revision}`" class="feeds">
        <OverviewFeed kind="alerts" :cluster-id="activeId" :scope="scope" />
        <OverviewFeed kind="issues" :cluster-id="activeId" :scope="scope" />
      </div>
      <OverviewTrends :key="revision" :cluster-id="activeId" :scope="scope" />
    </template>
    <section v-else-if="!loading" class="overview-panel">
      <el-empty :description="failed ? t('common.message.request_error') : t('manager.kube.overview_no_clusters')">
        <el-button :icon="Refresh" @click="reload">{{ t("manager.kube.refresh") }}</el-button>
      </el-empty>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { Bell, Box, Clock, Coin, Connection, Cpu, Folder, Monitor, Refresh } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import { clusterInfoService } from "../../../api/manager/admin/v1/cluster_info";
import type { ClusterOverview } from "../../../rpc/manager/app/v1/cluster_info";
import ClusterScopeSelect from "../../../components/kube/ClusterScopeSelect.vue";
import { useClusterScope } from "../../../components/kube/cluster-scope";
import { enumLabel } from "../../../components/kube/enums";
import UsageValue from "../../../components/kube/UsageValue.vue";
import OverviewFeed from "../../../components/kube/OverviewFeed.vue";
import OverviewTrends from "../../../components/kube/OverviewTrends.vue";

defineOptions({ name: "KubeOverview" });
const clusters = ref<ClusterOverview[]>([]);
const clusterId = ref("");
const scope = useClusterScope();
const loading = ref(true);
const failed = ref(false);
const revision = ref(0);
const visible = computed(() =>
  clusters.value
    .filter(cluster => !clusterId.value || cluster.id === clusterId.value)
    .map(cluster => ({
      ...cluster,
      label: scope.clusterMap.value.has(cluster.id) ? scope.label({ cluster_id: cluster.id }) : cluster.name
    }))
);
const single = computed(() => (visible.value.length === 1 ? visible.value[0] : undefined));
const activeId = computed(() => single.value?.id ?? "");
const title = computed(() => single.value?.label || t("manager.kube.overview_all"));
const healthCounts = computed(() => {
  const counts = new Map<number, number>();
  for (const cluster of visible.value) {
    const code = Number(cluster.health_status);
    counts.set(code, (counts.get(code) ?? 0) + 1);
  }
  return [...counts].map(
    ([code, count]) =>
      ({
        code,
        count,
        tone: code === 1 ? "success" : [3, 4, 6].includes(code) ? "danger" : "info"
      }) as const
  );
});
const gauges = computed(() =>
  [
    {
      label: t("manager.kube.overview_online"),
      current: visible.value.filter(item => Number(item.connection_status) === 2).length,
      total: visible.value.length
    },
    { label: t("manager.kube.overview_nodes"), current: sum("ready_node_count"), total: sum("node_count") },
    { label: t("manager.kube.overview_synced"), current: sum("collection_synced_count"), total: sum("collection_total_count") }
  ].map(item => ({ ...item, percentage: item.total ? Math.min(100, Math.floor((1000 * item.current) / item.total) / 10) : 0 }))
);
const resources = computed(
  () =>
    [
      { icon: Cpu, label: "CPU", used: "cpu_usage_percent", requested: "cpu_request_percent" },
      { icon: Coin, label: t("manager.kube.node.memory"), used: "memory_usage_percent", requested: "memory_request_percent" }
    ] as const
);
const inventory = computed(() => [
  { label: t("manager.kube.overview_clusters"), value: visible.value.length, icon: Connection, color: "var(--el-color-primary)" },
  { label: t("manager.kube.tab.nodes"), value: sum("node_count"), icon: Monitor, color: "var(--ready)" },
  { label: t("manager.kube.field.pod_count"), value: sum("pod_count"), icon: Box, color: "#8973df" },
  { label: t("manager.kube.tab.namespaces"), value: sum("namespace_count"), icon: Folder, color: "#4094ea" },
  { label: t("manager.kube.overview_alerts"), value: sum("active_alert_count"), icon: Bell, color: "var(--el-color-warning)" }
]);

/** 汇总当前筛选范围内的计数，兼容 int64 接口返回的字符串。 */
function sum(key: Extract<keyof ClusterOverview, `${string}_count`>) {
  return visible.value.reduce((value, cluster) => value + Number(cluster[key] ?? 0), 0);
}

/** 缺失的观测值不计作零使用率。 */
function percent(value: string) {
  return value ? Number(value) : undefined;
}

/** 刷新集群及下方看板，已移除的集群不再作为筛选条件。 */
async function reload() {
  loading.value = true;
  try {
    const [overview] = await Promise.all([
      clusterInfoService.ListClusterOverview({}),
      scope.load().catch(() => {
        // 项目目录不可用时仍展示已授权的集群概况，使用集群原名。
        scope.clusters.value = [];
      })
    ]);
    clusters.value = overview.clusters ?? [];
    if (!clusters.value.some(item => item.id === clusterId.value)) clusterId.value = "";
    failed.value = false;
    revision.value++;
  } catch {
    clusters.value = [];
    failed.value = true;
  } finally {
    loading.value = false;
  }
}

onMounted(reload);
</script>

<style scoped>
.overview-page {
  --ready: #21b588;

  display: flex;
  flex-direction: column;
  gap: 14px;
  height: 100%;
  container-type: inline-size;
  overflow: auto;
  font-variant-numeric: tabular-nums;
  color: var(--el-text-color-primary);
}
.overview-page > * {
  flex-shrink: 0;
}
.overview-page :deep(.overview-panel) {
  min-width: 0;
  background: var(--el-bg-color);
  border: 1px solid var(--el-border-color-light);
  border-radius: 10px;
  box-shadow: 0 2px 5px rgb(24 46 79 / 3%);
}
.summary-main {
  display: grid;
  grid-template-columns: minmax(220px, 1fr) minmax(340px, 1.5fr) minmax(305px, 1.15fr);
  align-items: center;
  padding: 20px 0;
}
.identity,
.resources {
  min-width: 0;
  padding: 0 20px;
}
.identity {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}
h2,
.selector,
.attributes,
.observed,
.usage-name,
.inventory > div,
.resource-labels span {
  display: flex;
  gap: 8px;
  align-items: center;
}
h2 {
  margin: 0;
  font-size: 17px;
}
h2 .cluster-icon {
  display: grid;
  flex-shrink: 0;
  place-items: center;
  width: 34px;
  height: 34px;
  color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
  border-radius: 9px;
}
.cluster-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.selector > :first-child {
  flex: 1;
  min-width: 0;
}
h2 .el-button {
  margin-left: auto;
}
.attributes,
.observed {
  flex-wrap: wrap;
  font-size: 12px;
  color: var(--el-text-color-regular);
  overflow-wrap: anywhere;
}
.observed {
  color: var(--el-text-color-secondary);
}
.gauges {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  padding: 0 10px;
  border-inline: 1px solid var(--el-border-color-lighter);
}
.gauge {
  display: flex;
  flex-direction: column;
  gap: 6px;
  align-items: center;
  font-size: 13px;
  text-align: center;
}
.gauge strong {
  font-size: 18px;
  color: var(--el-text-color-primary);
}
.gauge small {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}
.gauge b {
  color: var(--el-text-color-regular);
}
.partial :deep(.el-progress-circle__track) {
  stroke: var(--el-color-warning-light-5);
}
.usage {
  display: grid;
  gap: 13px;
}
.usage-item {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  gap: 6px 12px;
  font-size: 12px;
  color: var(--el-text-color-regular);

  --el-color-primary: var(--ready);
}
.usage-name {
  grid-column: span 2;
  font-size: 13px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}
.requested {
  --el-color-primary: #6689ee;
}
.resource-grid {
  display: grid;
  grid-template-columns: 1.15fr 1fr 1fr;
  gap: 10px;
  align-items: center;
  width: 100%;
  padding: 9px 0;
  font-size: 12px;
  color: var(--el-text-color-regular);
  text-align: left;
  background: transparent;
  border: none;
}
.resource-labels {
  font-weight: 600;
}
.resource-list {
  max-height: 126px;
  overflow-y: auto;
}
.resource-list button {
  cursor: pointer;
  border-top: 1px solid var(--el-border-color-lighter);
}
.resource-list button:hover {
  color: var(--el-color-primary);
  background: var(--el-fill-color-lighter);
}
.resource-list i {
  display: inline-block;
  width: 7px;
  height: 7px;
  margin-right: 5px;
  background: var(--el-color-warning);
  border-radius: 50%;
}
.resource-list .online {
  background: var(--ready);
}
.inventory,
.feeds {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.inventory {
  grid-template-columns: repeat(5, minmax(0, 1fr));
  padding: 15px 0;
  border-top: 1px solid var(--el-border-color-light);
}
.inventory > div {
  justify-content: center;
  font-size: 13px;
  color: var(--el-text-color-regular);
}
.inventory > div + div {
  border-left: 1px solid var(--el-border-color-light);
}
.inventory strong {
  font-size: 17px;
  color: var(--el-text-color-primary);
}
.feeds {
  gap: 14px;
}

@container (width < 920px) {
  .summary-main {
    grid-template-columns: 1fr 1.4fr;
    row-gap: 18px;
  }
  .gauges {
    border-right: none;
  }
  .resources {
    grid-column: 1 / -1;
    padding-top: 14px;
    border-top: 1px solid var(--el-border-color-lighter);
  }
  .usage {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 32px;
  }
  .inventory > div {
    flex-direction: column;
    gap: 4px;
    text-align: center;
  }
}

@container (width < 700px) {
  .summary-main,
  .feeds {
    grid-template-columns: minmax(0, 1fr);
  }
  .gauges {
    border: none;
  }
  .usage {
    grid-template-columns: 1fr;
    gap: 14px;
  }
  .inventory > div {
    font-size: 11px;
  }
  .gauge :deep(.el-progress-circle) {
    max-width: 23cqw;
    max-height: 23cqw;
  }
  .gauge strong {
    font-size: min(17px, 5cqw);
  }
}
</style>
