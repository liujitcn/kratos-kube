package module

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/liujitcn/kratos-admin/backend/pkg/agent"
)

const (
	// InputFormToolName 是请求管理端 AI 助手展示结构化输入表单的工具名。
	InputFormToolName = "manager_admin_ai_request_input_form"
	inputFormType     = "input_form"
	inputFormAction   = "input_form_submit"
)

var (
	inputFormIDPattern   = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]{1,63}$`)
	inputFormNamePattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
	inputFormFieldTypes  = map[string]struct{}{
		"input":    {},
		"textarea": {},
		"yaml":     {},
		"number":   {},
		"select":   {},
		"radio":    {},
		"switch":   {},
	}
)

// inputFormRequest 是 AI 请求结构化输入表单时的工具参数。
type inputFormRequest struct {
	// FormID 是表单的稳定标识。
	FormID string `json:"form_id" jsonschema:"required,description=表单稳定标识，只能使用字母、数字、下划线和短横线"`
	// Title 是表单标题。
	Title string `json:"title" jsonschema:"required,description=表单标题"`
	// Description 是表单说明。
	Description string `json:"description,omitempty" jsonschema:"description=表单说明，简明解释需要补充的信息"`
	// SubmitLabel 是表单提交按钮文字。
	SubmitLabel string `json:"submit_label,omitempty" jsonschema:"description=提交按钮文字，默认使用继续"`
	// FieldsJSON 是表单字段数组的 JSON 字符串。
	FieldsJSON string `json:"fields_json" jsonschema:"required,description=JSON格式的字段数组，支持 input、textarea、yaml、number、select、radio、switch 类型"`
}

// inputFormResponse 是结构化输入表单的后端协议。
type inputFormResponse struct {
	// Type 是结构化块类型。
	Type string `json:"type"`
	// FormID 是表单的稳定标识。
	FormID string `json:"form_id"`
	// Title 是表单标题。
	Title string `json:"title"`
	// Desc 是表单说明。
	Desc string `json:"desc,omitempty"`
	// SubmitLabel 是表单提交按钮文字。
	SubmitLabel string `json:"submit_label"`
	// Fields 是表单字段定义。
	Fields []inputFormField `json:"fields"`
}

// inputFormField 是结构化输入表单中的单个字段。
type inputFormField struct {
	// Name 是提交结果中的字段名。
	Name string `json:"name"`
	// Label 是字段展示名称。
	Label string `json:"label"`
	// Type 是字段控件类型。
	Type string `json:"type"`
	// Required 表示字段是否必填。
	Required bool `json:"required,omitempty"`
	// Placeholder 是输入控件占位提示。
	Placeholder string `json:"placeholder,omitempty"`
	// Description 是字段说明。
	Description string `json:"description,omitempty"`
	// Default 是字段默认值。
	Default any `json:"default,omitempty"`
	// Options 是下拉框或单选框选项。
	Options []inputFormOption `json:"options,omitempty"`
	// Min 是数字字段允许的最小值。
	Min *float64 `json:"min,omitempty"`
	// Max 是数字字段允许的最大值。
	Max *float64 `json:"max,omitempty"`
	// Rows 是文本或 YAML 字段的显示行数。
	Rows int `json:"rows,omitempty"`
}

// inputFormOption 是选择类字段的单个选项。
type inputFormOption struct {
	// Label 是选项展示名称。
	Label string `json:"label"`
	// Value 是提交结果中的选项值。
	Value string `json:"value"`
}

// NewInputFormTool 创建只负责表单编排、不执行业务变更的 AI 工具。
func NewInputFormTool() (agent.Tool, error) {
	return agent.InferTool[inputFormRequest, inputFormResponse](
		InputFormToolName,
		"当继续当前请求需要用户补充结构化参数时调用。只展示输入表单，不执行任何 Kubernetes 或其他业务写操作；不要猜测用户未提供的值。fields_json 必须是字段数组 JSON 字符串，字段包含 name、label、type，可选 required、placeholder、description、default、options、min、max、rows。select 和 radio 必须提供 options，YAML 粘贴内容使用 yaml 类型。",
		func(_ context.Context, request inputFormRequest) (inputFormResponse, error) {
			return buildInputForm(request)
		},
	)
}

// BuildInputFormResponseBlock 将表单工具结果转换为管理端 AI 助手可渲染的流程块。
func BuildInputFormResponseBlock(tool agent.ToolUsage) []map[string]any {
	if tool.Status != "success" {
		return nil
	}
	var form inputFormResponse
	err := json.Unmarshal([]byte(tool.Output), &form)
	if err != nil || form.Type != inputFormType {
		return nil
	}
	form, err = normalizeInputForm(form)
	if err != nil {
		return nil
	}
	return []map[string]any{{
		"type":         inputFormType,
		"form_id":      form.FormID,
		"title":        form.Title,
		"desc":         form.Desc,
		"submit_label": form.SubmitLabel,
		"fields":       form.Fields,
		"action": map[string]any{
			"flow":         "ai-input-form",
			"step":         "submit",
			"type":         inputFormAction,
			"payload_json": "{}",
		},
	}}
}

// buildInputForm 解析并校验 AI 生成的动态字段定义。
func buildInputForm(request inputFormRequest) (inputFormResponse, error) {
	var fields []inputFormField
	decoder := json.NewDecoder(strings.NewReader(request.FieldsJSON))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&fields)
	if err != nil {
		return inputFormResponse{}, fmt.Errorf("解析表单字段失败: %w", err)
	}
	var extra any
	err = decoder.Decode(&extra)
	if err != io.EOF {
		if err == nil {
			return inputFormResponse{}, fmt.Errorf("表单字段 JSON 只能包含一个数组")
		}
		return inputFormResponse{}, fmt.Errorf("表单字段 JSON 存在多余内容: %w", err)
	}
	return normalizeInputForm(inputFormResponse{
		Type:        inputFormType,
		FormID:      request.FormID,
		Title:       request.Title,
		Desc:        request.Description,
		SubmitLabel: request.SubmitLabel,
		Fields:      fields,
	})
}

// normalizeInputForm 规范化表单元数据并执行统一安全校验。
func normalizeInputForm(form inputFormResponse) (inputFormResponse, error) {
	form.FormID = strings.TrimSpace(form.FormID)
	form.Title = strings.TrimSpace(form.Title)
	form.Desc = strings.TrimSpace(form.Desc)
	form.SubmitLabel = strings.TrimSpace(form.SubmitLabel)
	if form.SubmitLabel == "" {
		form.SubmitLabel = "继续"
	}
	for index := range form.Fields {
		field := &form.Fields[index]
		field.Name = strings.TrimSpace(field.Name)
		field.Label = strings.TrimSpace(field.Label)
		field.Type = strings.TrimSpace(field.Type)
		field.Placeholder = strings.TrimSpace(field.Placeholder)
		field.Description = strings.TrimSpace(field.Description)
		for optionIndex := range field.Options {
			field.Options[optionIndex].Label = strings.TrimSpace(field.Options[optionIndex].Label)
			field.Options[optionIndex].Value = strings.TrimSpace(field.Options[optionIndex].Value)
		}
		if field.Type == "textarea" && field.Rows == 0 {
			field.Rows = 4
		}
		if field.Type == "yaml" && field.Rows == 0 {
			field.Rows = 14
		}
	}
	form.Type = inputFormType
	err := validateInputForm(form)
	if err != nil {
		return inputFormResponse{}, err
	}
	return form, nil
}

// validateInputForm 校验表单协议、字段和选择项边界。
func validateInputForm(form inputFormResponse) error {
	if !inputFormIDPattern.MatchString(form.FormID) {
		return fmt.Errorf("表单 form_id 必须匹配字母开头的稳定标识")
	}
	if form.Title == "" || utf8.RuneCountInString(form.Title) > 80 {
		return fmt.Errorf("表单标题不能为空且不能超过 80 个字符")
	}
	if utf8.RuneCountInString(form.Desc) > 240 {
		return fmt.Errorf("表单说明不能超过 240 个字符")
	}
	if utf8.RuneCountInString(form.SubmitLabel) == 0 || utf8.RuneCountInString(form.SubmitLabel) > 24 {
		return fmt.Errorf("提交按钮文字不能为空且不能超过 24 个字符")
	}
	if len(form.Fields) == 0 || len(form.Fields) > 32 {
		return fmt.Errorf("表单字段数量必须在 1 到 32 个之间")
	}
	names := make(map[string]struct{}, len(form.Fields))
	for _, field := range form.Fields {
		if !inputFormNamePattern.MatchString(field.Name) || utf8.RuneCountInString(field.Name) > 64 {
			return fmt.Errorf("表单字段名 %q 不合法", field.Name)
		}
		if _, exists := names[field.Name]; exists {
			return fmt.Errorf("表单字段名 %q 重复", field.Name)
		}
		names[field.Name] = struct{}{}
		if field.Label == "" || utf8.RuneCountInString(field.Label) > 80 {
			return fmt.Errorf("表单字段 %q 的 label 不能为空且不能超过 80 个字符", field.Name)
		}
		if _, ok := inputFormFieldTypes[field.Type]; !ok {
			return fmt.Errorf("表单字段 %q 的类型 %q 不支持", field.Name, field.Type)
		}
		if utf8.RuneCountInString(field.Placeholder) > 200 || utf8.RuneCountInString(field.Description) > 240 {
			return fmt.Errorf("表单字段 %q 的提示文字过长", field.Name)
		}
		if field.Type != "number" && (field.Min != nil || field.Max != nil) {
			return fmt.Errorf("表单字段 %q 只有 number 类型可以设置 min 或 max", field.Name)
		}
		if field.Min != nil && field.Max != nil && *field.Min > *field.Max {
			return fmt.Errorf("表单字段 %q 的 min 不能大于 max", field.Name)
		}
		if field.Type != "textarea" && field.Type != "yaml" && field.Rows != 0 {
			return fmt.Errorf("表单字段 %q 只有 textarea 或 yaml 类型可以设置 rows", field.Name)
		}
		if (field.Type == "textarea" || field.Type == "yaml") && (field.Rows < 1 || field.Rows > 40) {
			return fmt.Errorf("表单字段 %q 的 rows 必须在 1 到 40 之间", field.Name)
		}
		if field.Type == "select" || field.Type == "radio" {
			if len(field.Options) == 0 || len(field.Options) > 100 {
				return fmt.Errorf("表单字段 %q 的选项数量必须在 1 到 100 个之间", field.Name)
			}
			values := make(map[string]struct{}, len(field.Options))
			for _, option := range field.Options {
				if option.Label == "" || option.Value == "" || utf8.RuneCountInString(option.Label) > 80 || utf8.RuneCountInString(option.Value) > 128 {
					return fmt.Errorf("表单字段 %q 存在无效选项", field.Name)
				}
				if _, exists := values[option.Value]; exists {
					return fmt.Errorf("表单字段 %q 的选项值 %q 重复", field.Name, option.Value)
				}
				values[option.Value] = struct{}{}
			}
		} else if len(field.Options) > 0 {
			return fmt.Errorf("表单字段 %q 只有 select 或 radio 类型可以设置 options", field.Name)
		}
	}
	return nil
}
