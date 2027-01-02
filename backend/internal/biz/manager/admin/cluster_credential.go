package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/liujitcn/gorm-kit/repository"
	"github.com/liujitcn/kratos-core/biz"
	"github.com/liujitcn/kratos-core/errorsx"
	authdata "github.com/liujitcn/kratos-kit/auth/data"
	"github.com/liujitcn/kratos-kit/sdk"
	"github.com/liujitcn/kratos-kit/secretcrypto"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"github.com/liujitcn/kratos-kube/backend/internal/biz/manager/projectscope"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
	"github.com/liujitcn/kratos-kube/backend/internal/task"
	"github.com/liujitcn/kube-kit/client"
	"google.golang.org/protobuf/types/known/emptypb"
	"gorm.io/gen"
	"gorm.io/gen/field"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"k8s.io/client-go/rest"
)

// ClusterCredentialCase 提供cluster_credential业务查询。
type ClusterCredentialCase struct {
	*biz.BaseCase
	clusterCredentialRepo *gendata.ClusterCredentialRepository
	clusterDataSourceRepo *gendata.ClusterDataSourceRepository
	clusterInfoRepo       *gendata.ClusterInfoRepository
	tx                    gendata.Transaction
	platform              *data.PlatformReferences
}

// NewClusterCredentialCase 创建业务查询。
func NewClusterCredentialCase(
	baseCase *biz.BaseCase,
	clusterCredentialRepo *gendata.ClusterCredentialRepository,
	clusterDataSourceRepo *gendata.ClusterDataSourceRepository,
	clusterInfoRepo *gendata.ClusterInfoRepository,
	tx gendata.Transaction,
	platform *data.PlatformReferences,
) *ClusterCredentialCase {
	return &ClusterCredentialCase{
		BaseCase:              baseCase,
		clusterCredentialRepo: clusterCredentialRepo,
		clusterDataSourceRepo: clusterDataSourceRepo,
		clusterInfoRepo:       clusterInfoRepo,
		tx:                    tx,
		platform:              platform,
	}
}

