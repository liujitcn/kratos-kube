<template>
  <section v-loading="loading">
    <el-button :loading="loading" @click="load">{{ t('manager.kube.refresh') }}</el-button>
    <template v-if="manifest">
      <template v-if="mode === 'yaml' || mode === 'helm-values'">
        <el-alert :title="t('manager.kube.manifest_redacted')" type="info" :closable="false" class="section" />
        <el-descriptions direction="horizontal" v-if="manifest.helm_revision" :column="1" border class="section">
          <el-descriptions-item :label="t('manager.kube.field.revision')">{{ manifest.helm_revision }}</el-descriptions-item>
        </el-descriptions>
        <pre class="manifest">{{ mode === 'helm-values' ? manifest.helm_values_yaml : manifest.yaml }}</pre>
      </template>
      <div v-if="mode === 'keys'" class="no-card kube-inline-table section">
        <ProTable row-key="key" :data="manifest.config_keys ?? []" :pagination="false" :tool-button="false" :columns="[
          { prop: 'key', label: t('manager.kube.node.key') },
          { prop: 'source', label: t('manager.kube.field.source') },
          { prop: 'value', label: t('manager.kube.node.value') }
        ]">
          <template #value>••••••</template>
        </ProTable>
      </div>
      <template v-if="mode === 'schema' || mode === 'instances'">
        <el-descriptions direction="horizontal" :column="2" border class="section">
          <el-descriptions-item :label="t('manager.kube.field.api_group')">{{ manifest.resource_group }}</el-descriptions-item>
          <el-descriptions-item :label="t('manager.kube.field.kind')">{{ manifest.resource_kind }}</el-descriptions-item>
          <el-descriptions-item :label="t('manager.kube.field.scope_type')">{{ manifest.scope }}</el-descriptions-item>
          <el-descriptions-item :label="t('manager.kube.field.api_version')">{{ manifest.served_versions.join(', ') }}</el-descriptions-item>
        </el-descriptions>
        <div v-if="mode === 'schema'" class="no-card kube-inline-table section">
          <ProTable row-key="rowKey" :data="keyedRows(manifest.schema_fields, 'version', 'field')" :pagination="false" :tool-button="false" :columns="[
            { prop: 'version', label: t('manager.kube.field.api_version') },
            { prop: 'field', label: t('manager.kube.schema_field') },
            { prop: 'type', label: t('manager.kube.schema_type') }
          ]" />
        </div>
        <div v-if="mode === 'instances' && manifest.resource_group && manifest.resource_kind" class="instances section"><KubeTable :key="revision" :config="instanceConfig" /></div>
      </template>
    </template>
  </section>
</template>
<script setup lang="ts">
import ProTable from "@liujitcn/kratos-admin-core/components/ProTable";
import { computed, onMounted, ref } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
import { resourceInfoService } from '../../api/manager/admin/v1/resource_info';
import type { ReadResourceManifestResponse } from '../../rpc/manager/admin/v1/resource_info';
import KubeTable from './KubeTable.vue';
import { resourceInfoTable } from './resource_info';
import { keyedRows } from './table-rows';
import type { Row } from './types';
const props = defineProps<{ row: Row; mode: 'yaml' | 'keys' | 'schema' | 'instances' | 'helm-values' }>();
const manifest = ref<ReadResourceManifestResponse>();
const loading = ref(false);
const revision = ref(0);
const instanceConfig = computed(() => ({ ...resourceInfoTable, detailComponent: undefined, filters: { cluster_id: String(props.row.cluster_id), api_group: manifest.value?.resource_group, kind: manifest.value?.resource_kind }, search: ['keyword', 'namespace'] }));
async function load() {
  loading.value = true;
  try {
    manifest.value = await resourceInfoService.ReadResourceManifest({ id: props.row.id });
    revision.value++;
  } finally { loading.value = false; }
}
onMounted(load);
</script>
<style scoped>
.section { margin-top: 12px; }
.manifest { white-space: pre-wrap; overflow-wrap: anywhere; height: 420px; overflow: auto; padding: 12px; border: 1px solid var(--el-border-color); }
.instances { height: 420px; }
</style>
