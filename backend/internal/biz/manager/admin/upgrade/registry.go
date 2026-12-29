package upgrade

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/validation"
	"oras.land/oras-go/v2/registry/remote"
	"oras.land/oras-go/v2/registry/remote/auth"
)

// Source 绑定已发布的镜像和项目级仓库授权。
type Source struct {
	Repository, Tag string
	access          registryAccess
}

type registryAccess struct {
	Username, Password, TokenHost string
}

// Target 定位当前版本中的唯一容器，原地替换时只修改镜像字段。
func Target(objects []*unstructured.Unstructured, policy *adminv1.ClusterServiceUpgradePolicy, replacement string) (string, error) {
	for _, obj := range objects {
		if obj.GetAPIVersion() != "apps/v1" || obj.GetKind() != "Deployment" || obj.GetName() != policy.Workload {
			continue
		}
		containers, _, err := unstructured.NestedFieldNoCopy(obj.Object, "spec", "template", "spec", "containers")
		if err != nil {
			return "", err
		}
		list, _ := containers.([]any)
		for _, value := range list {
			container, _ := value.(map[string]any)
			if container["name"] != policy.Container {
				continue
			}
			image, _ := container["image"].(string)
			if image == "" {
				break
			}
			if replacement != "" {
				container["image"] = replacement
			}
			return image, nil
		}
	}
	return "", errors.New("当前版本中找不到指定的 Deployment 容器")
}

// Validate 检查策略边界，时间窗口按服务端本地时间执行。
func Validate(p *adminv1.ClusterServiceUpgradePolicy) error {
	if !p.Enabled {
		return nil
	}
	if len(validation.IsDNS1123Subdomain(p.Workload)) != 0 || len(validation.IsDNS1123Label(p.Container)) != 0 || p.IntervalMinutes < 1 || p.IntervalMinutes > 1440 || p.TimeoutSeconds < 30 || p.TimeoutSeconds > 3600 || (p.Scope != "patch" && p.Scope != "minor" && p.Scope != "major") {
		return errors.New("自动升级策略参数无效")
	}
	if p.WindowStart != "" || p.WindowEnd != "" {
		for _, v := range []string{p.WindowStart, p.WindowEnd} {
			_, err := time.Parse("15:04", v)
			if err != nil || len(v) != 5 || p.WindowStart == p.WindowEnd {
				return errors.New("自动升级时间窗口无效")
			}
		}
	}
	return nil
}

// InWindow 判断当前时刻是否位于半开升级窗口，支持跨午夜。
func InWindow(p *adminv1.ClusterServiceUpgradePolicy, now time.Time) bool {
	start, end := p.WindowStart, p.WindowEnd
	clock := now.Format("15:04")
	if start == "" {
		return true
	}
	if start < end {
		return clock >= start && clock < end
	}
	return clock >= start || clock < end
}

// OpenSource 从运维挂载的配置中按租户、项目和完整仓库路径查找授权，禁止由清单指定任意网络目标。
func OpenSource(tenant, project int64, image string) (*Source, error) {
	ref, _, _ := strings.Cut(image, "@")
	split := strings.LastIndex(ref, ":")
	if split <= strings.LastIndex(ref, "/") || split < 1 || stableVersion(ref[split+1:]) == nil {
		return nil, errors.New("镜像必须使用正式语义版本标签")
	}
	s := &Source{Repository: ref[:split], Tag: ref[split+1:]}
	var config struct {
		Projects map[string]map[string]registryAccess
	}
	raw, err := os.ReadFile(os.Getenv("KUBE_UPGRADE_CONFIG"))
	if err != nil || json.Unmarshal(raw, &config) != nil {
		return nil, errors.New("镜像仓库授权配置缺失或无效")
	}
	var ok bool
	s.access, ok = config.Projects[fmt.Sprintf("%d/%d", tenant, project)][s.Repository]
	if !ok {
		return nil, errors.New("当前项目未授权此镜像仓库")
	}
	return s, nil
}

// Latest 遍历 OCI 分页标签并解析清单摘要，避免检查后同名标签发生漂移。
func (s *Source) Latest(ctx context.Context, scope string) (string, string, error) {
	repo, err := remote.NewRepository(s.Repository)
	if err != nil || repo.Reference.Reference != "" {
		return "", "", errors.New("镜像仓库路径无效")
	}
	host := repo.Reference.Registry
	repo.Client = &auth.Client{
		Client:     &http.Client{Timeout: 15 * time.Second, Transport: registryTransport{host, s.access.TokenHost}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		Credential: auth.StaticCredential(host, auth.Credential{Username: s.access.Username, Password: s.access.Password}),
		Cache:      auth.NewCache(),
	}
	latest := s.Tag
	err = repo.Tags(ctx, "", func(tags []string) error {
		latest = latestTag(s.Tag, latest, scope, tags)
		return nil
	})
	if err != nil {
		return "", "", errors.New("读取镜像标签失败，请检查仓库地址和授权")
	}
	if latest == s.Tag {
		return latest, "", nil
	}
	descriptor, err := repo.Resolve(ctx, latest)
	if err != nil || descriptor.Digest.Validate() != nil {
		return "", "", errors.New("读取镜像摘要失败")
	}
	return latest, s.Repository + ":" + latest + "@" + descriptor.Digest.String(), nil
}

type registryTransport struct{ registry, tokenHost string }

// RoundTrip 将分页地址和认证挑战的请求限制在运维指定的 HTTPS 主机。
func (t registryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.User != nil || req.URL.Host == "" || (req.URL.Host != t.registry && req.URL.Host != t.tokenHost) {
		return nil, errors.New("仓库请求超出授权范围")
	}
	return http.DefaultTransport.RoundTrip(req)
}

// latestTag 按版本号比较而非字符串排序，仅接受指定升级范围的正式版本。
func latestTag(current, best, scope string, tags []string) string {
	base, selected := stableVersion(current), stableVersion(best)
	for _, tag := range tags {
		v := stableVersion(tag)
		if v == nil || (scope != "major" && v.Major() != base.Major()) || (scope == "patch" && v.Minor() != base.Minor()) {
			continue
		}
		if v.GreaterThan(selected) || (v.Equal(selected) && v.GreaterThan(base) && tag < best) {
			best, selected = tag, v
		}
	}
	return best
}

// stableVersion 兼容带 v 前缀的三段正式版本。
func stableVersion(tag string) *semver.Version {
	v, err := semver.StrictNewVersion(strings.TrimPrefix(tag, "v"))
	if err != nil || v.Prerelease() != "" || v.Metadata() != "" {
		return nil
	}
	return v
}
