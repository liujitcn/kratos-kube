import { assessmentTaskService } from "../../api/manager/admin/v1/assessment_task";
import type { TableConfig, Row } from "../shared/types";

export const assessmentTaskTable: TableConfig = {
  title: "assessment_task",
  fields: ["name", "cluster_id", "assessment_type", "current_version", "target_version", "status", "started_at", "completed_at"],
  search: ["keyword", "cluster_id"],
  page: async request => {
    const response = await assessmentTaskService.PageAssessmentTask(request);
    return { items: (response.assessment_tasks ?? []) as unknown as Row[], total: Number(response.total ?? 0) };
  },
  get: async id => await assessmentTaskService.GetAssessmentTask({ id }) as unknown as Row,
};
