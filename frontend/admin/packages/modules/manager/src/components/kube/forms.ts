import type { ProFormField } from "@liujitcn/kratos-admin-core/components/ProForm/interface";

const input = (prop: string, label: string): ProFormField => ({ prop, label, component: "input" });
const select = (prop: string, label: string, options: {value: number; label: string}[]): ProFormField => ({ prop, label, component: "select", options });
const credential = (): ProFormField => ({ prop: "credential_id", label: "凭据", component: "select", options: [], props: { filterable: true, clearable: true, valueOnClear: "" } });
const status = select("status", "状态", [{value: 1, label: "启用"}, {value: 2, label: "禁用"}]);
const ownership: ProFormField[] = [select("project_id", "集群授权", [])];
const number = (prop: string, label: string, min: number): ProFormField => ({ prop, label, component: "input-number", props: { min } });
const text = (prop: string, label: string): ProFormField => ({ prop, label, component: "textarea", props: { rows: 4 } });

export const clusterInfoForm = {
  defaults: { id: "", tenant_id: "", project_id: "", name: "", code: "", environment: "", region: "", auth_type: 1, credential_id: "", context_name: "", labels: "", event_retention_days: 30, change_retention_days: 30, remark: "", sort: 0, status: 1 },
  fields: [
    ...ownership, input("name", "集群名称"), input("code", "集群编码"),
    { ...input("environment", "环境编码"), colSpan: 12 }, { ...input("region", "区域"), colSpan: 12 },
    { ...select("auth_type", "接入方式", [{value: 1, label: "Kubeconfig"}, {value: 2, label: "InCluster"}]), colSpan: 12 },
    { ...credential(), colSpan: 12, visible: model => model.auth_type === 1 },
    { ...input("context_name", "Kubeconfig上下文"), visible: model => model.auth_type === 1 },
    text("labels", "标签（JSON）"),
    { ...number("event_retention_days", "事件保留天数", 1), colSpan: 12 },
    { ...number("change_retention_days", "变更保留天数", 1), colSpan: 12 },
    { ...number("sort", "排序", 0), colSpan: 12 }, { ...status, colSpan: 12 }, text("remark", "备注"),
  ] as ProFormField[],
};

const monitorInputs = { monitor_token: "", monitor_username: "", monitor_password: "" };

export const clusterCredentialForm = {
  defaults: { id: "", tenant_id: "", project_id: "", name: "", credential_type: 1, credential_content_secret: "", monitor_auth: "token", ...monitorInputs, remark: "", status: 1 },
  fields: [
    ...ownership, { ...input("name", "凭据名称"), colSpan: 12 },
    {
      ...select("credential_type", "凭据类型", [{value: 1, label: "Kubeconfig"}, {value: 2, label: "监控服务认证"}]), colSpan: 12,
      props: model => ({ disabled: Boolean(model.id), onChange: () => Object.assign(model, monitorInputs, { credential_content_secret: "", monitor_auth: "token" }) }),
    },
    { prop: "kubeconfig_command", label: "获取命令", component: "slot", visible: model => model.credential_type === 1 },
    {
      prop: "credential_content_secret", label: "凭据内容", component: "yaml-editor", visible: model => model.credential_type === 1,
      props: { minHeight: "min(220px, 28dvh)", maxHeight: "min(440px, 45dvh)", wrap: false },
    },
    {
      prop: "monitor_auth", label: "认证方式", component: "segmented", visible: model => model.credential_type === 2,
      options: [{ value: "token", label: "Bearer Token" }, { value: "basic", label: "Basic Auth" }],
      props: model => ({ onChange: () => Object.assign(model, monitorInputs) }),
    },
    { prop: "monitor_token", label: "Token", component: "password", visible: model => model.credential_type === 2 && model.monitor_auth === "token" },
    { ...input("monitor_username", "用户名"), props: { autocomplete: "off" }, visible: model => model.credential_type === 2 && model.monitor_auth === "basic" },
    { ...input("monitor_password", "密码"), secret: true, visible: model => model.credential_type === 2 && model.monitor_auth === "basic" },
    text("remark", "备注"), status,
  ] as ProFormField[],
};

