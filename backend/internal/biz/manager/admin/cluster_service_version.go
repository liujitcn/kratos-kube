package admin

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/liujitcn/kratos-core/errorsx"
	"github.com/liujitcn/kratos-kit/sdk"
	"github.com/liujitcn/kratos-kit/secretcrypto"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kube/backend/internal/task"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/yaml"
)

// PreviewClusterServiceManifest 将清单拆分为独立资源并隐藏敏感资源内容。
func (s *ClusterServiceCase) PreviewClusterServiceManifest(ctx context.Context, req *adminv1.PreviewClusterServiceManifestRequest) (*adminv1.ClusterServiceResources, error) {
	objects, err := task.ParseApplicationManifest(req.ManifestContentSecret)
	if err != nil {
		return nil, errorsx.InvalidArgument(err.Error())
	}
	result := &adminv1.ClusterServiceResources{}
	for i, obj := range objects {
		var row *adminv1.ClusterServiceResource
		row, err = applicationResourceView(obj, int32(i))
		if err != nil {
			return nil, err
		}
		result.Resources = append(result.Resources, row)
	}
	return result, nil
}

// SaveClusterServiceVersion 保存应用的草稿版本并维护完整资源快照。
func (s *ClusterServiceCase) SaveClusterServiceVersion(ctx context.Context, req *adminv1.SaveClusterServiceVersionRequest) (*adminv1.ClusterServiceVersion, error) {
	var result *adminv1.ClusterServiceVersion
	err := s.tx.Transaction(ctx, func(ctx context.Context) error {
		row, identity, err := s.lockApplication(ctx, req.ClusterServiceId)
		if err != nil {
			return err
		}
		if applicationExternal(row.Source) {
			return errorsx.InvalidArgument("外部应用版本由实际交付来源同步")
		}
		result, err = s.saveDraft(ctx, row, identity.UserId, req)
		return err
	})
	return result, err
}

// saveDraft 在应用行锁保护下创建或编辑草稿，可复制已保存的资源及保留未修改配置。
func (s *ClusterServiceCase) saveDraft(ctx context.Context, app *models.ClusterService, user int64, req *adminv1.SaveClusterServiceVersionRequest) (*adminv1.ClusterServiceVersion, error) {
	if req.Version == "" || len(req.Version) > 64 || len(req.Remark) > 500 {
		return nil, errorsx.InvalidArgument("应用版本或说明无效")
	}
	if req.Id != "" && req.BaseVersionId != "" {
		return nil, errorsx.InvalidArgument("编辑已有版本不能重新选择基础版本")
	}
	q := s.versions.Query(ctx).ClusterServiceVersion
	version := &models.ClusterServiceVersion{ClusterServiceID: app.ID, Version: req.Version, Remark: req.Remark, Status: 1, CreatedBy: user, UpdatedBy: user}
	var err error
	var baseID int64
	if req.Id != "" {
		version, err = q.WithContext(ctx).Where(q.ID.Eq(parseApplicationID(req.Id)), q.ClusterServiceID.Eq(app.ID)).Take()
		if err != nil {
			return nil, errorsx.ResourceNotFound("应用草稿不存在")
		}
		if version.Status != 1 || version.Digest != req.ExpectedDigest {
			return nil, errorsx.InvalidArgument("版本已发布或草稿已经变更，请刷新")
		}
		baseID = version.ID
	} else if req.BaseVersionId != "" {
		var base *models.ClusterServiceVersion
		base, err = q.WithContext(ctx).Where(q.ID.Eq(parseApplicationID(req.BaseVersionId)), q.ClusterServiceID.Eq(app.ID)).Take()
		if err != nil {
			return nil, errorsx.ResourceNotFound("基础版本不存在")
		}
		baseID = base.ID
	}
	var objects []*unstructured.Unstructured
	if baseID != 0 {
		var base []applicationResourceSnapshot
		base, err = s.loadApplicationResources(ctx, baseID)
		if err != nil {
			return nil, err
		}
		if !req.ReplaceResources {
			for _, item := range base {
				objects = append(objects, item.object)
			}
		} else {
			retained := make(map[string]bool, len(req.RetainedResourceHashes))
			for _, hash := range req.RetainedResourceHashes {
				if retained[hash] {
					return nil, errorsx.InvalidArgument("资源保留标识重复")
				}
				retained[hash] = true
			}
			for _, item := range base {
				if retained[item.row.IdentityHash] {
					objects = append(objects, item.object)
					delete(retained, item.row.IdentityHash)
				}
			}
			if len(retained) > 0 {
				return nil, errorsx.InvalidArgument("待保留资源已不存在")
			}
		}
	} else if len(req.RetainedResourceHashes) > 0 {
		return nil, errorsx.InvalidArgument("没有可保留的基础版本")
	}
	if req.ManifestContentSecret != "" {
		if !req.ReplaceResources {
			return nil, errorsx.InvalidArgument("更新清单时必须明确替换资源")
		}
		var parsed []*unstructured.Unstructured
		parsed, err = task.ParseApplicationManifest(req.ManifestContentSecret)
		if err != nil {
			return nil, errorsx.InvalidArgument(err.Error())
		}
		objects = append(objects, parsed...)
	}
	version.Version, version.Remark, version.UpdatedBy = req.Version, req.Remark, user
	return s.saveApplicationResourceVersion(ctx, version, objects)
}

