package admin

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/liujitcn/kratos-core/errorsx"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kube/backend/internal/task"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	k8syaml "k8s.io/apimachinery/pkg/util/yaml"
)

// applicationExternalRef 保存外部交付来源的稳定资源身份。
type applicationExternalRef struct {
	ResourceID string `json:"resource_id"`
	UID        string `json:"uid"`
}

// RegisterDiscoveredClusterService 将已授权的外部交付来源登记为应用，并保存当前观测版本。
func (s *ClusterServiceDeliveryCase) RegisterDiscoveredClusterService(ctx context.Context, req *adminv1.RegisterDiscoveredClusterServiceRequest) (*adminv1.ClusterServiceDetail, error) {
	if req.Code == "" || len(req.Code) > 64 || req.Name == "" || len(req.Name) > 100 {
		return nil, errorsx.InvalidArgument("应用编码或名称无效")
	}
	row, err := s.resources.GetResourceInfo(ctx, &adminv1.GetResourceInfoRequest{Id: req.ResourceId})
	if err != nil {
		return nil, err
	}
	var cluster *adminv1.ClusterInfo
	cluster, err = getRow[adminv1.ClusterInfo](ctx, s.BaseCase, new(s.clusters.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped(), s.clusters, clusterinfoRead, row.ClusterId)
	if err != nil {
		return nil, err
	}
	var identity *authdata.UserTokenPayload
	var tenant, project int64
	identity, tenant, project, err = authorizeProject(ctx, s.BaseCase, s.platform, cluster.TenantId, cluster.ProjectId)
	if err != nil {
		return nil, err
	}
	if cluster.Status != 1 || row.Namespace == "" || row.RemovedAt != "" {
		return nil, errorsx.InvalidArgument("外部应用来源不可用")
	}
	var labels map[string]string
	if row.Labels != "" {
		if err = json.Unmarshal([]byte(row.Labels), &labels); err != nil {
			return nil, errorsx.Internal("资源标签记录异常")
		}
	}
	if labels["kratos-kube.io/deployment-id"] != "" {
		return nil, errorsx.InvalidArgument("资源已由平台应用管理")
	}
	var source, revision string
	var objects []*unstructured.Unstructured
	source, revision, objects, err = s.discoveredSnapshot(ctx, row)
	if err != nil {
		return nil, err
	}
	app := &models.ClusterService{TenantID: tenant, ProjectID: project, Code: req.Code, Name: req.Name, Source: source, Status: 1, CreatedBy: identity.UserId, UpdatedBy: identity.UserId}
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		// 锁定来源行，避免并发重复登记。已删除的应用允许重新登记。
		resources := s.resources.resourceInfoRepo.Query(ctx).ResourceInfo
		if _, err = resources.WithContext(ctx).Where(resources.ID.Eq(parseApplicationID(row.Id))).Clauses(clause.Locking{Strength: "UPDATE"}).Take(); err != nil {
			return err
		}
		q := s.deployments.Query(ctx).ClusterServiceDeployment
		var deployments []*models.ClusterServiceDeployment
		deployments, err = q.WithContext(ctx).Where(q.ClusterID.Eq(parseApplicationID(row.ClusterId)), q.Namespace.Eq(row.Namespace), q.Status.Neq(6)).Find()
		if err != nil {
			return err
		}
		for _, deployment := range deployments {
			var ref applicationExternalRef
			if json.Unmarshal([]byte(deployment.ManagedResources), &ref) == nil && ref.ResourceID == row.Id {
				return errorsx.InvalidArgument("来源已登记为平台应用")
			}
		}
		if err = s.services.Query(ctx).ClusterService.WithContext(ctx).Create(app); err != nil {
			return err
		}
		var ref []byte
		ref, err = json.Marshal(applicationExternalRef{ResourceID: row.Id, UID: row.Uid})
		if err != nil {
			return err
		}
		deployment := &models.ClusterServiceDeployment{ClusterServiceID: app.ID, ClusterID: parseApplicationID(row.ClusterId), Namespace: row.Namespace, ManagedResources: string(ref), Status: 3, CreatedBy: identity.UserId, UpdatedBy: identity.UserId}
		if err = q.WithContext(ctx).Create(deployment); err != nil {
			return err
		}
		return s.saveDiscoveredSnapshot(ctx, app, deployment, identity.UserId, revision, objects)
	})
	if err != nil {
		return nil, err
	}
	return s.GetClusterService(ctx, &adminv1.GetClusterServiceRequest{Id: strconv.FormatInt(app.ID, 10)})
}

