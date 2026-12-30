import { Image, Text, View } from '@tarojs/components'
import { useI18n, useThemeStore } from '@liujitcn/kratos-taro-app-core'
import type { ClusterOverview } from '../../rpc/manager/app/v1/cluster_info'
import type { MetricTrend } from '../../rpc/manager/app/v1/metrics'
import { connectionKey, gib, millicores, healthKey, labelKey, percent, width } from '../monitor'
import { displayTime, periods } from '../presentation'
import { metricChart } from './chart'
import LineChart from './LineChart'

/** 成对展示 CPU 和内存，未知值保留占位符。 */
export function UsageBars({ cpu, memory, mode = '' }: { cpu: string; memory: string; mode?: string }) {
  const { t } = useI18n()
  return (
    <View className='m-row m-bars'>
      {[cpu, memory].map((value, i) => (
        <View key={i} className={i ? 'm-grow m-memory' : 'm-grow'}>
          <View className='m-between'>
            <Text className='m-muted'>{t(labelKey((i ? 'memory' : 'cpu') + mode))}</Text>
            <Text className='m-bold'>{percent(value)}</Text>
          </View>
          <View className='m-track'>
            <View className='m-fill' style={{ width: width(value) }} />
          </View>
        </View>
      ))}
    </View>
  )
}

/** 列表、首页、容量和详情使用相同的集群概况。 */
export function ClusterCard({
  item,
  page,
  icons,
  onOpen,
}: {
  item: ClusterOverview
  page: string
  icons: Record<string, string>
  onOpen: () => void
}) {
  const { t } = useI18n()
  const tr = (k: string) => t(labelKey(k))
  const status = healthKey(item.health_status)
  const capacity = page === 'capacity'
  const connection = connectionKey(item.connection_status)
  return (
    <View
      className={page === 'home' ? 'm-cluster' : 'm-card m-cluster'}
      onClick={['clusters', 'home'].includes(page) ? onOpen : undefined}
    >
      <View className='m-row m-cluster-title'>
        <Image className='m-icon-lg' src={icons.clusters} />
        <View className='m-grow'>
          <Text className='m-title'>{item.name}</Text>
          <Text className='m-meta'>
            {[item.environment, item.region, item.kube_version].filter(Boolean).join(' · ')}
          </Text>
        </View>
        <Text className={`m-badge ${status}`}>{tr(status)}</Text>
      </View>
      <View className='m-between m-counters'>
        <View>
          <Text className='m-muted'>{tr('node_count')}</Text>
          <Text className='m-bold'>
            {item.ready_node_count}/{item.node_count}
          </Text>
        </View>
        <View>
          <Text className='m-muted'>{tr('pod_count')}</Text>
          <Text className='m-bold'>{item.pod_count}</Text>
        </View>
        <View>
          <Text className='m-muted'>{tr('alert_count')}</Text>
          <Text className={Number(item.active_alert_count) ? 'm-bold m-danger' : 'm-bold'}>
            {item.active_alert_count}
          </Text>
        </View>
      </View>
      {capacity && (
        <UsageBars cpu={item.cpu_request_percent} memory={item.memory_request_percent} mode='_request' />
      )}
      <UsageBars
        cpu={item.cpu_usage_percent}
        memory={item.memory_usage_percent}
        mode={capacity ? '_actual' : ''}
      />
      {(capacity || page === 'cluster') && (
        <View className='m-between m-cap'>
          <View>
            {tr('cpu_size')} <Text className='m-bold'>{millicores(item.cpu_capacity_millicores)} m</Text>
          </View>
          <View>
            {tr('memory_size')} <Text className='m-bold'>{gib(item.memory_capacity_bytes)} GiB</Text>
          </View>
        </View>
      )}
      {page !== 'cluster' && (
        <View className='m-between m-foot'>
          <View className={`m-row ${connection === 'online' ? 'm-accent' : 'm-warn'}`}>
            <Image className='m-icon' src={icons.online} />
            {tr(connection)}
          </View>
          <Text>{t(labelKey('observed_time'), { time: displayTime(item.observed_at) })}</Text>
        </View>
      )}
    </View>
  )
}

/** 资源详情和集群监控共用时间切换与趋势图。 */
export function TrendPanel({
  series,
  title,
  hours,
  onTime,
}: {
  series: MetricTrend[]
  title: string
  hours: number
  onTime?: (hours: number) => void
}) {
  const { t } = useI18n()
  const dark = useThemeStore().theme === 'dark'
  return (
    <View>
      <View className='m-between'>
        <Text className='m-title'>{title}</Text>
        {onTime ? (
          <View className='m-seg'>
            {periods.map((h) => (
              <View
                key={h}
                className={`m-row m-seg-option ${h === hours ? 'm-active' : ''}`}
                onClick={() => onTime(h)}
              >
                {h}h
              </View>
            ))}
          </View>
        ) : (
          <Text className='m-muted'>{t(labelKey('duration'), { hours })}</Text>
        )}
      </View>
      {!series.length && <View className='m-empty'>{t(labelKey('no_metric'))}</View>}
      {series.map((item) => {
        const chart = metricChart(item, dark)
        return (
          <View className='m-chart' key={item.metric}>
            <View className='m-between m-plot-title'>
              <Text>{t(labelKey(chart.title))}</Text>
              <Text className={chart.metric === 'memory' ? 'm-value m-memory' : 'm-value'}>
                {chart.latest}
              </Text>
            </View>
            {chart.points.length ? (
              <View>
                <View className='m-plot'>
                  <View className='m-grid-labels'>
                    {chart.levels.map((n) => (
                      <Text key={n}>{n}%</Text>
                    ))}
                  </View>
                  {chart.levels.map((n, i) => (
                    <View className='m-gridline' key={n} style={{ top: 50 * i + '%' }} />
                  ))}
                  <LineChart points={chart.points} color={chart.color} />
                  <View className='m-endpoint' style={{ ...chart.marker, backgroundColor: chart.color }} />
                </View>
                <View className='m-between m-axis'>
                  {chart.ticks.map((v, i) => (
                    <Text key={i}>{v}</Text>
                  ))}
                </View>
              </View>
            ) : (
              <View className='m-empty'>{t(labelKey('no_metric'))}</View>
            )}
          </View>
        )
      })}
    </View>
  )
}
