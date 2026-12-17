import { assessmentItemService } from "../../api/manager/admin/v1/assessment_item";
import type { TableConfig, Row } from "../shared/types";

export const assessmentItemTable: TableConfig = {
  title: "assessment_item",
  fields: ["name", "cluster_id", "check_code", "category", "severity", "result", "message"],
  search: ["keyword", "cluster_id"],
  page: async request => {
    const response = await assessmentItemService.PageAssessmentItem(request);
    return { items: (response.assessment_items ?? []) as unknown as Row[], total: Number(response.total ?? 0) };
  },
  get: async id => await assessmentItemService.GetAssessmentItem({ id }) as unknown as Row,
};
