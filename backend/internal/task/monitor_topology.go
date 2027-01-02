package task

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
)

type edgeKey struct {
	from, to, relation, source string
}

// ReconcileResourceEdges 在集群锁内比较拓扑快照，只关闭消失的边并保留连续生效时间。
func (s *MonitorTask) ReconcileResourceEdges(ctx context.Context, cluster clusterScope, now time.Time) error {
	if s.resourceInfoRepo == nil || s.resourceEdgeRepo == nil || s.tx == nil {
		return errors.New("拓扑仓储未初始化")
	}
	return s.tx.Transaction(ctx, func(txCtx context.Context) error {
		err := s.lockProjectionCluster(txCtx, cluster)
		if err != nil {
			return err
		}
		r := s.resourceInfoRepo.Query(txCtx).ResourceInfo
		var rows []*models.ResourceInfo
		rows, err = r.WithContext(txCtx).Select(r.UID, r.APIGroup, r.Kind, r.Namespace, r.Name, r.Summary, r.Labels).
			Where(r.TenantID.Eq(cluster.TenantID), r.ClusterID.Eq(cluster.ClusterID), r.RemovedAt.IsNull()).Find()
		if err != nil {
			return err
		}
		edges := resourceEdges(rows)
		q := s.resourceEdgeRepo.Query(txCtx).ResourceEdge
		var previous []*models.ResourceEdge
		previous, err = q.WithContext(txCtx).Select(q.ID, q.FromUID, q.ToUID, q.RelationType, q.Source, q.ValidTo).
			Where(q.TenantID.Eq(cluster.TenantID), q.ProjectID.Eq(cluster.ProjectID), q.ClusterID.Eq(cluster.ClusterID)).Order(q.ValidTo, q.ID.Desc()).Find()
		if err != nil {
			return err
		}
		// 兼容旧库的普通索引，重复的活动边只保留一条。
		var ongoing, reopened, closed []int64
		for _, edge := range previous {
			key := edgeKey{edge.FromUID, edge.ToUID, edge.RelationType, edge.Source}
			if _, found := edges[key]; found {
				delete(edges, key)
				if edge.ValidTo == nil {
					ongoing = append(ongoing, edge.ID)
				} else {
					reopened = append(reopened, edge.ID)
				}
			} else if edge.ValidTo == nil {
				closed = append(closed, edge.ID)
			}
		}
		for _, update := range []struct {
			ids    []int64
			values map[string]any
		}{
			{ongoing, map[string]any{"observed_at": now, "updated_at": now}},
			{reopened, map[string]any{"observed_at": now, "updated_at": now, "valid_from": now, "valid_to": nil}},
			{closed, map[string]any{"valid_to": now, "updated_at": now}},
		} {
			for ids := range slices.Chunk(update.ids, 1000) {
				_, err = q.WithContext(txCtx).Where(q.ID.In(ids...)).Updates(update.values)
				if err != nil {
					return err
				}
			}
		}
		if len(edges) == 0 {
			return nil
		}
		added := make([]*models.ResourceEdge, 0, len(edges))
		for key := range edges {
			added = append(added, &models.ResourceEdge{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ClusterID, FromUID: key.from, ToUID: key.to, RelationType: key.relation, Source: key.source, Confidence: "high", ObservedAt: now, ValidFrom: now, CoverageStatus: "complete", CreatedAt: now, UpdatedAt: now})
		}
		return q.WithContext(txCtx).CreateInBatches(added, 500)
	})
}

// resourceEdges 按命名空间索引 Pod 和 Service，每个资源只解析一次摘要和标签。
func resourceEdges(rows []*models.ResourceInfo) map[edgeKey]struct{} {
	type pod struct {
		uid    string
		labels map[string]string
	}
	pods := make(map[string][]pod)
	services := make(map[string]string)
	for _, row := range rows {
		if row.APIGroup != "" {
			continue
		}
		switch row.Kind {
		case "Pod":
			var labels map[string]string
			if json.Unmarshal([]byte(row.Labels), &labels) == nil && len(labels) != 0 {
				pods[row.Namespace] = append(pods[row.Namespace], pod{row.UID, labels})
			}
		case "Service":
			services[row.Namespace+"/"+row.Name] = row.UID
		}
	}
	edges := make(map[edgeKey]struct{})
	add := func(from, to, relation, source string) {
		if from != "" && to != "" && from != to {
			edges[edgeKey{from, to, relation, source}] = struct{}{}
		}
	}
	for _, row := range rows {
		var summary struct {
			Owner    string            `json:"owner_uid"`
			Selector map[string]string `json:"service_selector"`
			Backends []struct {
				Name      string `json:"service_name"`
				Namespace string `json:"service_namespace"`
			} `json:"ingress_backends"`
		}
		if json.Unmarshal([]byte(row.Summary), &summary) != nil {
			continue
		}
		add(summary.Owner, row.UID, "owner", "owner_reference")
		switch {
		case row.APIGroup == "" && row.Kind == "Service" && len(summary.Selector) != 0:
		targets:
			for _, target := range pods[row.Namespace] {
				for key, want := range summary.Selector {
					if got, exists := target.labels[key]; !exists || got != want {
						continue targets
					}
				}
				add(row.UID, target.uid, "selector", "service_selector")
			}
		case row.APIGroup == "networking.k8s.io" && row.Kind == "Ingress":
			for _, backend := range summary.Backends {
				if backend.Namespace == "" {
					backend.Namespace = row.Namespace
				}
				add(row.UID, services[backend.Namespace+"/"+backend.Name], "backend", "ingress_backend")
			}
		}
	}
	return edges
}
