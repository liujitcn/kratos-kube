package main

import (
	"context"
	"fmt"
	"slices"

	bi "github.com/liujitcn/kratos-admin/backend/api/gen/go/bi/admin/v1"
)

type dimension struct {
	column, code, name, kind string
}

type measure struct {
	code, name, expression, unit string
}

type source struct {
	code, name, table, description string
	dimensions                     []dimension
	measures                       []measure
}

var resourceFields = []dimension{
	{"namespace", "namespace", "命名空间", "string"},
	{"kind", "kind", "资源类型", "string"},
	{"name", "resource_name", "资源名称", "string"},
}

var severity = dimension{"severity", "severity", "严重程度（1 提示、2 警告、3 严重）", "number"}
var health = dimension{"health_status", "health_status", "健康状态（1 健康、2 收敛中、3 降级、4 异常、5 暂停、6 缺失、7 未知）", "number"}

var sources = []source{
	{"kube_clusters", "集群台账", "cluster_info", "按集群计数，含未采集的集群。创建时间指接入平台时间。实时就绪节点、Pod 和用量请查集群概况。",
		[]dimension{{"created_at", "created_at", "接入时间", "date"}},
		[]measure{{"cluster_count", "集群数", "COUNT(*)", "个"}}},
	{"kube_health", "集群健康", "cluster_status", "每个有状态记录的集群计一次，未采集的集群不在此源。按最后同步时间判断时效，不能推算历史存量。",
		[]dimension{{"connection_status", "connection_status", "连接状态（1 未知、2 在线、3 离线、4 认证失败、5 权限不足）", "number"}, health, {"kube_version", "kube_version", "Kubernetes 版本", "string"}, {"last_synced_at", "last_synced_at", "最后同步时间", "date"}},
		[]measure{{"observed_count", "已采集集群数", "COUNT(*)", "个"}}},
	{"kube_resources", "资源存量", "resource_info", "resource_count 已扣除移除记录，忽略计数为零的分组。工作负载筛 category=3，异常资源筛 health_status in [3,4,6]。仅表示当前存量。",
		append(slices.Clip(resourceFields), dimension{"category", "category", "资源分类（1 命名空间、2 节点、3 工作负载、4 网络、5 存储、6 配置、7 自定义、8 其他）", "number"}, health),
		[]measure{{"resource_count", "在用资源数", "COUNT(*) - COUNT(removed_at)", "个"}}},
	{"kube_alerts", "告警记录", "alert_record", "活动告警筛 status=2，历史筛 3、4。新增告警按 fired_at 统计实际触发记录，等待触发的记录没有触发时间。",
		append(slices.Clip(resourceFields), severity, dimension{"status", "status", "状态（1 等待、2 告警中、3 已恢复、4 已终止）", "number"}, dimension{"rule_name", "rule_name", "规则名称", "string"}, dimension{"fired_at", "fired_at", "首次触发时间", "date"}),
		[]measure{{"alert_count", "告警记录数", "COUNT(*)", "条"}, {"fired_count", "已触发记录数", "COUNT(fired_at)", "条"}}},
	{"kube_events", "资源事件", "resource_event", "按最后发生时间统计事件记录。警告事件筛 event_type=2，累计出现次数含本次查询区间以外的历史重复。",
		append(slices.Clip(resourceFields), dimension{"event_type", "event_type", "事件类型（1 普通、2 警告、3 其他）", "number"}, dimension{"reason", "reason", "原因编码", "string"}, dimension{"last_occurred_at", "last_occurred_at", "最后发生时间", "date"}),
		[]measure{{"event_count", "事件记录数", "COUNT(*)", "条"}, {"occurrences", "累计出现次数", "COALESCE(SUM(event_count),0)", "次"}}},
	{"kube_changes", "资源变更", "resource_change", "按观测时间统计变更记录。实际增删改筛 change_type in [1,2,3]，首次观测不代表资源刚创建。",
		append(slices.Clip(resourceFields), dimension{"change_type", "change_type", "变更类型（1 创建、2 更新、3 删除、4 首次观测）", "number"}, dimension{"change_category", "change_category", "分类（1 无、2 配置、3 状态、4 元数据、5 其他、6 混合）", "number"}, dimension{"observed_at", "observed_at", "变更观测时间", "date"}),
		[]measure{{"change_count", "变更记录数", "COUNT(*)", "条"}}},
	{"kube_issues", "异常项", "issue_info", "当前活动筛 lifecycle_status=active，待处理另筛 handling_status=open。新增按首次观测时间统计。累计发生次数含历史重复。按异常项计数，不与关联告警相加。",
		append(slices.Clip(resourceFields), severity, dimension{"category", "category", "异常分类（1 资源健康、2 告警、3 评估）", "number"}, dimension{"lifecycle_status", "lifecycle_status", "生命周期（active、recovered、unknown）", "string"}, dimension{"handling_status", "handling_status", "处理状态（open、acknowledged、suppressed）", "string"}, dimension{"first_observed_at", "first_observed_at", "首次观测时间", "date"}),
		[]measure{{"issue_count", "异常项数", "COUNT(*)", "项"}, {"occurrences", "累计发生次数", "COALESCE(SUM(occurrence_count),0)", "次"}}},
	{"kube_applications", "应用台账", "cluster_service", "统计应用定义数量。当前应用筛 deleted_at=0，启用另筛 status=1。发布次数和结果须查发布记录。",
		[]dimension{{"name", "application_name", "应用名称", "string"}, {"source", "source", "应用来源", "string"}, {"status", "status", "启用状态（1 启用、2 停用）", "number"}, {"deleted_at", "deleted_at", "删除时间戳（0 未删除）", "number"}, {"created_at", "created_at", "创建时间", "date"}},
		[]measure{{"application_count", "应用数", "COUNT(*)", "个"}}},
}