// saveApplicationResourceVersion 保存版本资源快照，平台与外部来源共享加密和身份校验逻辑。
func (s *ClusterServiceCase) saveApplicationResourceVersion(ctx context.Context, version *models.ClusterServiceVersion, objects []*unstructured.Unstructured) (*adminv1.ClusterServiceVersion, error) {
	if len(objects) > 200 {
		return nil, errorsx.InvalidArgument("应用资源数量超过限制")
	}
	key, err := applicationManifestKey(ctx)
	if err != nil {
		return nil, err
	}
	// 摘要使用有密钥的计算方式，避免低熵敏感配置被通过摘要推测。
	digest := hmac.New(sha256.New, key)
	seen := make(map[string]bool, len(objects))
	snapshots := make([]applicationResourceSnapshot, 0, len(objects))
	for _, obj := range objects {
		hash := applicationResourceIdentity(obj)
		if seen[hash] {
			return nil, errorsx.InvalidArgument("应用清单包含重复资源")
		}
		seen[hash] = true
		var raw []byte
		raw, err = json.Marshal(obj.Object)
		if err != nil {
			return nil, err
		}
		snapshots = append(snapshots, applicationResourceSnapshot{row: &models.ClusterServiceConfig{APIVersion: obj.GetAPIVersion(), APIGroup: obj.GroupVersionKind().Group, Kind: obj.GetKind(), Name: obj.GetName(), IdentityHash: hash, Sort: int32(len(snapshots))}, object: obj, raw: raw})
		digest.Write(raw)
		digest.Write([]byte{0})
	}
	version.Digest = fmt.Sprintf("%x", digest.Sum(nil))
	q := s.versions.Query(ctx).ClusterServiceVersion
	version.UpdatedAt = time.Now()
	if version.ID == 0 {
		err = q.WithContext(ctx).Create(version)
	} else {
		_, err = q.WithContext(ctx).Where(q.ID.Eq(version.ID)).Updates(map[string]any{"version": version.Version, "remark": version.Remark, "digest": version.Digest, "updated_by": version.UpdatedBy, "updated_at": version.UpdatedAt})
	}
	if err != nil {
		return nil, err
	}
	configQuery := s.configs.Query(ctx).ClusterServiceConfig
	_, err = configQuery.WithContext(ctx).Where(configQuery.ClusterServiceVersionID.Eq(version.ID)).Delete()
	if err != nil {
		return nil, err
	}
	for _, snapshot := range snapshots {
		row := snapshot.row
		row.ClusterServiceVersionID = version.ID
		row.Manifest, err = secretcrypto.EncryptFieldEnvelope(key, applicationManifestAAD(version.ID, row.IdentityHash), string(snapshot.raw))
		if err != nil {
			return nil, err
		}
		if err = configQuery.WithContext(ctx).Create(row); err != nil {
			return nil, err
		}
	}
	return applicationVersionView(version), nil
}

