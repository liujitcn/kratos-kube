// Package testutil 为业务集成测试提供回滚事务和独立的项目授权样本。
package testutil

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/liujitcn/kratos-kit/auth/authn/engine"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	kitgorm "github.com/liujitcn/kratos-kit/database/gorm"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// MySQL 使用已完成迁移的独立测试库，每个用例结束时回滚样本。
func MySQL(t *testing.T) (*gorm.DB, *data.Data, map[string]*kitgorm.Client) {
	t.Helper()
	source := os.Getenv("KUBE_TEST_MYSQL")
	if source == "" {
		t.Skip("未配置独立 KUBE_TEST_MYSQL")
	}
	db, err := gorm.Open(mysql.Open(source), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	var pool *sql.DB
	pool, err = db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := pool.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	t.Cleanup(func() {
		if rollbackErr := tx.Rollback().Error; rollbackErr != nil {
			t.Error(rollbackErr)
		}
	})
	clients := map[string]*kitgorm.Client{kitgorm.DefaultClientName: {DB: tx}}
	var repos *data.Data
	repos, err = data.NewData(clients)
	if err != nil {
		t.Fatal(err)
	}
	return tx, repos, clients
}

// ProjectContext 准备同租户两个项目和另一个租户的集群，仅授权第一个项目。
func ProjectContext(t *testing.T, tx *gorm.DB) context.Context {
	t.Helper()
	now := time.Now()
	for i, tenant := range []int64{710, 710, 720} {
		id := int64(71001 + i)
		name := []string{"scope-a", "scope-b", "scope-c"}[i]
		err := tx.Table("base_tenant_project").Create(map[string]any{"id": id, "tenant_id": tenant, "name": name, "code": name, "remark": "", "status": 1, "sort": 1, "created_by": 1, "updated_by": 1, "created_at": now, "updated_at": now, "deleted_at": 0}).Error
		if err != nil {
			t.Fatal(err)
		}
		err = tx.Table("cluster_info").Create(map[string]any{"id": id, "tenant_id": tenant, "project_id": id, "code": name, "name": name, "auth_type": 2}).Error
		if err != nil {
			t.Fatal(err)
		}
	}
	user := authdata.UserTokenPayload{TenantId: 710, TenantCode: "tenant", RoleCode: "mgr", UserId: 42, TenantProjects: []authdata.TenantProjectScope{{TenantId: 710, ProjectId: []int64{71001}}}}
	return engine.ContextWithAuthClaims(t.Context(), user.MakeAuthClaims())
}
