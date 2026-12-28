import { alertRecordService } from "../../api/manager/admin/v1/alert_record";
import { ElMessageBox } from "element-plus";
import { ChatDotRound, CircleCheck, CircleClose } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import { alertActionService } from "../../api/manager/admin/v1/alert_action";
import type { TableConfig, Row } from "../shared/types";

export const alertRecordTable: TableConfig = {
  title: "alert_record",
  fields: ["title", "name", "cluster_id", "namespace", "severity", "status", "reason", "acknowledged_by_name", "last_observed_at"],
  search: ["keyword", "cluster_id", "namespace"],
  page: async request => {
    const response = await alertRecordService.PageAlertRecord(request);
    return { items: (response.alert_records ?? []) as unknown as Row[], total: Number(response.total ?? 0) };
  },
  get: async id => await alertRecordService.GetAlertRecord({ id }) as unknown as Row,
  rowActions: [
    { key: "kube:alert-action:create", label: "manager.kube.acknowledge", icon: CircleCheck, visible: row => Number(row.status) === 2 && !row.acknowledged_by, run: row => handleAlert(row, 1) },
    { key: "kube:alert-action:create", label: "manager.kube.unacknowledge", icon: CircleClose, visible: row => Number(row.status) === 2 && Boolean(row.acknowledged_by), run: row => handleAlert(row, 2) },
    { key: "kube:alert-action:create", label: "manager.kube.comment", icon: ChatDotRound, run: row => handleAlert(row, 3) },
  ],
};

async function handleAlert(row: Row, action: 1 | 2 | 3) {
  const { value } = await ElMessageBox.prompt(t("manager.kube.field.remark"), String(row.title), {
    inputType: "textarea",
    inputValidator: value => value.length <= 1000 && (action !== 3 || value.length > 0) || t("manager.kube.invalid_remark"),
  });
  await alertActionService.CreateAlertAction({ alert_id: row.id, action_type: action, remark: value });
}
