package task

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/liujitcn/kratos-kube/backend/internal/data"
	"github.com/liujitcn/kube-kit/client"
	"github.com/liujitcn/kube-kit/configrefs"
	"github.com/liujitcn/kube-kit/diagnostics"
	"github.com/liujitcn/kube-kit/events"
	"github.com/liujitcn/kube-kit/inventory"
	"github.com/liujitcn/kube-kit/upgrade"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/version"
	versioninfo "k8s.io/apimachinery/pkg/version"
	"k8s.io/client-go/rest"
)

// AssessmentFinding 表示可持久化的脱敏评估结果。
type AssessmentFinding struct {
	UID, APIGroup, Kind, Namespace, Name, Code, Category, Message string
	Severity, Result                                              int
}

// AssessmentReport 保存本次读取范围、实际版本和检查结果。
type AssessmentReport struct {
	CurrentVersion string
	Coverage       map[string]string
	Findings       []AssessmentFinding
}

// AssessCluster 对已登记集群执行限定范围的只读升级评估或资源诊断。
func (s *MonitorTask) AssessCluster(ctx context.Context, clusterID int64, targetVersion, targetUID, namespace string) (AssessmentReport, error) {
	report := AssessmentReport{Coverage: map[string]string{}}
	var cluster clusterRecord
	err := s.db.WithContext(ctx).Table("cluster_info").Where(data.ActiveProjectCondition("cluster_info")).Where("id=? AND status=1 AND deleted_at=0", clusterID).Take(&cluster).Error
	if err != nil {
		return report, err
	}
	var config *rest.Config
	config, err = s.connectionConfig(ctx, cluster)
	if err != nil {
		return report, fmt.Errorf("连接配置不可用")
	}
	var kube *client.Client
	kube, err = client.New(config)
	if err != nil {
		return report, fmt.Errorf("集群客户端不可用")
	}
	err = s.verifyClusterIdentity(ctx, cluster, kube)
	if err != nil {
		return report, err
	}
	var info *versioninfo.Info
	info, err = kube.Version()
	if err != nil {
		return report, fmt.Errorf("无法读取集群版本")
	}
	report.CurrentVersion = info.GitVersion
	selections := slices.Clone(monitorSelections)
	if targetVersion != "" {
		from, parseErr := version.ParseGeneric(info.GitVersion)
		if parseErr != nil {
			return report, fmt.Errorf("无法解析实际集群版本")
		}
		to, parseErr := version.ParseGeneric(targetVersion)
		if parseErr != nil || to.Major() != from.Major() || to.LessThan(from) {
			return report, fmt.Errorf("升级目标版本无效")
		}
		// 检查发现目录中当前实际提供且属于移除目录的 API 版本。
		_, resources, discoveryErr := kube.Discovery.ServerGroupsAndResources()
		if discoveryErr != nil {
			report.Coverage["api_discovery"] = "Partial"
		} else {
			report.Coverage["api_discovery"] = "Observed"
		}
		catalog, catalogErr := inventory.Catalog(resources)
		if catalogErr != nil {
			return report, fmt.Errorf("无法解析 API 发现目录")
		}
		for _, discovered := range catalog {
			gvk := discovered.GVR.GroupVersion().WithKind(discovered.Kind)
			if !slices.ContainsFunc(upgrade.RemovalCatalog(), func(rule upgrade.Rule) bool { return rule.GVK == gvk && int(to.Minor()) >= rule.RemovedMinor }) {
				continue
			}
			if !slices.ContainsFunc(selections, func(item inventory.Selection) bool { return item.Resource.GVR == discovered.GVR }) {
				selections = append(selections, inventory.Selection{Resource: discovered})
			}
		}
	}
	if namespace != "" {
		for i := range selections {
			if selections[i].Resource.Namespaced {
				selections[i].Namespace = namespace
			}
		}
	}
	snapshot := inventory.ReadAll(ctx, kube.Dynamic, selections, 3)
	var coverage []configrefs.Coverage
	var objects []*unstructured.Unstructured
	for _, collection := range snapshot.Collections {
		selection := collection.Selection
		if collection.Err != nil {
			report.Coverage[selection.Resource.GVR.String()] = collection.Reason()
			continue
		}
		report.Coverage[selection.Resource.GVR.String()] = "Observed"
		coverage = append(coverage, configrefs.Coverage{Kind: selection.Resource.Kind, Group: selection.Resource.GVR.Group, Namespace: selection.Namespace, AllNamespaces: selection.Namespace == ""})
		objects = append(objects, collection.Items...)
	}
	if ctx.Err() != nil {
		return report, ctx.Err()
	}
	if targetVersion != "" {
		var findings []upgrade.CompatibilityFinding
		findings, err = upgrade.CheckCompatibility(objects, info.GitVersion, targetVersion)
		if err != nil {
			return report, fmt.Errorf("升级版本或兼容性评估失败")
		}
		for _, finding := range findings {
			reference := finding.Resource
			report.Findings = append(report.Findings, AssessmentFinding{UID: string(reference.UID), APIGroup: schema.FromAPIVersionAndKind(reference.APIVersion, reference.Kind).Group, Kind: reference.Kind, Namespace: reference.Namespace, Name: reference.Name, Code: "REMOVED_API", Category: "API", Message: fmt.Sprintf("API 在 Kubernetes 1.%d 移除，替代版本 %s。%s", finding.RemovedMinor, finding.Replacement, finding.MigrationNote), Severity: 3, Result: 3})
		}
		for _, object := range objects {
			if object.GetKind() != "Node" {
				continue
			}
			kubelet, found, _ := unstructured.NestedString(object.Object, "status", "nodeInfo", "kubeletVersion")
			if !found || kubelet == "" {
				continue
			}
			if kubelet != info.GitVersion {
				report.Findings = append(report.Findings, AssessmentFinding{UID: string(object.GetUID()), Kind: "Node", Name: object.GetName(), Code: "NODE_VERSION_SKEW", Category: "Version", Message: "节点版本与控制面版本存在差异，请核对升级顺序。", Severity: 2, Result: 2})
			}
		}
		return report, nil
	}
	index := map[string]*unstructured.Unstructured{}
	owners := map[string]string{}
	for _, object := range objects {
		index[object.GetKind()+"/"+object.GetNamespace()+"/"+object.GetName()] = object
		if refs := object.GetOwnerReferences(); len(refs) > 0 {
			owners[string(object.GetUID())] = string(refs[0].UID)
		}
	}
	if !slices.ContainsFunc(objects, func(object *unstructured.Unstructured) bool { return string(object.GetUID()) == targetUID }) {
		return report, fmt.Errorf("诊断目标已移除或当前不可读")
	}
	var observedEvents []corev1.Event
	observedEvents, err = events.List(ctx, kube.Kubernetes, namespace, "", false, 1000)
	if err != nil {
		report.Coverage["events"] = "Unavailable"
	} else {
		report.Coverage["events"] = "Observed"
	}
	result := diagnostics.AssessResources(objects, observedEvents, coverage, time.Now(), 30*24*time.Hour)
	for _, check := range result.Checks {
		object := index[check.Resource]
		if object == nil {
			continue
		}
		uid := string(object.GetUID())
		if uid != targetUID && !slices.Contains(resourceAncestors(uid, owners), targetUID) {
			continue
		}
		severity, outcome := 1, 4
		switch strings.ToLower(check.Severity) {
		case "error":
			severity, outcome = 3, 3
		case "warning":
			severity, outcome = 2, 2
		case "info":
			severity, outcome = 1, 2
		}
		report.Findings = append(report.Findings, AssessmentFinding{UID: uid, APIGroup: object.GroupVersionKind().Group, Kind: object.GetKind(), Namespace: object.GetNamespace(), Name: object.GetName(), Code: check.Reason, Category: check.Category, Message: check.Reason, Severity: severity, Result: outcome})
	}
	return report, nil
}
