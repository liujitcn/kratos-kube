import { Input, Image, ScrollView, Text, View } from '@tarojs/components'
import { useDidShow, useRouter } from '@tarojs/taro'
import { useEffect, useMemo, useRef, useState } from 'react'
import {
  KratosEmpty,
  KratosNavBar,
  KratosSubmitButton,
  type KratosSubmitButtonRef,
  navigateAppView,
  useAppNavigation,
  useI18n,
  useThemeStore,
} from '@liujitcn/kratos-taro-app-core'
import { monitorService } from '../../api/monitor'
import type { ClusterOverview } from '../../rpc/manager/app/v1/cluster_info'
import type { MonitorOverview as ResourceOverview } from '../../api/monitor'
import type { MetricTrend } from '../../rpc/manager/app/v1/metrics'
import {
  alertKey,
  connectionKey,
  deliveryMethod,
  driftedResources,
  detailSource,
  detailView,
  isDetailPage,
  issueLifecycleKey,
  issueLifecycles,
  kindFilterViews,
  resourceScope,
  labelKey,
  query,
  homeViews,
  quickViews,
  listTabs,
  relationshipTabs,
  resourceStatus,
  resourceTabs,
  versionHistory,
  viewKey,
} from '../monitor'
import './monitor.scss'
import { usePageToast } from '../toast'
import OptionSheet from './OptionSheet'
import PageState from './PageState'
import { clusterArt, monitorIcons } from '../icons'
import {
  deliveryLabel,
  alertViews,
  alertSeverities,
  kindOptions,
  trendKinds,
  homeStats,
  latestObservation,
  trendGroups,
  displayTime,
  detailFields,
  clusterDetailFields,
  logSegments,
  monitorSkeletonLayout,
  type Selector,
} from '../presentation'
import { ClusterCard, TrendPanel, UsageBars } from './MonitorCards'