// PageClusterCredential 分页查询授权记录。
func (s *ClusterCredentialCase) PageClusterCredential(ctx context.Context, req *adminv1.PageClusterCredentialRequest) (*adminv1.PageClusterCredentialResponse, error) {
	rows, total, err := pageRows[adminv1.ClusterCredential](ctx, s.BaseCase, new(s.clusterCredentialRepo.Query(ctx).ClusterCredential.WithContext(ctx).DO).Unscoped(), nil, clustercredentialRead, pageFilter{TenantId: req.TenantId, ProjectId: req.ProjectId, Keyword: req.Keyword, Status: req.Status, PageNum: req.PageNum, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	return &adminv1.PageClusterCredentialResponse{ClusterCredentials: rows, Total: total}, nil
}

// GetClusterCredential 查询指定授权记录。
func (s *ClusterCredentialCase) GetClusterCredential(ctx context.Context, req *adminv1.GetClusterCredentialRequest) (*adminv1.ClusterCredential, error) {
	return getRow[adminv1.ClusterCredential](ctx, s.BaseCase, new(s.clusterCredentialRepo.Query(ctx).ClusterCredential.WithContext(ctx).DO).Unscoped(), nil, clustercredentialRead, req.GetId())
}

// SaveClusterCredential 创建加密凭据或更新非敏感信息，空凭据内容表示保留现有密文。
func (s *ClusterCredentialCase) SaveClusterCredential(ctx context.Context, req *adminv1.SaveClusterCredentialRequest) (*adminv1.ClusterCredential, error) {
	identity, tenantID, projectID, err := authorizeProject(ctx, s.BaseCase, s.platform, req.TenantId, req.ProjectId)
	if err != nil {
		return nil, err
	}
	if req.Name == "" || len([]rune(req.Name)) > 100 || len([]rune(req.Remark)) > 500 || req.CredentialType < 1 || req.CredentialType > 2 || req.Status < 1 || req.Status > 2 {
		return nil, errorsx.InvalidArgument("凭据配置无效")
	}
	if req.Id == "" || req.CredentialContentSecret != "" {
		err = validateCredential(int32(req.CredentialType), req.CredentialContentSecret)
		if err != nil {
			return nil, err
		}
	}
	id := req.Id
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		row := models.ClusterCredential{TenantID: tenantID, ProjectID: projectID, Name: req.Name, CredentialType: int32(req.CredentialType), Remark: req.Remark, Status: int32(req.Status), CreatedBy: identity.UserId, UpdatedBy: identity.UserId}
		if id == "" {
			if err = s.clusterCredentialRepo.Create(ctx, &row); err != nil {
				return err
			}
			id = strconv.FormatInt(row.ID, 10)
		} else {
			if err = data.TakeProjection(new(s.clusterCredentialRepo.Query(ctx).ClusterCredential.WithContext(ctx).DO).Unscoped().Clauses(clause.Locking{Strength: "UPDATE"}).Where(field.NewUnsafeFieldRaw("id=? AND tenant_id=? AND project_id=? AND deleted_at=0", id, tenantID, projectID)), &row); errors.Is(err, gorm.ErrRecordNotFound) {
				return errorsx.ResourceNotFound("凭据不存在或归属不一致")
			}
			if err != nil {
				return err
			}
			if row.CredentialType != int32(req.CredentialType) {
				return errorsx.InvalidArgument("凭据类型不可变更")
			}
			if req.Status == 2 && row.Status != 2 {
				if err = s.credentialUnused(ctx, row.ID); err != nil {
					return err
				}
			}
		}
		values := map[string]any{"name": req.Name, "remark": req.Remark, "status": req.Status, "updated_by": identity.UserId, "updated_at": time.Now()}
		if req.CredentialContentSecret != "" {
			// 已登记的集群凭据轮换时逐一验证现有集群身份。
			if req.CredentialType == 1 && req.Id != "" {
				clusterQuery := s.clusterInfoRepo.Query(ctx).ClusterInfo
				var clusters []*models.ClusterInfo
				clusters, err = s.clusterInfoRepo.List(ctx, repository.Where(clusterQuery.CredentialID.Eq(row.ID), clusterQuery.TenantID.Eq(tenantID), clusterQuery.ProjectID.Eq(projectID)), repository.Clauses(clause.Locking{Strength: "UPDATE"}))
				if err != nil {
					return err
				}
				for _, cluster := range clusters {
					var config *rest.Config
					config, err = task.KubeconfigConnection([]byte(req.CredentialContentSecret), cluster.ContextName)
					if err != nil {
						return errorsx.InvalidArgument("新凭据不能连接原集群上下文")
					}
					if cluster.ClusterUID != "" {
						var kube *client.Client
						kube, err = client.New(config)
						if err != nil {
							return errorsx.InvalidArgument("无法创建集群客户端")
						}
						var uid string
						uid, err = task.ClusterIdentity(ctx, kube)
						if err != nil || uid != cluster.ClusterUID {
							return errorsx.InvalidArgument("新凭据无法验证原集群身份")
						}
					}
					_, err = clusterQuery.WithContext(ctx).Where(clusterQuery.ID.Eq(cluster.ID)).UpdateColumn(clusterQuery.APIServer, config.Host)
					if err != nil {
						return err
					}
				}
			}
			var cipher string
			cipher, err = encryptCredential(ctx, tenantID, projectID, row.ID, req.CredentialContentSecret)
			if err != nil {
				return err
			}
			values["secret_data"] = cipher
		}
		credentialQuery := s.clusterCredentialRepo.Query(ctx).ClusterCredential
		_, err = credentialQuery.WithContext(ctx).Where(credentialQuery.ID.Eq(row.ID)).Updates(values)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetClusterCredential(ctx, &adminv1.GetClusterCredentialRequest{Id: id})
}

// DeleteClusterCredential 删除无引用的项目凭据。
func (s *ClusterCredentialCase) DeleteClusterCredential(ctx context.Context, req *adminv1.DeleteClusterCredentialRequest) (*emptypb.Empty, error) {
	row, err := s.GetClusterCredential(ctx, &adminv1.GetClusterCredentialRequest{Id: req.Id})
	if err != nil {
		return nil, err
	}
	var identity *authdata.UserTokenPayload
	var tenantID, projectID int64
	identity, tenantID, projectID, err = authorizeProject(ctx, s.BaseCase, s.platform, row.TenantId, row.ProjectId)
	if err != nil {
		return nil, err
	}
	err = s.tx.Transaction(ctx, func(ctx context.Context) error {
		var credential models.ClusterCredential
		err = data.TakeProjection(new(s.clusterCredentialRepo.Query(ctx).ClusterCredential.WithContext(ctx).DO).Unscoped().Clauses(clause.Locking{Strength: "UPDATE"}).Where(field.NewUnsafeFieldRaw("id=? AND tenant_id=? AND project_id=? AND deleted_at=0", req.Id, tenantID, projectID)), &credential)
		if err != nil {
			return err
		}
		err = s.credentialUnused(ctx, credential.ID)
		if err != nil {
			return err
		}
		return deleteConfig(new(s.clusterCredentialRepo.Query(ctx).ClusterCredential.WithContext(ctx).DO).Unscoped(), req.Id, map[string]any{"tenant_id": tenantID, "project_id": projectID}, identity.UserId)
	})
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

// credentialUnused 防止删除或禁用仍被纳管集群和数据源引用的凭据。
func (s *ClusterCredentialCase) credentialUnused(ctx context.Context, id int64) error {
	for _, query := range []gen.Dao{new(s.clusterInfoRepo.Query(ctx).ClusterInfo.WithContext(ctx).DO).Unscoped(), new(s.clusterDataSourceRepo.Query(ctx).ClusterDataSource.WithContext(ctx).DO).Unscoped()} {
		count, err := query.Where(field.NewUnsafeFieldRaw("credential_id=? AND deleted_at=0", id)).Count()
		if err != nil {
			return err
		}
		if count > 0 {
			return errorsx.InvalidArgument("凭据仍被集群或数据源引用")
		}
	}
	return nil
}

// validateCredential 校验待加密凭据内容，不将原始内容返回给调用方。
func validateCredential(kind int32, raw string) error {
	if raw == "" || len(raw) > 1024*1024 {
		return errorsx.InvalidArgument("凭据内容为空或超出大小限制")
	}
	if kind == 1 {
		_, err := task.KubeconfigConnection([]byte(raw), "")
		if err != nil {
			return errorsx.InvalidArgument("Kubeconfig 格式或认证方式无效")
		}
		return nil
	}
	var config struct {
		Token    string `json:"token"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	err := json.Unmarshal([]byte(raw), &config)
	if err != nil || (config.Token == "" && (config.Username == "" || config.Password == "")) || (config.Token != "" && (config.Username != "" || config.Password != "")) {
		return errorsx.InvalidArgument("监控服务认证格式无效")
	}
	return nil
}

// encryptCredential 将凭据与所属项目、记录身份绑定后加密。
func encryptCredential(ctx context.Context, tenant, project, id int64, raw string) (string, error) {
	key := sdk.Runtime.GetKey()
	if key == nil {
		return "", errorsx.Internal("凭据密钥未初始化")
	}
	derived, err := key.Derive(ctx, "kratos-kube:cluster:credential")
	if err != nil {
		return "", err
	}
	return secretcrypto.EncryptFieldEnvelope(derived, fmt.Sprintf("cluster_credential:%d:%d:%d", tenant, project, id), raw)
}

// loadCredential 读取同项目已启用的指定类型凭据。
func loadCredential(ctx context.Context, repo *gendata.ClusterCredentialRepository, tenant, project int64, id string, kind int32) (*models.ClusterCredential, error) {
	_, err := positiveID(id)
	if err != nil {
		return nil, err
	}
	row := new(models.ClusterCredential)
	err = data.TakeProjection(new(repo.Query(ctx).ClusterCredential.WithContext(ctx).DO).Unscoped().Clauses(clause.Locking{Strength: "UPDATE"}).Where(field.NewUnsafeFieldRaw("id=? AND tenant_id=? AND project_id=? AND credential_type=? AND status=1 AND deleted_at=0", id, tenant, project, kind)), row)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errorsx.ResourceNotFound("凭据不存在、类型不符或未启用")
	}
	if err != nil {
		return nil, err
	}
	return row, nil
}

// decryptCredential 解密已验证归属的凭据。
func decryptCredential(ctx context.Context, row *models.ClusterCredential) (string, error) {
	key := sdk.Runtime.GetKey()
	if key == nil {
		return "", errorsx.Internal("凭据密钥未初始化")
	}
	derived, err := key.Derive(ctx, "kratos-kube:cluster:credential")
	if err != nil {
		return "", err
	}
	return secretcrypto.DecryptFieldEnvelope(derived, fmt.Sprintf("cluster_credential:%d:%d:%d", row.TenantID, row.ProjectID, row.ID), row.SecretData)
}

var clustercredentialRead = readSpec{
	table:      models.TableNameClusterCredential,
	project:    true,
	softDelete: true,
	filters:    []string{"tenant_id", "project_id", "status"},
	search:     []string{"name"},
	projection: `COALESCE(CAST(r.id AS CHAR),'') AS id,
  COALESCE(CAST(r.tenant_id AS CHAR),'') AS tenant_id,
  COALESCE(CAST(r.project_id AS CHAR),'') AS project_id,
  r.name,
  r.credential_type,
  r.remark,
  r.status,
  COALESCE(CAST(r.created_by AS CHAR),'') AS created_by,
  COALESCE(CAST(r.updated_by AS CHAR),'') AS updated_by,
  COALESCE(CAST(r.created_at AS CHAR),'') AS created_at,
  COALESCE(CAST(r.updated_at AS CHAR),'') AS updated_at,
  COALESCE(CAST(r.deleted_at AS CHAR),'') AS deleted_at`,
}

// authorizeProject 校验当前身份及业务目标项目有效性。
func authorizeProject(ctx context.Context, baseCase *biz.BaseCase, platform *data.PlatformReferences, tenant, project string) (*authdata.UserTokenPayload, int64, int64, error) {
	identity, err := baseCase.GetAuthInfo(ctx)
	if err != nil || identity == nil || identity.UserId <= 0 {
		return nil, 0, 0, errorsx.Unauthenticated("用户认证失败")
	}
	var tenantID, projectID int64
	tenantID, err = positiveID(tenant)
	if err != nil {
		return nil, 0, 0, err
	}
	projectID, err = positiveID(project)
	if err != nil {
		return nil, 0, 0, err
	}
	if !projectscope.Allows(identity, tenantID, projectID) {
		return nil, 0, 0, errorsx.PermissionDenied("无项目操作权限")
	}
	var count int64
	count, err = platform.CountProject(ctx, tenantID, projectID)
	if err != nil {
		return nil, 0, 0, err
	}
	if count != 1 {
		return nil, 0, 0, errorsx.ResourceNotFound("所属项目不存在或未启用")
	}
	return identity, tenantID, projectID, nil
}

// saveConfig 保存已通过业务校验的配置列，并保持租户、项目及集群归属稳定。
func saveConfig(dao gen.Dao, id string, owner map[string]any, values map[string]any, user int64) (string, error) {
	now := time.Now()
	values["updated_by"] = user
	values["updated_at"] = now
	query := dao.Where(ownerConditions(owner)...)
	if id == "" {
		for key, value := range owner {
			values[key] = value
		}
		values["created_by"] = user
		values["created_at"] = now
		values["deleted_at"] = 0
		err := dao.Create(&values)
		if err != nil {
			return "", err
		}
		return createdConfigID(values)
	}
	result, err := query.Where(field.NewUnsafeFieldRaw("id=? AND deleted_at=0", id)).Updates(values)
	if err != nil {
		return "", err
	}
	if result.RowsAffected == 0 {
		return "", errorsx.ResourceNotFound("配置不存在或归属不一致")
	}
	return id, nil
}

// deleteConfig 软删除已验证归属的配置。
func deleteConfig(dao gen.Dao, id string, owner map[string]any, user int64) error {
	result, err := dao.Where(ownerConditions(owner)...).Where(field.NewUnsafeFieldRaw("id=? AND deleted_at=0", id)).Updates(map[string]any{"deleted_at": time.Now().UnixMilli(), "updated_by": user, "updated_at": time.Now()})
	if err != nil {
		return err
	}
	if result.RowsAffected != 1 {
		return errorsx.ResourceNotFound("配置不存在或归属不一致")
	}
	return nil
}

// positiveID 解析业务表主键，兼容前端字符串形式的 bigint。
func positiveID(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, errorsx.InvalidArgument("标识必须为有效正整数")
	}
	return id, nil
}

// optionalJSON 校验非敏感 JSON 对象配置，空值以数据库 NULL 保存。
func optionalJSON(value string) (any, error) {
	if value == "" {
		return nil, nil
	}
	var object map[string]any
	err := json.Unmarshal([]byte(value), &object)
	if err != nil || object == nil {
		return nil, errorsx.InvalidArgument("配置必须为 JSON 对象")
	}
	return value, nil
}

// ownerConditions 将配置所属字段转换为仓储查询条件。
func ownerConditions(owner map[string]any) []gen.Condition {
	conditions := make([]gen.Condition, 0, len(owner))
	for column, value := range owner {
		conditions = append(conditions, field.NewUnsafeFieldRaw(column+"=?", value))
	}
	return conditions
}

// createdConfigID 返回模型创建后数据库生成的主键。
func createdConfigID(values map[string]any) (string, error) {
	number, ok := values["id"].(int64)
	if !ok || number <= 0 {
		return "", errorsx.Internal("未获取新建记录 ID")
	}
	return strconv.FormatInt(number, 10), nil
}
