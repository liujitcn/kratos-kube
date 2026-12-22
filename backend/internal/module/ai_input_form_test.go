package module

import (
	"context"
	"testing"

	"github.com/liujitcn/kratos-admin/backend/pkg/agent"
)

// TestNewInputFormTool 验证表单工具可以生成可执行的 Eino 工具定义。
func TestNewInputFormTool(t *testing.T) {
	tool, err := NewInputFormTool()
	if err != nil {
		t.Fatal(err)
	}
	info, err := tool.Info(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != InputFormToolName {
		t.Fatalf("工具名为 %q，期望 %q", info.Name, InputFormToolName)
	}
}

// TestBuildInputFormResponseBlock 验证合法表单会注入可回传的流程动作。
func TestBuildInputFormResponseBlock(t *testing.T) {
	blocks := BuildInputFormResponseBlock(agent.ToolUsage{
		Name:   InputFormToolName,
		Status: "success",
		Output: `{"type":"input_form","form_id":"kubernetes-deploy","title":"补充部署信息","desc":"请填写目标环境","submit_label":"继续部署","fields":[{"name":"namespace","label":"命名空间","type":"input","required":true},{"name":"manifest","label":"Kubernetes YAML","type":"yaml","required":true}]}`,
	})
	if len(blocks) != 1 {
		t.Fatalf("表单流程块数量为 %d，期望 1", len(blocks))
	}
	if blocks[0]["type"] != inputFormType {
		t.Fatalf("流程块类型为 %v，期望 %s", blocks[0]["type"], inputFormType)
	}
	action, ok := blocks[0]["action"].(map[string]any)
	if !ok {
		t.Fatalf("流程块缺少 action: %#v", blocks[0]["action"])
	}
	if action["flow"] != "ai-input-form" || action["step"] != "submit" || action["type"] != inputFormAction || action["payload_json"] != "{}" {
		t.Fatalf("表单动作不符合协议: %#v", action)
	}
}

// TestBuildInputFormResponseBlockRejectsInvalidForm 验证非法字段不会生成可交互流程块。
func TestBuildInputFormResponseBlockRejectsInvalidForm(t *testing.T) {
	blocks := BuildInputFormResponseBlock(agent.ToolUsage{
		Name:   InputFormToolName,
		Status: "success",
		Output: `{"type":"input_form","form_id":"kubernetes-deploy","title":"补充部署信息","fields":[{"name":"namespace","label":"命名空间","type":"unknown"}]}`,
	})
	if len(blocks) != 0 {
		t.Fatalf("非法表单仍生成了流程块: %#v", blocks)
	}
}
