import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { registerHooks } from 'node:module'
import { after, test } from 'node:test'
import { runInNewContext } from 'node:vm'
import ts from 'typescript'

const httpMock =
  'data:text/javascript,' +
  encodeURIComponent(`
  export const calls = []
  export const responses = new Map()
  export async function http(request) {
    calls.push(request)
    if (!responses.has(request.url)) throw new Error('unexpected request: ' + request.url)
    return responses.get(request.url)
  }
`)

const hooks = registerHooks({
  resolve(specifier, context, nextResolve) {
    if (specifier === '@liujitcn/kratos-uni-app-core') {
      return {
        url: "data:text/javascript,export const getCurrentLocale = () => 'zh-CN'",
        shortCircuit: true,
      }
    }
    if (specifier === '@liujitcn/kratos-uni-app-core/utils/http') {
      return { url: httpMock, shortCircuit: true }
    }
    if (context.parentURL?.includes('/src/api/') && specifier.startsWith('./')) {
      return nextResolve(specifier + '.ts', context)
    }
    if (
      specifier === './monitor' ||
      specifier === '../monitor' ||
      specifier === '../presentation'
    ) {
      return nextResolve(specifier + '.ts', context)
    }
    return nextResolve(specifier, context)
  },
})
after(() => hooks.deregister())

const root = new URL('../packages/modules/manager/src/', import.meta.url)
const {
  viewKey,
  detailView,
  detailSource,
  isDetailPage,
  resourceScope,
  resourceTabs,
  query,
  width,
} = await import(new URL('views/monitor.ts', root))
const {
  clusterDetailFields,
  detailFields,
  homeStats,
  logSegments,
  monitorSkeletonLayout,
  trendGroups,
} = await import(new URL('views/presentation.ts', root))
const { metricChart } = await import(new URL('views/components/chart.ts', root))

test('全部监控入口与模块视图键一致，详情保留九个页签', () => {
  const manifest = readFileSync(new URL('index.mjs', root), 'utf8')
  const entries = [...manifest.matchAll(/(\w+): 'pages\/kube\/(\w+)\/index'/g)]
  assert.equal(entries.length, 22)
  for (const [, key, page] of entries) assert.equal(viewKey(page), key)
  assert.deepEqual(['alerts', 'events', 'timeline', 'helm', 'gitops', 'issues'].map(detailView), [
    'alert',
    'event',
    'change',
    'delivery',
    'delivery',
    'issues',
  ])
  assert.deepEqual(resourceTabs, [
    'overview',
    'pods',
    'metrics',
    'logs',
    'events',
    'topology',
    'related',
    'timeline',
    'diagnostics',
  ])
  const params = query('resources', 'east', 'trade', 'Pod', 'api', 2, '', 'owner')
  assert.deepEqual(
    [
      params.cluster_id,
      params.namespace,
      params.kind,
      params.keyword,
      params.page_num,
      params.page_size,
      params.related_uid,
    ],
    ['east', 'trade', 'Pod', 'api', 2, 20, 'owner'],
  )
})

test('主要监控入口使用对应的骨架布局，其余页面保留现有加载状态', () => {
  assert.equal(monitorSkeletonLayout('home'), 'home')
  assert.equal(monitorSkeletonLayout('monitoring'), 'metrics')
  for (const page of ['clusters', 'cluster', 'capacity']) {
    assert.equal(monitorSkeletonLayout(page), 'cluster')
  }
  for (const page of ['workloads', 'resources', 'alerts']) {
    assert.equal(monitorSkeletonLayout(page), 'list')
  }
  for (const page of ['nodes', 'namespaces', 'issues', 'events', 'timeline', 'release', 'detail']) {
    assert.equal(monitorSkeletonLayout(page), undefined)
  }
})

