import { operationRecordService } from "../../api/manager/admin/v1/operation_record";
import type { TableConfig, Row } from "../shared/types";

export const operationRecordTable: TableConfig = {
  title: "operation_record",
  fields: ["name", "kind", "cluster_id", "namespace", "action", "status", "created_by_name", "started_at", "completed_at"],
  search: ["keyword", "cluster_id", "namespace", "kind"],
  page: async request => {
    const response = await operationRecordService.PageOperationRecord(request);
    return { items: (response.operation_records ?? []) as unknown as Row[], total: Number(response.total ?? 0) };
  },
  get: async id => await operationRecordService.GetOperationRecord({ id }) as unknown as Row,
};
