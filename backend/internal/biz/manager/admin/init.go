package admin

import "github.com/google/wire"

// ProviderSet 提供管理端业务依赖。
var ProviderSet = wire.NewSet(NewClusterCredentialCase, NewClusterInfoCase, NewClusterStatusCase, NewClusterDataSourceCase, NewResourceCollectionCase, NewResourceInfoCase, NewResourceEventCase, NewResourceChangeCase, NewAlertRuleCase, NewAlertRecordCase, NewAlertActionCase, NewOperationRecordCase, NewAssessmentTaskCase, NewAssessmentItemCase, NewIssueCase, NewTopologyCase, NewClusterInsightCase, NewMetricsCase, NewClusterServiceCase)
