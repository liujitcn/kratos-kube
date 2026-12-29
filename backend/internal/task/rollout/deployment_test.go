package rollout

import (
	"encoding/json"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	clienttesting "k8s.io/client-go/testing"
)

// TestDeploymentRollout 验证按轮次核对、超时回滚、响应丢失及外部干预后的处理。
func TestDeploymentRollout(t *testing.T) {
	for _, scenario := range []string{"succeeded", "rolled_back", "rollback_timeout", "rollback_lost_response", "no_rollback", "concurrent", "manual_image", "recreated", "not_submitted"} {
		t.Run(scenario, func(t *testing.T) {
			now := time.Now().UTC()
			plan := &Plan{Namespace: "demo", DeploymentID: "10", Workload: "app", Container: "server", Operation: "kube-upgrade-10-1", PreviousImage: "repo:1", Image: "repo:2", PreviousVersion: "v1", Version: "v2", Timeout: 30, Rollback: scenario != "no_rollback", Deadline: now.Add(30 * time.Second)}
			d := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Namespace: plan.Namespace, Name: "app", UID: "uid1", ResourceVersion: "42", Generation: 1, Labels: map[string]string{deploymentLabel: "10"}, Annotations: map[string]string{versionAnnotation: "v1"}}, Spec: appsv1.DeploymentSpec{Replicas: new(int32(1)), Strategy: appsv1.DeploymentStrategy{Type: appsv1.RollingUpdateDeploymentStrategyType}, Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "sidecar", Image: "sidecar:1"}, {Name: "server", Image: "repo:1", ReadinessProbe: &corev1.Probe{}}}}}}, Status: appsv1.DeploymentStatus{ObservedGeneration: 1, Replicas: 1, UpdatedReplicas: 1, ReadyReplicas: 1, AvailableReplicas: 1}}
			client := fake.NewSimpleClientset(d)
			writes := 0
			client.PrependReactor("patch", "deployments", func(action clienttesting.Action) (bool, runtime.Object, error) {
				patch := action.(clienttesting.PatchActionImpl)
				if len(patch.GetPatchOptions().DryRun) > 0 {
					return true, d.DeepCopy(), nil
				}
				writes++
				return false, nil, nil
			})
			ctx := t.Context()
			target, err := plan.Prepare(ctx, client)
			if err != nil || writes != 0 {
				t.Fatalf("预检失败或改变了部署: %v", err)
			}
			var phase string
			if scenario == "not_submitted" {
				if phase, err = plan.Observe(ctx, client, plan.Deadline); err != nil || phase != "failed" || writes != 0 {
					t.Fatalf("未提交的升级被重放: %s %v", phase, err)
				}
				return
			}
			if err = plan.Apply(ctx, client, target, false); err != nil {
				t.Fatal(err)
			}
			var raw []byte
			raw, err = json.Marshal(plan)
			if err != nil {
				t.Fatal(err)
			}
			var resumed Plan
			if err = json.Unmarshal(raw, &resumed); err != nil {
				t.Fatal(err)
			}
			deployments := client.AppsV1().Deployments(plan.Namespace)
			var live *appsv1.Deployment
			live, err = deployments.Get(ctx, plan.Workload, metav1.GetOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if live.Spec.Template.Spec.Containers[0].Image != "sidecar:1" || live.Spec.Template.Spec.Containers[1].Image != plan.Image || live.Annotations[operationAnnotation] != plan.Operation {
				t.Fatal("升级未精确更新目标容器和操作标识")
			}
			live.Generation++
			switch scenario {
			case "succeeded":
				live.Status.ObservedGeneration = live.Generation
			case "concurrent":
				live.Spec.Template.Spec.Containers[0].Image = "external:1"
			case "manual_image":
				live.Spec.Template.Spec.Containers[1].Image = "repo:3"
			case "recreated":
				live.UID = "another-uid"
			}
			if _, err = deployments.Update(ctx, live, metav1.UpdateOptions{}); err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "succeeded":
				throttled := true
				client.PrependReactor("get", "deployments", func(clienttesting.Action) (bool, runtime.Object, error) {
					if throttled {
						throttled = false
						return true, nil, apierrors.NewTooManyRequests("busy", 1)
					}
					return false, nil, nil
				})
				if phase, err = resumed.Observe(ctx, client, now); !apierrors.IsTooManyRequests(err) || phase != "" {
					t.Fatalf("临时限流不应写入终态: %s %v", phase, err)
				}
				if phase, err = resumed.Observe(ctx, client, now); err != nil || phase != "succeeded" || writes != 1 {
					t.Fatalf("未确认目标版本: %s %v", phase, err)
				}
				return
			case "concurrent", "manual_image", "recreated", "no_rollback":
				if phase, err = resumed.Observe(ctx, client, plan.Deadline); err != nil || phase != "unknown" || writes != 1 {
					t.Fatalf("越权回滚或错误确认部署: %s %v", phase, err)
				}
				return
			}
			if phase, err = resumed.Observe(ctx, client, now); err != nil || phase != "running" || writes != 1 {
				t.Fatalf("未到期限就开始回滚: %s %v", phase, err)
			}
			if phase, err = resumed.Observe(ctx, client, plan.Deadline); err != nil || phase != "running" || !resumed.RollingBack || writes != 2 {
				t.Fatalf("超时后未提交回滚: %s %v", phase, err)
			}
			if scenario == "rollback_timeout" {
				if phase, err = resumed.Observe(ctx, client, resumed.Deadline); err != nil || phase != "unknown" || writes != 2 {
					t.Fatalf("回滚超时仍重复提交: %s %v", phase, err)
				}
				return
			}
			if scenario == "rollback_lost_response" {
				if err = json.Unmarshal(raw, &resumed); err != nil {
					t.Fatal(err)
				}
				if phase, err = resumed.Observe(ctx, client, plan.Deadline); err != nil || phase != "running" || !resumed.RollingBack || writes != 2 {
					t.Fatalf("未能从操作注解恢复回滚: %s %v", phase, err)
				}
			}
			live, err = deployments.Get(ctx, plan.Workload, metav1.GetOptions{})
			if err != nil {
				t.Fatal(err)
			}
			live.Status.ObservedGeneration = live.Generation
			if _, err = deployments.UpdateStatus(ctx, live, metav1.UpdateOptions{}); err != nil {
				t.Fatal(err)
			}
			if phase, err = resumed.Observe(ctx, client, plan.Deadline); err != nil || phase != "rolled_back" || writes != 2 {
				t.Fatalf("未确认回滚结果: %s %v", phase, err)
			}
		})
	}
}

// TestRolloutHealth 验证新代次未被控制器观察、旧 Pod 仍可用及仅部分就绪时均不能确认升级。
func TestRolloutHealth(t *testing.T) {
	d := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Generation: 3}, Spec: appsv1.DeploymentSpec{Replicas: new(int32(2))}, Status: appsv1.DeploymentStatus{ObservedGeneration: 2, Replicas: 2, UpdatedReplicas: 2, ReadyReplicas: 2, AvailableReplicas: 2}}
	if Healthy(d) {
		t.Fatal("使用旧代次确认了升级")
	}
	d.Status.ObservedGeneration = 3
	d.Status.UpdatedReplicas = 1
	if Healthy(d) {
		t.Fatal("旧副本掩盖升级失败")
	}
	d.Status.UpdatedReplicas = 2
	d.Status.AvailableReplicas = 1
	if Healthy(d) {
		t.Fatal("未等待可用副本达到目标数")
	}
	d.Status.AvailableReplicas = 2
	if !Healthy(d) {
		t.Fatal("全部副本已就绪仍判定失败")
	}
}
