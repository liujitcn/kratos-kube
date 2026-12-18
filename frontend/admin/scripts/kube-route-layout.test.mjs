import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { pathToFileURL } from 'node:url';
import test from 'node:test';

const require = createRequire(new URL('../packages/modules/manager/package.json', import.meta.url));
const { parse } = require('vue/compiler-sfc');
const src = new URL('../packages/modules/manager/src/', import.meta.url);

/** 读取路由和业务组件的模板，检查弹层在实际页面中的位置。 */
function templateRoots(file, base = src) {
  const { descriptor, errors } = parse(readFileSync(new URL(file, base), 'utf8'));
  assert.deepEqual(errors, []);
  return descriptor.template.ast.children.filter(node => node.tag);
}

function containsTag(nodes, tag) {
  return nodes.some(node => node.tag === tag || containsTag(node.children ?? [], tag));
}

// 管理端路由使用 out-in 过渡，页面根节点必须能够触发离场事件。
test('集群列表和接入配置抽屉位于同一个页面根元素内', () => {
  const roots = templateRoots('views/clusters/projects.vue');
  assert.equal(roots.length, 1);
  assert.equal(roots[0].tag, 'div');
});

test('资源指标只保留时段选择，图表和空状态位于工具栏下方', () => {
  const [section] = templateRoots('components/monitoring/MetricTrend.vue');
  const [toolbar, charts, empty] = section.children.filter(node => node.tag);
  assert.deepEqual(toolbar.children.filter(node => node.tag).map(node => node.tag), ['el-radio-group']);
  assert.ok(charts.children.some(node => node.props?.some(prop => prop.name === 'for')));
  assert.equal(empty.tag, 'el-empty');
});

test('指标趋势和集群状态使用两个独立的三级页面', () => {
  const metricRoots = templateRoots('views/monitor/index.vue');
  const statusRoots = templateRoots('views/monitor/status/index.vue');
  assert.equal(metricRoots.length, 1);
  assert.equal(statusRoots.length, 1);
  assert.equal(metricRoots[0].tag, 'div');
  assert.ok(containsTag(metricRoots, 'MetricTrend'));
  assert.ok(!containsTag(metricRoots, 'KubeTable'));
  assert.equal(statusRoots[0].tag, 'KubeTable');
});

test('管理端各详情入口使用侧边抽屉，应用表单保留对话框', () => {
  const drawers = {
    'components/resources/KubeTable.vue': ['detailVisible'],
    'components/monitoring/OverviewFeed.vue': ['showAll', 'showDetail'],
    'components/applications/ApplicationManagement.vue': ['detailVisible', 'previewVisible', 'yamlVisible', 'compareVisible', 'historyVisible'],
    'components/applications/ApplicationReleaseDialog.vue': ['visible'],
    'components/resources/ManifestCreate.vue': ['visible'],
    'views/capacity/index.vue': ['recommendationsVisible'],
    'views/compare/index.vue': ['resultVisible'],
    'views/clusters/projects.vue': ['visible'],
    'views/topology/index.vue': ['visible']
  };
  for (const [file, models] of Object.entries(drawers)) {
    const elements = templateRoots(file).flatMap(root => [root, ...root.children]);
    const overlays = new Map(elements.filter(node => node.tag).map(node => [
      node.props.find(prop => prop.name === 'model')?.exp?.content, node
    ]));
    for (const model of models) {
      const drawer = overlays.get(model);
      assert.equal(drawer?.tag, 'ProDrawer', `${file} ${model}`);
      for (const name of ['append-to-body', 'destroy-on-close', 'size']) {
        assert.ok(drawer.props.some(prop => (prop.arg?.content ?? prop.name) === name), `${file} ${model} ${name}`);
      }
    }
    if (file.endsWith('ApplicationManagement.vue')) assert.equal(overlays.get('formVisible')?.tag, 'el-dialog');
  }
});

