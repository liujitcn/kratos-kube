package task

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/liujitcn/kratos-core/errorsx"
	"github.com/liujitcn/kube-kit/client"
	"github.com/liujitcn/kube-kit/helm"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/metadata"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/yaml"
)

// helmReleaseRecord 保存 Helm 发布记录中需要解析的受控字段。
type helmReleaseRecord struct {
	Name, Namespace string
	Version         int
	Chart           struct {
		Metadata struct{ Name, Version, AppVersion string }
	}
	Config   map[string]any
	Manifest string
}

var helmVersionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+\-]{0,127}$`)

// readHelmDetail 读取已授权发布的最新版本，仅返回脱敏 Values 和资源清单。
func readHelmDetail(ctx context.Context, kube *client.Client, config *rest.Config, target ManifestTarget) (ResourceManifest, error) {
	if target.Kind != "HelmRelease" || target.Namespace == "" || target.UID != helmReleaseUID(target.Namespace, target.Name) {
		return ResourceManifest{}, errorsx.Conflict("资源索引已变化，请刷新后重试")
	}
	reader, err := metadata.NewForConfig(config)
	if err != nil {
		return ResourceManifest{}, errorsx.Conflict("集群客户端不可用")
	}
	var history []helm.Revision
	history, err = helm.History(ctx, reader, target.Namespace, target.Name)
	if err != nil {
		return ResourceManifest{}, clusterReadError(err)
	}
	if len(history) == 0 {
		return ResourceManifest{}, errorsx.ResourceNotFound("外部交付资源已不存在")
	}
	version := history[0].Version
	var secret *v1.Secret
	secret, err = kube.Kubernetes.CoreV1().Secrets(target.Namespace).Get(ctx, fmt.Sprintf("sh.helm.release.v1.%s.v%d", target.Name, version), metav1.GetOptions{})
	if err != nil {
		return ResourceManifest{}, clusterReadError(err)
	}
	return helmDetailProjection(secret, target, version)
}

// helmDetailProjection 将 Helm 存储记录转换为脱敏展示内容，并校验记录与发布身份一致。
func helmDetailProjection(secret *v1.Secret, target ManifestTarget, version int) (ResourceManifest, error) {
	release, err := decodeHelmRelease(secret, target, version)
	if err != nil {
		return ResourceManifest{}, err
	}
	var values []byte
	values, err = yaml.Marshal(redactHelmValues(release.Config))
	if err != nil {
		return ResourceManifest{}, fmt.Errorf("生成 Helm Values 失败")
	}
	result := ResourceManifest{HelmValuesYAML: string(values), HelmRevision: fmt.Sprint(version)}
	decoder := utilyaml.NewYAMLOrJSONDecoder(strings.NewReader(release.Manifest), 4096)
	var manifests []string
	for {
		obj := &unstructured.Unstructured{}
		err = decoder.Decode(&obj.Object)
		if err == io.EOF {
			break
		}
		if err != nil {
			return ResourceManifest{}, fmt.Errorf("读取 Helm Manifest 失败")
		}
		if len(obj.Object) == 0 {
			continue
		}
		if obj.GetKind() == "" || obj.GetAPIVersion() == "" {
			return ResourceManifest{}, fmt.Errorf("Helm Manifest 包含无效资源") //nolint:staticcheck // ST1005: 专有名词大写
		}
		var projection ResourceManifest
		projection, err = manifestProjection(obj)
		if err != nil {
			return ResourceManifest{}, fmt.Errorf("生成 Helm 脱敏清单失败")
		}
		manifests = append(manifests, projection.YAML)
	}
	result.YAML = strings.Join(manifests, "---\n")
	return result, nil
}

// helmReleaseMetadata 返回允许展示的 Chart 名称和版本，过滤其他发布内容。
func helmReleaseMetadata(secret *v1.Secret, target ManifestTarget, version int) (map[string]any, error) {
	release, err := decodeHelmRelease(secret, target, version)
	if err != nil {
		return nil, err
	}
	metadata := release.Chart.Metadata
	fields := map[string]any{}
	for key, value := range map[string]string{"chart_name": metadata.Name, "chart_version": metadata.Version, "app_version": metadata.AppVersion} {
		if helmVersionPattern.MatchString(value) {
			fields[key] = value
		}
	}
	return fields, nil
}

// decodeHelmRelease 验证发布身份并限制存储记录解码及解压大小。
func decodeHelmRelease(secret *v1.Secret, target ManifestTarget, version int) (helmReleaseRecord, error) {
	const limit = 16 << 20
	encoded := secret.Data["release"]
	if secret.Type != v1.SecretType("helm.sh/release.v1") || secret.Namespace != target.Namespace || secret.Labels["owner"] != "helm" || secret.Labels["name"] != target.Name || secret.Labels["version"] != fmt.Sprint(version) || len(encoded) == 0 || len(encoded) > limit {
		return helmReleaseRecord{}, fmt.Errorf("Helm 发布记录身份或大小无效") //nolint:staticcheck // ST1005: 专有名词大写
	}
	data, err := base64.StdEncoding.DecodeString(string(encoded))
	if err != nil {
		return helmReleaseRecord{}, fmt.Errorf("解析 Helm 发布记录失败")
	}
	if bytes.HasPrefix(data, []byte{0x1f, 0x8b}) {
		var reader *gzip.Reader
		reader, err = gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return helmReleaseRecord{}, fmt.Errorf("解压 Helm 发布记录失败")
		}
		data, err = io.ReadAll(io.LimitReader(reader, limit+1))
		closeErr := reader.Close()
		if err != nil || closeErr != nil {
			return helmReleaseRecord{}, fmt.Errorf("读取 Helm 发布记录失败")
		}
	}
	if len(data) > limit {
		return helmReleaseRecord{}, fmt.Errorf("Helm 发布记录超出读取限制") //nolint:staticcheck // ST1005: 专有名词大写
	}
	var release helmReleaseRecord
	err = json.Unmarshal(data, &release)
	if err != nil || release.Name != target.Name || release.Namespace != target.Namespace || release.Version != version {
		return helmReleaseRecord{}, fmt.Errorf("Helm 发布记录与目标不一致") //nolint:staticcheck // ST1005: 专有名词大写
	}
	return release, nil
}

// redactHelmValues 保留配置键与结构，不返回任意配置标量中的敏感值。
func redactHelmValues(value any) any {
	switch data := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(data))
		for key, item := range data {
			result[key] = redactHelmValues(item)
		}
		return result
	case []any:
		result := make([]any, len(data))
		for index, item := range data {
			result[index] = redactHelmValues(item)
		}
		return result
	case nil:
		return nil
	default:
		return "******"
	}
}

// helmReleaseUID 生成与资源索引一致的 Helm 发布身份。
func helmReleaseUID(namespace, name string) string {
	return fmt.Sprintf("helm-%x", sha256.Sum256([]byte(namespace+"/"+name)))
}
