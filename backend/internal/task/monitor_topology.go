package task

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"gorm.io/gen/field"
	"gorm.io/gorm/clause"
)

// ReconcileResourceEdges 从资源摘要和 owner 关系刷新基础结构拓扑边。
func (s *MonitorTask) ReconcileResourceEdges(ctx context.Context, cluster clusterScope, now time.Time) error {
	if s.resourceInfoRepo == nil || s.resourceEdgeRepo == nil || s.tx == nil {
		return errors.New("拓扑仓储未初始化")
	}
	var rows []struct {
		UID, Kind, Namespace, Name, Summary, Labels string
	}
	resourceQuery := s.resourceInfoRepo.Query(ctx).ResourceInfo.WithContext(ctx).Unscoped().Where(field.NewUnsafeFieldRaw("tenant_id=? AND cluster_id=? AND removed_at IS NULL", cluster.TenantID, cluster.ClusterID))
	err := resourceQuery.Select(field.NewUnsafeFieldRaw("uid,kind,namespace,name,summary,labels")).Scan(&rows)
	if err != nil {
		return err
	}
	return s.tx.Transaction(ctx, func(txCtx context.Context) error {
		_, err = s.resourceEdgeRepo.Query(txCtx).ResourceEdge.WithContext(txCtx).Where(field.NewUnsafeFieldRaw("tenant_id=? AND project_id=? AND cluster_id=?", cluster.TenantID, cluster.ProjectID, cluster.ClusterID)).Updates(map[string]any{"valid_to": now})
		if err != nil {
			return err
		}
		upsertEdge := func(fromUID, toUID, relationType, source, confidence, coverage string) error {
			if fromUID == "" || toUID == "" || fromUID == toUID {
				return nil
			}
			edge := models.ResourceEdge{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ClusterID, FromUID: fromUID, ToUID: toUID, RelationType: relationType, Source: source, Confidence: confidence, ObservedAt: now, ValidFrom: now, CoverageStatus: coverage, CreatedAt: now, UpdatedAt: now}
			return s.resourceEdgeRepo.Query(txCtx).ResourceEdge.WithContext(txCtx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "tenant_id"}, {Name: "project_id"}, {Name: "cluster_id"}, {Name: "from_uid"}, {Name: "to_uid"}, {Name: "relation_type"}, {Name: "source"}}, DoUpdates: clause.Assignments(map[string]any{"observed_at": now, "valid_from": now, "valid_to": nil, "updated_at": now, "coverage_status": coverage})}).Create(&edge)
		}
		for _, row := range rows {
			owner := extractSummaryString(row.Summary, "owner_uid")
			if err = upsertEdge(owner, row.UID, "owner", "owner_reference", "high", "complete"); err != nil {
				return err
			}
			var summary map[string]any
			if row.Summary != "" && json.Unmarshal([]byte(row.Summary), &summary) != nil {
				summary = nil
			}
			if row.Kind == "Service" {
				selector, ok := summary["service_selector"].(map[string]any)
				if ok && len(selector) > 0 {
					for _, target := range rows {
						if target.Kind != "Pod" || target.Namespace != row.Namespace || !labelsMatch(selector, target.Labels) {
							continue
						}
						if err = upsertEdge(row.UID, target.UID, "selector", "service_selector", "high", "complete"); err != nil {
							return err
						}
					}
				}
			}
			if row.Kind == "Ingress" {
				backends, ok := summary["ingress_backends"].([]any)
				if ok {
					for _, item := range backends {
						backend, ok := item.(map[string]any)
						if !ok {
							continue
						}
						serviceName := stringValue(backend["service_name"])
						serviceNamespace := stringValue(backend["service_namespace"])
						if serviceNamespace == "" {
							serviceNamespace = row.Namespace
						}
						for _, target := range rows {
							if target.Kind != "Service" || target.Name != serviceName || target.Namespace != serviceNamespace {
								continue
							}
							if err = upsertEdge(row.UID, target.UID, "backend", "ingress_backend", "high", "complete"); err != nil {
								return err
							}
						}
					}
				}
			}
		}
		return nil
	})
}

func extractSummaryString(summary, key string) string {
	var fields map[string]any
	if json.Unmarshal([]byte(summary), &fields) != nil {
		return ""
	}
	return stringValue(fields[key])
}

func labelsMatch(selector map[string]any, labelsJSON string) bool {
	var labels map[string]string
	if json.Unmarshal([]byte(labelsJSON), &labels) != nil {
		return false
	}
	for key, value := range selector {
		want, ok := value.(string)
		if !ok || labels[key] != want {
			return false
		}
	}
	return true
}
