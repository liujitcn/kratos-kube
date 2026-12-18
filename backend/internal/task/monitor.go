package task

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/liujitcn/kratos-core/sse"
	kitgorm "github.com/liujitcn/kratos-kit/database/gorm"
	"github.com/liujitcn/kratos-kube/backend/internal/data"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/stream"
	"github.com/liujitcn/kube-kit/client"
	"github.com/liujitcn/kube-kit/inventory"
	"github.com/liujitcn/kube-kit/metrics"
	"github.com/liujitcn/kube-kit/topology"
	"gorm.io/gorm"
	v1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/version"
	"k8s.io/client-go/metadata"
	"k8s.io/client-go/rest"
)

// MonitorTaskName 为集群只读观测任务名称。
const MonitorTaskName = "manager.kube.Monitor"

// MonitorTask 定时采集已配置集群的资源状态。
type MonitorTask struct {
	db                      *gorm.DB
	eventBus                *stream.InsightEventBus
	tx                      gendata.Transaction
	issueInfoRepo           *gendata.IssueInfoRepository
	issueOccurrenceRepo     *gendata.IssueOccurrenceRepository
	issueEvidenceRepo       *gendata.IssueEvidenceRepository
	issueAckRepo            *gendata.IssueAckRepository
	clusterInfoRepo         *gendata.ClusterInfoRepository
	resourceInfoRepo        *gendata.ResourceInfoRepository
	resourceCollectionRepo  *gendata.ResourceCollectionRepository
	resourceEdgeRepo        *gendata.ResourceEdgeRepository
	alertRecordRepo         *gendata.AlertRecordRepository
	assessmentItemRepo      *gendata.AssessmentItemRepository
	trafficEdgeSnapshotRepo *gendata.TrafficEdgeSnapshotRepository
	vulnerabilityRepo       *gendata.VulnerabilityRepository
	deliveryDriftRepo       *gendata.DeliveryDriftRepository
	collectorCheckpointRepo *gendata.CollectorCheckpointRepository
	credentialRepo          *gendata.ClusterCredentialRepository
	instanceID              string
	mu                      sync.Mutex
	projectionLocksMu       sync.Mutex
	projectionLocks         map[int64]*sync.Mutex
}

type clusterRecord struct {
	ID, TenantID, ProjectID, CredentialID   int64
	AuthType                                int
	EventRetentionDays, ChangeRetentionDays int
	ContextName, ClusterUID, APIServer      string
}

// NewMonitorTask 创建集群监控任务。
func NewMonitorTask(databases map[string]*kitgorm.Client) *MonitorTask {
	return newMonitorTask(databases, nil)
}

// NewMonitorTaskWithSSE 创建带实时刷新通知能力的集群监控任务。
func NewMonitorTaskWithSSE(databases map[string]*kitgorm.Client, runtime *sse.SSE) *MonitorTask {
	return NewMonitorTaskWithEventBus(databases, stream.NewInsightEventBus(runtime, nil))
}

// NewMonitorTaskWithEventBus 创建使用共享 集群洞察 事件总线的集群监控任务。
func NewMonitorTaskWithEventBus(databases map[string]*kitgorm.Client, eventBus *stream.InsightEventBus) *MonitorTask {
	return newMonitorTask(databases, eventBus)
}

// newMonitorTask 创建监控任务并装配所有 GORM Gen 生成 Repository。
func newMonitorTask(databases map[string]*kitgorm.Client, eventBus *stream.InsightEventBus) *MonitorTask {
	task := &MonitorTask{eventBus: eventBus, credentialRepo: monitorCredentialRepository(databases), instanceID: monitorInstanceID()}
	client := databases[kitgorm.DefaultClientName]
	if client == nil {
		return task
	}
	task.db = client.DB
	dataAccess, err := gendata.NewData(databases)
	if err != nil {
		return task
	}
	task.tx = gendata.NewTransaction(dataAccess)
	task.issueInfoRepo = gendata.NewIssueInfoRepository(dataAccess)
	task.issueOccurrenceRepo = gendata.NewIssueOccurrenceRepository(dataAccess)
	task.issueEvidenceRepo = gendata.NewIssueEvidenceRepository(dataAccess)
	task.issueAckRepo = gendata.NewIssueAckRepository(dataAccess)
	task.clusterInfoRepo = gendata.NewClusterInfoRepository(dataAccess)
	task.resourceInfoRepo = gendata.NewResourceInfoRepository(dataAccess)
	task.resourceCollectionRepo = gendata.NewResourceCollectionRepository(dataAccess)
	task.resourceEdgeRepo = gendata.NewResourceEdgeRepository(dataAccess)
	task.alertRecordRepo = gendata.NewAlertRecordRepository(dataAccess)
	task.assessmentItemRepo = gendata.NewAssessmentItemRepository(dataAccess)
	task.trafficEdgeSnapshotRepo = gendata.NewTrafficEdgeSnapshotRepository(dataAccess)
	task.vulnerabilityRepo = gendata.NewVulnerabilityRepository(dataAccess)
	task.deliveryDriftRepo = gendata.NewDeliveryDriftRepository(dataAccess)
	task.collectorCheckpointRepo = gendata.NewCollectorCheckpointRepository(dataAccess)
	return task
}

