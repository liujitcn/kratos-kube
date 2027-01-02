<template>
  <div class="table-box">
    <ProTable ref="table" row-key="id" :columns="columns" :header-actions="actions" :request-api="load" :tool-button="['setting', 'search']" />
    <ProDrawer
      v-model="detailVisible"
      :title="t(actionResult?.label ?? 'common.action.detail')"
      :size="actionResult ? 650 : config.detailComponent ? 1100 : 840"
      class="kube-detail-drawer"
      append-to-body
      destroy-on-close
      @closed="resetDetail"
    >
      <component v-if="!actionResult && detail && config.detailComponent" :is="config.detailComponent" :row="detail" v-bind="config.title === 'resource_info' ? { scope, initialTab: config.initialDetailTab } : {}" />
      <el-descriptions direction="horizontal" v-else :column="actionResult ? 1 : 2" border>
        <el-descriptions-item v-if="detailScope" :label="scope.scopeLabel.value">{{ detailScope }}</el-descriptions-item>
        <el-descriptions-item v-for="(value, key) in detailFields" :key="key" :label="fieldLabel(String(key))">
          <pre class="detail-value" :class="{ 'detail-json': isStructuredValue(value) }">{{ enumLabel(config.title, String(key), value) ?? displayValue(value, String(key)) }}</pre>
        </el-descriptions-item>
      </el-descriptions>
    </ProDrawer>
    <ManifestCreate v-if="config.manifestAction && manifestVisible" v-model="manifestVisible" :title="t(config.manifestAction.label)" @created="table?.getTableList()" />
    <FormDialog
      v-if="config.edit" v-model="formVisible" :title="t(form.id ? 'common.action.edit' : 'common.action.create')"
      class="adaptive-dialog kube-field-form" width="min(960px, 95vw)" style="height: auto; max-height: calc(100dvh - 32px)"
      label-width="var(--kube-label-width)"
      label-position="right" append-to-body align-center destroy-on-close
      :model="form" :fields="formFields" :confirm-loading="saving" @confirm="submit" @closed="!formVisible && clearForm()"
    >
      <template #submit_error>
        <el-alert :title="submitError" type="error" :closable="false" show-icon />
      </template>
      <template #notification_config>
        <AlertNotification v-model="notification" :tenant-id="String(form.tenant_id || '')" />
      </template>
      <template #kubeconfig_command>
        <div class="kubeconfig-hint">
          <code>kubectl config view --minify --flatten --raw</code>
          <div>{{ t('manager.kube.kubeconfig_command_hint') }}</div>
        </div>
      </template>
    </FormDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, h, onMounted, reactive, ref, watch } from "vue";
import { ElMessage } from "element-plus";
import { confirmAction, handleConfirmDismissal } from "@liujitcn/kratos-admin-core/utils";
import { CirclePlus, Delete, EditPen, View } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import FormDialog from "@liujitcn/kratos-admin-core/components/Dialog/FormDialog.vue";
import type { ColumnProps, EnumProps, HeaderActionProps, ProTableInstance, SearchProps } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import type { KubePageFilters } from "../shared/types";
import { pageRequest, type Row, type TableConfig } from "../shared/types";
import { enumLabel, enumOptions } from "../shared/enums";
import ProDrawer from "@liujitcn/kratos-admin-core/components/Dialog/ProDrawer.vue";
import ManifestCreate from "./ManifestCreate.vue";
import ClusterScopeSelect from "../clusters/ClusterScopeSelect.vue";
import { displayFields, displayValue, isIdentifier } from "../shared/display-fields";
import AlertNotification from "../alerts/AlertNotification.vue";
import { messageCategoryOptions, withDetailNames, withUserNames } from "../../api/manager/admin/v1/display_names";
import { useClusterScope } from "../clusters/cluster-scope";
import { resourceInfoService } from "../../api/manager/admin/v1/resource_info";
import { clusterCredentialService } from "../../api/manager/admin/v1/cluster_credential";
import type { ProFormField, ProFormOption } from "@liujitcn/kratos-admin-core/components/ProForm/interface";