/** 只提交当前认证方式的内容，编辑时留空交由服务端保留原密文。 */
export function clusterCredentialPayload(form: Record<string, unknown>) {
  const { monitor_auth, monitor_token, monitor_username, monitor_password, ...data } = form;
  if (data.credential_type !== 2) return data;
  if (monitor_auth === "basic") {
    data.credential_content_secret = monitor_username || monitor_password ? JSON.stringify({ username: monitor_username, password: monitor_password }) : "";
  } else {
    // 兼容原表单使用的认证 JSON，数据源客户端会自行添加 Bearer 前缀。
    const token = String(monitor_token ?? "").trim().replace(/^Bearer\s+/i, "");
    data.credential_content_secret = !token || token.startsWith("{") ? token : JSON.stringify({ token });
  }
  return data;
}

export const clusterDataSourceForm = {
  defaults: { id: "", cluster_id: "", name: "", source_type: 1, endpoint: "", credential_id: "", cluster_scope_type: 1, cluster_label: "", cluster_label_value: "", config: "", status: 1 },
  fields: [
    select("cluster_id", "集群", []), input("name", "数据源名称"),
    select("source_type", "数据源类型", [{value: 1, label: "Prometheus"}, {value: 2, label: "OpenCost"}]),
    input("endpoint", "服务地址"), credential(),
    select("cluster_scope_type", "数据源范围", [{value: 1, label: "专用"}, {value: 2, label: "共享"}]),
    {...input("cluster_label", "共享集群标签"), visible: model => model.cluster_scope_type === 2},
    {...input("cluster_label_value", "标签值"), visible: model => model.cluster_scope_type === 2},
    text("config", "扩展配置（JSON）"), status,
  ] as ProFormField[],
};

export const alertRuleForm = {
  defaults: { id: "", tenant_id: "", project_id: "", cluster_id: "", namespace_scope: 1, namespace: "", code: "", name: "", signal_type: 1, severity: 2, condition_config: '{"version":1,"kind":"Pod","health_statuses":[3,4]}', duration_seconds: 0, interval_seconds: 60, message_category_id: "", notification_config: "", remark: "", status: 1 },
  fields: [
    ...ownership, select("cluster_id", "集群", []),
    select("namespace_scope", "命名空间范围", [{value: 1, label: "全部"}, {value: 2, label: "集群级"}, {value: 3, label: "指定命名空间"}]),
    {...input("namespace", "命名空间"), visible: model => model.namespace_scope === 3},
    input("code", "规则编码"), input("name", "规则名称"),
    select("signal_type", "信号类型", [{value: 1, label: "资源健康"}, {value: 2, label: "原生事件"}, {value: 3, label: "指标"}, {value: 4, label: "证书有效期"}]),
    select("severity", "级别", [{value: 1, label: "提示"}, {value: 2, label: "警告"}, {value: 3, label: "严重"}]),
    text("condition_config", "告警条件（JSON）"), number("duration_seconds", "持续时间（秒）", 0), number("interval_seconds", "评估间隔（秒）", 1),
    select("message_category_id", "消息分类", []), { prop: "notification_config", label: "通知配置", component: "slot" }, text("remark", "备注"), status,
  ] as ProFormField[],
};

/** 已保存的接收人可能不在当前账号的目录内，编辑可见接收人时保留隐藏的关联。 */
export function notificationSelection(raw: string, available: number[]) {
  const config = JSON.parse(raw || '{}') ?? {};
  const ids: number[] = Array.isArray(config.user_ids) ? config.user_ids : [];
  return {
    users: ids.filter(id => available.includes(id)),
    phases: Array.isArray(config.phases) ? config.phases : [],
    setUsers: (users: number[]) => JSON.stringify({ ...config, user_ids: [...ids.filter(id => !available.includes(id)), ...users] }),
    setPhases: (phases: string[]) => JSON.stringify({ ...config, phases }),
  };
}
