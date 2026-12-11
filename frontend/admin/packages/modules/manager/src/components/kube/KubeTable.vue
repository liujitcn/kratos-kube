<template>
  <div class="table-box">
    <ProTable ref="table" row-key="id" :columns="columns" :header-actions="actions" :request-api="load" />
    <el-dialog v-model="detailVisible" :title="t('common.action.detail')"  :width="config.detailComponent ? '1100px' : '840px'" destroy-on-close>
      <component v-if="detail && config.detailComponent" :is="config.detailComponent" :row="detail" />
      <el-descriptions v-else-if="detail" :column="2" border>
        <el-descriptions-item v-for="(value, key) in detail" :key="key" :label="fieldLabel(String(key))">
          <pre class="detail-value">{{ enumLabel(config.title, String(key), value) ?? display(value) }}</pre>
        </el-descriptions-item>
      </el-descriptions>
    </el-dialog>
    <ManifestCreate v-if="config.manifestAction && manifestVisible" v-model="manifestVisible" :title="t(config.manifestAction.label)" @created="table?.getTableList()" />
    <FormDialog v-if="config.edit" v-model="formVisible" :title="t(form.id ? 'common.action.edit' : 'common.action.create')" width="720px" :model="form" :fields="formFields" :confirm-loading="saving" @confirm="submit">
      <template #submit_error>
        <el-alert :title="submitError" type="error" :closable="false" show-icon />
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
import { ElMessage, ElMessageBox } from "element-plus";
import { CirclePlus } from "@element-plus/icons-vue";
import { t } from "@liujitcn/kratos-admin-core";
import { useAuthButtons } from "@liujitcn/kratos-admin-core/auth";
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import FormDialog from "@liujitcn/kratos-admin-core/components/Dialog/FormDialog.vue";
import type { ColumnProps, EnumProps, HeaderActionProps, ProTableInstance, SearchProps } from "@liujitcn/kratos-admin-core/components/ProTable/interface";
import type { KubePageFilters } from "./types";
import { pageRequest, type Row, type TableConfig } from "./types";
import { enumLabel, enumOptions } from "./enums";
import ManifestCreate from "./ManifestCreate.vue";
import ClusterScopeSelect from "./ClusterScopeSelect.vue";
import { useClusterScope } from "./cluster-scope";
import { resourceInfoService } from "../../api/manager/admin/v1/resource_info";
import { clusterCredentialService } from "../../api/manager/admin/v1/cluster_credential";
import type { ProFormField, ProFormOption } from "@liujitcn/kratos-admin-core/components/ProForm/interface";

const props = defineProps<{ config: TableConfig }>();
const { BUTTONS } = useAuthButtons();
const table = ref<ProTableInstance>();
const scope = useClusterScope();
const namespaceOptions = ref<EnumProps[]>([]);
const scopeSearch = computed(() => !props.config.filters?.cluster_id && !props.config.filters?.project_id && !props.config.filters?.tenant_id);
const namespaceSearch = computed(() => props.config.fields.includes("namespace") && props.config.search?.includes("namespace") && props.config.filters?.category !== 1 && props.config.filters?.namespace === undefined);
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

const detail = ref<Row>();
const detailVisible = ref(false);
const formVisible = ref(false);
const manifestVisible = ref(false);
const form = reactive<Record<string, unknown>>({});
const saving = ref(false);
const submitError = ref("");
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
      options.push(...rows.filter(row => Number(row.credential_type) === type).map(row => ({ value: row.id, label: row.name })));
      if (rows.length < 100 || page * 100 >= Number(result.total ?? 0)) break;
    }
    credentialOptions.value = options;
  } catch { /* 请求层统一展示错误 */ }
  finally { if (!cancelled) credentialLoading.value = false; }
});
const canEdit = computed(() => Boolean(props.config.edit && BUTTONS.value[`${props.config.edit.permission}:save`]));
const canDelete = computed(() => Boolean(props.config.edit && BUTTONS.value[`${props.config.edit.permission}:delete`]));
const formFields = computed<ProFormField[]>(() => {
  const fields = (props.config.edit?.fields ?? []).map(field => {
    const result = { ...field, label: fieldLabel(field.prop) };
    if (field.prop === "credential_content_secret") result.props = { ...field.props, placeholder: t("manager.kube.credential_keep_placeholder") };
    if (field.prop === "credential_id") {
      result.options = credentialOptions.value;
      result.props = { ...field.props, loading: credentialLoading.value };
    } else if (Array.isArray(field.options) && enumOptions(props.config.title, field.prop)) {
      result.options = field.options.map(option => ({ ...option, label: enumLabel(props.config.title, field.prop, option.value) ?? option.label }));
    }
    return result;
  });
  if (submitError.value) fields.push({ prop: "submit_error", label: "", component: "slot", itemProps: { labelWidth: "0" } });
  return fields;
});
function fieldLabel(key: string) { return t(`manager.kube.field.${key}`); }
function display(value: unknown) {
  if (value == null || value === "") return "—";
  if (typeof value === "object") return JSON.stringify(value, null, 2);
  if (typeof value === "string" && (value.startsWith("{") || value.startsWith("["))) {
    try { return JSON.stringify(JSON.parse(value), null, 2); } catch { return value; }
  }
  return String(value);
}

