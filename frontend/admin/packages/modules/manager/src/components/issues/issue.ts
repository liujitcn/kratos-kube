import { defineAsyncComponent } from "vue";
import { issueService } from "../../api/manager/admin/v1/issue";
import type { TableConfig, Row } from "../shared/types";

export const issueTable: TableConfig = {
  title: "issue",
  fields: ["name", "kind", "cluster_id", "namespace", "category", "code", "severity", "latest_summary", "last_observed_at"],
  search: ["keyword", "cluster_id", "namespace", "kind"],
  filters: { lifecycle_status: 1 },
  detailComponent: defineAsyncComponent(() => import("./IssueDetail.vue")),
  /** 异常项用枚举零值表示不限，资源和告警接口则按传入值精确筛选。 */
  page: async request => {
    const response = await issueService.PageIssue({ category: 0, severity: 0, lifecycle_status: 0, ...request });
    return { items: (response.issues ?? []) as unknown as Row[], total: Number(response.total ?? 0) };
  },
  get: async id => await issueService.GetIssue({ id }) as unknown as Row,
};
