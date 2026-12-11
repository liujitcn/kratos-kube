import { alertActionService } from "../../api/manager/admin/v1/alert_action";
import type { TableConfig, Row } from "./types";

export const alertActionTable: TableConfig = {
  title: "alert_action",
  fields: ["alert_id", "cluster_id", "action_type", "user_id", "remark", "occurred_at"],
  search: ["keyword", "cluster_id"],
  page: async request => {
    const response = await alertActionService.PageAlertAction(request);
    return { items: (response.alert_actions ?? []) as unknown as Row[], total: Number(response.total ?? 0) };
  },
  get: async id => await alertActionService.GetAlertAction({ id }) as unknown as Row,
};