function columnSearch(field: string, index: number): SearchProps | undefined {
  if (field === "namespace" && props.config.search?.includes(field)) {
    return namespaceSearch.value ? { el: "select", enum: namespaceOptions.value, props: { filterable: true, allowCreate: true, defaultFirstOption: true, valueOnClear: undefined } } : undefined;
  }
  return props.config.searchConfig?.[field] ?? (props.config.search?.includes(field) ? { el: "input" } : index === 0 && props.config.search?.includes("keyword") ? { el: "input", key: "keyword", label: t("manager.kube.keyword") } : undefined);
}

const columns = computed<ColumnProps[]>(() => {
  const ownerFields = ["tenant_id", "project_id", "cluster_id"];
  const fields = props.config.fields.filter(field => !ownerFields.includes(field));
  const list: ColumnProps[] = fields.map((field, index) => ({
    prop: field, label: fieldLabel(field), render: scope => enumLabel(props.config.title,field,scope.row[field]) ?? display(scope.row[field]), minWidth: field.endsWith("_at") ? 180 : 135, showOverflowTooltip: true,
    search: columnSearch(field, index),
  }));
  const renderSearch = (search: { searchParam: Record<string, unknown> }) => h(ClusterScopeSelect, {
    scope, project: true,
    modelValue: String(search.searchParam.tenant_project_tree_value || ""),
    "onUpdate:modelValue": value => { search.searchParam.tenant_project_tree_value = value; },
  });
  renderSearch.inheritAttrs = false;
  list.unshift({
    prop: "project_id", label: scope.scopeLabel.value, minWidth: scope.isDefaultTenant.value ? 220 : 160, showOverflowTooltip: true,
    render: ({ row }) => scope.label(row),
    search: scopeSearch.value ? { key: "tenant_project_tree_value", order: 1, render: renderSearch } : undefined,
  });
  list.push({ prop: "operation", label: t("common.field.action"), fixed: "right", minWidth: props.config.rowActions ? 280 : 184, cellType: "actions", actions: [
    { label: t("common.action.detail"), type: "primary", link: true, onClick: async scope => { detail.value = await props.config.get(String(scope.row.id)); detailVisible.value = true; } },
    { label: t("common.action.edit"), type: "primary", link: true, hidden: () => !canEdit.value, onClick: async scope => openForm(String(scope.row.id)) },
    { label: t("common.action.delete"), type: "danger", link: true, hidden: () => !canDelete.value, onClick: async scope => remove(String(scope.row.id)) },
    ...(props.config.rowActions ?? []).map<NonNullable<ColumnProps["actions"]>[number]>(action => ({
      label: t(action.label), type: "primary" as const, link: true,
      hidden: scope => !BUTTONS.value[action.key] || (action.visible ? !action.visible(scope.row as Row) : false),
      onClick: async scope => {
        await action.run(scope.row as Row);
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
  return { data: { list: response.items, total: response.total } };
}
async function openForm(id?: string) {
  const edit = props.config.edit;
  if (!edit) return;
  const row = id ? (edit.prepare ? edit.prepare(await props.config.get(id)) : await props.config.get(id)) : {};
  submitError.value = "";
  Object.keys(form).forEach(key => delete form[key]);
  for (const [key, value] of Object.entries(edit.defaults)) form[key] = key in row ? row[key as keyof typeof row] : value;
  formVisible.value = true;
}
async function submit() {
  if (!props.config.edit || saving.value) return;
  submitError.value = "";
  saving.value = true;
  try {
    await props.config.edit.save({ ...form });
    formVisible.value = false;
    ElMessage.success(t("common.message.success"));
    table.value?.getTableList();
  } catch (error) {
    submitError.value = error instanceof Error && error.message ? error.message : t("common.message.system_error");
  } finally {
    saving.value = false;
    if (!formVisible.value && "credential_content_secret" in form) form.credential_content_secret = "";
  }
}
async function remove(id: string) {
  if (!props.config.edit) return;
  await ElMessageBox.confirm(t("manager.kube.confirm_delete"), t("common.action.delete"), { type: "warning" });
  await props.config.edit.remove(id);
  table.value?.getTableList();
}
</script>

<style scoped>
.detail-value { margin: 0; max-width: 100%; white-space: pre-wrap; overflow-wrap: anywhere; font-family: inherit; }
.kubeconfig-hint {
  box-sizing: border-box;
  padding: 8px 12px;
  width: 100%;
  border-radius: var(--el-border-radius-base);
  background: var(--el-fill-color-light);
  color: var(--el-text-color-secondary);
  font-size: 12px;
  line-height: 1.6;
}
.kubeconfig-hint code {
  display: block;
  margin-bottom: 4px;
  color: var(--el-text-color-primary);
  overflow-wrap: anywhere;
  user-select: all;
}
</style>
