import { alertActionService } from "../../api/manager/admin/v1/alert_action";
import type { TableConfig, Row } from "../shared/types";

export const alertActionTable: TableConfig = {
  title: "alert_action",
  fields: ["action_type", "cluster_id", "alert_name", "user_name", "remark", "occurred_at"],
  search: ["keyword", "cluster_id"],
  page: async request => {
    const response = await alertActionService.PageAlertAction(request);
    return { items: (response.alert_actions ?? []) as unknown as Row[], total: Number(response.total ?? 0) };
  },
  get: async id => await alertActionService.GetAlertAction({ id }) as unknown as Row,
};