// SyncDiscoveredClusterService 将外部来源的当前实际版本同步为不可变快照。
func (s *ClusterServiceDeliveryCase) SyncDiscoveredClusterService(ctx context.Context, req *adminv1.GetClusterServiceRequest) (*adminv1.ClusterServiceDetail, error) {
	detail, err := s.GetClusterService(ctx, req)
	if err != nil {
		return nil, err
	}
	if !applicationExternal(detail.Application.Source) || len(detail.Deployments) != 1 || detail.Deployments[0].SourceResourceId == "" {
		return nil, errorsx.InvalidArgument("应用没有可同步的外部交付来源")
	}
	view := detail.Deployments[0]
	var row *adminv1.ResourceInfo
	row, err = s.resources.GetResourceInfo(ctx, &adminv1.GetResourceInfoRequest{Id: view.SourceResourceId})
	if err != nil {
		return nil, err
	}
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		app, identity, err := s.lockApplication(ctx, req.Id)
		if err != nil {
			return err
		}
		q := s.deployments.Query(ctx).ClusterServiceDeployment
		var deployment *models.ClusterServiceDeployment
		deployment, err = q.WithContext(ctx).Where(q.ID.Eq(parseApplicationID(view.Id)), q.ClusterServiceID.Eq(app.ID), q.Status.Eq(3)).Take()
		if err != nil {
			return err
		}
		var ref applicationExternalRef
		if err = json.Unmarshal([]byte(deployment.ManagedResources), &ref); err != nil || ref.ResourceID != row.Id || ref.UID != row.Uid {
			return errorsx.InvalidArgument("外部交付来源身份已变化")
		}
		var source, revision string
		var objects []*unstructured.Unstructured
		source, revision, objects, err = s.discoveredSnapshot(ctx, row)
		if err != nil {
			return err
		}
		if source != app.Source {
			return errorsx.InvalidArgument("外部交付类型已改变")
		}
		return s.saveDiscoveredSnapshot(ctx, app, deployment, identity.UserId, revision, objects)
	})
	if err != nil {
		return nil, err
	}
	return s.GetClusterService(ctx, req)
}

// discoveredSnapshot 读取真实来源，并生成脱敏的资源版本快照，外部控制器继续负责发布。
func (s *ClusterServiceDeliveryCase) discoveredSnapshot(ctx context.Context, row *adminv1.ResourceInfo) (string, string, []*unstructured.Unstructured, error) {
	if row.RemovedAt != "" || row.Namespace == "" {
		return "", "", nil, errorsx.InvalidArgument("外部交付资源已不存在")
	}
	source := "observed"
	switch row.ApiGroup {
	case "helm.storage":
		source = "helm"
	case "argoproj.io", "helm.toolkit.fluxcd.io", "kustomize.toolkit.fluxcd.io":
		source = "gitops"
	}
	result, err := s.monitor.ReadResourceManifest(ctx, task.ManifestTarget{ClusterID: parseApplicationID(row.ClusterId), Group: row.ApiGroup, Version: row.ApiVersion, Resource: row.ApiResource, Kind: row.Kind, Namespace: row.Namespace, Name: row.Name, UID: row.Uid})
	if err != nil {
		return "", "", nil, err
	}
	if result.ManagedByApplication {
		return "", "", nil, errorsx.InvalidArgument("资源已由平台应用管理")
	}
	revision := result.SourceRevision
	if source == "helm" {
		revision = result.HelmRevision
	}
	if revision == "" {
		return "", "", nil, errorsx.InvalidArgument("外部交付版本尚未可用")
	}
	var objects []*unstructured.Unstructured
	objects, err = externalSnapshotResources(row, result.YAML, source, revision)
	return source, revision, objects, err
}

