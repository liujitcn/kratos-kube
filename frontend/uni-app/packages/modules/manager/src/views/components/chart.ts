import type { MetricTrend } from '../../rpc/manager/app/v1/metrics'
import { chartScale } from '../presentation'
import { percent } from '../monitor'

/** 将指标序列映射为两端一致的刻度、最新值和画布颜色。 */
export function metricChart(series: MetricTrend, dark: boolean) {
  const cpu = series.metric === 'cpu'
  const points = series.points || []
  const scale = chartScale(points)
  return {
    metric: series.metric,
    points,
    title: cpu ? 'cpu_usage' : series.metric === 'memory' ? 'memory_usage' : series.metric,
    latest: points.length ? percent(String(points[points.length - 1].value)) : '—',
    marker: points.length
      ? {
          top: (1 - points[points.length - 1].value / scale.max) * 100 + '%',
          left: points.length === 1 ? '50%' : '100%',
        }
      : undefined,
    levels: [scale.max, scale.max / 2, 0],
    ticks: scale.ticks,
    color: cpu ? (dark ? '#28f0d4' : '#039e8c') : dark ? '#45bdff' : '#359ce3',
  }
}