// loadActiveClusters 查询当前租户范围内已启用的集群。
func (s *MonitorTask) loadActiveClusters(ctx context.Context) ([]clusterRecord, error) {
	var clusters []clusterRecord
	err := s.db.WithContext(ctx).Table("cluster_info").Where(data.ActiveProjectCondition("cluster_info")).Where("status=1 AND deleted_at=0").Order("id").Find(&clusters).Error
	return clusters, err
}

// monitorCredentialRepository 创建可选数据源使用的凭据仓储。
func monitorCredentialRepository(databases map[string]*kitgorm.Client) *gendata.ClusterCredentialRepository {
	dataAccess, err := gendata.NewData(databases)
	if err != nil {
		return nil
	}
	return gendata.NewClusterCredentialRepository(dataAccess)
}

// Exec 并发采集已启用的集群，独立保存每个集群的观测结果。
func (s *MonitorTask) Exec(ctx context.Context, _ map[string]string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	clusters, err := s.loadActiveClusters(ctx)
	if err != nil {
		return nil, err
	}
	return observeClusters(ctx, clusters, func(ctx context.Context, cluster clusterRecord) (resourceWatchPlan, error) {
		var plan resourceWatchPlan
		err := errors.Join(s.collect(ctx, cluster, &plan), s.pruneHistory(ctx, cluster, time.Now()))
		return plan, err
	}, func(context.Context, clusterRecord, resourceWatchPlan) error { return nil })
}

// watchCluster 等待本集群所有已提交的采集范围完成增量监听。
func (s *MonitorTask) watchCluster(ctx context.Context, cluster clusterRecord, plan resourceWatchPlan) error {
	var watchers sync.WaitGroup
	failures := make([]error, len(plan.collections))
	for i, collection := range plan.collections {
		watchers.Go(func() {
			failures[i] = s.watchResourceCollection(ctx, cluster, plan, collection)
		})
	}
	watchers.Wait()
	return errors.Join(failures...)
}