// saveDiscoveredSnapshot 保存或复用同一外部来源版本，更新登记实例的已观测版本。
func (s *ClusterServiceDeliveryCase) saveDiscoveredSnapshot(ctx context.Context, app *models.ClusterService, deployment *models.ClusterServiceDeployment, user int64, revision string, objects []*unstructured.Unstructured) error {
	versionName := revision
	if len(versionName) > 64 {
		versionName = fmt.Sprintf("sha256-%x", sha256.Sum256([]byte(revision)))[:64]
	}
	q := s.versions.Query(ctx).ClusterServiceVersion
	version, err := q.WithContext(ctx).Where(q.ClusterServiceID.Eq(app.ID), q.Version.Eq(versionName)).Take()
	var id int64
	if errors.Is(err, gorm.ErrRecordNotFound) {
		var created *adminv1.ClusterServiceVersion
		created, err = s.saveApplicationResourceVersion(ctx, &models.ClusterServiceVersion{ClusterServiceID: app.ID, Version: versionName, Status: 1, CreatedBy: user, UpdatedBy: user}, objects)
		if err != nil {
			return err
		}
		id = parseApplicationID(created.Id)
		now := time.Now()
		_, err = q.WithContext(ctx).Where(q.ID.Eq(id)).Updates(map[string]any{"status": 2, "published_at": now, "updated_at": now})
		if err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else {
		id = version.ID
	}
	d := s.deployments.Query(ctx).ClusterServiceDeployment
	_, err = d.WithContext(ctx).Where(d.ID.Eq(deployment.ID)).Updates(map[string]any{"desired_version_id": id, "current_version_id": id, "updated_by": user, "updated_at": time.Now()})
	return err
}

// applicationExternal 判断应用是否由外部交付来源提供版本。
func applicationExternal(source string) bool {
	return source == "helm" || source == "gitops" || source == "observed"
}

// externalSnapshotResources 将脱敏后的多资源投影拆分保存，保留外部资源的命名空间。
func externalSnapshotResources(row *adminv1.ResourceInfo, manifest, source, revision string) ([]*unstructured.Unstructured, error) {
	var objects []*unstructured.Unstructured
	decoder := k8syaml.NewYAMLOrJSONDecoder(strings.NewReader(manifest), 4096)
	var err error
	for {
		obj := &unstructured.Unstructured{}
		err = decoder.Decode(&obj.Object)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errorsx.Internal("外部来源清单无效")
		}
		if len(obj.Object) == 0 {
			continue
		}
		if obj.GetAPIVersion() == "" || obj.GetKind() == "" || obj.GetName() == "" {
			return nil, errorsx.Internal("外部来源清单无效")
		}
		for _, key := range []string{"uid", "resourceVersion", "creationTimestamp", "managedFields", "ownerReferences", "generation"} {
			unstructured.RemoveNestedField(obj.Object, "metadata", key)
		}
		objects = append(objects, obj)
	}
	if source == "helm" {
		root := &unstructured.Unstructured{}
		root.SetAPIVersion("helm.storage/v1")
		root.SetKind("HelmRelease")
		root.SetName(row.Name)
		root.SetNamespace(row.Namespace)
		objects = append([]*unstructured.Unstructured{root}, objects...)
	}
	if len(objects) == 0 {
		return nil, errorsx.Internal("外部来源清单无效")
	}
	objects[0].SetAnnotations(map[string]string{"kratos-kube.io/source-revision": revision, "kratos-kube.io/source-namespace": row.Namespace})
	return objects, nil
}