// GetClusterServiceVersion 查询已授权的版本及独立资源配置。
func (s *ClusterServiceCase) GetClusterServiceVersion(ctx context.Context, req *adminv1.GetClusterServiceVersionRequest) (*adminv1.ClusterServiceVersionDetail, error) {
	version, err := s.readApplicationVersion(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	var resources []applicationResourceSnapshot
	resources, err = s.loadApplicationResources(ctx, version.ID)
	if err != nil {
		return nil, err
	}
	result := &adminv1.ClusterServiceVersionDetail{Version: applicationVersionView(version)}
	for _, resource := range resources {
		var view *adminv1.ClusterServiceResource
		view, err = applicationResourceView(resource.object, resource.row.Sort)
		if err != nil {
			return nil, err
		}
		view.Id = strconv.FormatInt(resource.row.ID, 10)
		view.ClusterServiceVersionId = req.Id
		result.Resources = append(result.Resources, view)
	}
	return result, nil
}

// PublishClusterServiceVersion 发布并冻结已确认的非空草稿版本。
func (s *ClusterServiceCase) PublishClusterServiceVersion(ctx context.Context, req *adminv1.GetClusterServiceVersionRequest) (*adminv1.ClusterServiceVersion, error) {
	version, err := s.readApplicationVersion(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		app, identity, err := s.lockApplication(ctx, strconv.FormatInt(version.ClusterServiceID, 10))
		if err != nil {
			return err
		}
		if applicationExternal(app.Source) {
			return errorsx.InvalidArgument("外部应用版本由实际交付来源同步")
		}
		q := s.versions.Query(ctx).ClusterServiceVersion
		version, err = q.WithContext(ctx).Where(q.ID.Eq(version.ID), q.ClusterServiceID.Eq(version.ClusterServiceID)).Take()
		if err != nil {
			return err
		}
		if version.Digest != req.ExpectedDigest || version.Status != 1 {
			return errorsx.InvalidArgument("版本已经发布或草稿发生变更")
		}
		configQuery := s.configs.Query(ctx).ClusterServiceConfig
		var count int64
		count, err = configQuery.WithContext(ctx).Where(configQuery.ClusterServiceVersionID.Eq(version.ID)).Count()
		if err != nil {
			return err
		}
		if count == 0 {
			return errorsx.InvalidArgument("空版本不能发布")
		}
		now := time.Now()
		_, err = q.WithContext(ctx).Where(q.ID.Eq(version.ID), q.Status.Eq(1)).Updates(map[string]any{"status": 2, "published_at": now, "updated_at": now, "updated_by": identity.UserId})
		if err != nil {
			return err
		}
		version.Status, version.PublishedAt, version.UpdatedAt, version.UpdatedBy = 2, &now, now, identity.UserId
		return nil
	})
	if err != nil {
		return nil, err
	}
	return applicationVersionView(version), nil
}

// CompareClusterServiceVersion 对比同一应用版本中的资源新增、修改与删除。
func (s *ClusterServiceCase) CompareClusterServiceVersion(ctx context.Context, req *adminv1.CompareClusterServiceVersionRequest) (*adminv1.CompareClusterServiceVersionResponse, error) {
	source, err := s.readApplicationVersion(ctx, req.SourceId)
	if err != nil {
		return nil, err
	}
	var target *models.ClusterServiceVersion
	target, err = s.readApplicationVersion(ctx, req.TargetId)
	if err != nil {
		return nil, err
	}
	if source.ClusterServiceID != target.ClusterServiceID {
		return nil, errorsx.InvalidArgument("只能对比同一应用的版本")
	}
	var left, right []applicationResourceSnapshot
	left, err = s.loadApplicationResources(ctx, source.ID)
	if err != nil {
		return nil, err
	}
	right, err = s.loadApplicationResources(ctx, target.ID)
	if err != nil {
		return nil, err
	}
	old := make(map[string]applicationResourceSnapshot, len(left))
	for _, row := range left {
		old[row.row.IdentityHash] = row
	}
	result := &adminv1.CompareClusterServiceVersionResponse{}
	for _, row := range right {
		before, exists := old[row.row.IdentityHash]
		delete(old, row.row.IdentityHash)
		if exists && slices.Equal(before.raw, row.raw) {
			continue
		}
		diff := &adminv1.ClusterServiceResourceDifference{IdentityHash: row.row.IdentityHash, Change: "added"}
		diff.Target, err = applicationResourceView(row.object, row.row.Sort)
		if err != nil {
			return nil, err
		}
		if exists {
			diff.Change = "modified"
			diff.Source, err = applicationResourceView(before.object, before.row.Sort)
			if err != nil {
				return nil, err
			}
		}
		result.Differences = append(result.Differences, diff)
	}
	for _, row := range left {
		if _, exists := old[row.row.IdentityHash]; !exists {
			continue
		}
		var view *adminv1.ClusterServiceResource
		view, err = applicationResourceView(row.object, row.row.Sort)
		if err != nil {
			return nil, err
		}
		result.Differences = append(result.Differences, &adminv1.ClusterServiceResourceDifference{IdentityHash: row.row.IdentityHash, Change: "removed", Source: view})
	}
	return result, nil
}

// readApplicationVersion 读取版本并依据所属应用验证权限。
func (s *ClusterServiceCase) readApplicationVersion(ctx context.Context, id string) (*models.ClusterServiceVersion, error) {
	parsed, err := positiveID(id)
	if err != nil {
		return nil, err
	}
	q := s.versions.Query(ctx).ClusterServiceVersion
	var version *models.ClusterServiceVersion
	version, err = q.WithContext(ctx).Where(q.ID.Eq(parsed)).Take()
	if err != nil {
		return nil, errorsx.ResourceNotFound("应用版本不存在或无访问权限")
	}
	appQuery := s.services.Query(ctx).ClusterService
	_, err = getRow[adminv1.ClusterService](ctx, s.BaseCase, new(appQuery.WithContext(ctx).DO).Unscoped(), s.clusters, clusterServiceRead, strconv.FormatInt(version.ClusterServiceID, 10))
	if err != nil {
		return nil, err
	}
	return version, nil
}

