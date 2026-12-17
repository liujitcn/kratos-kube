import type { ProFormField } from "@liujitcn/kratos-admin-core/components/ProForm/interface";

const input = (prop: string, label: string): ProFormField => ({ prop, label, component: "input" });
const select = (prop: string, label: string, options: {value: number; label: string}[]): ProFormField => ({ prop, label, component: "select", options });
const credential = (): ProFormField => ({ prop: "credential_id", label: "manager.kube.field.credential_id", component: "select", options: [], props: { filterable: true, clearable: true, valueOnClear: "" } });
const status = select("status", "manager.kube.field.status", [{value: 1, label: "manager.kube.enum.enabled.1"}, {value: 2, label: "manager.kube.enum.enabled.2"}]);
const ownership: ProFormField[] = [select("project_id", "manager.kube.field.project_id", [])];
const number = (prop: string, label: string, min: number): ProFormField => ({ prop, label, component: "input-number", props: { min } });
const text = (prop: string, label: string): ProFormField => ({ prop, label, component: "textarea", props: { rows: 4 } });

export const clusterInfoForm = {
  defaults: { id: "", tenant_id: "", project_id: "", name: "", code: "", environment: "", region: "", auth_type: 1, credential_id: "", context_name: "", labels: "", event_retention_days: 30, change_retention_days: 30, remark: "", sort: 0, status: 1 },
  fields: [
    ...ownership, input("name", "manager.kube.field.name"), input("code", "manager.kube.field.code"),
    { ...input("environment", "manager.kube.field.environment"), colSpan: 12 }, { ...input("region", "manager.kube.field.region"), colSpan: 12 },
    { ...select("auth_type", "manager.kube.field.auth_type", [{value: 1, label: "Kubeconfig"}, {value: 2, label: "InCluster"}]), colSpan: 12 },
    { ...credential(), colSpan: 12, visible: model => model.auth_type === 1 },
    { ...input("context_name", "manager.kube.field.context_name"), visible: model => model.auth_type === 1 },
    text("labels", "manager.kube.field.labels"),
    { ...number("event_retention_days", "manager.kube.field.event_retention_days", 1), colSpan: 12 },
    { ...number("change_retention_days", "manager.kube.field.change_retention_days", 1), colSpan: 12 },
    { ...number("sort", "manager.kube.field.sort", 0), colSpan: 12 }, { ...status, colSpan: 12 }, text("remark", "manager.kube.field.remark"),
  ] as ProFormField[],
};

const monitorInputs = { monitor_token: "", monitor_username: "", monitor_password: "" };

export const clusterCredentialForm = {
  defaults: { id: "", tenant_id: "", project_id: "", name: "", credential_type: 1, credential_content_secret: "", monitor_auth: "token", ...monitorInputs, remark: "", status: 1 },
  fields: [
    ...ownership, { ...input("name", "manager.kube.field.name"), colSpan: 12 },
    {
      ...select("credential_type", "manager.kube.field.credential_type", [{value: 1, label: "Kubeconfig"}, {value: 2, label: "manager.kube.enum.credential.2"}]), colSpan: 12,
      props: model => ({ disabled: Boolean(model.id), onChange: () => Object.assign(model, monitorInputs, { credential_content_secret: "", monitor_auth: "token" }) }),
    },
    { prop: "kubeconfig_command", label: "manager.kube.field.kubeconfig_command", component: "slot", visible: model => model.credential_type === 1 },
    {
      prop: "credential_content_secret", label: "manager.kube.field.credential_content_secret", component: "yaml-editor", visible: model => model.credential_type === 1,
      props: { minHeight: "min(220px, 28dvh)", maxHeight: "min(440px, 45dvh)", wrap: false },
    },
    {
      prop: "monitor_auth", label: "manager.kube.field.monitor_auth", component: "segmented", visible: model => model.credential_type === 2,
      options: [{ value: "token", label: "Bearer Token" }, { value: "basic", label: "Basic Auth" }],
      props: model => ({ onChange: () => Object.assign(model, monitorInputs) }),
    },
    { prop: "monitor_token", label: "Token", component: "password", visible: model => model.credential_type === 2 && model.monitor_auth === "token" },
    { ...input("monitor_username", "manager.kube.field.monitor_username"), props: { autocomplete: "off" }, visible: model => model.credential_type === 2 && model.monitor_auth === "basic" },
    { ...input("monitor_password", "manager.kube.field.monitor_password"), secret: true, visible: model => model.credential_type === 2 && model.monitor_auth === "basic" },
    text("remark", "manager.kube.field.remark"), status,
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
    select("cluster_id", "manager.kube.field.cluster_id", []), input("name", "manager.kube.field.name"),
    select("source_type", "manager.kube.field.source_type", [{value: 1, label: "Prometheus"}, {value: 2, label: "OpenCost"}]),
    input("endpoint", "manager.kube.field.endpoint"), credential(),
    select("cluster_scope_type", "manager.kube.field.cluster_scope_type", [{value: 1, label: "manager.kube.enum.source_scope.1"}, {value: 2, label: "manager.kube.enum.source_scope.2"}]),
    {...input("cluster_label", "manager.kube.field.cluster_label"), visible: model => model.cluster_scope_type === 2},
    {...input("cluster_label_value", "manager.kube.field.cluster_label_value"), visible: model => model.cluster_scope_type === 2},
    text("config", "manager.kube.field.config"), status,
  ] as ProFormField[],
};

export const alertRuleForm = {
  defaults: { id: "", tenant_id: "", project_id: "", cluster_id: "", namespace_scope: 1, namespace: "", code: "", name: "", signal_type: 1, severity: 2, condition_config: '{"version":1,"kind":"Pod","health_statuses":[3,4]}', duration_seconds: 0, interval_seconds: 60, message_category_id: "", notification_config: "", remark: "", status: 1 },
  fields: [
    ...ownership, select("cluster_id", "manager.kube.field.cluster_id", []),
    select("namespace_scope", "manager.kube.field.namespace_scope", [{value: 1, label: "manager.kube.enum.namespace_scope.1"}, {value: 2, label: "manager.kube.enum.namespace_scope.2"}, {value: 3, label: "manager.kube.enum.namespace_scope.3"}]),
    {...input("namespace", "manager.kube.field.namespace"), visible: model => model.namespace_scope === 3},
    input("code", "manager.kube.field.code"), input("name", "manager.kube.field.name"),
    select("signal_type", "manager.kube.field.signal_type", [{value: 1, label: "manager.kube.enum.signal.1"}, {value: 2, label: "manager.kube.enum.signal.2"}, {value: 3, label: "manager.kube.enum.signal.3"}, {value: 4, label: "manager.kube.enum.signal.4"}]),
    select("severity", "manager.kube.field.severity", [{value: 1, label: "manager.kube.enum.severity.1"}, {value: 2, label: "manager.kube.enum.severity.2"}, {value: 3, label: "manager.kube.enum.severity.3"}]),
    text("condition_config", "manager.kube.field.condition_config"), number("duration_seconds", "manager.kube.field.duration_seconds", 0), number("interval_seconds", "manager.kube.field.interval_seconds", 1),
    select("message_category_id", "manager.kube.field.message_category_id", []), { prop: "notification_config", label: "manager.kube.field.notification_config", component: "slot" }, text("remark", "manager.kube.field.remark"), status,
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