/** 移动端监控页面。 */
export default function MonitorPage({ page }: { page: string }) {
  const { params } = useRouter()
  const { t } = useI18n()
  const theme = useThemeStore()
  const menus = useAppNavigation((state) => state.menus)
  const translate = (key: string) => t(labelKey(key))
  const [clusters, setClusters] = useState<ClusterOverview[]>([])
  const [rows, setRows] = useState<ResourceOverview[]>([])
  const [recentChanges, setRecentChanges] = useState<ResourceOverview[]>([])
  const [recentAlerts, setRecentAlerts] = useState<ResourceOverview[]>([])
  const [selected, setSelected] = useState<ResourceOverview>()
  const [trend, setTrend] = useState<MetricTrend[]>([])
  const [hours, setHours] = useState(1)
  const [logText, setLogText] = useState('')
  const [logPod, setLogPod] = useState('')
  const [logContainers, setLogContainers] = useState<string[]>([])
  const [logContainer, setLogContainer] = useState('')
  const [logPrevious, setLogPrevious] = useState(false)
  const [logTruncated, setLogTruncated] = useState(false)
  const logGeneration = useRef(0)
  const [clusterId, setClusterId] = useState(params.cluster_id || '')
  const [namespace, setNamespace] = useState(params.namespace || '')
  const [kind, setKind] = useState('')
  const [keyword, setKeyword] = useState('')
  const searchButton = useRef<KratosSubmitButtonRef>(null)
  const [search, setSearch] = useState<string>()
  const [issueLifecycle, setIssueLifecycle] = useState('active')
  const [resourceFilterUid, setResourceFilterUid] = useState(
    ['alerts', 'resources'].includes(page) ? params.resource_uid || '' : '',
  )
  const [alertView, setAlertView] = useState('active_alerts')
  const [alertSeverity, setAlertSeverity] = useState<number | undefined>()
  const [alertCounts, setAlertCounts] = useState([0, 0])
  const [tab, setTab] = useState(['detail', 'delivery'].includes(page) ? params.tab || 'overview' : 'overview')
  const [namespaceOptions, setNamespaceOptions] = useState<string[]>([])
  const [total, setTotal] = useState(0)
  const [pageNum, setPageNum] = useState(1)
  const [loading, setLoading] = useState(true)
  const [failed, setFailed] = useState(false)
  const [queryResult, setQueryResult] = useState<{ key: string; ok: boolean }>()
  const skeletonLayout = monitorSkeletonLayout(page)
  const generation = useRef(0)
  const source = detailSource(page, params.view || '')
  const isDetail = isDetailPage(page, params.id || '')
  const canOpen = (target: string) => menus.some((menu) => menu.viewKey === viewKey(target))
  const isCluster = ['home', 'clusters', 'cluster', 'monitoring', 'capacity'].includes(page)
  const scoped = clusters.filter((item) => !clusterId || item.id === clusterId)
  const currentCluster = clusters.find((item) => item.id === clusterId)
  const currentView = isDetail ? source : page

  function resultKey(submittedSearch = search) {
    return JSON.stringify([
      page, clusterId, namespace, kind, submittedSearch || '', hours, alertView, alertSeverity, resourceFilterUid,
    ])
  }

  function open(next: string, values: Record<string, string> = {}) {
    navigateAppView(viewKey(next), {
      cluster_id: next === 'clusters' ? '' : clusterId,
      namespace: ['clusters', 'cluster', 'nodes', 'namespaces', 'monitoring', 'capacity'].includes(next)
        ? ''
        : namespace,
      ...values,
    })
  }
  function openResource(item: ResourceOverview, view = currentView) {
    open(detailView(view), {
      id: item.id,
      view,
      tab: view === 'topology' ? 'topology' : 'overview',
      cluster_id: item.cluster_id,
      namespace: item.namespace,
    })
  }
  async function load(reset = true, submittedSearch = search) {
    if (!reset && loading) return
    const request = ++generation.current
    const key = skeletonLayout ? resultKey(submittedSearch) : undefined
    const keepContent = !!key && queryResult?.key === key && queryResult.ok
    setLoading(true)
    setFailed(false)
    const number = reset ? 1 : pageNum + 1
    if (reset && !keepContent) {
      if (skeletonLayout) setQueryResult(undefined)
      setRows([])
      setTotal(0)
      setPageNum(1)
      setRecentAlerts([])
      setRecentChanges([])
      setTrend([])
    }
    let ok = true
    let nextClusters: ClusterOverview[] | undefined
    let nextNamespaces: string[] | undefined
    let nextAlertCounts: number[] | undefined
    try {
      if (reset) {
        const result = await monitorService.ListCluster(page === 'cluster' && clusterId ? { cluster_id: clusterId } : {})
        if (request !== generation.current) return
        nextClusters = result.clusters || []
        if (!keepContent) setClusters(nextClusters)
        if ((!isCluster || page === 'home') && !isDetail) {
          const response = await monitorService.ListResource({
            ...query('namespaces', clusterId),
            page_size: 100,
          })
          if (request !== generation.current) return
          nextNamespaces = [...new Set((response.resources || []).map((item) => item.name))]
          if (!keepContent) setNamespaceOptions(nextNamespaces)
        }
      }
      if (page === 'home' || page === 'cluster') {
        const [alerts, changes] = await Promise.all([
          monitorService.ListResource({
            ...query('active_alerts', clusterId, namespace),
            page_size: 2,
          }),
          page === 'home'
            ? monitorService.ListResource({
                ...query('timeline', clusterId, namespace),
                page_size: 2,
              })
            : Promise.resolve(undefined),
        ])
        if (request === generation.current) {
          setRecentAlerts(alerts.resources || [])
          setRecentChanges(changes?.resources || [])
        }
        return
      }
      let view = page === 'alerts' ? alertView : currentView
      if (page === 'alerts' && reset) {
        const counts = await Promise.all(
          [3, 2].map((severity) =>
            monitorService.ListResource({
              ...query('active_alerts', clusterId, namespace, kind, submittedSearch, 1, resourceFilterUid),
              page_size: 1,
              severity,
            }),
          ),
        )
        if (request !== generation.current) return
        nextAlertCounts = counts.map((result) => Number(result.total || 0))
        if (!keepContent) setAlertCounts(nextAlertCounts)
      }
      let uid = resourceFilterUid
      let relatedUid = ''
      let requestKind = kind
      let requestCluster = clusterId
      if (isDetail) {
        if (!params.id) return
        let item = selected
        if (reset) {
          const response = await monitorService.GetResource({
            id: params.id,
            view: source,
          })
          if (request !== generation.current) return
          item = response.resource
          setSelected(item)
        }
        if (tab === 'metrics' && item && trendKinds.includes(item.kind)) {
          const response = await monitorService.GetMetricTrend({
            cluster_id: item.cluster_id,
            resource_id: item.id,
            hours,
          })
          if (request === generation.current) setTrend(response.series || [])
          return
        }
        if (!listTabs.includes(tab)) return
        const resourceUid = item?.resource_uid || ''
        if (!resourceUid) return
        requestCluster = item?.cluster_id || clusterId
        if (relationshipTabs.includes(tab)) {
          view = 'resources'
          relatedUid = resourceUid
          requestKind = ['pods', 'logs'].includes(tab) ? 'Pod' : ''
          if (tab === 'logs' && item?.kind === 'Pod' && item.api_group === '') {
            return await readLog(item.id)
          }
        } else {
          view = tab
          uid = resourceUid
        }
      } else if (isCluster) {
        if (page === 'monitoring') {
          const response = await monitorService.GetMetricTrend({
            cluster_id: clusterId,
            resource_id: '',
            hours,
          })
          if (request === generation.current) setTrend(response.series || [])
        }
        return
      }
      const response = await monitorService.ListResource({
        ...query(view, requestCluster, namespace, requestKind, submittedSearch, number, uid, relatedUid),
        severity: page === 'alerts' ? alertSeverity : undefined,
        lifecycle_status: page === 'issues' ? issueLifecycle : undefined,
      })
      if (request !== generation.current) return
      setRows((previous) => (reset ? response.resources || [] : [...previous, ...(response.resources || [])]))
      setTotal(Number(response.total || 0))
      setPageNum(number)
    } catch {
      ok = false
      if (request === generation.current) {
        setFailed(true)
        if (keepContent) showToast(translate('failed'))
      }
      return false
    } finally {
      if (request === generation.current) {
        if (ok && keepContent) {
          if (nextClusters) setClusters(nextClusters)
          if (nextNamespaces) setNamespaceOptions(nextNamespaces)
          if (nextAlertCounts) setAlertCounts(nextAlertCounts)
        }
        // 空结果也算查询完成，同一查询刷新时继续显示。
        if (key && reset && (ok || !keepContent)) setQueryResult({ key, ok })
        setLoading(false)
      }
    }
  }
  const loadRef = useRef(load)
  loadRef.current = load
  useEffect(() => {
    void loadRef.current()
  }, [clusterId, namespace, kind, tab, hours, alertView, alertSeverity, issueLifecycle, resourceFilterUid, params.id, source])
  const shown = useRef(false)
  useDidShow(() => {
    // 首次进入已由筛选条件的 effect 发起加载。
    if (shown.current) refresh()
    shown.current = true
  })

  async function readLog(id: string, container = '', previous = false) {
    const request = ++logGeneration.current
    setReading(true)
    if (logPod !== id) {
      setLogContainers([])
      setLogContainer('')
    }
    setLogPod(id)
    setLogPrevious(previous)
    setLogTruncated(false)
    setLogText('')
    setFailed(false)
    try {
      const response = await monitorService.ReadPodLog({ id, container, previous })
      if (request !== logGeneration.current) return
      setLogText(response.text || '')
      setLogTruncated(response.truncated)
      setLogContainer(response.container || '')
      setLogContainers(response.containers || [])
    } catch {
      if (request === logGeneration.current) setFailed(true)
      return false
    } finally {
      if (request === logGeneration.current) setReading(false)
    }
  }

  const [sheet, setSheet] = useState<Selector>()
  const [reading, setReading] = useState(false)
  const dark = theme.theme === 'dark'
  const icons = useMemo(() => monitorIcons(dark), [dark])
  const art = useMemo(() => clusterArt(dark), [dark])
  const typed = kindFilterViews.includes(page)
  const hasFilters = !isDetail && !['clusters', 'cluster'].includes(page)
  const hasNamespace = (!isCluster || page === 'home') && !['nodes', 'namespaces'].includes(page)
  const waitingForResult = skeletonLayout ? queryResult?.key !== resultKey() : loading && !rows.length
  const queryFailed = skeletonLayout ? !waitingForResult && queryResult?.ok === false : failed
  const showPageState = !(isDetail && selected) && (queryFailed || waitingForResult)
  const hasSearch = page === 'clusters' ? !showPageState : !isDetail && !isCluster
  const filtered =
    page === 'clusters'
      ? clusters.filter((c) => c.name.toLowerCase().includes(keyword.toLowerCase()))
      : scoped
  const rowView = isDetail ? (relationshipTabs.includes(tab) ? 'resources' : tab) : page
  const rowTabs =
    page === 'detail'
      ? resourceTabs.slice(0, 4)
      : [
          'overview',
          'related',
          ...(selected && deliveryMethod(selected) === 'gitops'
            ? ['sync_history', 'drift']
            : ['version_history']),
        ]
  const extraTabs = resourceTabs.slice(4)
  const groups = trendGroups(trend)
  const logActive = isDetail && tab === 'logs' && !!logPod
  const msg = (key: string, values: Record<string, string | number>) => t(labelKey(key), values)
  const icon = (name: string, cls = 'm-icon') => <Image className={cls} src={icons[name]} />
  const go = icon('go', 'm-chev')
  const down = icon('down', 'm-chev')
  const badge = (key: string, label = translate(key)) => <Text className={`m-badge ${key}`}>{label}</Text>

  function choose(title: string, labels: string[], index: number, select: Selector['select']) {
    setSheet({ title: translate(title), labels, index, select })
  }
  function selectTab(next: string) {
    if (next === tab) return
    logGeneration.current++
    setReading(false)
    setLogPod('')
    setLogText('')
    setLogContainer('')
    setLogContainers([])
    setLogPrevious(false)
    setTab(next)
  }
  const { toast, showToast } = usePageToast()

  /** 手动刷新成功时提示，自动加载和已过期请求不触发。 */
  async function manualRefresh() {
    const sequence = logActive ? logGeneration : generation
    const request = sequence.current + 1
    const result = await (logActive ? readLog(logPod, logContainer, logPrevious) : load())
    if (result === false || request !== sequence.current) return
    showToast(translate('refreshed'))
  }
  function refresh() {
    if (logActive) {
      void readLog(logPod, logContainer, logPrevious)
      return
    }
    void load()
  }
  /** 直接等待本次关键词的查询，避免通过 effect 再次触发请求。 */
  async function searchRows() {
    setSearch(keyword)
    await load(true, keyword)
  }
  function empty(key: string) {
    return (
      <View className='m-empty'>
        {icon(key === 'failed' ? 'failure' : 'empty')}
        <KratosEmpty title={translate(key)} />
        {key === 'failed' && (
          <View className='m-retry' onClick={refresh}>
            {translate('retry')}
          </View>
        )}
      </View>
    )
  }
  function section(key: string, target?: string) {
    return (
      <View className='m-section' onClick={target ? () => open(target) : undefined}>
        <Text className='m-title'>{translate(key)}</Text>
        {target && (
          <View className='m-row m-muted m-all'>
            {translate('all')}
            {go}
          </View>
        )}
      </View>
    )
  }
  function preview(view: string, items: ResourceOverview[]) {
    return (
      <View className='m-card'>
        {section(view === 'alerts' ? 'recent_alerts' : 'recent_changes', view)}
        <View className='m-feed'>
          {items.map((item) => (
            <View key={item.id} className='m-row m-preview' onClick={() => openResource(item, view)}>
              {badge(resourceStatus(view, item))}
              <View className='m-grow'>
                <Text className='m-preview-name'>{item.name}</Text>
                <Text className='m-meta'>
                  {[item.cluster_name, item.namespace].filter(Boolean).join(' · ')}
                </Text>
              </View>
              <Text className='m-when'>{displayTime(item.observed_at, 'short')}</Text>
            </View>
          ))}
          {!items.length && empty('empty')}
        </View>
      </View>
    )
  }
  function shortcuts() {
    return (
      <View className='m-card'>
        {section('quick_access')}
        <View className='m-entries'>
          {(page === 'home' ? homeViews : quickViews).map((entry) => (
            <View key={entry} className='m-entry' onClick={() => open(entry)}>
              {icon(entry)}
              <Text>{translate(entry)}</Text>
            </View>
          ))}
        </View>
      </View>
    )
  }
  function clusterCard(c: ClusterOverview) {
    return (
      <ClusterCard
        key={c.id}
        page={page}
        icons={icons}
        item={c}
        onOpen={() => open('cluster', { cluster_id: c.id })}
      />
    )
  }
  function clusterBody() {
    if (page === 'home')
      return (
        <>
          <View className='m-card m-cover'>
            <Image className='m-art' mode='aspectFit' src={art} />
            <View className='m-headline'>
              <Text className='m-title'>{translate('cluster_overview')}</Text>
              <Text className='m-muted'>
                {namespace
                  ? translate('cluster_scope')
                  : translate('last_sample') + '  ' + latestObservation(scoped)}
              </Text>
            </View>
            <View className='m-stats'>
              {homeStats(scoped).map((item) => (
                <View key={item.key} className='m-stat' onClick={() => open(item.view)}>
                  <Text className={`m-number ${item.view === 'alerts' && item.value ? 'm-danger' : ''}`}>
                    {item.value}
                  </Text>
                  <Text className='m-muted'>{translate(item.key)}</Text>
                </View>
              ))}
            </View>
          </View>
          {preview('alerts', recentAlerts)}
          {shortcuts()}
          <View className='m-card m-grouped'>
            {section('cluster_health', 'clusters')}
            {scoped.slice(0, 2).map(clusterCard)}
          </View>
          {preview('timeline', recentChanges)}
        </>
      )
    return (
      <>
        {page === 'clusters' && (
          <View className='m-between m-subheading'>
            <Text className='m-title'>{translate('cluster_list')}</Text>
            <Text className='m-muted'>{msg('cluster_total', { count: clusters.length })}</Text>
          </View>
        )}
        {page === 'monitoring' &&
          (groups.length ? groups : [[]]).map((series, i) => (
            <View className='m-card m-pad' key={series[0]?.cluster_id || i}>
              <TrendPanel
                series={series}
                title={series[0]?.cluster_name || translate('metrics')}
                hours={hours}
                onTime={i === 0 ? setHours : undefined}
              />
            </View>
          ))}
        {filtered.map(clusterCard)}
        {page === 'cluster' && currentCluster && (
          <>
            {shortcuts()}
            {preview('alerts', recentAlerts)}
            <View className='m-card'>
              {section('cluster_info')}
              <View className='m-fields'>
                {clusterDetailFields(currentCluster).map(([key, value]) => (
                  <View className='m-field' key={key}>
                    <Text className='m-field-key'>{translate(key)}</Text>
                    <Text className='m-value'>{value}</Text>
                  </View>
                ))}
                <View className='m-field'>
                  <Text className='m-field-key'>{translate('connection')}</Text>
                  {badge(connectionKey(currentCluster.connection_status))}
                </View>
                <View className='m-field'>
                  <Text className='m-field-key'>{translate('auth_type')}</Text>
                  <Text>{currentCluster.auth_type === 1 ? 'Kubeconfig' : translate('in_cluster')}</Text>
                </View>
                <View className='m-field'>
                  <Text className='m-field-key'>{translate('last_observed')}</Text>
                  <Text>{displayTime(currentCluster.observed_at)}</Text>
                </View>
              </View>
            </View>
          </>
        )}
      </>
    )
  }
  function resourceRow(item: ResourceOverview) {
    const timeline = rowView === 'timeline'
    const topo = (page === 'topology' || tab === 'topology') && !!item.owner_name
    const delivery = ['release', 'helm', 'gitops'].includes(page)
    const status = resourceStatus(rowView, item)
    const title = (
      <View className='m-grow'>
        <View className='m-between'>
          <Text className='m-name'>{item.name}</Text>
          {badge(status)}
        </View>
        <Text className='m-meta'>
          {[item.cluster_name, item.namespace, item.kind].filter(Boolean).join(' / ')}
        </Text>
      </View>
    )
    return (
      <View
        key={item.id}
        className={timeline ? 'm-event' : 'm-item'}
        onClick={() => (isDetail && tab === 'logs' ? void readLog(item.id) : openResource(item, rowView))}
      >
        {timeline && (
          <View className='m-between m-when'>
            <Text>{displayTime(item.observed_at)}</Text>
            {go}
          </View>
        )}
        {topo ? (
          <>
            <View className='m-tree-owner'>
              <Text className='m-muted'>{item.owner_kind}　</Text>
              <Text className='m-bold'>{item.owner_name}</Text>
            </View>
            <View className='m-tree-child'>
              {icon('branch')}
              {title}
            </View>
          </>
        ) : (
          title
        )}
        {page === 'nodes' && (
          <>
            <UsageBars cpu={item.cpu_usage_percent} memory={item.memory_usage_percent} />
            <View className='m-between m-small'>
              <Text
                className={
                  item.node_ready === 'false'
                    ? 'm-danger'
                    : item.node_ready === 'true'
                      ? 'm-accent'
                      : 'm-muted'
                }
              >
                {item.node_ready === 'true' ? 'Ready' : item.node_ready === 'false' ? 'NotReady' : '—'} ·{' '}
                {item.node_schedulable
                  ? translate(item.node_schedulable === 'true' ? 'schedulable' : 'unschedulable')
                  : '—'}
              </Text>
              <Text>
                {translate('node_pod_capacity')}　{item.node_pod_count || '—'} /{' '}
                {item.node_pod_capacity || '—'}
              </Text>
            </View>
          </>
        )}
        {delivery && (
          <View className='m-between m-message'>
            <Text>{[deliveryLabel(item, translate), item.phase].filter(Boolean).join(' · ')}</Text>
            {item.revision && (
              <Text className='m-muted'>
                {translate('revision')} {item.revision}
              </Text>
            )}
          </View>
        )}
        {(item.chart_name || item.app_version) && (
          <Text className='m-meta'>
            {[
              item.chart_name && 'Chart ' + item.chart_name + ' ' + item.chart_version,
              item.app_version && translate('app_version') + ' ' + item.app_version,
            ]
              .filter(Boolean)
              .join(' · ')}
          </Text>
        )}
        {item.desired_replicas && (
          <View className='m-between m-message'>
            <View>
              {translate('replicas')}　
              <Text
                className={
                  Number(item.ready_replicas) < Number(item.desired_replicas) ? 'm-bold m-warn' : 'm-bold'
                }
              >
                {item.ready_replicas || '—'} / {item.desired_replicas}
              </Text>
            </View>
            <View>
              {translate('restarts')}　<Text className='m-bold'>{item.restart_count || '—'}</Text>
            </View>
          </View>
        )}
        {item.reason && (
          <Text className='m-meta'>
            {item.reason}
            {item.event_count ? ' · ' + msg('event_times', { count: item.event_count }) : ''}
          </Text>
        )}
        {item.message && <Text className='m-message'>{item.message}</Text>}
        {timeline && item.changed_fields && <Text className='m-meta'>{item.changed_fields}</Text>}
        {!timeline && (
          <View className='m-between m-last'>
            <Text>
              {displayTime(item.observed_at)}
              {item.revision && !delivery ? ' · ' + translate('revision') + ' ' + item.revision : ''}
            </Text>
            {page === 'alerts' ? (
              <Text className={alertKey(item.status) === 'firing' ? 'm-warn' : 'm-accent'}>
                {translate(alertKey(item.status))}
              </Text>
            ) : rowView === 'issues' ? (
              <Text>{translate(issueLifecycleKey(item.lifecycle_status))}</Text>
            ) : tab === 'logs' ? (
              icon('log', 'm-chev')
            ) : (
              icon('next', 'm-chev')
            )}
          </View>
        )}
      </View>
    )
  }
  function listBody() {
    return (
      <>
        {rows.map(resourceRow)}
        {!loading && rows.length < total && (
          <View className='m-more' onClick={() => void load(false)}>
            {t(labelKey('more_count'), { count: rows.length, total })}
          </View>
        )}
      </>
    )
  }
  function logs() {
    const pod = rows.find((item) => item.id === logPod)
    return (
      <>
        <View className='m-log-control'>
          <View className='m-between'>
            {pod && (
              <View
                className='m-link m-grow'
                onClick={() =>
                  choose(
                    'choose_pod',
                    rows.map((item) => item.name),
                    rows.indexOf(pod),
                    (i) => void readLog(rows[i].id),
                  )
                }
              >
                <Text className='m-clip'>{pod.name}</Text>
                {icon('expand', 'm-chev')}
              </View>
            )}
            <View
              className='m-link'
              onClick={() =>
                logContainers.length &&
                choose(
                  'choose_container',
                  logContainers,
                  logContainers.indexOf(logContainer),
                  (i) => void readLog(logPod, logContainers[i], logPrevious),
                )
              }
            >
              {logContainer || '—'}
              {icon('expand', 'm-chev')}
            </View>
          </View>
          <View className='m-seg m-wide'>
            {['current_logs', 'previous_logs'].map((key, i) => (
              <View
                key={key}
                className={`m-row m-seg-option ${Boolean(i) === logPrevious ? 'm-active' : ''}`}
                onClick={() => void readLog(logPod, logContainer, Boolean(i))}
              >
                {translate(key)}
              </View>
            ))}
          </View>
          {logTruncated && <View className='m-warn m-small m-log-warn'>{translate('logs_truncated')}</View>}
        </View>
        {failed ? (
          empty('failed')
        ) : reading ? (
          <View className='m-empty'>{translate('loading')}</View>
        ) : logText ? (
          <Text className='m-log' selectable>
            {logSegments(logText).map((v, i) => (
              <Text key={i} className={v.tone}>
                {v.value}
              </Text>
            ))}
          </Text>
        ) : (
          empty('no_logs')
        )}
        {!loading && rows.length < total && (
          <View className='m-more' onClick={() => void load(false)}>
            {t(labelKey('more_count'), { count: rows.length, total })}
          </View>
        )}
      </>
    )
  }

  function detailBody(item: ResourceOverview) {
    const status = resourceStatus(source, item)
    const heading = (
      <View className='m-heading'>
        <View className='m-between'>
          <Text className='m-title'>{item.name}</Text>
          {badge(status)}
        </View>
        <Text className='m-meta'>
          {[item.cluster_name, item.namespace, item.kind].filter(Boolean).join(' / ')}
        </Text>
        {page === 'alert' && item.message && <Text className='m-message'>{item.message}</Text>}
      </View>
    )
    const tabs = page === 'detail' || page === 'delivery'
    const relatedTarget = tabs ? 'alerts' : ['event', 'change', 'alert'].includes(page) ? 'resources' : ''
    const showRelated = tab === 'overview' && !!item.resource_uid && !!relatedTarget && canOpen(relatedTarget)
    const extra = extraTabs.includes(tab)
    const history =
      tab === 'version_history' || tab === 'sync_history' ? versionHistory(item.version_history) : []
    const drift = tab === 'drift' ? driftedResources(item.drifted_resources) : []
    return (
      <>
        {!tabs && <View className='m-card'>{heading}</View>}
        {page === 'alert' && (
          <View className='m-card'>
            {section('related')}
            <View className='m-fields'>
              <View className='m-field' onClick={() => open('cluster', { cluster_id: item.cluster_id })}>
                <Text className='m-field-key'>{translate('cluster')}</Text>
                <View className='m-row m-accent'>
                  {item.cluster_name}
                  {icon('forward', 'm-chev')}
                </View>
              </View>
              {item.resource_id && canOpen('detail') && (
                <View
                  className='m-field'
                  onClick={() =>
                    open('detail', {
                      id: item.resource_id,
                      view: 'resources',
                      tab: 'diagnostics',
                      cluster_id: item.cluster_id,
                      namespace: item.namespace,
                    })
                  }
                >
                  <Text className='m-field-key'>{translate('diagnostics')}</Text>
                  <View className='m-row m-accent'>
                    {item.resource_name}
                    {icon('forward', 'm-chev')}
                  </View>
                </View>
              )}
            </View>
          </View>
        )}
        <View className='m-card'>
          {tabs ? (
            <>
              {heading}
              <View className='m-row m-strip'>
                {rowTabs.map((key) => (
                  <View
                    key={key}
                    className={`m-row m-tab ${tab === key ? 'm-active' : ''}`}
                    onClick={() => selectTab(key)}
                  >
                    {translate(key)}
                  </View>
                ))}
                {page === 'detail' && (
                  <View
                    className={`m-row m-tab ${extra ? 'm-active' : ''}`}
                    onClick={() =>
                      choose('detail', extraTabs.map(translate), extraTabs.indexOf(tab), (i) =>
                        selectTab(extraTabs[i]),
                      )
                    }
                  >
                    {translate(extra ? 'tab_' + tab : 'more_tabs')}
                    {down}
                  </View>
                )}
              </View>
            </>
          ) : (
            section(page + '_info')
          )}
          {failed && !logActive ? (
            empty('failed')
          ) : loading && !rows.length ? (
            <View className='m-empty'>{translate('loading')}</View>
          ) : tab === 'overview' || tab === 'diagnostics' ? (
            <>
              {tab === 'diagnostics' && (item.message || item.reason) && (
                <View
                  className={`m-focus ${status === 'unhealthy' || status === 'degraded' ? status : 'info'}`}
                >
                  <Text className='m-bold'>{item.reason || translate('reason')}</Text>
                  {item.message && <Text className='m-focus-copy'>{item.message}</Text>}
                </View>
              )}
              <View className='m-fields'>
                {detailFields(item, page, source, tab, translate).map(([key, value]) => (
                  <View className='m-field' key={key}>
                    <Text className='m-field-key'>{translate(key)}</Text>
                    {key === 'severity' ? badge(status) : <Text className='m-value'>{value}</Text>}
                  </View>
                ))}
                {showRelated && (
                  <View className='m-field' onClick={() => open(relatedTarget, resourceScope(item))}>
                    <Text className='m-field-key'>{translate(tabs ? 'alerts' : 'related')}</Text>
                    <View className='m-link'>{translate('view_action')}{go}</View>
                  </View>
                )}
              </View>
            </>
          ) : tab === 'metrics' ? (
            <View className='m-pad'>
              <UsageBars cpu={item.cpu_usage_percent} memory={item.memory_usage_percent} />
              {trendKinds.includes(item.kind) && (
                <View className='m-trend'>
                  <TrendPanel
                    series={trend}
                    title={translate('metric_trend')}
                    hours={hours}
                    onTime={setHours}
                  />
                </View>
              )}
            </View>
          ) : tab === 'version_history' || tab === 'sync_history' ? (
            history.length ? (
              <View className='m-pad'>
                {history.map((record, i) => (
                  <View key={i} className='m-step'>
                    <View className='m-between'>
                      <Text className='m-name'>
                        {translate('revision')} {record.version}
                      </Text>
                      {badge(record.status, record.status)}
                    </View>
                    <Text className='m-meta'>{displayTime(record.created_at)}</Text>
                  </View>
                ))}
              </View>
            ) : (
              empty('empty')
            )
          ) : tab === 'drift' ? (
            drift.length ? (
              drift.map((record, i) => (
                <View className='m-item' key={i}>
                  <View className='m-between'>
                    <Text className='m-name'>{record.name}</Text>
                    {badge(record.status, record.status)}
                  </View>
                  <Text className='m-meta'>
                    {[record.namespace, record.kind].filter(Boolean).join(' · ')}
                  </Text>
                </View>
              ))
            ) : (
              empty(item.drifted_resources ? 'no_relations' : 'delivery_unobserved')
            )
          ) : logActive ? (
            logs()
          ) : rows.length ? (
            listBody()
          ) : (
            empty(tab === 'logs' ? 'no_logs' : relationshipTabs.includes(tab) ? 'no_relations' : 'empty')
          )}
        </View>
      </>
    )
  }

  function content() {
    if (isDetail && selected) return detailBody(selected)
    if (showPageState)
      return <PageState failed={queryFailed} layout={skeletonLayout} retry={refresh} />
    if (isCluster && (filtered.length || page === 'clusters'))
      return (
        <>
          {clusterBody()}
          {!filtered.length && (
            <View className='m-card'>{empty(keyword ? 'no_cluster_match' : 'empty')}</View>
          )}
        </>
      )
    return (
      <View className='m-card'>
        {rows.length
          ? listBody()
          : empty(search ? 'no_name_match' : page === 'monitoring' ? 'no_metric' : 'empty')}
      </View>
    )
  }

  return (
    <View className={`monitor-page theme-${theme.theme}`}>
      <KratosNavBar
        title={translate(page)}
        variant={page === 'home' || page === 'clusters' ? 'tab' : 'page'}
        action={{ label: translate('refresh'), icon: icons.refresh, display: 'both', onClick: manualRefresh }}
      />
      {hasFilters && (
        <View className='m-row m-filters'>
          <View
            className={`m-row m-filter ${clusterId ? 'm-accent' : ''}`}
            onClick={() =>
              choose(
                'cluster_count',
                [translate('all_clusters'), ...clusters.map((c) => c.name)],
                clusters.findIndex((c) => c.id === clusterId) + 1,
                (i) => {
                  const nextCluster = clusters[i - 1]?.id || ''
                  if (nextCluster !== clusterId) setResourceFilterUid('')
                  setClusterId(nextCluster)
                  setNamespace('')
                },
              )
            }
          >
            {!typed && icon('scope')}
            <Text className='m-clip'>{currentCluster?.name || translate('all_clusters')}</Text>
            {down}
          </View>
          {hasNamespace && (
            <View
              className={`m-row m-filter ${namespace ? 'm-accent' : ''}`}
              onClick={() =>
                choose(
                  'namespace',
                  [translate('all_namespaces'), ...namespaceOptions],
                  namespaceOptions.indexOf(namespace) + 1,
                  (i) => setNamespace(namespaceOptions[i - 1] || ''),
                )
              }
            >
              {!typed && icon('namespaces')}
              <Text className='m-clip'>{namespace || translate('all_namespaces')}</Text>
              {down}
            </View>
          )}
          {typed && (
            <View
              className={`m-row m-filter ${kind ? 'm-accent' : ''}`}
              onClick={() =>
                choose(
                  'resource_kind',
                  [translate('all_kinds'), ...kindOptions],
                  kindOptions.indexOf(kind) + 1,
                  (i) => setKind(kindOptions[i - 1] || ''),
                )
              }
            >
              <Text className='m-clip'>{kind || translate('all_kinds')}</Text>
              {down}
            </View>
          )}
        </View>
      )}
      <ScrollView className='m-scroll' scrollY={!sheet}>
        <View className='m-content'>
          {resourceFilterUid && (
            <View className='m-card m-alert-filters'>
              <View className='m-between'>
                <Text className='m-clip'>{translate('resource_uid')} · {resourceFilterUid}</Text>
                <View className='m-link' onClick={() => setResourceFilterUid('')}>{translate('clear_filter')}</View>
              </View>
            </View>
          )}
          {page === 'issues' && !isDetail && (
            <View className='m-card m-alert-filters'>
              <View className='m-seg m-wide'>
                {issueLifecycles.map((status) => (
                  <View
                    key={status}
                    className={`m-row m-seg-option ${issueLifecycle === status ? 'm-active' : ''}`}
                    onClick={() => setIssueLifecycle(status)}
                  >
                    {translate(issueLifecycleKey(status))}
                  </View>
                ))}
              </View>
            </View>
          )}
          {!showPageState && page === 'alerts' && (
            <View className='m-card m-between m-alert-counts'>
              <Text className='m-title'>{translate('active_alerts')}</Text>
              <View className='m-stats'>
                {[3, 2].map((level, i) => (
                  <View
                    className='m-stat'
                    key={level}
                    onClick={() => {
                      setAlertView('active_alerts')
                      setAlertSeverity(
                        alertSeverity === level && alertView === 'active_alerts' ? undefined : level,
                      )
                    }}
                  >
                    <Text className={i ? 'm-number m-warn' : 'm-number m-danger'}>{alertCounts[i]}</Text>
                    <Text className='m-muted'>{translate(alertSeverities[level])}</Text>
                  </View>
                ))}
              </View>
            </View>
          )}
          {hasSearch && (
            <View className='m-card m-row m-search'>
              {icon('search')}
              <Input
                className='m-input m-grow'
                value={keyword}
                placeholder={translate(page === 'clusters' ? 'search_clusters' : 'search')}
                confirmType='search'
                onInput={(e) => setKeyword(e.detail.value)}
                onConfirm={() => void searchButton.current?.submit()}
              />
              {page !== 'clusters' && (
                <KratosSubmitButton ref={searchButton} className='m-link' onSubmit={searchRows}>
                  {translate('search_action')}
                </KratosSubmitButton>
              )}
            </View>
          )}
          {!showPageState && page === 'alerts' && (
            <View className='m-card m-alert-filters'>
              <View className='m-seg m-wide'>
                {alertViews.map((view) => (
                  <View
                    key={view}
                    className={`m-row m-seg-option ${alertView === view ? 'm-active' : ''}`}
                    onClick={() => setAlertView(view)}
                  >
                    {translate(view === 'alerts' ? 'all_alerts' : view)}
                  </View>
                ))}
              </View>
              <View
                className='m-between'
                onClick={() =>
                  choose('severity', alertSeverities.map(translate), alertSeverity || 0, (i) =>
                    setAlertSeverity(i || undefined),
                  )
                }
              >
                <Text className='m-muted'>{translate('severity')}</Text>
                <View className='m-link'>
                  {translate(alertSeverities[alertSeverity || 0])}
                  {icon('expand', 'm-chev')}
                </View>
              </View>
            </View>
          )}
          {!showPageState && page === 'release' && (
            <View className='m-row m-methods'>
              {['helm', 'gitops'].map((key) => (
                <View className='m-card m-between m-method' key={key} onClick={() => open(key)}>
                  <View className='m-row'>
                    {icon(key)}
                    {translate(key)}
                  </View>
                  {icon('arrow', 'm-chev')}
                </View>
              ))}
            </View>
          )}
          {content()}
        </View>
      </ScrollView>
      {toast && <View className='m-toast'>{toast}</View>}
      {sheet && <OptionSheet sheet={sheet} close={() => setSheet(undefined)} />}
    </View>
  )
}