// collect 根据预先配置的集群身份采集固定资源范围，记录成功和失败状态。
func (s *MonitorTask) collect(ctx context.Context, cluster clusterRecord, plan *resourceWatchPlan) (err error) {
	parent := ctx
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	now := time.Now().Truncate(time.Millisecond)
	status := map[string]any{"tenant_id": cluster.TenantID, "cluster_id": cluster.ID, "connection_status": 1, "health_status": 7, "last_checked_at": now, "error_message": ""}
	defer func() {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			status["health_status"] = 7
			status["error_message"] = "集群资源采集超时"
			delete(status, "last_synced_at")
			delete(status, "summary")
			err = errors.Join(err, ctx.Err())
		} else if err != nil && status["error_message"] == "" {
			status["error_message"] = "部分观测任务未完成"
		}
		err = errors.Join(err, s.saveStatus(ctx, status))
	}()
	var config *rest.Config
	config, err = s.connectionConfig(ctx, cluster)
	if err != nil {
		status["connection_status"] = 4
		status["error_message"] = "集群连接配置不可用"
		return err
	}
	var kube *client.Client
	kube, err = client.New(config)
	if err != nil {
		status["connection_status"] = 3
		status["error_message"] = "无法创建集群客户端"
		return err
	}
	var version *version.Info
	version, err = kube.Version()
	if err != nil {
		status["connection_status"] = 3
		status["error_message"] = "集群 API 不可用"
		return err
	}
	err = s.verifyClusterIdentity(ctx, cluster, kube)
	if err != nil {
		status["connection_status"] = 3
		status["error_message"] = "集群身份验证失败"
		return err
	}
	status["connection_status"] = 2
	status["last_connected_at"] = now
	status["kube_version"] = version.GitVersion
	status["platform"] = version.Platform
	snapshot := inventory.ReadAll(ctx, kube.Dynamic, monitorSelections, 3)
	optional := inventory.ReadAll(ctx, kube.Dynamic, monitorDeliverySelections, 2)
	var metadataReader metadata.Interface
	metadataReader, err = metadata.NewForConfig(config)
	if err != nil {
		return err
	}
	for _, selection := range monitorMetadataSelections {
		collection := readResourceMetadata(ctx, metadataReader, selection)
		if collection.Err == nil && selection.Resource.Kind == "Secret" {
			// TLS 扩展观测失败时保留本次 Secret 元数据，证书有效期保持未知。
			if enrichTLSMetadata(ctx, kube.Kubernetes, collection.Items) != nil {
				status["error_message"] = "TLS 证书部分观测不可用"
			}
		}
		optional.Collections = append(optional.Collections, collection)
	}
	for _, collection := range optional.Collections {
		if collection.Selection.Resource.GVR.Group != "apiextensions.k8s.io" || collection.Selection.Resource.Kind != "CustomResourceDefinition" || collection.Err != nil {
			continue
		}
		known := append(slices.Clone(monitorSelections), monitorDeliverySelections...)
		known = append(known, monitorMetadataSelections...)
		selections := customResourceSelections(collection.Items, known)
		customContext, stopCustom := context.WithTimeout(ctx, 8*time.Second)
		optional.Collections = append(optional.Collections, readCustomResourceCollections(customContext, metadataReader, selections)...)
		stopCustom()
		break
	}
	owners := map[string]string{}
	var objects []*unstructured.Unstructured
	for _, collection := range append(snapshot.Collections, optional.Collections...) {
		if collection.Err != nil {
			continue
		}
		for _, obj := range collection.Items {
			objects = append(objects, obj)
			if refs := obj.GetOwnerReferences(); len(refs) > 0 {
				owners[string(obj.GetUID())] = string(refs[0].UID)
			}
		}
	}
	graph := topology.Build(objects)
	related := map[string][]string{}
	for _, edge := range graph.Edges {
		from, to := string(edge.From.UID), string(edge.To.UID)
		if from == "" || to == "" || from == to {
			continue
		}
		related[from] = append(related[from], to)
		related[to] = append(related[to], from)
	}
	for uid, ids := range related {
		slices.Sort(ids)
		related[uid] = slices.Compact(ids)
	}
	var nodeMetrics []metrics.Sample
	nodeMetrics, err = metrics.List(ctx, kube.Dynamic, "Node", "")
	capabilities := map[string]string{"api_server": "available", "metrics_api": "available"}
	if err != nil {
		capabilities["metrics_api"] = "unavailable"
		nodeMetrics = nil
	}
	for _, collection := range optional.Collections {
		switch collection.Selection.Resource.GVR.Group {
		case "argoproj.io", "kustomize.toolkit.fluxcd.io", "helm.toolkit.fluxcd.io":
			group := collection.Selection.Resource.GVR.Group
			capabilities[group] = "available"
			if collection.Err != nil {
				capabilities[group] = "unavailable"
			}
		}
	}
	var capabilityJSON []byte
	capabilityJSON, err = json.Marshal(capabilities)
	if err != nil {
		return err
	}
	status["capabilities"] = string(capabilityJSON)
	usage := map[string]metrics.Usage{}
	var pods []v1.Pod
	podsObserved := false
	for _, collection := range snapshot.Collections {
		if collection.Selection.Resource.Kind != "Pod" || collection.Err != nil {
			continue
		}
		podsObserved = true
		if pods == nil {
			pods = []v1.Pod{}
		}
		for _, obj := range collection.Items {
			var pod v1.Pod
			err = runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &pod)
			if err != nil {
				return err
			}
			pods = append(pods, pod)
		}
	}
	for _, sample := range nodeMetrics {
		if len(sample.Usage) == 1 && now.Sub(sample.Timestamp) < 5*time.Minute {
			usage[sample.Name] = sample.Usage[0]
		}
	}
	var endpoints []discoveryv1.EndpointSlice
	for _, collection := range optional.Collections {
		if collection.Selection.Resource.Kind != "EndpointSlice" || collection.Selection.Resource.GVR.Group != "discovery.k8s.io" || collection.Err != nil {
			continue
		}
		endpoints = make([]discoveryv1.EndpointSlice, 0, len(collection.Items))
		for _, obj := range collection.Items {
			var endpoint discoveryv1.EndpointSlice
			err = runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &endpoint)
			if err != nil {
				return err
			}
			endpoints = append(endpoints, endpoint)
		}
	}
	observation := resourceObservation{usage: usage, pods: pods, restarts: workloadRestarts(pods, owners), endpoints: endpoints, owners: owners, related: related, volumes: map[string]*v1.PersistentVolume{}, classes: map[string]*storagev1.StorageClass{}}
	for _, obj := range objects {
		switch obj.GroupVersionKind().Group + "/" + obj.GetKind() {
		case "/PersistentVolume":
			volume := &v1.PersistentVolume{}
			err = runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, volume)
			if err != nil {
				return err
			}
			observation.volumes[volume.Name] = volume
		case "storage.k8s.io/StorageClass":
			class := &storagev1.StorageClass{}
			err = runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, class)
			if err != nil {
				return err
			}
			observation.classes[class.Name] = class
		}
	}
	if plan != nil {
		*plan, err = newResourceWatchPlan(config, kube.Kubernetes, observation)
		if err != nil {
			return err
		}
	}
	dynamicSelections := append(slices.Clone(monitorSelections), monitorDeliverySelections...)
	var cpuCapacity, memCapacity, cpuUsed, memUsed, cpuAllocated, memAllocated, cpuRequested, memRequested int64
	var nodeCount, measuredNodes int
	worst := 1
	complete := snapshot.Complete() && optional.Complete()
	checkpointOwner := ""
	if plan != nil {
		checkpointOwner = plan.owner
	}
	for _, collection := range append(snapshot.Collections, optional.Collections...) {
		if collection.Err == nil {
			for _, obj := range collection.Items {
				if obj.GetKind() != "Node" || obj.GroupVersionKind().Group != "" {
					continue
				}
				nodeCount++
				cpu, memory := nodeCapacity(obj)
				cpuCapacity += cpu
				memCapacity += memory
				if podsObserved {
					var node v1.Node
					err = runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &node)
					if err != nil {
						return err
					}
					capacity := metrics.NodeCapacity(&node, pods)
					cpuAllocated += capacity.Allocatable.Cpu().MilliValue()
					memAllocated += capacity.Allocatable.Memory().Value()
					cpuRequested += capacity.Requests.Cpu().MilliValue()
					memRequested += capacity.Requests.Memory().Value()
				}
				if sample, ok := usage[obj.GetName()]; ok {
					measuredNodes++
					cpuUsed += sample.CPU.MilliValue()
					memUsed += sample.Memory.Value()
				}
			}
		}
		var resourceHealth int
		resourceHealth, err = s.saveCollectionWithOwner(ctx, cluster, collection, observation, now, checkpointOwner)
		if err != nil {
			return err
		}
		if s.collectorCheckpointRepo != nil {
			checkpointStatus, checkpointMessage := collectionCheckpointStatus(collection)
			err = s.SaveCheckpoint(ctx, clusterScope{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ID}, collection.Selection.Resource.GVR.Group, collection.Selection.Resource.GVR.Version, collection.Selection.Resource.Kind, collection.Selection.Namespace, collection.ResourceVersion, checkpointOwner, checkpointStatus, checkpointMessage, now, false)
			if err != nil {
				return err
			}
		}
		if plan != nil && collection.Err == nil && collection.ResourceVersion != "" {
			metadataOnly := !slices.ContainsFunc(dynamicSelections, func(selection inventory.Selection) bool {
				return selection.Resource.GVR == collection.Selection.Resource.GVR
			})
			// 只保留采集范围及确认版本，配置和自定义资源继续使用元数据接口。
			plan.collections = append(plan.collections, resourceWatchScope{selection: collection.Selection, version: collection.ResourceVersion, metadataOnly: metadataOnly})
		}
		if resourceHealth == 3 || resourceHealth == 4 {
			worst = max(worst, resourceHealth)
		}
	}
	summary := map[string]any{}
	if podsObserved {
		pending := 0
		for _, pod := range pods {
			if pod.Status.Phase == v1.PodPending && pod.Spec.NodeName == "" {
				pending++
			}
		}
		summary["pending_pod_count"] = pending
	}
	if nodeCount > 0 {
		summary["cpu_capacity_millicores"] = cpuCapacity
		summary["memory_capacity_bytes"] = memCapacity
		if podsObserved && cpuAllocated > 0 && memAllocated > 0 {
			summary["cpu_allocatable_millicores"] = cpuAllocated
			summary["memory_allocatable_bytes"] = memAllocated
			summary["cpu_requested_millicores"] = cpuRequested
			summary["memory_requested_bytes"] = memRequested
			summary["cpu_request_percent"] = float64(cpuRequested) * 100 / float64(cpuAllocated)
			summary["memory_request_percent"] = float64(memRequested) * 100 / float64(memAllocated)
		}
		if nodeCount == measuredNodes && cpuCapacity > 0 && memCapacity > 0 {
			summary["cpu_usage_percent"] = float64(cpuUsed) * 100 / float64(cpuCapacity)
			summary["memory_usage_percent"] = float64(memUsed) * 100 / float64(memCapacity)
		}
	}
	var raw []byte
	raw, err = json.Marshal(summary)
	if err != nil {
		return err
	}
	status["summary"] = string(raw)
	if complete {
		status["health_status"] = worst
		status["last_synced_at"] = now
	} else {
		status["error_message"] = "存在未完成的资源采集范围"
	}
	helmErr := s.collectHelm(ctx, cluster, kube.Kubernetes, config, now)
	eventErr := s.collectEvents(ctx, cluster, kube, now)
	cancel()
	// 事件采集超时后，已成功观测的其他资源仍能在集群任务期限内评估告警。
	alertCtx, cancelAlerts := context.WithTimeout(parent, 10*time.Second)
	defer cancelAlerts()
	err = s.evaluateAlerts(alertCtx, cluster, now, eventErr == nil)
	err = errors.Join(helmErr, eventErr, err)
	if s.issueInfoRepo != nil {
		clusterScope := clusterScope{TenantID: cluster.TenantID, ProjectID: cluster.ProjectID, ClusterID: cluster.ID}
		err = errors.Join(err, s.ReconcileCluster(parent, clusterScope, complete, now), s.ReconcileResourceEdges(parent, clusterScope, now), s.ReconcileOptionalInsights(parent, clusterScope, now))
		err = errors.Join(err, s.collectTraffic(parent, cluster, now))
	}
	if !complete {
		err = errors.Join(err, fmt.Errorf("部分资源采集范围未完成"))
	}
	return err
}

