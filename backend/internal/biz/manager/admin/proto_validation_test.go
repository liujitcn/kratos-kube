package admin

import (
	"encoding/json"
	"strings"
	"testing"

	"buf.build/go/protovalidate"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	appv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/app/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// TestProtoValidation 验证管理端和移动端请求的参数约束及默认值。
func TestProtoValidation(t *testing.T) {
	for _, tt := range []struct {
		name    string
		request proto.Message
		valid   bool
	}{
		{"详情ID必填", &adminv1.GetResourceInfoRequest{}, false},
		{"详情ID不能为非数字", &adminv1.GetResourceInfoRequest{Id: "abc"}, false},
		{"有效ID", &adminv1.GetResourceInfoRequest{Id: "123"}, true},
		{"全部授权集群命名空间选项", &adminv1.OptionResourceNamespaceRequest{}, true},
		{"有效集群命名空间选项", &adminv1.OptionResourceNamespaceRequest{ClusterId: "123"}, true},
		{"无效集群命名空间选项", &adminv1.OptionResourceNamespaceRequest{ClusterId: "abc"}, false},
		{"默认分页", &adminv1.PageResourceInfoRequest{PageNum: 1, PageSize: 20}, true},
		{"缺少页码", &adminv1.PageResourceInfoRequest{PageSize: 20}, false},
		{"缺少页大小", &adminv1.PageResourceInfoRequest{PageNum: 1}, false},
		{"页大小越界", &adminv1.PageResourceInfoRequest{PageNum: 1, PageSize: 101}, false},
		{"有效健康状态集合", &adminv1.PageResourceInfoRequest{PageNum: 1, PageSize: 20, HealthStatuses: []int32{1, 3, 4, 7}}, true},
		{"重复健康状态", &adminv1.PageResourceInfoRequest{PageNum: 1, PageSize: 20, HealthStatuses: []int32{3, 3}}, false},
		{"无效健康状态", &adminv1.PageResourceInfoRequest{PageNum: 1, PageSize: 20, HealthStatuses: []int32{8}}, false},
		{"管理端命名空间超长", &adminv1.PageResourceInfoRequest{PageNum: 1, PageSize: 20, Namespace: new(strings.Repeat("x", 64))}, false},
		{"管理端筛选集群级资源", &adminv1.PageResourceInfoRequest{PageNum: 1, PageSize: 20, Namespace: new("")}, true},
		{"管理端命名空间格式错误", &adminv1.PageResourceInfoRequest{PageNum: 1, PageSize: 20, Namespace: new("Invalid.Namespace")}, false},
		{"管理端有效命名空间", &adminv1.PageResourceInfoRequest{PageNum: 1, PageSize: 20, Namespace: new("team-1")}, true},
		{"容量分析非法命名空间", &adminv1.GetCapacityRecommendationsRequest{ClusterId: "1", Namespace: "-default"}, false},
		{"容量分析全部命名空间", &adminv1.GetCapacityRecommendationsRequest{ClusterId: "1"}, true},
		{"移动端非法命名空间", &appv1.ListResourceRequest{PageNum: 1, PageSize: 20, Namespace: "team_1"}, false},
		{"移动端全部命名空间", &appv1.ListResourceRequest{PageNum: 1, PageSize: 20}, true},
		{"管理端无效容器名称", &adminv1.ReadPodLogRequest{Id: "1", Container: "app."}, false},
		{"移动端无效容器名称", &appv1.ReadPodLogRequest{Id: "1", Container: "APP"}, false},
		{"移动端默认容器", &appv1.ReadPodLogRequest{Id: "1"}, true},
		{"管理端上次容器日志", &adminv1.ReadPodLogRequest{Id: "1", Container: "app", Previous: new(true)}, true},
		{"移动端上次容器日志", &appv1.ReadPodLogRequest{Id: "1", Container: "app", Previous: new(true)}, true},
		{"管理端关键词超长", &adminv1.PageResourceInfoRequest{PageNum: 1, PageSize: 20, Keyword: strings.Repeat("字", 254)}, false},
		{"管理端容器名超长", &adminv1.ReadPodLogRequest{Id: "1", Container: strings.Repeat("a", 64)}, false},
		{"移动端资源类型超长", &appv1.ListResourceRequest{PageNum: 1, PageSize: 20, Kind: strings.Repeat("x", 129)}, false},
		{"移动端UID超长", &appv1.ListResourceRequest{PageNum: 1, PageSize: 20, ResourceUid: strings.Repeat("x", 129)}, false},
		{"移动端容器名超长", &appv1.ReadPodLogRequest{Id: "1", Container: strings.Repeat("x", 64)}, false},
		{"负数分页", &adminv1.PageResourceInfoRequest{PageSize: 20, PageNum: -1}, false},
		{"筛选未就绪节点", &adminv1.PageResourceInfoRequest{PageNum: 1, PageSize: 20, NodeReady: "false"}, true},
		{"非法节点状态", &adminv1.PageResourceInfoRequest{PageNum: 1, PageSize: 20, NodeSchedulable: "invalid"}, false},
		{"无效凭据表单", &adminv1.SaveClusterCredentialRequest{}, false},
		{"修改凭据保留密文", &adminv1.SaveClusterCredentialRequest{Id: "1", TenantId: "2", ProjectId: "3", Name: "集群凭据", CredentialType: 1, Status: 1}, true},
		{"未填写新凭据", &adminv1.SaveClusterCredentialRequest{TenantId: "2", ProjectId: "3", Name: "集群凭据", CredentialType: 1, Status: 1}, false},
		{"无效动作", &adminv1.CreateAlertActionRequest{AlertId: "1", ActionType: 4}, false},
		{"备注不能为空", &adminv1.CreateAlertActionRequest{AlertId: "1", ActionType: 3}, false},
		{"重启不需要副本数", &adminv1.RunWorkloadOperationRequest{OperationKey: "test", ResourceId: "1", ExpectedVersion: "2", Action: "restart"}, true},
		{"扩缩容必须提供副本数", &adminv1.RunWorkloadOperationRequest{OperationKey: "test", ResourceId: "1", ExpectedVersion: "2", Action: "scale"}, false},
		{"缩容为零", &adminv1.RunWorkloadOperationRequest{OperationKey: "test", ResourceId: "1", ExpectedVersion: "2", Action: "scale", Replicas: new(int32)}, true},
		{"有效资源创建", &adminv1.CreateManifestRequest{OperationKey: "create-1", ClusterId: "1", Namespace: "default", ManifestContentSecret: "apiVersion: apps/v1"}, true},
		{"资源创建命名空间必填", &adminv1.CreateManifestRequest{OperationKey: "create-1", ClusterId: "1", ManifestContentSecret: "apiVersion: apps/v1"}, false},
		{"资源创建命名空间无效", &adminv1.CreateManifestRequest{OperationKey: "create-1", ClusterId: "1", Namespace: "Invalid", ManifestContentSecret: "apiVersion: apps/v1"}, false},
		{"资源创建清单必填", &adminv1.CreateManifestRequest{OperationKey: "create-1", ClusterId: "1", Namespace: "default"}, false},
		{"移动端默认资源查询", &appv1.ListResourceRequest{PageNum: 1, PageSize: 20}, true},
		{"告警接口不支持资源视图", &appv1.ListAlertRequest{View: "resources", PageNum: 1, PageSize: 20}, false},
		{"告警接口支持历史视图", &appv1.ListAlertRequest{View: "history_alerts", PageNum: 1, PageSize: 20}, true},
		{"事件列表独立分页", &appv1.ListEventRequest{PageNum: 1, PageSize: 20}, true},
		{"移动端无效详情ID", &appv1.GetResourceRequest{}, false},
		{"移动端非法指标范围", &appv1.GetMetricTrendRequest{Hours: 2}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := protovalidate.Validate(tt.request)
			if (err == nil) != tt.valid {
				t.Fatalf("valid=%v, err=%v", tt.valid, err)
			}
		})
	}
}

