import type { ProFormField } from "@liujitcn/kratos-admin-core/components/ProForm/interface";

const input = (prop: string, label: string): ProFormField => ({ prop, label, component: "input" });
const select = (prop: string, label: string, options: {value: number; label: string}[]): ProFormField => ({ prop, label, component: "select", options });
const credential = (): ProFormField => ({ prop: "credential_id", label: "凭据", component: "select", options: [], props: { filterable: true, clearable: true, valueOnClear: "" } });
const status = select("status", "状态", [{value: 1, label: "启用"}, {value: 2, label: "禁用"}]);
const ownership: ProFormField[] = [input("tenant_id", "租户ID"), input("project_id", "集群授权ID")];
const number = (prop: string, label: string, min: number): ProFormField => ({ prop, label, component: "input-number", props: { min } });
const text = (prop: string, label: string): ProFormField => ({ prop, label, component: "textarea", props: { rows: 4 } });

export const clusterInfoForm = {
  defaults: { id: "", tenant_id: "", project_id: "", name: "", code: "", environment: "", region: "", auth_type: 1, credential_id: "", context_name: "", labels: "", event_retention_days: 30, change_retention_days: 30, remark: "", sort: 0, status: 1 },
  fields: [
    ...ownership, input("name", "集群名称"), input("code", "集群编码"), input("environment", "环境编码"), input("region", "区域"),
    select("auth_type", "接入方式", [{value: 1, label: "Kubeconfig"}, {value: 2, label: "InCluster"}]),
    {...credential(), visible: model => model.auth_type === 1},
    {...input("context_name", "Kubeconfig上下文"), visible: model => model.auth_type === 1},
    text("labels", "标签（JSON）"), number("event_retention_days", "事件保留天数", 1), number("change_retention_days", "变更保留天数", 1), number("sort", "排序", 0), text("remark", "备注"), status
  ] as ProFormField[],
};

export const clusterCredentialForm = {
  defaults: { id: "", tenant_id: "", project_id: "", name: "", credential_type: 1, credential_content_secret: "", remark: "", status: 1 },
  fields: [
    ...ownership, input("name", "凭据名称"),
    select("credential_type", "凭据类型", [{value: 1, label: "Kubeconfig"}, {value: 2, label: "监控服务认证"}]),
    { prop: "kubeconfig_command", label: "获取命令", component: "slot", visible: model => model.credential_type === 1 },
    {...text("credential_content_secret", "凭据内容"), props: { rows: 8, placeholder: "manager.kube.credential_keep_placeholder", autocomplete: "off" }},
    text("remark", "备注"), status,
  ] as ProFormField[],
};

export const clusterDataSourceForm = {
  defaults: { id: "", cluster_id: "", name: "", source_type: 1, endpoint: "", credential_id: "", cluster_scope_type: 1, cluster_label: "", cluster_label_value: "", config: "", status: 1 },
  fields: [
    input("cluster_id", "集群ID"), input("name", "数据源名称"),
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
    ...ownership, input("cluster_id", "集群ID"),
    select("namespace_scope", "命名空间范围", [{value: 1, label: "全部"}, {value: 2, label: "集群级"}, {value: 3, label: "指定命名空间"}]),
    {...input("namespace", "命名空间"), visible: model => model.namespace_scope === 3},
    input("code", "规则编码"), input("name", "规则名称"),
    select("signal_type", "信号类型", [{value: 1, label: "资源健康"}, {value: 2, label: "原生事件"}, {value: 3, label: "指标"}, {value: 4, label: "证书有效期"}]),
    select("severity", "级别", [{value: 1, label: "提示"}, {value: 2, label: "警告"}, {value: 3, label: "严重"}]),
    text("condition_config", "告警条件（JSON）"), number("duration_seconds", "持续时间（秒）", 0), number("interval_seconds", "评估间隔（秒）", 1),
    input("message_category_id", "消息分类ID"), text("notification_config", "通知配置（JSON）"), text("remark", "备注"), status,
  ] as ProFormField[],
};
