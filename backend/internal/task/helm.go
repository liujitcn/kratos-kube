package task

import (
	"context"
	"fmt"
	"maps"
	"strconv"
	"time"

	"github.com/liujitcn/kube-kit/helm"
	"github.com/liujitcn/kube-kit/inventory"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/metadata"
	"k8s.io/client-go/rest"
)

// readHelm 查询 Helm 发布状态，并补充每个发布最新版本的公开 Chart 信息。
func readHelm(ctx context.Context, kube kubernetes.Interface, config *rest.Config) inventory.Collection {
	selection := inventory.Selection{Resource: inventory.Resource{GVR: schema.GroupVersionResource{Group: "helm.storage", Version: "v1", Resource: "releases"}, Kind: "HelmRelease", Namespaced: true}}
	result := inventory.Collection{Selection: selection}
	reader, err := metadata.NewForConfig(config)
	if err != nil {
		result.Err = err
		return result
	}
	options := metav1.ListOptions{LabelSelector: "owner=helm", Limit: 250}
	var records []metav1.PartialObjectMetadata
	for {
		var page *metav1.PartialObjectMetadataList
		page, err = reader.Resource(schema.GroupVersionResource{Version: "v1", Resource: "secrets"}).Namespace("").List(ctx, options)
		if err != nil {
			result.Err = err
			return result
		}
		records = append(records, page.Items...)
		if page.Continue == "" {
			result.ResourceVersion = page.ResourceVersion
			break
		}
		if page.Continue == options.Continue {
			// Helm 为专有名词，且该文案是 i18n legacy key 源文，改首字母会破坏翻译键。
			result.Err = fmt.Errorf("Helm 记录分页未推进") //nolint:staticcheck // ST1005: 专有名词大写
			return result
		}
		options.Continue = page.Continue
	}
	var revisions []helm.Revision
	revisions, err = helm.Parse(records)
	if err != nil {
		result.Err = err
		return result
	}
	storage := make(map[string]metav1.PartialObjectMetadata, len(records))
	for _, record := range records {
		storage[record.Namespace+"/"+record.Labels["name"]+"/"+record.Labels["version"]] = record
	}
	metadataContext, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	history := map[string][]any{}
	for _, item := range revisions {
		key := item.Namespace + "/" + item.Name
		history[key] = append(history[key], map[string]any{"version": strconv.Itoa(item.Version), "status": item.Status, "created_at": item.CreatedAt.Format(time.RFC3339)})
	}
	seen := map[string]bool{}
	for _, item := range revisions {
		key := item.Namespace + "/" + item.Name
		if seen[key] {
			continue
		}
		seen[key] = true
		version := strconv.Itoa(item.Version)
		record := storage[key+"/"+version]
		status := map[string]any{"phase": item.Status, "revision": version, "history": history[key]}
		// 只读取已发现的最新发布记录。没有读取权限时仍保留状态和版本历史。
		if metadataContext.Err() == nil && record.Name == fmt.Sprintf("sh.helm.release.v1.%s.v%d", item.Name, item.Version) {
			var secret *v1.Secret
			secret, err = kube.CoreV1().Secrets(item.Namespace).Get(metadataContext, record.Name, metav1.GetOptions{})
			if err == nil && secret.UID == record.UID && secret.ResourceVersion == record.ResourceVersion {
				var fields map[string]any
				fields, err = helmReleaseMetadata(secret, ManifestTarget{Namespace: item.Namespace, Name: item.Name}, item.Version)
				if err == nil {
					maps.Copy(status, fields)
				}
			}
		}
		uid := helmReleaseUID(item.Namespace, item.Name)
		obj := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "helm.storage/v1", "kind": "HelmRelease", "metadata": map[string]any{"name": item.Name, "namespace": item.Namespace, "uid": uid, "resourceVersion": record.ResourceVersion}, "status": status}}
		result.Items = append(result.Items, obj)
	}
	return result
}

// collectHelm 保存 Helm 发布状态观测结果。
func (s *MonitorTask) collectHelm(ctx context.Context, cluster clusterRecord, kube kubernetes.Interface, config *rest.Config, now time.Time, owner string) error {
	collection := readHelm(ctx, kube, config)
	_, err := s.saveCollectionWithOwner(ctx, cluster, collection, resourceObservation{}, now, owner, false)
	return err
}