test('异常项使用原菜单承载列表和详情，保留真实生命周期和严重级别', () => {
  assert.equal(viewKey(detailView('issues')), 'ISSUES')
  assert.equal(isDetailPage('issues', ''), false)
  assert.equal(isDetailPage('issues', 'issue-1'), true)
  assert.equal(detailSource('issues', ''), 'issues')
  assert.equal(detailSource('issues', 'alerts'), 'issues')
  assert.equal(detailSource('detail', 'issues'), 'resources')
  assert.equal(detailSource('event', ''), 'events')
  assert.equal(detailSource('change', ''), 'timeline')
  assert.equal(detailSource('alert', 'history_alerts'), 'history_alerts')
  assert.equal(detailSource('delivery', 'gitops'), 'gitops')
  const fields = Object.fromEntries(
    detailFields(
      { lifecycle_status: 'recovered', severity: 3, message: 'summary' },
      'issues',
      'issues',
      'overview',
      String,
    ),
  )
  assert.equal(fields.status, 'issue_recovered')
  assert.equal(fields.severity, 'critical')
  assert.equal(fields.message, 'summary')
})

test('移动端调用正确传递集群、资源 UID、类型、生命周期和分页', async () => {
  const { monitorService } = await import(new URL('api/monitor.ts', root))
  const { calls, responses } = await import(httpMock)
  const suffix = (route) => '/v1/app/manager/' + route
  const scope = resourceScope({ cluster_id: '7', namespace: 'trade', resource_uid: 'pod-uid' })
  const cluster = {
    code: 'east',
    namespace_count: 0,
    collection_synced_count: 2,
    collection_total_count: 5,
  }
  responses.set(suffix('clusters'), { clusters: [cluster] })
  const { clusters } = await monitorService.ListCluster({ cluster_id: scope.cluster_id })
  assert.deepEqual(calls.pop().data, { cluster_id: '7' })
  assert.deepEqual(Object.fromEntries(clusterDetailFields(clusters[0])), {
    cluster_code: 'east',
    namespace_count: '0',
    collection_sync: '2 / 5',
  })

  const item = {
    ...scope,
    id: '902',
    name: 'api',
    kind: 'Pod',
    health_status: 3,
    api_group: 'apps',
  }
  const alert = { ...item, severity: 3, status: 2, resource_id: '902' }
  const issue = { ...item, severity: 2, lifecycle_status: 'recovered', summary: 'restarted' }
  for (const [view, collection, detail, row] of [
    [
      'resources',
      'resources',
      'resource',
      { ...item, owner_uid: 'owner-uid', cpu_capacity_millicores: '0', memory_capacity_bytes: '0' },
    ],
    ['events', 'events', 'event', { ...item, event_count: 2 }],
    ['timeline', 'changes', 'change', { ...item, changed_fields: 'phase' }],
    ['history_alerts', 'alerts', 'alert', alert],
    ['issues', 'issues', 'issue', issue],
  ]) {
    responses.set(suffix(collection), { [collection]: [row], total: 21 })
    const filter = {
      ...query(view, scope.cluster_id, scope.namespace, row.kind, 'api', 2, scope.resource_uid),
    }
    if (view === 'issues') filter.lifecycle_status = 'recovered'
    const result = await monitorService.ListResource(filter)
    assert.equal(result.total, 21)
    assert.equal(result.resources[0].id, row.id)
    const list = calls.pop()
    assert.equal(list.url, suffix(collection))
    assert.equal(list.method, 'GET')
    assert.equal(list.data.cluster_id, '7')
    assert.equal(list.data.namespace, 'trade')
    assert.equal(list.data.kind, 'Pod')
    assert.equal(list.data.keyword, 'api')
    assert.equal(list.data.page_num, 2)
    assert.equal(list.data.page_size, 20)
    if (view === 'issues') {
      assert.equal(list.data.lifecycle_status, 'recovered')
      assert.equal(result.resources[0].lifecycle_status, 'recovered')
      assert.equal(result.resources[0].severity, 2)
    } else {
      assert.equal(list.data.resource_uid, 'pod-uid')
      assert.equal(list.data.lifecycle_status, undefined)
    }
    const route = detail + '/' + row.id
    responses.set(suffix(route), view === 'issues' ? row : { [detail]: row })
    const response = await monitorService.GetResource({ id: row.id, view })
    const get = calls.pop()
    assert.equal(get.url, suffix(route))
    assert.equal(get.method, 'GET')
    if (view === 'resources' || view === 'history_alerts') assert.deepEqual(get.data, { view })
    assert.equal(response.resource.id, row.id)
    const fields = Object.fromEntries(
      detailFields(response.resource, detailView(view), view, 'overview', String),
    )
    if (view !== 'issues') assert.equal(fields.resource_uid, 'pod-uid')
    if (view === 'resources') {
      assert.equal(fields.owner_uid, 'owner-uid')
      assert.equal(fields.cpu_capacity, '0')
      assert.equal(fields.memory_capacity, '0')
    }
    if (view === 'timeline') assert.equal(fields.health_status, 'degraded')
    if (view === 'history_alerts') {
      assert.equal(fields.api_group, 'apps')
      assert.equal(response.resource.resource_id, '902')
    }
  }
  const count = {
    ...query(
      'active_alerts',
      scope.cluster_id,
      scope.namespace,
      'Pod',
      'api',
      1,
      scope.resource_uid,
    ),
    page_size: 1,
    severity: 3,
  }
  await monitorService.ListResource(count)
  const data = calls.pop().data
  assert.equal(data.resource_uid, 'pod-uid')
  assert.equal(data.severity, 3)
  assert.equal(data.view, 'active_alerts')
  assert.equal(data.page_size, 1)

  const metrics = { cluster_id: '7', hours: 6, resource_id: '902' }
  const trend = {
    series: [{ cluster_id: '7', metric: 'cpu', points: [{ time: '10:00', value: 0 }] }],
  }
  responses.set(suffix('metrics/trend'), trend)
  assert.deepEqual(await monitorService.GetMetricTrend(metrics), trend)
  assert.deepEqual(calls.pop(), { url: suffix('metrics/trend'), method: 'GET', data: metrics })

  const log = { containers: ['nginx'], container: 'nginx', text: 'started', truncated: false }
  responses.set(suffix('pod/902/logs'), log)
  assert.deepEqual(
    await monitorService.ReadPodLog({ id: '902', container: 'nginx', previous: true }),
    log,
  )
  assert.deepEqual(calls.pop(), {
    url: suffix('pod/902/logs'),
    method: 'GET',
    data: { container: 'nginx', previous: true },
  })
})

