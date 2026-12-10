package data

import (
	"os"
	"sync"
	"testing"

	configv1 "github.com/liujitcn/kratos-kit/api/gen/go/config/v1"
	"github.com/liujitcn/kratos-kit/database/gorm"
	_ "github.com/liujitcn/kratos-kit/database/gorm/driver/mysql"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"gorm.io/gorm/schema"
)

// TestModelsMySQL 验证业务模型注册和空库自动建表，供独立 MySQL 集成测试使用。
func TestModelsMySQL(t *testing.T) {
	models := Models()
	if len(models) != 18 {
		t.Fatalf("业务模型数量 = %d，期望 18", len(models))
	}
	dsn := os.Getenv("KUBE_MODEL_TEST_MYSQL")
	if dsn == "" {
		t.Skip("未配置独立模型迁移测试库")
	}
	client, cleanup, err := gorm.NewGormClient(&configv1.Data_Database{
		Driver: "mysql", Source: dsn, EnableMigrate: true,
	}, gorm.WithMigrateModels(models...))
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	for _, model := range models {
		if !client.Migrator().HasTable(model) {
			t.Errorf("模型 %T 未自动创建表", model)
		}
	}
}

// TestClusterProjectUniqueIndex 验证一个租户项目只能对应一份未删除的集群接入配置。
func TestClusterProjectUniqueIndex(t *testing.T) {
	parsed, err := schema.Parse(&models.ClusterInfo{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	index := parsed.LookIndex("unique_cluster_project")
	if index == nil || index.Class != "UNIQUE" || len(index.Fields) != 2 || index.Fields[0].Field.DBName != "project_id" || index.Fields[1].Field.DBName != "deleted_at" {
		t.Fatal("缺少项目集群一对一约束")
	}
}
