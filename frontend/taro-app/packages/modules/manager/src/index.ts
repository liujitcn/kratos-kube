import { defineKratosTaroModule } from '@liujitcn/kratos-taro-app-core'
import { managerPages } from './pages'
import { LOCALE_MESSAGES } from './locales/generated'

/** manager 业务模块。 */
export const managerModule = defineKratosTaroModule({
  // 底座依据运行时模块名校验语言键前缀，与 npm 包名无关。
  name: 'kube',
  pages: managerPages,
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