// monitorInstanceID 生成当前进程的短期采集器标识。
func monitorInstanceID() string {
	return "monitor-" + strconv.FormatInt(time.Now().UnixNano(), 10)
}

// observeClusters 限制全量采集并发数，每个集群从开始采集时独立计算监听期限。
func observeClusters(ctx context.Context, clusters []clusterRecord, collect func(context.Context, clusterRecord) (resourceWatchPlan, error), watch func(context.Context, clusterRecord, resourceWatchPlan) error) ([]string, error) {
	results := make([]string, len(clusters))
	failures := make([]error, len(clusters))
	var workers sync.WaitGroup
	slots := make(chan struct{}, 4)
	started := 0
schedule:
	for i, cluster := range clusters {
		select {
		case <-ctx.Done():
			break schedule
		case slots <- struct{}{}:
		}
		started++
		workers.Go(func() {
			watchContext, cancelWatch := context.WithTimeout(ctx, 90*time.Second)
			defer cancelWatch()
			plan, err := collect(watchContext, cluster)
			<-slots
			if err != nil {
				failures[i] = fmt.Errorf("集群 %d 观测未完整完成", cluster.ID)
			}
			err = watch(watchContext, cluster, plan)
			if err != nil {
				failures[i] = errors.Join(failures[i], fmt.Errorf("集群 %d: %w", cluster.ID, err))
			}
			if failures[i] != nil {
				results[i] = fmt.Sprintf("集群 %d: 观测未完整完成", cluster.ID)
				return
			}
			results[i] = fmt.Sprintf("集群 %d: 已观测", cluster.ID)
		})
	}
	workers.Wait()
	return results[:started], errors.Join(append(failures, ctx.Err())...)
}
