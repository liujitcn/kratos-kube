const groupByField: Record<string, string> = {
  namespace_scope: "namespace_scope",
  credential_type: "credential",
  auth_type: "auth",
  connection_status: "connection",
  health_status: "health",
  source_type: "source",
  cluster_scope_type: "source_scope",
  scope_type: "resource_scope",
  event_type: "event",
  change_type: "change",
  change_category: "change_category",
  signal_type: "signal",
  severity: "severity",
  action_type: "alert_action",
  target_type: "target",
  assessment_type: "assessment_type",
  result: "assessment_result",
  category: "resource_category"
};
const statusByTable: Record<string, string> = {
  resource_collection: "collection",
  alert_record: "alert",
  operation_record: "operation",
  assessment_task: "assessment"
};
const values: Record<string, number> = {
  namespace_scope: 3,
  credential: 2,
  auth: 2,
  connection: 5,
  health: 7,
  source: 2,
  source_scope: 2,
  resource_scope: 3,
  event: 3,
  change: 4,
  change_category: 6,
  signal: 4,
  severity: 3,
  alert_action: 3,
  target: 5,
  assessment_type: 2,
  assessment_result: 5,
  resource_category: 8,
  collection: 6,
  alert: 4,
  operation: 6,
  assessment: 5,
  enabled: 2
};

function enumGroup(table: string, field: string) {
  const group =
    field === "status"
      ? (statusByTable[table] ?? "enabled")
      : field === "category" && table !== "resource_info"
        ? undefined
        : groupByField[field];
  return group && values[group] !== undefined ? group : undefined;
}

/** 返回固定枚举的国际化键选项，供表单配置复用。 */
export function enumOptionKeys(table: string, field: string) {
  if (table === "issue" && field === "category") {
    return [
      { value: 1, label: "manager.kube.issue_category.resource_health" },
      { value: 2, label: "manager.kube.issue_category.alert" },
      { value: 3, label: "manager.kube.issue_category.assessment" }
    ];
  }
  const group = enumGroup(table, field);
  if (!group) return undefined;
  return Array.from({ length: values[group] + 1 }, (_, value) => ({ value, label: `manager.kube.enum.${group}.${value}` }));
}
