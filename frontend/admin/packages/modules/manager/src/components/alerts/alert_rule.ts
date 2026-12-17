import { alertRuleService } from "../../api/manager/admin/v1/alert_rule";
import type { SaveAlertRuleRequest } from "../../rpc/manager/admin/v1/alert_rule";
import { alertRuleForm } from "../shared/forms";
import type { TableConfig, Row } from "../shared/types";

export const alertRuleTable: TableConfig = {
  title: "alert_rule",
  fields: ["name", "code", "cluster_id", "namespace", "signal_type", "severity", "status", "interval_seconds"],
  search: ["keyword", "cluster_id", "namespace"],
  page: async request => {
    const response = await alertRuleService.PageAlertRule(request);
    return { items: (response.alert_rules ?? []) as unknown as Row[], total: Number(response.total ?? 0) };
  },
  get: async id => await alertRuleService.GetAlertRule({ id }) as unknown as Row,
  edit: {
    ...alertRuleForm,
    permission: "kube:alert-rule",
    save: data => {
      const { namespace_scope, ...fields } = data;
      return alertRuleService.SaveAlertRule({ ...fields, namespace: namespace_scope === 1 ? undefined : namespace_scope === 2 ? "" : fields.namespace } as unknown as SaveAlertRuleRequest);
    },
    remove: id => alertRuleService.DeleteAlertRule({ id }),
    prepare: row => ({ ...row, namespace_scope: row.namespace == null ? 1 : row.namespace === "" ? 2 : 3 }),
  },
};