// syncSources 仅创建缺失的数据源。模型保存失败时仅续建同一预设的初始空模型。
func syncSources(ctx context.Context, client bi.BiSourceServiceHTTPClient, apply bool) error {
	existing := make(map[string]*bi.BiSource)
	var err error
	for page := int64(1); ; page++ {
		var result *bi.PageBiSourceResponse
		result, err = client.PageBiSource(ctx, &bi.PageBiSourceRequest{Code: "kube_", PageNum: page, PageSize: 100})
		if err != nil {
			return fmt.Errorf("读取问数数据源: %w", err)
		}
		for _, item := range result.Sources {
			existing[item.Code] = item
		}
		if page*100 >= int64(result.Total) {
			break
		}
	}
	for _, s := range sources {
		description := s.description + " 按项目名称分组，重名时加项目编号。启用项目筛 project_status=1 且 project_deleted_at=0。"
		if s.table != "cluster_service" {
			description += " 当前启用集群另筛 cluster_status=1 且 cluster_deleted_at=0，按集群名称展示。"
		}
		item := existing[s.code]
		if item != nil && (item.ModelConfigured || item.Version != 1 || item.Status != 2 || item.SourceName != "default" || item.Host != "" || item.Name != s.name || item.Description != description) {
			fmt.Println("保留已有数据源", s.code)
			continue
		}
		fmt.Println("配置数据源", s.code, s.name)
		if !apply {
			continue
		}
		if item == nil {
			item, err = client.CreateBiSource(ctx, &bi.CreateBiSourceRequest{Source: &bi.BiSourceForm{Code: s.code, Name: s.name, Description: description, SourceName: "default", MaxRows: 500, Status: 2}})
			if err != nil {
				return fmt.Errorf("创建数据源 %s: %w", s.code, err)
			}
		}
		var schema *bi.ListBiSourceTablesResponse
		schema, err = client.ListBiSourceTables(ctx, &bi.ListBiSourceTablesRequest{Id: item.Id})
		if err != nil {
			return fmt.Errorf("读取 %s 表结构: %w", s.code, err)
		}
		keys := make(map[string]string)
		for _, table := range schema.Tables {
			keys[table.Name] = table.Key
		}
		var model *bi.BiSourceModel
		model, err = s.model(keys)
		if err != nil {
			return err
		}
		_, err = client.SaveBiSourceModel(ctx, &bi.SaveBiSourceModelRequest{Id: item.Id, Model: model, ExpectedSourceVersion: item.Version})
		if err != nil {
			return fmt.Errorf("保存 %s 语义模型: %w", s.code, err)
		}
	}
	return nil
}

// model 用底座发现的表标识构造多对一关联。观测表没有项目列时保留租户级限制。
func (s source) model(keys map[string]string) (*bi.BiSourceModel, error) {
	tables := []string{s.table}
	if s.table != "cluster_info" && s.table != "cluster_service" {
		tables = append(tables, "cluster_info")
	}
	tables = append(tables, "base_tenant_project")
	model := &bi.BiSourceModel{BaseTable: keys[s.table], ReportTimezone: "Asia/Shanghai"}
	for i, table := range tables {
		key := keys[table]
		if key == "" {
			return nil, fmt.Errorf("%s 缺少表 %s", s.code, table)
		}
		t := &bi.BiSourceModelTable{Key: key, TenantColumn: "tenant_id", X: int32(i) * 360, Y: 40}
		fields := s.dimensions
		if i > 0 {
			fields = nil
		}
		switch table {
		case "issue_info", "cluster_service":
			t.ProjectColumn = "project_id"
		case "cluster_info":
			t.ProjectColumn = "project_id"
			fields = append(slices.Clip(fields), dimension{"id", "cluster_id", "集群编号", "number"}, dimension{"name", "cluster_name", "集群名称", "string"}, dimension{"environment", "environment", "环境", "string"}, dimension{"region", "region", "区域", "string"}, dimension{"status", "cluster_status", "集群启用状态（1 启用、2 停用）", "number"}, dimension{"deleted_at", "cluster_deleted_at", "集群删除时间戳（0 未删除）", "number"})
		case "base_tenant_project":
			t.ProjectColumn = "id"
			fields = []dimension{{"id", "project_id", "项目编号", "number"}, {"name", "project_name", "项目名称", "string"}, {"status", "project_status", "项目启用状态（1 启用、2 停用）", "number"}, {"deleted_at", "project_deleted_at", "项目删除时间戳（0 未删除）", "number"}}
		}
		model.Tables = append(model.Tables, t)
		if i > 0 {
			column := "project_id"
			if table == "cluster_info" {
				column = "cluster_id"
			}
			model.Relations = append(model.Relations, &bi.BiSourceRelation{LeftTable: keys[tables[i-1]], LeftColumn: column, RightTable: key, RightColumn: "id", JoinType: "inner"})
		}
		for _, d := range fields {
			model.Dimensions = append(model.Dimensions, &bi.BiSourceDimension{Table: key, Column: d.column, Code: d.code, Name: d.name, Type: d.kind, Filterable: true})
		}
	}
	for _, m := range s.measures {
		model.Measures = append(model.Measures, &bi.BiSourceMeasure{Code: m.code, Name: m.name, Expression: m.expression, Unit: m.unit, Type: "number"})
	}
	return model, nil
}
