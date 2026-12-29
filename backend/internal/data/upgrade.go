package data

import "time"

// ApplicationUpgrade 持久化实例策略、检测进度和正在执行的升级计划，配置中不保存凭据。
type ApplicationUpgrade struct {
	DeploymentID       int64     `gorm:"primaryKey;autoIncrement:false"`
	ApplicationID      int64     `gorm:"not null;index"`
	UserTenantID       int64     `gorm:"not null"`
	UserID             int64     `gorm:"not null"`
	Revision           int64     `gorm:"not null"`
	Enabled            bool      `gorm:"not null;index:upgrade_due,priority:1"`
	NextCheckAt        time.Time `gorm:"not null;index:upgrade_due,priority:2"`
	CheckedAt          *time.Time
	Policy             string `gorm:"type:json;not null"`
	Phase              string `gorm:"size:32;not null"`
	Message            string `gorm:"size:512"`
	CurrentImage       string `gorm:"type:text"`
	LatestTag          string `gorm:"size:128"`
	BaseVersionID      int64
	CandidateVersionID int64
	OperationID        int64
	Plan               string `gorm:"type:text"`
	UpdatedAt          time.Time
}

// TableName 固定升级策略表名，与其他业务表命名保持一致。
func (*ApplicationUpgrade) TableName() string { return "cluster_service_upgrade" }