// TestSensitiveRequestFields 验证历史 JSON 输入仍可解析，且日志使用的字段名符合两个底座脱敏规则。
func TestSensitiveRequestFields(t *testing.T) {
	for _, tt := range []struct {
		message    proto.Message
		legacyJSON string
		field      string
	}{
		{&adminv1.SaveClusterCredentialRequest{}, `{"secret":"test-value"}`, "credential_content_secret"},
		{&adminv1.CreateManifestRequest{}, `{"manifest_secret":"test-value"}`, "manifest_content_secret"},
	} {
		err := protojson.Unmarshal([]byte(tt.legacyJSON), tt.message)
		if err != nil {
			t.Fatal(err)
		}
		var wireJSON, auditJSON []byte
		wireJSON, err = (protojson.MarshalOptions{UseProtoNames: true}).Marshal(tt.message)
		if err != nil {
			t.Fatal(err)
		}
		auditJSON, err = json.Marshal(tt.message)
		if err != nil {
			t.Fatal(err)
		}
		for _, raw := range [][]byte{wireJSON, auditJSON} {
			if !strings.Contains(string(raw), tt.field) || !strings.Contains(string(raw), "test-value") || !strings.Contains(tt.field, "content") || !strings.HasSuffix(tt.field, "secret") {
				t.Fatal("敏感字段命名或历史输入兼容性错误")
			}
		}
	}
}