const props = defineProps<{ config: TableConfig }>();
const { BUTTONS } = useAuthButtons();
const table = ref<ProTableInstance>();
const scope = useClusterScope();
const namespaceOptions = ref<EnumProps[]>([]);
/** 判断过滤值是否实际锁定了一个搜索条件。 */
function hasFilterValue(value: unknown) {
  return value !== undefined && value !== null && value !== "" && (!Array.isArray(value) || value.length > 0);
}
/** 判断搜索字段是否已由表格上下文固定。 */
function isFixedSearch(field: string, search?: SearchProps) {
  const key = search?.key ?? field;
  const filters = props.config.filters as Record<string, unknown> | undefined;
  return Boolean(filters && Object.prototype.hasOwnProperty.call(filters, key) && hasFilterValue(filters[key]));
}
const scopeSearch = computed(() => props.config.showScopeSearch !== false && !hasFilterValue(props.config.filters?.cluster_id) && !hasFilterValue(props.config.filters?.project_id) && !hasFilterValue(props.config.filters?.tenant_id));
const namespaceSearch = computed(() => props.config.fields.includes("namespace") && (props.config.search?.includes("namespace") || props.config.searchOnly?.includes("namespace")) && props.config.filters?.category !== 1 && props.config.filters?.namespace === undefined);
const selectedScope = computed(() => scope.normalize(String(table.value?.searchParam?.tenant_project_tree_value || "")));
const namespaceScope = computed(() => ({ ...selectedScope.value, ...props.config.filters }));
onMounted(() => scope.load());

watch([namespaceScope, namespaceSearch], async ([selection, enabled], [previousSelection], onCleanup) => {
  if (!enabled) return;
  if (previousSelection && table.value?.searchParam && (selection.tenant_id !== previousSelection.tenant_id || selection.project_id !== previousSelection.project_id || selection.cluster_id !== previousSelection.cluster_id)) {
    delete table.value.searchParam.namespace;
  }
  let cancelled = false;
  onCleanup(() => { cancelled = true; });
  namespaceOptions.value = [];
  try {
    const { tenant_id, project_id, cluster_id = "" } = selection;
    const result = await resourceInfoService.OptionResourceNamespace({ tenant_id, project_id, cluster_id });
    if (!cancelled) namespaceOptions.value = (result.items ?? []).map(name => ({ label: name, value: name }));
  } catch { /* 请求层统一展示错误 */ }
}, { immediate: true, flush: "sync" });

