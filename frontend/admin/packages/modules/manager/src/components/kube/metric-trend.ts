import { ref, watch } from "vue";
import { metricsService } from "../../api/manager/admin/v1/metrics";
import type { MetricTrend } from "../../rpc/manager/app/v1/metrics";

/** useMetricTrend 按当前集群、资源和时段加载趋势，忽略快速切换前的旧响应。 */
export function useMetricTrend(props: { clusterId: string; resourceId?: string }) {
  const loading = ref(false);
  const failed = ref(false);
  const hours = ref(1);
  const series = ref<MetricTrend[]>([]);
  let generation = 0;

  /** 清除旧范围的曲线，区分没有采样点和请求失败。 */
  async function load() {
    const current = ++generation;
    loading.value = true;
    failed.value = false;
    series.value = [];
    try {
      const response = await metricsService.GetMetricTrend({
        cluster_id: props.clusterId,
        resource_id: props.resourceId ?? "",
        hours: hours.value
      });
      if (current === generation) series.value = (response.series ?? []).filter(line => line.points?.length);
    } catch {
      if (current === generation) failed.value = true;
    } finally {
      if (current === generation) loading.value = false;
    }
  }

  watch(() => [props.clusterId, props.resourceId, hours.value], load, { immediate: true });
  return { loading, failed, hours, series, load };
}