// applicationResourceSnapshot 表示加密持久化前或解密后的资源快照。
type applicationResourceSnapshot struct {
	row    *models.ClusterServiceConfig
	object *unstructured.Unstructured
	raw    []byte
}

// loadApplicationResources 按版本读取并解密独立资源快照。
func (s *ClusterServiceCase) loadApplicationResources(ctx context.Context, versionID int64) ([]applicationResourceSnapshot, error) {
	q := s.configs.Query(ctx).ClusterServiceConfig
	rows, err := q.WithContext(ctx).Where(q.ClusterServiceVersionID.Eq(versionID)).Order(q.Sort, q.ID).Find()
	if err != nil {
		return nil, err
	}
	var key []byte
	key, err = applicationManifestKey(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]applicationResourceSnapshot, 0, len(rows))
	for _, row := range rows {
		var raw string
		raw, err = secretcrypto.DecryptFieldEnvelope(key, applicationManifestAAD(versionID, row.IdentityHash), row.Manifest)
		if err != nil {
			return nil, err
		}
		obj := &unstructured.Unstructured{}
		if err = obj.UnmarshalJSON([]byte(raw)); err != nil {
			return nil, err
		}
		if applicationResourceIdentity(obj) != row.IdentityHash {
			return nil, errorsx.Internal("资源快照身份校验失败")
		}
		result = append(result, applicationResourceSnapshot{row: row, object: obj, raw: []byte(raw)})
	}
	return result, nil
}

// applicationManifestKey 派生应用资源快照的独立加密密钥。
func applicationManifestKey(ctx context.Context) ([]byte, error) {
	key := sdk.Runtime.GetKey()
	if key == nil {
		return nil, errorsx.Internal("应用配置加密密钥未初始化")
	}
	return key.Derive(ctx, "kratos-kube:application:manifest")
}

// applicationManifestAAD 将资源密文与所属版本及资源身份绑定。
func applicationManifestAAD(versionID int64, hash string) string {
	return fmt.Sprintf("cluster_service_config:%d:%s", versionID, hash)
}

// applicationResourceIdentity 计算资源身份，外部观测快照保留实际命名空间。
func applicationResourceIdentity(obj *unstructured.Unstructured) string {
	identity := []string{obj.GroupVersionKind().Group, obj.GetKind(), obj.GetName()}
	if obj.GetNamespace() != "" {
		identity = append(identity, obj.GetNamespace())
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(identity, "\x00"))))
}

// applicationVersionView 将版本记录转换为应用接口返回。
func applicationVersionView(row *models.ClusterServiceVersion) *adminv1.ClusterServiceVersion {
	result := &adminv1.ClusterServiceVersion{Id: strconv.FormatInt(row.ID, 10), ClusterServiceId: strconv.FormatInt(row.ClusterServiceID, 10), Version: row.Version, Remark: row.Remark, Digest: row.Digest, Status: row.Status, CreatedBy: strconv.FormatInt(row.CreatedBy, 10), UpdatedBy: strconv.FormatInt(row.UpdatedBy, 10), CreatedAt: row.CreatedAt.Format(time.RFC3339Nano), UpdatedAt: row.UpdatedAt.Format(time.RFC3339Nano)}
	if row.PublishedAt != nil {
		result.PublishedAt = row.PublishedAt.Format(time.RFC3339Nano)
	}
	return result
}

// applicationResourceView 显示独立清单，隐藏 Secret 的数据及注解内容。
func applicationResourceView(obj *unstructured.Unstructured, sort int32) (*adminv1.ClusterServiceResource, error) {
	result := &adminv1.ClusterServiceResource{ApiVersion: obj.GetAPIVersion(), ApiGroup: obj.GroupVersionKind().Group, Kind: obj.GetKind(), Name: obj.GetName(), IdentityHash: applicationResourceIdentity(obj), Sort: sort, Sensitive: obj.GroupVersionKind().Group == "" && obj.GetKind() == "Secret"}
	data := obj.Object
	if result.Sensitive {
		data = map[string]any{"apiVersion": obj.GetAPIVersion(), "kind": obj.GetKind(), "metadata": map[string]any{"name": obj.GetName()}}
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	var content []byte
	content, err = yaml.JSONToYAML(encoded)
	if err != nil {
		return nil, err
	}
	result.Manifest = string(content)
	return result, nil
}