let detailRevision = 0;
let formRevision = 0;
const detail = ref<Row>();
const actionResult = ref<{ label: string; fields: Record<string, unknown> }>();
const detailScope = computed(() => !actionResult.value && detail.value ? scope.label(detail.value) : "");
const detailFields = computed(() => displayFields(actionResult.value?.fields ?? detail.value ?? {}));
const pageRows = ref<Row[]>([]);
const hasScopeName = computed(() => pageRows.value.some(row => scope.label(row)));
const detailVisible = ref(false);
const formVisible = ref(false);
const manifestVisible = ref(false);
watch(formVisible, opened => { if (!opened) formRevision++; }, { flush: "sync" });
watch(detailVisible, opened => { if (!opened) detailRevision++; }, { flush: "sync" });
watch(() => props.config, () => {
  formRevision++;
  detailRevision++;
  formVisible.value = false;
  detailVisible.value = false;
});
const form = reactive<Record<string, unknown>>({});
const saving = ref(false);
const submitError = ref("");
const notification = computed({
  get: () => String(form.notification_config || ""),
  set: value => { form.notification_config = value; },
});
const categoryOptions = ref<ProFormOption[]>([]);
watch(formVisible, async (opened, _, onCleanup) => {
  categoryOptions.value = [];
  if (!opened || props.config.title !== "alert_rule") return;
  let cancelled = false;
  onCleanup(() => { cancelled = true; });
  try {
    const options = await messageCategoryOptions();
    if (!cancelled) categoryOptions.value = options;
  } catch { /* 请求层已展示错误，保留原分类。 */ }
});
const credentialOptions = ref<ProFormOption[]>([]);
const credentialLoading = ref(false);
const hasCredential = computed(() => props.config.edit?.fields.some(field => field.prop === "credential_id"));
const credentialOwner = computed(() => {
  const cluster = scope.clusterMap.value.get(String(form.cluster_id ?? props.config.filters?.cluster_id ?? ""));
  return {
    tenant_id: String(form.tenant_id || props.config.filters?.tenant_id || cluster?.tenant_id || ""),
    project_id: String(form.project_id || props.config.filters?.project_id || cluster?.project_id || ""),
  };
});
watch([formVisible, hasCredential, credentialOwner], async ([opened, enabled, owner], _, onCleanup) => {
  credentialOptions.value = [];
  credentialLoading.value = false;
  if (!opened || !enabled || !owner.tenant_id || !owner.project_id) return;
  let cancelled = false;
  onCleanup(() => { cancelled = true; });
  credentialLoading.value = true;
  try {
    const options: ProFormOption[] = [];
    const type = props.config.title === "cluster_info" ? 1 : 2;
    for (let page = 1; ; page++) {
      const result = await clusterCredentialService.PageClusterCredential({ ...owner, keyword: "", status: 1, page_num: page, page_size: 100 });
      if (cancelled) return;
      const rows = result.cluster_credentials ?? [];
      options.push(...rows.filter(row => row.name && Number(row.credential_type) === type).map(row => ({ value: row.id, label: row.name })));
      if (rows.length < 100 || page * 100 >= Number(result.total ?? 0)) break;
    }
    credentialOptions.value = options;
  } catch { /* 请求层统一展示错误 */ }
  finally { if (!cancelled) credentialLoading.value = false; }
});
const canEdit = computed(() => Boolean(props.config.edit && BUTTONS.value[`${props.config.edit.permission}:save`]));
const canDelete = computed(() => Boolean(props.config.edit && BUTTONS.value[`${props.config.edit.permission}:delete`]));
/** 切换授权范围时只保留同一租户下的接收人。 */
function changeProject(value: string) {
  const project = scope.projects.value.find(item => item.project_id === value);
  if (project?.tenant_id !== form.tenant_id) form.notification_config = "";
  form.tenant_id = project?.tenant_id || "";
  form.cluster_id = "";
}
const relationOptions = computed<Record<string, ProFormOption[]>>(() => ({
  project_id: scope.projects.value.map(item => ({ value: item.project_id, label: item.label })),
  cluster_id: scope.clusters.value
    .filter(item => item.name && (!("project_id" in form) || (item.tenant_id === form.tenant_id && item.project_id === form.project_id)))
    .map(item => ({ value: item.id, label: item.name })),
  credential_id: credentialOptions.value,
  message_category_id: categoryOptions.value,
}));
const formFields = computed<ProFormField[]>(() => {
  const fields = (props.config.edit?.fields ?? []).map(field => {
    const result = { ...field, label: fieldLabel(field.prop) };
    if (field.prop === "credential_content_secret") {
      result.props = {
        ...field.props,
        placeholderText: t(form.id ? "manager.kube.credential_keep_placeholder" : "manager.kube.kubeconfig_placeholder"),
        lineLabel: t("manager.kube.yaml_line_unit"),
      };
      result.rules = [{ required: !form.id, message: t("manager.kube.kubeconfig_placeholder") }];
    } else if (field.prop === "monitor_token") {
      result.props = { placeholder: t(form.id ? "manager.kube.credential_keep_placeholder" : "manager.kube.monitor_token_placeholder") };
      result.rules = [{ required: !form.id, pattern: /^(?:\{.*\}|(?:Bearer\s+)?[^\s{}]+)$/i, message: t("manager.kube.monitor_token_placeholder"), trigger: "blur" }];
    } else if (field.prop === "monitor_username" || field.prop === "monitor_password") {
      if (form.id) result.props = { ...field.props, placeholder: t("manager.kube.credential_keep_placeholder") };
      const other = field.prop === "monitor_username" ? form.monitor_password : form.monitor_username;
      result.rules = [{ required: !form.id || Boolean(other), message: t("common.validation.required_input", { field: result.label }), trigger: "blur" }];
    } else if (field.prop in relationOptions.value) {
      const options = relationOptions.value[field.prop];
      const project = field.prop === "project_id";
      const current = form[field.prop];
      // 异步选项未就绪或关联已失效时，避免选择框将模型值直接作为文案。
      result.visible = model => (field.visible?.(model) ?? true) && (!current || options.some(item => item.value === current));
      result.options = options;
      result.props = { ...field.props, filterable: true, clearable: !project, valueOnClear: "",
        ...(project ? { disabled: Boolean(form.id), onChange: changeProject } : {}),
        ...(field.prop === "credential_id" ? { loading: credentialLoading.value } : {}),
      };
      if (project) result.rules = [{ required: true, message: t("common.validation.required_select", { field: result.label }) }];
    } else if (Array.isArray(field.options) && enumOptions(props.config.title, field.prop)) {
      result.options = field.options.map(option => ({ ...option, label: enumLabel(props.config.title, field.prop, option.value) ?? option.label }));
    }
    return result;
  });
  if (submitError.value) fields.push({ prop: "submit_error", label: "", component: "slot", itemProps: { labelWidth: "0" } });
  return fields;
});
/** 异常项的分类、诊断编码与资源及集群同名字段含义不同。 */
function fieldLabel(key: string) {
  if (props.config.title === "issue" && (key === "category" || key === "code")) {
    return t(`manager.kube.field.issue_${key}`);
  }
  return t(`manager.kube.field.${key}`);
}
/** 判断详情字段是否为结构化 JSON（对象或 JSON 字符串），用于套用代码块样式。 */
function isStructuredValue(value: unknown) {
  if (value != null && typeof value === 'object') return true;
  return typeof value === 'string' && /^\s*[[{]/.test(value);
}
/** 根据表格配置生成统一的搜索项。 */
function columnSearch(field: string): SearchProps | undefined {
  const configured = props.config.searchConfig?.[field];
  if (field === "cluster_id" && scopeSearch.value) return undefined;
  if (isFixedSearch(field, configured)) return undefined;
  const searchIndex = props.config.search?.indexOf(field) ?? -1;
  const searchOnlyIndex = props.config.searchOnly?.indexOf(field) ?? -1;
  const orderIndex = searchIndex >= 0 ? searchIndex : searchOnlyIndex;
  if (field === "namespace" && orderIndex >= 0) {
    return namespaceSearch.value ? {
      el: "select",
      order: orderIndex + 2,
      enum: namespaceOptions.value,
      props: { filterable: true, allowCreate: true, defaultFirstOption: true, valueOnClear: undefined },
    } : undefined;
  }
  if (configured) return { ...configured, order: configured.order ?? (orderIndex >= 0 ? orderIndex + 2 : undefined) };
  if (orderIndex < 0) return undefined;
  return {
    el: "input",
    order: orderIndex + 2,
    ...(field === "keyword" ? { key: "keyword", label: fieldLabel("keyword") } : {}),
  };
}

const columns = computed<ColumnProps[]>(() => {
  const fields = props.config.fields.filter(field => !isIdentifier(field) && (!field.endsWith("_name") || pageRows.value.some(row => row[field])));
  const list: ColumnProps[] = fields.map((field, index) => ({
    prop: field, label: fieldLabel(field), render: scope => enumLabel(props.config.title,field,scope.row[field]) ?? displayValue(scope.row[field], field), minWidth: field.endsWith("_at") ? 180 : 135, showOverflowTooltip: true,
    search: columnSearch(field),
  }));
  const searchFields = [...(props.config.search ?? []), ...(props.config.searchOnly ?? [])];
  for (const field of searchFields) {
    if (list.some(column => column.prop === field)) continue;
    const search = columnSearch(field);
    if (!search) continue;
    list.push({ prop: field, label: search.label ?? fieldLabel(field), isShow: false, isSetting: false, search });
  }
  const renderSearch = (search: { searchParam: Record<string, unknown> }) => h(ClusterScopeSelect, {
    scope, project: true,
    modelValue: String(search.searchParam.tenant_project_tree_value || ""),
    "onUpdate:modelValue": value => { search.searchParam.tenant_project_tree_value = value; },
  });
  renderSearch.inheritAttrs = false;
  list.unshift({
    prop: "scope_name", label: scope.scopeLabel.value, isShow: hasScopeName.value, isSetting: hasScopeName.value,
    minWidth: scope.isDefaultTenant.value ? 220 : 160, showOverflowTooltip: true,
    render: ({ row }) => scope.label(row) || "—",
    search: scopeSearch.value ? { key: "tenant_project_tree_value", order: 1, render: renderSearch } : undefined,
  });
  list.push({ prop: "operation", label: t("common.field.action"), fixed: "right", cellType: "actions", actions: [
    { label: t("common.action.detail"), type: "primary", link: true, icon: View, onClick: scope => openDetail(String(scope.row.id)) },
    { label: t("common.action.edit"), type: "primary", link: true, icon: EditPen, hidden: () => !canEdit.value, onClick: async scope => openForm(String(scope.row.id)) },
    { label: t("common.action.delete"), type: "danger", link: true, icon: Delete, hidden: () => !canDelete.value, onClick: async scope => remove(String(scope.row.id)) },
    ...(props.config.rowActions ?? []).map<NonNullable<ColumnProps["actions"]>[number]>(action => ({
      label: t(action.label), type: "primary" as const, link: true, icon: action.icon,
      hidden: scope => !BUTTONS.value[action.key] || (action.visible ? !action.visible(scope.row as Row) : false),
      onClick: async scope => {
        if (!BUTTONS.value[action.key]) return;
        const revision = ++detailRevision;
        const fields = await action.run(scope.row as Row);
        if (fields && revision === detailRevision && BUTTONS.value[action.key]) {
          actionResult.value = { label: action.label, fields };
          detailVisible.value = true;
        }
        table.value?.getTableList();
      },
    })),
  ] });
  return list;
});

const actions = computed<HeaderActionProps[]>(() => {
  const items: HeaderActionProps[] = [];
  if (canEdit.value) items.push({ label: t("common.action.create"), type: "primary", icon: CirclePlus, onClick: () => openForm() });
  const action = props.config.manifestAction;
  if (action && BUTTONS.value[action.key]) items.push({ label: t(action.label), type: "primary", icon: CirclePlus, onClick: () => { manifestVisible.value = true; } });
  return items;
});
async function load(params: Partial<KubePageFilters> & { tenant_project_tree_value?: string }) {
  const { tenant_project_tree_value, ...search } = params;
  const selection = scope.normalize(tenant_project_tree_value);
  if (namespaceSearch.value && search.namespace === "") delete search.namespace;
  const response = await props.config.page(pageRequest({ ...search, ...selection, ...props.config.filters }));
  const list = await withUserNames(response.items, props.config.fields);
  pageRows.value = list;
  return { data: { list, total: response.total } };
}
/** 详情按需补全关联名称，编辑、操作始终读取原始记录。 */
async function openDetail(id: string) {
  const revision = ++detailRevision;
  const row = await props.config.get(id);
  if (revision !== detailRevision) return;
  const resolved = props.config.title === "resource_info" ? row : await withDetailNames(row);
  if (revision !== detailRevision) return;
  detail.value = resolved;
  actionResult.value = undefined;
  detailVisible.value = true;
}
function resetDetail() {
  if (detailVisible.value) return;
  detail.value = undefined;
  actionResult.value = undefined;
}
function clearForm() {
  Object.keys(form).forEach(key => delete form[key]);
}
async function openForm(id?: string) {
  const edit = props.config.edit;
  if (!edit || !canEdit.value) return;
  const revision = ++formRevision;
  const record = id ? await props.config.get(id) : undefined;
  if (revision !== formRevision || !canEdit.value) return;
  const row = record && edit.prepare ? edit.prepare(record) : record ?? {};
  submitError.value = "";
  clearForm();
  for (const [key, value] of Object.entries(edit.defaults)) form[key] = key in row ? row[key as keyof typeof row] : value;
  formVisible.value = true;
}
async function submit() {
  if (!props.config.edit || !canEdit.value || !formVisible.value || saving.value) return;
  const revision = formRevision;
  submitError.value = "";
  saving.value = true;
  try {
    await props.config.edit.save({ ...form });
    if (revision === formRevision) formVisible.value = false;
    ElMessage.success(t("common.message.success"));
    table.value?.getTableList();
  } catch (error) {
    if (revision !== formRevision) return;
    submitError.value = error instanceof Error && error.message ? error.message : t("common.message.system_error");
  } finally {
    saving.value = false;
  }
}
async function remove(id: string) {
  const edit = props.config.edit;
  if (!edit || !canDelete.value) return;
  await confirmAction(`${t("manager.kube.confirm_delete")} (#${id})`, { title: t("common.action.delete") }).then(async () => {
    if (edit !== props.config.edit || !canDelete.value) return;
    await edit.remove(id);
    table.value?.getTableList();
  }, handleConfirmDismissal);
}
</script>

<style scoped>
.detail-value {
  max-width: 100%;
  margin: 0;
  font-family: inherit;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
.detail-value.detail-json {
  box-sizing: border-box;
  max-width: 100%;
  max-height: 240px;
  margin: 0;
  padding: 8px 10px;
  overflow: auto;
  font-family: var(--el-font-family-mono, monospace);
  font-size: 12px;
  line-height: 1.6;
  white-space: pre-wrap;
  overflow-wrap: break-word;
  word-break: break-word;
  color: var(--el-text-color-primary);
  background: var(--el-fill-color-light);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: var(--el-border-radius-base);
}
.kubeconfig-hint {
  box-sizing: border-box;
  width: 100%;
  padding: 8px 12px;
  font-size: 12px;
  line-height: 1.6;
  color: var(--el-text-color-secondary);
  background: var(--el-fill-color-light);
  border-radius: var(--el-border-radius-base);
}
.kubeconfig-hint code {
  display: block;
  margin-bottom: 4px;
  color: var(--el-text-color-primary);
  overflow-wrap: anywhere;
  user-select: all;
}
</style>
