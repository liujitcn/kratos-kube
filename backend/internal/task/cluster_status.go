package task

import (
	"context"
	"time"

	"gorm.io/gorm/clause"
)

// saveStatus 使用独立的有限期限保存集群状态，保留上次有效观测时间。
func (s *MonitorTask) saveStatus(ctx context.Context, values map[string]any) error {
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return s.db.WithContext(saveCtx).Table("cluster_status").Clauses(clause.OnConflict{DoUpdates: clause.Assignments(values)}).Create(values).Error
}
