package v1

import "github.com/google/wire"

// ProviderSet 提供管理端服务依赖。
var ProviderSet = wire.NewSet(NewClusterCredentialService, NewClusterInfoService, NewClusterStatusService, NewClusterDataSourceService, NewResourceCollectionService, NewResourceInfoService, NewResourceEventService, NewResourceChangeService, NewAlertRuleService, NewAlertRecordService, NewAlertActionService, NewOperationRecordService, NewAssessmentTaskService, NewAssessmentItemService, NewIssueService, NewTopologyService, NewClusterInsightService, NewMetricsService, NewClusterServiceService)
