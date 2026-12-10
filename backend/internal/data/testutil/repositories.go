package testutil

import (
	"testing"

	kitgorm "github.com/liujitcn/kratos-kit/database/gorm"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"gorm.io/gorm"
)

// Repositories 汇总测试使用的生成仓储。
type Repositories struct {
	Tx                       gendata.Transaction
	AlertAction              *gendata.AlertActionRepository
	AlertRecord              *gendata.AlertRecordRepository
	AlertRule                *gendata.AlertRuleRepository
	AssessmentItem           *gendata.AssessmentItemRepository
	AssessmentTask           *gendata.AssessmentTaskRepository
	ClusterCredential        *gendata.ClusterCredentialRepository
	ClusterDataSource        *gendata.ClusterDataSourceRepository
	ClusterInfo              *gendata.ClusterInfoRepository
	ClusterStatus            *gendata.ClusterStatusRepository
	ClusterService           *gendata.ClusterServiceRepository
	ClusterServiceVersion    *gendata.ClusterServiceVersionRepository
	ClusterServiceConfig     *gendata.ClusterServiceConfigRepository
	ClusterServiceDeployment *gendata.ClusterServiceDeploymentRepository
	OperationRecord          *gendata.OperationRecordRepository
	ResourceChange           *gendata.ResourceChangeRepository
	ResourceCollection       *gendata.ResourceCollectionRepository
	ResourceEvent            *gendata.ResourceEventRepository
	ResourceInfo             *gendata.ResourceInfoRepository
}

// NewRepositories 使用测试数据库构建与正式环境相同的生成仓储。
func NewRepositories(t *testing.T, db *gorm.DB) (*Repositories, *data.PlatformReferences) {
	t.Helper()
	clients := map[string]*kitgorm.Client{kitgorm.DefaultClientName: {DB: db}}
	provider, err := gendata.NewData(clients)
	if err != nil {
		t.Fatal(err)
	}
	var platform *data.PlatformReferences
	platform, err = data.NewPlatformReferences(clients)
	if err != nil {
		t.Fatal(err)
	}
	return &Repositories{
		Tx:                       gendata.NewTransaction(provider),
		AlertAction:              gendata.NewAlertActionRepository(provider),
		AlertRecord:              gendata.NewAlertRecordRepository(provider),
		AlertRule:                gendata.NewAlertRuleRepository(provider),
		AssessmentItem:           gendata.NewAssessmentItemRepository(provider),
		AssessmentTask:           gendata.NewAssessmentTaskRepository(provider),
		ClusterCredential:        gendata.NewClusterCredentialRepository(provider),
		ClusterDataSource:        gendata.NewClusterDataSourceRepository(provider),
		ClusterInfo:              gendata.NewClusterInfoRepository(provider),
		ClusterStatus:            gendata.NewClusterStatusRepository(provider),
		ClusterService:           gendata.NewClusterServiceRepository(provider),
		ClusterServiceVersion:    gendata.NewClusterServiceVersionRepository(provider),
		ClusterServiceConfig:     gendata.NewClusterServiceConfigRepository(provider),
		ClusterServiceDeployment: gendata.NewClusterServiceDeploymentRepository(provider),
		OperationRecord:          gendata.NewOperationRecordRepository(provider),
		ResourceChange:           gendata.NewResourceChangeRepository(provider),
		ResourceCollection:       gendata.NewResourceCollectionRepository(provider),
		ResourceEvent:            gendata.NewResourceEventRepository(provider),
		ResourceInfo:             gendata.NewResourceInfoRepository(provider),
	}, platform
}
