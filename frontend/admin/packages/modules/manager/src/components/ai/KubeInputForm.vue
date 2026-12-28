<template>
  <section v-if="formBlock" class="kube-ai-input-form">
    <div class="kube-ai-input-form__header">
      <strong>{{ formBlock.title }}</strong>
      <p v-if="formBlock.desc">{{ formBlock.desc }}</p>
    </div>
    <el-form
      ref="formRef"
      :model="fieldValues"
      label-position="top"
      class="kube-ai-input-form__body"
      @submit.prevent="submit"
    >
      <el-form-item
        v-for="field in formFields"
        :key="field.name"
        :label="field.label"
        :prop="field.name"
        :rules="field.required ? [{ required: true, message: `请填写${field.label}`, trigger: ['blur', 'change'] }] : []"
      >
        <p v-if="field.description" class="kube-ai-input-form__field-desc">{{ field.description }}</p>
        <el-input
          v-if="field.type === 'input'"
          v-model="fieldValues[field.name]"
          :placeholder="field.placeholder"
        />
        <el-input
          v-else-if="field.type === 'textarea' || field.type === 'yaml'"
          v-model="fieldValues[field.name]"
          type="textarea"
          :rows="field.rows || (field.type === 'yaml' ? 14 : 4)"
          :placeholder="field.placeholder"
          :spellcheck="field.type !== 'yaml'"
        />
        <el-input-number
          v-else-if="field.type === 'number'"
          v-model="fieldValues[field.name]"
          :min="field.min"
          :max="field.max"
          controls-position="right"
        />
        <el-select
          v-else-if="field.type === 'select'"
          v-model="fieldValues[field.name]"
          :placeholder="field.placeholder || '请选择'"
          filterable
          style="width: 100%"
        >
          <el-option v-for="option in field.options" :key="option.value" :label="option.label" :value="option.value" />
        </el-select>
        <el-radio-group v-else-if="field.type === 'radio'" v-model="fieldValues[field.name]">
          <el-radio v-for="option in field.options" :key="option.value" :value="option.value">{{ option.label }}</el-radio>
        </el-radio-group>
        <el-switch v-else-if="field.type === 'switch'" v-model="fieldValues[field.name]" />
      </el-form-item>
      <el-button
        type="primary"
        native-type="submit"
        :icon="ArrowRight"
        :disabled="!isActive"
      >
        {{ formBlock.submit_label || '继续' }}
      </el-button>
    </el-form>
  </section>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from "vue";
import { ArrowRight } from "@element-plus/icons-vue";
import type { FormInstance } from "element-plus";
import type { AiAction } from "@liujitcn/kratos-admin-system/rpc/base/v1/ai_message";

/** AI 表单字段协议。 */
type InputFormField = {
  name: string;
  label: string;
  type: "input" | "textarea" | "yaml" | "number" | "select" | "radio" | "switch";
  required?: boolean;
  placeholder?: string;
  description?: string;
  default?: unknown;
  options?: Array<{ label: string; value: string }>;
  min?: number;
  max?: number;
  rows?: number;
};

/** AI 输入表单流程块。 */
type InputFormBlock = {
  type: "input_form";
  form_id: string;
  title: string;
  desc?: string;
  submit_label?: string;
  fields: InputFormField[];
  disabled?: boolean;
  action?: AiAction;
};

/** AI 消息中供流程块渲染器使用的最小消息协议。 */
type InputFormMessage = {
  id?: string | number;
  blocks?: Array<{ type?: string } & Partial<InputFormBlock>>;
};

const props = defineProps<{
  /** 当前助手消息及其结构化表单块。 */
  message: InputFormMessage;
  /** 当前会话中最新可交互流程消息的编号。 */
  activeFlowMessageId: string;
}>();

const emit = defineEmits<{
  /** 将表单动作和可读补充信息交回聊天页。 */
  "flow-action": [action: AiAction, label?: string];
}>();

const formRef = ref<FormInstance>();
const fieldValues = reactive<Record<string, any>>({});

const formBlock = computed<InputFormBlock | undefined>(() => {
  const block = props.message.blocks?.find(item => item.type === "input_form");
  return block as InputFormBlock | undefined;
});

const formFields = computed(() => formBlock.value?.fields ?? []);

const isActive = computed(() => {
  const messageID = String(props.message.id ?? "");
  return Boolean(
    !formBlock.value?.disabled &&
    formBlock.value?.action &&
    messageID === props.activeFlowMessageId &&
    isFlowActionFromMessage(formBlock.value.action, messageID)
  );
});

watch(formFields, initializeValues, { immediate: true, deep: true });

/** 按后端字段定义初始化表单值，不改动 YAML 等文本内容。 */
function initializeValues(fields: InputFormField[]) {
  Object.keys(fieldValues).forEach(name => delete fieldValues[name]);
  fields.forEach(field => {
    if (field.default !== undefined) {
      fieldValues[field.name] = field.default;
      return;
    }
    fieldValues[field.name] = field.type === "switch" ? false : field.type === "number" ? undefined : "";
  });
}

/** 校验并提交当前表单，继续原 AI 会话。 */
async function submit() {
  if (!isActive.value || !formBlock.value?.action) return;
  const form = formRef.value;
  if (!form) return;
  const valid = await form.validate().catch(() => false);
  if (!valid) return;

  const payload = Object.fromEntries(formFields.value.map(field => [field.name, fieldValues[field.name]]));
  const action: AiAction = {
    ...formBlock.value.action,
    payload_json: JSON.stringify(payload)
  };
  emit("flow-action", action, buildReadableText(formBlock.value, payload));
}

/** 构造会话中可读的表单补充信息，便于模型理解用户提交的参数。 */
function buildReadableText(block: InputFormBlock, payload: Record<string, unknown>) {
  return `我已按表单补充以下信息，请继续执行原请求。\n\n表单：${block.title}\n\n\`\`\`json\n${JSON.stringify(payload, null, 2)}\n\`\`\``;
}

/** 判断流程动作是否仍属于当前助手消息，避免重复提交旧表单。 */
function isFlowActionFromMessage(action: AiAction | undefined, messageID: string) {
  if (!messageID || !action?.source_message_id || !action.action_id) return false;
  return action.source_message_id === messageID && String(action.flow_version || "") === messageID;
}
</script>

<style scoped>
.kube-ai-input-form {
  width: min(100%, 760px);
  padding: 14px;
  border: 1px solid var(--admin-page-divider);
  border-radius: var(--admin-page-radius);
  background: var(--admin-page-bg);
}

.kube-ai-input-form__header strong {
  color: var(--admin-page-text-primary);
}

.kube-ai-input-form__header p,
.kube-ai-input-form__field-desc {
  margin: 5px 0 0;
  color: var(--admin-page-text-secondary);
  font-size: 12px;
}

.kube-ai-input-form__body {
  margin-top: 14px;
}

.kube-ai-input-form__body :deep(.el-input-number),
.kube-ai-input-form__body :deep(.el-input),
.kube-ai-input-form__body :deep(.el-textarea) {
  width: 100%;
}

.kube-ai-input-form__body :deep(.el-textarea__inner) {
  font-family: var(--kube-font-mono, ui-monospace, SFMono-Regular, Menlo, monospace);
}
</style>