test('系统模块详情、预览和日志使用抽屉，共用编辑器只在查看模式切换', () => {
  const system = pathToFileURL(require.resolve('@liujitcn/kratos-admin-system'));
  const core = pathToFileURL(require.resolve('@liujitcn/kratos-admin-core'));
  assert.equal(templateRoots('components/Dialog/ProDialog.vue', core)[0].tag, 'el-dialog');
  assert.equal(templateRoots('components/Dialog/ProDrawer.vue', core)[0].tag, 'el-drawer');
  for (const file of ['components/Mfa/MfaRecoveryCodesDialog', 'layouts/components/Header/components/InfoDialog', 'views/login/components/LoginForm']) {
    assert.ok(templateRoots(`${file}.vue`, core).some(node => node.tag === 'ProDrawer'), file);
  }
  const entries = [
    'components/log/LogTable', 'components/notification/Notification', 'components/ai/workspace/AutomationPanel', 'views/base/script/index', 'views/workflow/definition/script-select',
    'views/message/inbox/index', 'views/base/message/index', 'views/base/file/index', 'views/base/job/log',
    'views/base/script/log', 'views/base/tenant/index', 'views/tool/cache/index', 'views/tool/mqtt-message/index',
    'views/workflow/approval/index', 'views/workflow/definition/definition-view', 'views/ai/session/index',
    'views/ai/chat/workspace/AssistantNavigation', 'views/tool/code-gen/components/CodeGenProgressDialog'
  ];
  for (const file of entries) {
    const nodes = templateRoots(`${file}.vue`, system).flatMap(root => [root, ...root.children]);
    const count = ['components/ai/workspace/AutomationPanel', 'views/base/message/index', 'views/ai/session/index',
      'views/tool/code-gen/components/CodeGenProgressDialog'].includes(file) ? 2 : 1;
    assert.equal(nodes.filter(node => node.tag === 'ProDrawer').length, count, file);
    assert.ok(!nodes.some(node => node.tag === 'ProDialog'), file);
  }
  for (const file of ['views/ai/shortcut/shortcut-dialog', 'components/i18n/DynamicI18nEditor']) {
    const nodes = templateRoots(`${file}.vue`, system).flatMap(root => [root, ...root.children]);
    const container = nodes.find(node => node.tag === 'component');
    assert.equal(container.props.find(prop => prop.arg?.content === 'is').exp.content, 'viewOnly ? ProDrawer : ProDialog', file);
  }
});

test('运维总览只在抽屉中加载完整管理表格，摘要不渲染搜索卡片和工具栏', () => {
  for (const file of ['views/overview/index.vue', 'components/monitoring/OverviewFeed.vue']) {
    const pending = templateRoots(file);
    while (pending.length) {
      const node = pending.pop();
      if (!node.tag || node.tag === 'ProDrawer') continue;
      assert.ok(!['SearchForm', 'KubeTable', 'ProTable'].includes(node.tag), `${file}: ${node.tag}`);
      pending.push(...node.children);
    }
  }
});

test('路由级页面不在内容区重复渲染菜单或页面切换标签', () => {
  for (const file of [
    'views/clusters/index.vue',
    'views/clusters/resource-collection/index.vue',
    'views/alerts/index.vue',
    'views/releases/index.vue',
    'views/upgrade/index.vue',
    'views/insights/index.vue',
    'views/monitor/index.vue',
    'views/monitor/status/index.vue'
  ]) {
    const pending = templateRoots(file);
    while (pending.length) {
      const node = pending.pop();
      if (!node?.tag) continue;
      assert.ok(!['el-menu', 'el-sub-menu', 'el-menu-item', 'el-tabs', 'el-tab-pane'].includes(node.tag), `${file}: ${node.tag}`);
      pending.push(...node.children);
    }
  }
});

test('升级评估页面由 base_menu 子菜单切换，不保留内容区互跳按钮', () => {
  const source = readFileSync(new URL('views/upgrade/index.vue', src), 'utf8');
  assert.doesNotMatch(source, /assessment-header/);
  assert.doesNotMatch(source, /manager\.kube\.tab\.assessment_(task|item)/);
  assert.doesNotMatch(source, /router\.push\('\/manager\/upgrade'\)/);
});

test('容量页租户集群和容量状态各占一列，不用固定宽度填充搜索栅格', () => {
  const source = readFileSync(new URL('views/capacity/index.vue', src), 'utf8');
  assert.match(source, /prop: 'capacity_status'/);
  assert.match(source, /#capacity_status/);
  assert.match(source, /:search-col="\{ xs: 1, sm: 2, md: 3, lg: 3, xl: 3 \}"/);
  assert.match(source, /:show-operation="true"/);
  assert.doesNotMatch(source, /<ClusterScopeSelect[^\n]*style=/);
});

test('监控页租户集群筛选复用公共搜索表单，不单独限制控件宽度', () => {
  const source = readFileSync(new URL('views/monitor/index.vue', src), 'utf8');
  assert.match(source, /<SearchForm[\s\S]*:search-col="\{ xs: 1, sm: 2, md: 2, lg: 3, xl: 4 \}"/);
  assert.match(source, /<template #cluster><ClusterScopeSelect/);
  assert.match(source, /class="kube-monitor kube-search-page"/);
  assert.match(source, /:search="search" :reset="resetSearch" :show-operation="true"/);
  assert.match(source, /v-model="selectedClusterId"/);
  assert.doesNotMatch(source, /metric-toolbar/);
  assert.doesNotMatch(source, /style="width:/);
});
