import type { Component } from "vue";
import type { SearchProps } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import type { PageAlertActionRequest } from "../../rpc/manager/admin/v1/alert_action";
import type { PageAlertRecordRequest } from "../../rpc/manager/admin/v1/alert_record";
import type { PageAlertRuleRequest } from "../../rpc/manager/admin/v1/alert_rule";
import type { PageAssessmentItemRequest } from "../../rpc/manager/admin/v1/assessment_item";
import type { PageAssessmentTaskRequest } from "../../rpc/manager/admin/v1/assessment_task";
import type { PageClusterCredentialRequest } from "../../rpc/manager/admin/v1/cluster_credential";
import type { PageClusterDataSourceRequest } from "../../rpc/manager/admin/v1/cluster_data_source";
import type { PageClusterInfoRequest } from "../../rpc/manager/admin/v1/cluster_info";
import type { PageClusterStatusRequest } from "../../rpc/manager/admin/v1/cluster_status";
import type { PageOperationRecordRequest } from "../../rpc/manager/admin/v1/operation_record";
import type { PageResourceChangeRequest } from "../../rpc/manager/admin/v1/resource_change";
import type { PageResourceCollectionRequest } from "../../rpc/manager/admin/v1/resource_collection";
import type { PageResourceEventRequest } from "../../rpc/manager/admin/v1/resource_event";
import type { PageResourceInfoRequest } from "../../rpc/manager/admin/v1/resource_info";
import type { PageIssueRequest } from "../../rpc/manager/admin/v1/issue";

export type KubePageFilters = PageAlertActionRequest & PageAlertRecordRequest & PageAlertRuleRequest & PageAssessmentItemRequest & PageAssessmentTaskRequest & PageClusterCredentialRequest & PageClusterDataSourceRequest & PageClusterInfoRequest & PageClusterStatusRequest & PageOperationRecordRequest & PageResourceChangeRequest & PageResourceCollectionRequest & PageResourceEventRequest & PageResourceInfoRequest & Partial<Pick<PageIssueRequest, "lifecycle_status">>;
import type { ProFormField } from "@liujitcn/kratos-admin-core/components/ProForm/interface";

export interface Row {
  id: string;
  [key: string]: unknown;
}

export interface TableConfig {
  title: string;
  fields: string[];
  /** 仅用于搜索、不展示为表格列的字段。 */
  searchOnly?: string[];
  /** 是否在表格搜索区显示租户 / 集群范围选择。 */
  showScopeSearch?: boolean;
  /** 详情抽屉打开时默认激活的 Tab。 */
  initialDetailTab?: string;
  detailComponent?: Component;
  search?: string[];
  searchConfig?: Record<string, SearchProps>;
  filters?: Partial<KubePageFilters>;
  page: (request: KubePageFilters) => Promise<{ items: Row[]; total: number }>;
  get: (id: string) => Promise<Row>;
  rowActions?: {
    key: string;
    label: string;
    icon?: Component;
    visible?: (row: Row) => boolean;
    /** 返回需要在详情抽屉展示的字段，普通操作无需返回。 */
    run: (row: Row) => Promise<Record<string, unknown> | void>;
  }[];
  manifestAction?: { key: string; label: string };
  edit?: {
    permission: string;
    defaults: Record<string, unknown>;
    fields: ProFormField[];
    save: (data: Record<string, unknown>) => Promise<unknown>;
    remove: (id: string) => Promise<unknown>;
    prepare?: (row: Row) => Record<string, unknown>;
  };
}

/** 构造公共分页参数，未指定的可选筛选条件保持缺省。 */
export function pageRequest(params: Partial<KubePageFilters> = {}): KubePageFilters {
  return {
    tenant_id: "", project_id: "", cluster_id: "", kind: "", keyword: "", assessment_id: "", alert_id: "",
    page_num: 1, page_size: 20, health_statuses: [], resource_uid: "", related_uid: "", api_group: "", delivery_view: "", certificate_only: false, certificate_status: "", node_ready: "", node_schedulable: "",
    ...params,
  };
}
