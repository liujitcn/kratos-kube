import { defineKratosAppModule } from '@liujitcn/kratos-uni-app-core/module'
import { LOCALE_MESSAGES } from './locales/generated.mjs'

/** manager 业务模块，注册本地页面与语言资源。 */
export default defineKratosAppModule({
  // 底座依据运行时模块名校验语言键前缀，与 npm 包名无关。
  name: 'kube',
  pages: {
    'pages/kube/home/index': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
    'pages/kube/clusters/index': {
      style: { navigationStyle: 'custom', navigationBarTitleText: '' },
    },
    'pages/kube/cluster/index': {
      style: { navigationStyle: 'custom', navigationBarTitleText: '' },
    },
    'pages/kube/workloads/index': {
      style: { navigationStyle: 'custom', navigationBarTitleText: '' },
    },
    'pages/kube/detail/index': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
    'pages/kube/nodes/index': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
    'pages/kube/namespaces/index': {
      style: { navigationStyle: 'custom', navigationBarTitleText: '' },
    },
    'pages/kube/resources/index': {
      style: { navigationStyle: 'custom', navigationBarTitleText: '' },
    },
    'pages/kube/issues/index': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
    'pages/kube/monitoring/index': {
      style: { navigationStyle: 'custom', navigationBarTitleText: '' },
    },
    'pages/kube/capacity/index': {
      style: { navigationStyle: 'custom', navigationBarTitleText: '' },
    },
    'pages/kube/topology/index': {
      style: { navigationStyle: 'custom', navigationBarTitleText: '' },
    },
    'pages/kube/events/index': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
    'pages/kube/event/index': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
    'pages/kube/timeline/index': {
      style: { navigationStyle: 'custom', navigationBarTitleText: '' },
    },
    'pages/kube/change/index': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
    'pages/kube/alerts/index': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
    'pages/kube/alert/index': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
    'pages/kube/release/index': {
      style: { navigationStyle: 'custom', navigationBarTitleText: '' },
    },
    'pages/kube/helm/index': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
    'pages/kube/gitops/index': { style: { navigationStyle: 'custom', navigationBarTitleText: '' } },
    'pages/kube/delivery/index': {
      style: { navigationStyle: 'custom', navigationBarTitleText: '' },
    },
  },
  views: {
    HOME: 'pages/kube/home/index',
    KUBE_CLUSTERS: 'pages/kube/clusters/index',
    KUBE_CLUSTER: 'pages/kube/cluster/index',
    KUBE_WORKLOADS: 'pages/kube/workloads/index',
    KUBE_DETAIL: 'pages/kube/detail/index',
    KUBE_NODES: 'pages/kube/nodes/index',
    KUBE_NAMESPACES: 'pages/kube/namespaces/index',
    KUBE_RESOURCES: 'pages/kube/resources/index',
    KUBE_ISSUES: 'pages/kube/issues/index',
    KUBE_MONITORING: 'pages/kube/monitoring/index',
    KUBE_CAPACITY: 'pages/kube/capacity/index',
    KUBE_TOPOLOGY: 'pages/kube/topology/index',
    KUBE_EVENTS: 'pages/kube/events/index',
    KUBE_EVENT: 'pages/kube/event/index',
    KUBE_TIMELINE: 'pages/kube/timeline/index',
    KUBE_CHANGE: 'pages/kube/change/index',
    KUBE_ALERTS: 'pages/kube/alerts/index',
    KUBE_ALERT: 'pages/kube/alert/index',
    KUBE_RELEASE: 'pages/kube/release/index',
    KUBE_HELM: 'pages/kube/helm/index',
    KUBE_GITOPS: 'pages/kube/gitops/index',
    KUBE_DELIVERY: 'pages/kube/delivery/index',
  },
  icons: {
    KUBE_CLUSTER_DEFAULT: 'static/tabs/cluster_default.png',
    KUBE_CLUSTER_SELECTED: 'static/tabs/cluster_selected.png',
  },
  messages: LOCALE_MESSAGES,
})
