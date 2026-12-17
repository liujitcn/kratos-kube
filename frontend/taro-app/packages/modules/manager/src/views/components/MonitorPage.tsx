import { Input, Picker, ScrollView, Text, View } from "@tarojs/components";
import { useDidShow, useRouter } from "@tarojs/taro";
import { useEffect, useRef, useState } from "react";
import {
  KratosEmpty,
  KratosNavBar,
  navigateAppView,
  useI18n,
  useThemeStore,
} from "@liujitcn/kratos-taro-app-core";
import { monitorService } from "../../api/monitor";
import type { ClusterOverview } from "../../rpc/manager/app/v1/cluster_info";
import type { MonitorOverview as ResourceOverview } from "../../api/monitor";
import type { MetricTrend } from "../../rpc/manager/app/v1/metrics";
import {
  alertKey,
  connectionKey,
  deliveryMethod,
  driftedResources,
  detailView,
  detailViews,
  gib,
  healthKey,
  labelKey,
  percent,
  query,
  homeViews,
  quickViews,
  listTabs,
  relationshipTabs,
  resourceStatus,
  resourceTabs,
  versionHistory,
  viewKey,
  width,
} from "../monitor";
import "./monitor.scss";
import LineChart from "./LineChart";

/** 移动端监控页面。 */
export default function MonitorPage({ page }: { page: string }) {
  const { params } = useRouter();
  const { t } = useI18n();
  const theme = useThemeStore();
  const translate = (key: string) => t(labelKey(key));
  const [clusters, setClusters] = useState<ClusterOverview[]>([]);
  const [rows, setRows] = useState<ResourceOverview[]>([]);
  const [recentChanges, setRecentChanges] = useState<ResourceOverview[]>([]);
  const [recentAlerts, setRecentAlerts] = useState<ResourceOverview[]>([]);
  const [selected, setSelected] = useState<ResourceOverview>();
  const [trend, setTrend] = useState<MetricTrend[]>([]);
  const [hours, setHours] = useState(1);
  const [logText, setLogText] = useState("");
  const [logPod, setLogPod] = useState("");
  const [logContainers, setLogContainers] = useState<string[]>([]);
  const [logContainer, setLogContainer] = useState("");
  const [logPrevious, setLogPrevious] = useState(false);
  const [logTruncated, setLogTruncated] = useState(false);
  const logGeneration = useRef(0);
  const [clusterId, setClusterId] = useState(params.cluster_id || "");
  const [namespace, setNamespace] = useState(params.namespace || "");
  const [kind, setKind] = useState("");
  const [keyword, setKeyword] = useState("");
  const [search, setSearch] = useState("");
  const [alertView, setAlertView] = useState("active_alerts");
  const [alertSeverity, setAlertSeverity] = useState<number | undefined>();
  const [alertCounts, setAlertCounts] = useState([0, 0]);
  const alertViews = ["active_alerts", "history_alerts", "alerts"];
  const alertSeverities = ["all", "info", "warning", "critical"];
  const [tab, setTab] = useState(params.tab || "overview");
  const [namespaceOptions, setNamespaceOptions] = useState<string[]>([]);
  const [total, setTotal] = useState(0);
  const [pageNum, setPageNum] = useState(1);
  const [loading, setLoading] = useState(false);
  const [failed, setFailed] = useState(false);
  const generation = useRef(0);
  const source = params.view || "resources";
  const isDetail = detailViews.includes(page);
  const isCluster = [
    "home",
    "clusters",
    "cluster",
    "monitoring",
    "capacity",
  ].includes(page);
  const scoped = clusters.filter((item) => !clusterId || item.id === clusterId);
  const currentCluster = clusters.find((item) => item.id === clusterId);
  const kindOptions = [
    "Deployment",
    "StatefulSet",
    "DaemonSet",
    "Job",
    "CronJob",
    "Pod",
    "Service",
    "Ingress",
    "PersistentVolumeClaim",
    "ConfigMap",
    "Secret",
    "CustomResourceDefinition",
    "HorizontalPodAutoscaler",
  ];
  const currentView = isDetail ? source : page;

  function open(next: string, values: Record<string, string> = {}) {
    navigateAppView(viewKey(next), {
      cluster_id: clusterId,
      namespace,
      ...values,
    });
  }
  function openResource(item: ResourceOverview, view = currentView) {
    open(detailView(view), {
      id: item.id,
      view,
      tab: view === "topology" ? "topology" : "overview",
      cluster_id: item.cluster_id,
      namespace: item.namespace,
    });
  }
  async function load(reset = true) {
    if (!reset && loading) return;
    const request = ++generation.current;
    setLoading(true);
    setFailed(false);
    const number = reset ? 1 : pageNum + 1;
    if (reset) {
      setRows([]);
      setTotal(0);
      setPageNum(1);
      setRecentAlerts([]);
      setRecentChanges([]);
      setTrend([]);
    }
    try {
      if (reset) {
        const result = await monitorService.ListCluster({});
        if (request !== generation.current) return;
        setClusters(result.clusters || []);
        if ((!isCluster || page === "home") && !isDetail) {
          const response = await monitorService.ListResource({
            ...query("namespaces", clusterId),
            page_size: 100,
          });
          if (request !== generation.current) return;
          setNamespaceOptions([
            ...new Set((response.resources || []).map((item) => item.name)),
          ]);
        }
      }
      if (page === "home" || page === "cluster") {
        const [alerts, changes] = await Promise.all([
          monitorService.ListResource({
            ...query("active_alerts", clusterId, namespace),
            page_size: 2,
          }),
          page === "home"
            ? monitorService.ListResource({
                ...query("timeline", clusterId, namespace),
                page_size: 2,
              })
            : Promise.resolve(undefined),
        ]);
        if (request === generation.current) {
          setRecentAlerts(alerts.resources || []);
          setRecentChanges(changes?.resources || []);
        }
        return;
      }
      let view = page === "alerts" ? alertView : currentView;
      if (page === "alerts" && reset) {
        const counts = await Promise.all(
          [3, 2].map((severity) =>
            monitorService.ListResource({
              ...query("active_alerts", clusterId, namespace),
              page_size: 1,
              severity,
            }),
          ),
        );
        if (request !== generation.current) return;
        setAlertCounts(counts.map((result) => Number(result.total || 0)));
      }
      let uid = "";
      let relatedUid = "";
      let requestKind = kind;
      let requestCluster = clusterId;
      if (isDetail) {
        if (!params.id) return;
        let item = selected;
        if (reset) {
          const response = await monitorService.GetResource({
            id: params.id,
            view: source,
          });
          if (request !== generation.current) return;
          item = response.resource;
          setSelected(item);
        }
        if (
          tab === "metrics" &&
          item &&
          [
            "Pod",
            "Deployment",
            "StatefulSet",
            "DaemonSet",
            "ReplicaSet",
            "Job",
            "CronJob",
          ].includes(item.kind)
        ) {
          const response = await monitorService.GetMetricTrend({
            cluster_id: item.cluster_id,
            resource_id: item.id,
            hours,
          });
          if (request === generation.current) setTrend(response.series || []);
          return;
        }
        if (!listTabs.includes(tab)) return;
        const resourceUid = item?.resource_uid || "";
        if (!resourceUid) return;
        requestCluster = item?.cluster_id || clusterId;
        if (relationshipTabs.includes(tab)) {
          view = "resources";
          relatedUid = resourceUid;
          requestKind = ["pods", "logs"].includes(tab) ? "Pod" : "";
          if (tab === "logs" && item?.kind === "Pod" && item.api_group === "") {
            await readLog(item.id);
            return;
          }
        } else {
          view = tab;
          uid = resourceUid;
        }
      } else if (isCluster) {
        if (page === "monitoring") {
          const response = await monitorService.GetMetricTrend({
            cluster_id: clusterId,
            resource_id: "",
            hours,
          });
          if (request === generation.current) setTrend(response.series || []);
        }
        return;
      }
      const response = await monitorService.ListResource({
        ...query(
          view,
          requestCluster,
          namespace,
          requestKind,
          search,
          number,
          uid,
          relatedUid,
        ),
        severity: page === "alerts" ? alertSeverity : undefined,
      });
      if (request !== generation.current) return;
      setRows((previous) =>
        reset
          ? response.resources || []
          : [...previous, ...(response.resources || [])],
      );
      setTotal(Number(response.total || 0));
      setPageNum(number);
    } catch {
      if (request === generation.current) setFailed(true);
    } finally {
      if (request === generation.current) setLoading(false);
    }
  }
  const loadRef = useRef(load);
  loadRef.current = load;
  useEffect(() => {
    void loadRef.current();
  }, [
    clusterId,
    namespace,
    kind,
    search,
    tab,
    hours,
    alertView,
    alertSeverity,
  ]);
  useDidShow(() => {
    void load();
  });

  async function readLog(id: string, container = "", previous = false) {
    const request = ++logGeneration.current;
    if (logPod !== id) {
      setLogContainers([]);
      setLogContainer("");
    }
    setLogPod(id);
    setLogPrevious(previous);
    setLogTruncated(false);
    setLogText("");
    setFailed(false);
    try {
      const response = await monitorService.ReadPodLog({ id, container, previous });
      if (request !== logGeneration.current) return;
      setLogText(response.text || "");
      setLogTruncated(response.truncated);
      setLogContainer(response.container || "");
      setLogContainers(response.containers || []);
    } catch {
      if (request === logGeneration.current) setFailed(true);
    }
  }
  function count(field: "node_count" | "pod_count" | "active_alert_count") {
    return scoped.reduce((sum, item) => sum + Number(item[field] || 0), 0);
  }
  function bar(key: string, value: string) {
    return (
      <View key={key} className='monitor-bar-block'>
        <View className='monitor-row'>
          <Text className='monitor-muted'>{translate(key)}</Text>
          <Text>{percent(value)}</Text>
        </View>
        <View className='monitor-track'>
          <View className='monitor-fill' style={{ width: width(value) }} />
        </View>
      </View>
    );
  }
  const detailFields = selected
    ? [
        ["name", selected.resource_name || selected.name],
        ["kind", selected.kind],
        ["namespace", selected.namespace],
        [
          "status",
          translate(
            page === "alert"
              ? alertKey(selected.status)
              : resourceStatus(source, selected),
          ),
        ],
        [
          "severity",
          page === "alert" ? translate(resourceStatus("alerts", selected)) : "",
        ],
        ["reason", selected.reason],
        ["message", selected.message],
        [
          "replicas",
          selected.desired_replicas
            ? `${selected.ready_replicas || "—"}/${selected.desired_replicas}`
            : "",
        ],
        ["restarts", selected.restart_count],
        ["available_replicas", selected.available_replicas],
        ["updated_replicas", selected.updated_replicas],
        ["job_completions", selected.job_completions],
        ["job_active", selected.job_active],
        ["job_succeeded", selected.job_succeeded],
        ["job_failed", selected.job_failed],
        ["cron_schedule", selected.cron_schedule],
        ["cron_suspended", selected.cron_suspended],
        ["cron_active", selected.cron_active],
        ["cron_last_schedule", selected.cron_last_schedule],
        ["cron_last_success", selected.cron_last_success],
        ["hpa_min_replicas", selected.hpa_min_replicas],
        ["hpa_max_replicas", selected.hpa_max_replicas],
        ["hpa_current_replicas", selected.hpa_current_replicas],
        ["hpa_desired_replicas", selected.hpa_desired_replicas],
        ["hpa_target_kind", selected.hpa_target_kind],
        ["hpa_target_name", selected.hpa_target_name],
        [
          "delivery_method",
          page === "delivery" ? translate(deliveryMethod(selected)) : "",
        ],
        [
          page === "delivery" && deliveryMethod(selected) === "gitops"
            ? "sync_status"
            : "phase",
          selected.phase,
        ],
        ["revision", selected.revision],
        ["chart_name", selected.chart_name],
        ["chart_version", selected.chart_version],
        ["app_version", selected.app_version],
        ["node", selected.node_name],
        ["app", selected.app_name],
        ...(selected.kind === "Node" && selected.api_group === "" ? [
          ["ready", selected.node_ready === "true" ? translate("ready") : selected.node_ready === "false" ? translate("not_ready") : "—"],
          ["schedulable", selected.node_schedulable ? translate(selected.node_schedulable === "true" ? "schedulable" : "unschedulable") : "—"],
          ["node_pod_capacity", `${selected.node_pod_count || "—"}/${selected.node_pod_capacity || "—"}`],
          ["cpu", percent(selected.cpu_usage_percent)],
          ["memory", percent(selected.memory_usage_percent)],
          ["abnormal_conditions", selected.node_abnormal_conditions],
        ] : []),
        [
          "event_count",
          selected.event_count ? String(selected.event_count) : "",
        ],
        ["changed_fields", selected.changed_fields],
        ["last_observed", selected.observed_at],
      ].filter((field) => field[1])
    : [];

  function preview(title: string, view: string, items: ResourceOverview[]) {
    return (
      <View className='monitor-stack'>
        <View className='monitor-row' onClick={() => open(view)}>
          <Text className='monitor-section'>{translate(title)}</Text>
          <Text className='monitor-link'>›</Text>
        </View>
        <View className='k-glass monitor-card'>
          {items.map((item) => (
            <View
              className='monitor-preview-item'
              key={item.id}
              onClick={() => openResource(item, view)}
            >
              <View className='monitor-row'>
                <Text className='monitor-name'>{item.name}</Text>
                <Text className={`monitor-tag ${resourceStatus(view, item)}`}>
                  {translate(resourceStatus(view, item))}
                </Text>
              </View>
              <Text className='monitor-muted'>
                {[item.cluster_name, item.namespace, item.observed_at]
                  .filter(Boolean)
                  .join(" · ")}
              </Text>
            </View>
          ))}
          {!loading && !items.length && (
            <KratosEmpty title={translate("empty")} />
          )}
        </View>
      </View>
    );
  }

  return (
    <View
      className={`monitor-page ${theme.theme === "light" ? "theme-light" : "theme-dark"}`}
    >
      <KratosNavBar
        title={translate(page)}
        variant={page === "home" || page === "clusters" ? "tab" : "page"}
        action={{ label: translate("refresh"), onClick: () => void load() }}
      />
      <ScrollView className='monitor-scroll' scrollY>
        <View className='monitor-content'>
          {!isDetail && page !== "cluster" && page !== "clusters" && (
            <View className='k-glass monitor-filter'>
              <Picker
                mode='selector'
                range={[
                  translate("all_clusters"),
                  ...clusters.map((item) => item.name),
                ]}
                value={Math.max(
                  0,
                  clusters.findIndex((item) => item.id === clusterId) + 1,
                )}
                onChange={(event) => {
                  setClusterId(
                    clusters[Number(event.detail.value) - 1]?.id || "",
                  );
                  setNamespace("");
                }}
              >
                <View className='monitor-row'>
                  <Text>{translate("cluster_count")}</Text>
                  <Text className='monitor-link'>
                    {currentCluster?.name || translate("all_clusters")} ›
                  </Text>
                </View>
              </Picker>
              {(!isCluster || page === "home") &&
                page !== "nodes" &&
                page !== "namespaces" && (
                  <Picker
                    mode='selector'
                    range={[translate("all_namespaces"), ...namespaceOptions]}
                    onChange={(event) =>
                      setNamespace(
                        namespaceOptions[Number(event.detail.value) - 1] || "",
                      )
                    }
                  >
                    <View className='monitor-row'>
                      <Text>{translate("namespace")}</Text>
                      <Text className='monitor-link'>
                        {namespace || translate("all_namespaces")} ›
                      </Text>
                    </View>
                  </Picker>
                )}
              {(page === "resources" || page === "workloads") && (
                <Picker
                  mode='selector'
                  range={[translate("all_kinds"), ...kindOptions]}
                  onChange={(event) =>
                    setKind(kindOptions[Number(event.detail.value) - 1] || "")
                  }
                >
                  <View className='monitor-row'>
                    <Text>{translate("kind")}</Text>
                    <Text className='monitor-link'>
                      {kind || translate("all_kinds")} ›
                    </Text>
                  </View>
                </Picker>
              )}
              {!isCluster && (
                <Input
                  className='monitor-input'
                  value={keyword}
                  placeholder={translate("search")}
                  confirmType='search'
                  onInput={(event) => setKeyword(event.detail.value)}
                  onConfirm={() => setSearch(keyword)}
                />
              )}
            </View>
          )}
          {page === "alerts" && (
            <>
              <View className='monitor-grid'>
                {["critical", "warning"].map((level, index) => (
                  <View key={level} className='k-glass monitor-card'>
                    <Text className='monitor-muted'>{translate(level)}</Text>
                    <Text className='monitor-metric'>{alertCounts[index]}</Text>
                  </View>
                ))}
              </View>
              <View className='k-glass monitor-filter'>
                <Picker
                  mode='selector'
                  range={alertViews.map(translate)}
                  value={alertViews.indexOf(alertView)}
                  onChange={(event) =>
                    setAlertView(alertViews[Number(event.detail.value)])
                  }
                >
                  <View className='monitor-row'>
                    <Text>{translate("status")}</Text>
                    <Text className='monitor-link'>
                      {translate(alertView)} ›
                    </Text>
                  </View>
                </Picker>
                <Picker
                  mode='selector'
                  range={alertSeverities.map(translate)}
                  value={alertSeverity || 0}
                  onChange={(event) =>
                    setAlertSeverity(Number(event.detail.value) || undefined)
                  }
                >
                  <View className='monitor-row'>
                    <Text>{translate("severity")}</Text>
                    <Text className='monitor-link'>
                      {translate(alertSeverities[alertSeverity || 0])} ›
                    </Text>
                  </View>
                </Picker>
              </View>
            </>
          )}
          {page === "home" && (
            <View className='monitor-grid'>
              {[
                {
                  key: "cluster_count",
                  value: scoped.length,
                  view: "clusters",
                },
                {
                  key: "node_count",
                  value: count("node_count"),
                  view: "nodes",
                },
                {
                  key: "pod_count",
                  value: count("pod_count"),
                  view: "workloads",
                },
                {
                  key: "alert_count",
                  value: count("active_alert_count"),
                  view: "alerts",
                },
              ].map((metric) => (
                <View
                  className='k-glass monitor-card'
                  key={metric.key}
                  onClick={() => open(metric.view)}
                >
                  <Text className='monitor-muted'>{translate(metric.key)}</Text>
                  <Text className='monitor-metric'>{metric.value}</Text>
                </View>
              ))}
            </View>
          )}
          {page === "home" && preview("recent_alerts", "alerts", recentAlerts)}
          {page === "home" && (
            <View className='monitor-stack'>
              <Text className='monitor-section'>
                {translate("quick_access")}
              </Text>
              <View className='k-glass monitor-card monitor-grid monitor-entries'>
                {homeViews.map((entry) => (
                  <View
                    key={entry}
                    className='monitor-entry'
                    onClick={() => open(entry)}
                  >
                    <Text>{translate(entry)}</Text>
                  </View>
                ))}
              </View>
              <View className='monitor-row' onClick={() => open("clusters")}>
                <Text className='monitor-section'>
                  {translate("cluster_health")}
                </Text>
                <Text className='monitor-link'>›</Text>
              </View>
            </View>
          )}
          {page === "clusters" && (
            <View className='monitor-stack'>
              <View className='k-glass monitor-card'>
                <Text className='monitor-muted'>
                  {translate("cluster_count")}
                </Text>
                <Text className='monitor-metric'>{clusters.length}</Text>
              </View>
              <Input
                className='k-glass monitor-input'
                value={keyword}
                placeholder={translate("search_clusters")}
                onInput={(event) => setKeyword(event.detail.value)}
              />
              <Text className='monitor-section'>
                {translate("cluster_list")}
              </Text>
            </View>
          )}
          {page === "monitoring" && (
            <View className='k-glass monitor-card'>
              <View className='monitor-row'>
                <Text>{translate("metrics")}</Text>
                <View className='monitor-row'>
                  {[1, 6, 24].map((h) => (
                    <Text
                      key={h}
                      className={`monitor-tab ${hours === h ? "active" : ""}`}
                      onClick={() => setHours(h)}
                    >
                      {h}h
                    </Text>
                  ))}
                </View>
              </View>
              {trend.map((item) => (
                <View key={item.cluster_id + item.metric}>
                  <Text className='monitor-muted'>
                    {item.cluster_name} · {translate(item.metric)}
                  </Text>
                  {item.points?.length ? (
                    <LineChart
                      points={item.points}
                      color={item.metric === "cpu" ? "#28c8ae" : "#45aaff"}
                    />
                  ) : (
                    <KratosEmpty title={translate("no_metric")} />
                  )}
                </View>
              ))}
              {!loading && !trend.length && (
                <KratosEmpty title={translate("no_metric")} />
              )}
            </View>
          )}
          {isCluster && (
            <View className='monitor-stack'>
              {(page === "home"
                ? scoped.slice(0, 2)
                : page === "clusters"
                  ? clusters.filter((item) =>
                      item.name.toLowerCase().includes(keyword.toLowerCase()),
                    )
                  : scoped
              ).map((item) => (
                <View
                  className='k-glass monitor-card'
                  key={item.id}
                  onClick={() => {
                    if (page === "clusters" || page === "home")
                      open("cluster", { cluster_id: item.id });
                  }}
                >
                  <View className='monitor-row'>
                    <Text className='monitor-name'>{item.name}</Text>
                    <Text
                      className={`monitor-tag ${healthKey(item.health_status)}`}
                    >
                      {translate(healthKey(item.health_status))}
                    </Text>
                  </View>
                  <Text className='monitor-muted'>
                    {[item.environment, item.region, item.kube_version]
                      .filter(Boolean)
                      .join(" · ")}
                  </Text>
                  <View className='monitor-row'>
                    <Text>
                      {translate("node_count")} {item.ready_node_count}/
                      {item.node_count}
                    </Text>
                    <Text>
                      {translate("pod_count")} {item.pod_count}
                    </Text>
                    <Text>
                      {translate("alert_count")} {item.active_alert_count}
                    </Text>
                  </View>
                  {page === "capacity" && (
                    <>
                      {bar("cpu_request", item.cpu_request_percent)}
                      {bar("memory_request", item.memory_request_percent)}
                    </>
                  )}
                  {bar(
                    page === "capacity" ? "cpu_actual" : "cpu",
                    item.cpu_usage_percent,
                  )}
                  {bar(
                    page === "capacity" ? "memory_actual" : "memory",
                    item.memory_usage_percent,
                  )}
                  {(page === "capacity" || page === "cluster") && (
                    <View className='monitor-row'>
                      <Text>
                        {translate("cpu_capacity")}{" "}
                        {item.cpu_capacity_millicores || "—"}
                      </Text>
                      <Text>
                        {translate("memory_capacity")}{" "}
                        {gib(item.memory_capacity_bytes)}
                      </Text>
                    </View>
                  )}
                  <View className='monitor-row'>
                    <Text className='monitor-muted'>
                      {translate(connectionKey(item.connection_status))}
                    </Text>
                    <Text className='monitor-muted'>
                      {item.observed_at || "—"}
                    </Text>
                  </View>
                </View>
              ))}
            </View>
          )}
          {page === "cluster" && (
            <View>
              <Text className='monitor-section'>
                {translate("quick_access")}
              </Text>
              <View className='k-glass monitor-card monitor-grid monitor-entries'>
                {quickViews.map((entry) => (
                  <View
                    key={entry}
                    className='monitor-entry'
                    onClick={() => open(entry)}
                  >
                    <Text>{translate(entry)}</Text>
                  </View>
                ))}
              </View>
            </View>
          )}
          {page === "cluster" &&
            preview("recent_alerts", "alerts", recentAlerts)}
          {page === "cluster" && currentCluster && (
            <View className='monitor-stack'>
              <Text className='monitor-section'>
                {translate("cluster_info")}
              </Text>
              <View className='k-glass monitor-card'>
                {[
                  [
                    "connection",
                    translate(connectionKey(currentCluster.connection_status)),
                  ],
                  [
                    "auth_type",
                    currentCluster.auth_type === 1
                      ? "Kubeconfig"
                      : translate("in_cluster"),
                  ],
                  ["last_observed", currentCluster.observed_at || "—"],
                ].map(([key, value]) => (
                  <View key={key} className='monitor-field'>
                    <Text className='monitor-muted'>{translate(key)}</Text>
                    <Text className='monitor-value'>{value}</Text>
                  </View>
                ))}
              </View>
            </View>
          )}
          {page === "home" &&
            preview("recent_changes", "timeline", recentChanges)}
          {page === "release" && (
            <View className='monitor-grid'>
              {["helm", "gitops"].map((entry) => (
                <View
                  key={entry}
                  className='k-glass monitor-card'
                  onClick={() => open(entry)}
                >
                  <Text>{translate(entry)}</Text>
                </View>
              ))}
            </View>
          )}
          {isDetail && selected && (
            <View className='monitor-stack'>
              <View className='k-glass monitor-card'>
                <View className='monitor-row'>
                  <Text className='monitor-name'>{selected.name}</Text>
                  <Text className='monitor-tag'>
                    {translate(resourceStatus(source, selected))}
                  </Text>
                </View>
                <Text className='monitor-muted'>
                  {[selected.cluster_name, selected.namespace, selected.kind]
                    .filter(Boolean)
                    .join(" / ")}
                </Text>
              </View>
              {page === "alert" && (
                <View className='k-glass monitor-card'>
                  <Text className='monitor-section'>
                    {translate("related")}
                  </Text>
                  <View
                    className='monitor-row'
                    onClick={() =>
                      open("cluster", { cluster_id: selected.cluster_id })
                    }
                  >
                    <Text>{translate("cluster")}</Text>
                    <Text className='monitor-link'>
                      {selected.cluster_name} ›
                    </Text>
                  </View>
                  {selected.resource_id && (
                    <View
                      className='monitor-row'
                      onClick={() =>
                        open("detail", {
                          id: selected.resource_id,
                          view: "resources",
                          tab: "diagnostics",
                          cluster_id: selected.cluster_id,
                          namespace: selected.namespace,
                        })
                      }
                    >
                      <Text>{translate("diagnostics")}</Text>
                      <Text className='monitor-link'>
                        {selected.resource_name} ›
                      </Text>
                    </View>
                  )}
                </View>
              )}
              {(page === "detail" || page === "delivery") && (
                <ScrollView scrollX className='monitor-tabs'>
                  <View className='monitor-tab-row'>
                    {(page === "delivery"
                      ? [
                          "overview",
                          "related",
                          ...(deliveryMethod(selected) === "gitops"
                            ? ["sync_history", "drift"]
                            : ["version_history"]),
                        ]
                      : resourceTabs
                    ).map((item) => (
                      <Text
                        key={item}
                        className={`monitor-tab ${item === tab ? "active" : ""}`}
                        onClick={() => {
                          logGeneration.current++;
                          setLogPod("");
                          setLogText("");
                          setTab(item);
                        }}
                      >
                        {translate(item)}
                      </Text>
                    ))}
                  </View>
                </ScrollView>
              )}
              {(tab === "overview" || tab === "diagnostics") && (
                <View className='k-glass monitor-card'>
                  {detailFields.map((field) => (
                    <View key={field[0]} className='monitor-field'>
                      <Text className='monitor-muted'>
                        {translate(field[0])}
                      </Text>
                      <Text className='monitor-value'>{field[1]}</Text>
                    </View>
                  ))}
                </View>
              )}
              {tab === "metrics" && (
                <View className='k-glass monitor-card'>
                  {bar("cpu", selected.cpu_usage_percent)}
                  {bar("memory", selected.memory_usage_percent)}
                  {[
                    "Pod",
                    "Deployment",
                    "StatefulSet",
                    "DaemonSet",
                    "ReplicaSet",
                    "Job",
                    "CronJob",
                  ].includes(selected.kind) && (
                    <>
                      <View className='monitor-row'>
                        {[1, 6, 24].map((h) => (
                          <Text
                            key={h}
                            className={`monitor-tab ${hours === h ? "active" : ""}`}
                            onClick={() => setHours(h)}
                          >
                            {h}h
                          </Text>
                        ))}
                      </View>
                      {trend.map((series) => (
                        <View key={series.metric}>
                          <Text className='monitor-muted'>
                            {translate(series.metric)}
                          </Text>
                          {series.points?.length ? (
                            <LineChart
                              points={series.points}
                              color={
                                series.metric === "cpu" ? "#28c8ae" : "#45aaff"
                              }
                            />
                          ) : (
                            <KratosEmpty title={translate("no_metric")} />
                          )}
                        </View>
                      ))}
                      {!loading && !trend.length && (
                        <KratosEmpty title={translate("no_metric")} />
                      )}
                    </>
                  )}
                </View>
              )}
              {["version_history", "sync_history"].includes(tab) && (
                <View className='k-glass monitor-card'>
                  {versionHistory(selected.version_history).map((record) => (
                    <View key={record.version} className='monitor-preview-item'>
                      <View className='monitor-row'>
                        <Text>
                          {translate("revision")} {record.version}
                        </Text>
                        <Text>{record.status}</Text>
                      </View>
                      <Text className='monitor-muted'>{record.created_at}</Text>
                    </View>
                  ))}
                </View>
              )}
              {tab === "drift" && (
                <View className='k-glass monitor-card'>
                  {driftedResources(selected.drifted_resources).map((record) => (
                    <View key={`${record.group}/${record.kind}/${record.namespace}/${record.name}`} className='monitor-preview-item'>
                      <View className='monitor-row'><Text>{record.name}</Text><Text>{record.status}</Text></View>
                      <Text className='monitor-muted'>{record.namespace} · {record.kind}</Text>
                    </View>
                  ))}
                  {!selected.drifted_resources && <KratosEmpty title={translate("delivery_unobserved")} />}
                  {!!selected.drifted_resources && !driftedResources(selected.drifted_resources).length && <KratosEmpty title={translate("no_relations")} />}
                </View>
              )}
              {![
                "overview",
                "diagnostics",
                "metrics",
                "version_history",
                "sync_history",
                "drift",
                ...listTabs,
              ].includes(tab) && (
                <KratosEmpty
                  title={translate(tab === "logs" ? "no_logs" : "no_relations")}
                />
              )}
            </View>
          )}
          {isDetail && tab === "logs" && logPod && (
            <View className='k-glass monitor-card'>
              <Picker
                mode='selector'
                range={logContainers}
                onChange={(event) =>
                  void readLog(
                    logPod,
                    logContainers[Number(event.detail.value)] || "",
                    logPrevious,
                  )
                }
              >
                <View className='monitor-row'>
                  <Text>{logContainer || "—"}</Text>
                  <Text className='monitor-link'>›</Text>
                </View>
              </Picker>
              <View className='monitor-row' onClick={() => void readLog(logPod, logContainer, !logPrevious)}>
                <Text>{translate(logPrevious ? "previous_logs" : "current_logs")}</Text>
                <Text className='monitor-link'>›</Text>
              </View>
              {logTruncated && <Text className='monitor-tag'>{translate("logs_truncated")}</Text>}
              <Text className='monitor-log' selectable>
                {logText || translate("no_logs")}
              </Text>
            </View>
          )}
          {!isCluster && (
            <View className='monitor-stack'>
              {rows.map((item) => (
                <View
                  key={item.id}
                  className='k-glass monitor-card'
                  onClick={() =>
                    isDetail && tab === "logs"
                      ? void readLog(item.id)
                      : openResource(
                          item,
                          isDetail
                            ? relationshipTabs.includes(tab)
                              ? "resources"
                              : tab
                            : currentView,
                        )
                  }
                >
                  <View className='monitor-row'>
                    <Text className='monitor-name'>{item.name}</Text>
                    <Text
                      className={`monitor-tag ${resourceStatus(isDetail ? (relationshipTabs.includes(tab) ? "resources" : tab) : currentView, item)}`}
                    >
                      {translate(
                        resourceStatus(
                          isDetail
                            ? relationshipTabs.includes(tab)
                              ? "resources"
                              : tab
                            : currentView,
                          item,
                        ),
                      )}
                    </Text>
                  </View>
                  <Text className='monitor-muted'>
                    {[item.cluster_name, item.namespace, item.kind]
                      .filter(Boolean)
                      .join(" / ")}
                  </Text>
                  {page === "nodes" && (
                    <>
                      {bar("cpu", item.cpu_usage_percent)}
                      {bar("memory", item.memory_usage_percent)}
                      <View className='monitor-row'>
                        <Text>{item.node_ready === "true" ? "Ready" : item.node_ready === "false" ? "NotReady" : "—"}</Text>
                        <Text>{item.node_schedulable ? translate(item.node_schedulable === "true" ? "schedulable" : "unschedulable") : "—"}</Text>
                      </View>
                      <Text className='monitor-muted'>{translate("node_pod_capacity")} {item.node_pod_count || "—"}/{item.node_pod_capacity || "—"}</Text>

                    </>
                  )}
                  {["release", "helm", "gitops"].includes(page) && (
                    <Text className='monitor-muted'>
                      {translate(deliveryMethod(item))} {item.phase}
                    </Text>
                  )}
                  {item.chart_name && (
                    <Text className='monitor-muted'>
                      {translate("chart_name")} {item.chart_name} {item.chart_version}
                    </Text>
                  )}
                  {item.app_version && (
                    <Text className='monitor-muted'>
                      {translate("app_version")} {item.app_version}
                    </Text>
                  )}
                  {item.revision && (
                    <Text className='monitor-muted'>
                      {translate("revision")} {item.revision}
                    </Text>
                  )}
                  {item.desired_replicas && (
                    <View className='monitor-row'>
                      <Text>
                        {translate("replicas")} {item.ready_replicas || "—"}/
                        {item.desired_replicas}
                      </Text>
                      <Text>
                        {translate("restarts")} {item.restart_count || "—"}
                      </Text>
                    </View>
                  )}
                  {(page === "topology" || tab === "topology") &&
                    item.owner_name && (
                      <Text className='monitor-muted'>
                        {item.owner_kind} {item.owner_name} → {item.kind}{" "}
                        {item.name}
                      </Text>
                    )}
                  {item.reason && (
                    <Text className='monitor-muted'>{item.reason}</Text>
                  )}
                  {item.message && (
                    <Text className='monitor-message'>{item.message}</Text>
                  )}
                  <Text className='monitor-muted'>
                    {item.observed_at || "—"}
                  </Text>
                </View>
              ))}
            </View>
          )}
          {failed ? (
            <KratosEmpty title={translate("failed")}>
              <Text className='monitor-link' onClick={() => void load()}>
                {translate("retry")}
              </Text>
            </KratosEmpty>
          ) : loading ? (
            <KratosEmpty title={translate("loading")} />
          ) : (
            (isDetail
              ? !selected ||
                (listTabs.includes(tab) &&
                  !rows.length &&
                  !(tab === "logs" && logPod))
              : isCluster
                ? !scoped.length
                : !rows.length) && <KratosEmpty title={translate("empty")} />
          )}
          {!loading && rows.length < total && (
            <Text className='monitor-more' onClick={() => void load(false)}>
              {translate("more")} ({rows.length}/{total})
            </Text>
          )}
        </View>
      </ScrollView>
    </View>
  );
}