test('集群计数使用实际范围，指标保留超额值与缺测区别', () => {
  const clusters = [
    { node_count: '12', pod_count: '186', active_alert_count: '2' },
    { node_count: '8', pod_count: '92', active_alert_count: '0' },
  ]
  assert.deepEqual(
    homeStats(clusters).map((item) => item.value),
    [2, 20, 278, 2],
  )
  const points = [
    { time: '2026-12-29T08:30:00', value: 0 },
    { time: '2026-12-29T09:30:00', value: 121.5 },
  ]
  const cpu = { cluster_id: 'east', metric: 'cpu', points }
  const groups = trendGroups([cpu, { ...cpu, cluster_id: 'west' }, { ...cpu, metric: 'memory' }])
  assert.deepEqual(
    groups.map((rows) => rows.length),
    [2, 1],
  )
  const chart = metricChart(cpu, false)
  assert.deepEqual(chart.levels, [140, 70, 0])
  assert.deepEqual(chart.ticks, ['08:30', '08:45', '09:00', '09:15', '09:30'])
  assert.equal(chart.latest, '121.5%')
  assert.equal(width('121.5'), '100%')
  assert.equal(metricChart({ ...cpu, points: [] }, true).latest, '—')
  assert.equal(metricChart({ ...cpu, points: points.slice(0, 1) }, true).latest, '0.0%')
})

