export default defineAppConfig(process.env.TARO_ENV === 'weapp' ? {
  "pages": [
    "pages/bootstrap/index",
    "pages/index/index",
    "pages/login/login",
    "pages/login/protocal",
    "pages/login/recovery",
    "pages/status/index",
    "pages/webview/webview",
    "pages/my/my",
    "pages/kube/alert/index",
    "pages/kube/alerts/index",
    "pages/kube/capacity/index",
    "pages/kube/change/index",
    "pages/kube/cluster/index",
    "pages/kube/clusters/index",
    "pages/kube/delivery/index",
    "pages/kube/detail/index",
    "pages/kube/event/index",
    "pages/kube/events/index",
    "pages/kube/gitops/index",
    "pages/kube/helm/index",
    "pages/kube/home/index",
    "pages/kube/issues/index",
    "pages/kube/monitoring/index",
    "pages/kube/namespaces/index",
    "pages/kube/nodes/index",
    "pages/kube/release/index",
    "pages/kube/resources/index",
    "pages/kube/timeline/index",
    "pages/kube/topology/index",
    "pages/kube/workloads/index"
  ],
  "animation": false,
  "darkmode": true,
  "themeLocation": "theme.json",
  "window": {
    "backgroundTextStyle": "light",
    "navigationBarBackgroundColor": "#f8f8f8",
    "navigationBarTitleText": "",
    "navigationBarTextStyle": "black",
    "backgroundColor": "#f8f8f8"
  },
  "subpackages": [
    {
      "root": "pagesMember",
      "pages": [
        "message/detail",
        "message/index",
        "password/password",
        "profile/profile",
        "settings/settings"
      ]
    }
  ]
} : {
  "pages": [
    "pages/bootstrap/index",
    "pages/index/index",
    "pages/login/login",
    "pages/login/protocal",
    "pages/login/recovery",
    "pages/status/index",
    "pages/webview/webview",
    "pages/my/my",
    "pages/kube/alert/index",
    "pages/kube/alerts/index",
    "pages/kube/capacity/index",
    "pages/kube/change/index",
    "pages/kube/cluster/index",
    "pages/kube/clusters/index",
    "pages/kube/delivery/index",
    "pages/kube/detail/index",
    "pages/kube/event/index",
    "pages/kube/events/index",
    "pages/kube/gitops/index",
    "pages/kube/helm/index",
    "pages/kube/home/index",
    "pages/kube/issues/index",
    "pages/kube/monitoring/index",
    "pages/kube/namespaces/index",
    "pages/kube/nodes/index",
    "pages/kube/release/index",
    "pages/kube/resources/index",
    "pages/kube/timeline/index",
    "pages/kube/topology/index",
    "pages/kube/workloads/index"
  ],
  "animation": false,
  "darkmode": true,
  "themeLocation": "theme.json",
  "window": {
    "backgroundTextStyle": "light",
    "navigationBarBackgroundColor": "#f8f8f8",
    "navigationBarTitleText": "",
    "navigationBarTextStyle": "black",
    "backgroundColor": "#f8f8f8"
  },
  "subpackages": [
    {
      "root": "pagesMember",
      "pages": [
        "ai/index",
        "message/detail",
        "message/index",
        "password/password",
        "profile/profile",
        "settings/settings"
      ]
    }
  ]
})