test('详情保留零值、节点和伸缩字段，诊断单独展示原因和内容，日志保留原文', () => {
  const item = {
    name: 'worker',
    kind: 'Node',
    api_group: '',
    node_ready: 'false',
    node_pod_count: '0',
    node_pod_capacity: '110',
    restart_count: '0',
    hpa_min_replicas: '0',
    job_failed: '0',
    cron_schedule: '0 1 * * *',
    reason: 'NotReady',
    message: 'offline',
  }
  const fields = (tab) =>
    Object.fromEntries(detailFields(item, 'detail', 'resources', tab, (key) => key))
  const overview = fields('overview')
  assert.equal(overview.ready, 'not_ready')
  assert.equal(overview.node_pod_capacity, '0 / 110')
  assert.equal(overview.restarts, '0')
  assert.equal(overview.hpa_min_replicas, '0')
  assert.equal(overview.job_failed, '0')
  assert.equal(overview.cron_schedule, '0 1 * * *')
  assert.equal(overview.reason, item.reason)
  assert.equal(fields('diagnostics').message, undefined)
  const line = '14:32:16 INFO  started\n14:32:17 WARN waiting\r\nERROR <tag> ⚠\n'
  const parts = logSegments(line)
  assert.equal(parts.map((part) => part.value).join(''), line)
  assert.deepEqual(parts.map((part) => part.tone).filter(Boolean), [
    'm-log-time',
    'm-log-info',
    'm-log-time',
    'm-log-warning',
    'm-log-error',
  ])
})

/** 运行监控页脚本并模拟查询，保持加载顺序和失效判断与页面一致。 */
function monitorPage(page, monitorService) {
  const source = readFileSync(new URL('views/components/MonitorPage.uvue', root), 'utf8')
  const script = source.slice(
    source.indexOf('const props = defineProps'),
    source.indexOf('</script>'),
  )
  const code = ts.transpileModule(script, {
    compilerOptions: { target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.CommonJS },
  }).outputText
  return runInNewContext(
    code +
      '\n;({ load, readLog, rows, clusterId, namespaceOptions, recordId, selected, logText, showPageState, failed })',
    {
      defineProps: () => ({ page }),
      ref: (value) => ({ value }),
      computed: (get) => ({
        get value() {
          return get()
        },
      }),
      useThemeStore: () => ({}),
      useAppNavigation: () => ({}),
      usePageToast: () => ({ showToast: (message) => message }),
      getSessionVersion: () => 1,
      onLoad: () => undefined,
      onShow: () => undefined,
      query,
      monitorService,
      monitorSkeletonLayout,
      isDetailPage,
      resourceTabs,
      listTabs: [],
    },
  )
}

test('命名空间翻页合并同名项，节点列表不发起命名空间请求', async () => {
  const pages = []
  const service = {
    ListCluster: async () => ({ clusters: [] }),
    async ListResource(request) {
      if (request.view !== 'namespaces') return { resources: [] }
      pages.push(request.page_num)
      const names =
        request.page_num === 1 ? Array.from({ length: 100 }, (_, i) => String(i)) : ['1', '100']
      return { resources: names.map((name) => ({ name })), total: 102 }
    },
  }
  const workloads = monitorPage('workloads', service)
  await workloads.load()
  await monitorPage('nodes', service).load()
  assert.deepEqual(pages, [1, 2])
  assert.equal(workloads.namespaceOptions.value.length, 101)
  assert.equal(workloads.namespaceOptions.value.at(-1), '100')
})

test('撤权后清空列表，迟到的日志不能恢复已失权的详情', async () => {
  const delayed = Promise.withResolvers()
  const service = {
    ListCluster: async () => ({ clusters: [{ id: '7' }] }),
    ListResource: async () => ({ resources: [{ name: 'test' }], total: 1 }),
    GetResource: async () => ({ resource: { id: '42', cluster_id: '7' } }),
    ReadPodLog: () => delayed.promise,
  }
  const list = monitorPage('workloads', service)
  list.clusterId.value = '7'
  await list.load()
  assert.equal(list.rows.value.length, 1)
  const detail = monitorPage('detail', service)
  detail.recordId.value = '42'
  await detail.load()
  assert.equal(detail.selected.value.id, '42')
  const log = detail.readLog('42')
  service.GetResource = async () => {
    throw { statusCode: 403 }
  }
  await detail.load()
  delayed.resolve({ text: 'old', containers: [] })
  await log
  assert.equal(detail.selected.value, undefined)
  assert.equal(detail.logText.value, '')
  assert.equal(detail.showPageState.value, true)
  service.ListCluster = async () => ({ clusters: [] })
  await list.load()
  assert.equal(list.rows.value.length, 0)
  assert.equal(list.failed.value, true)
  assert.equal(list.showPageState.value, true)
})
