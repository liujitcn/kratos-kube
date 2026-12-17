<template>
  <el-cascader v-if="scope.isDefaultTenant.value" v-model="value" :options="tree" :props="cascaderProps" :placeholder="scope.scopeLabel.value" clearable filterable />
  <el-select v-else v-model="value" :placeholder="scope.scopeLabel.value" clearable filterable>
    <el-option v-for="item in options" :key="item.value" :label="item.label" :value="item.value" :disabled="item.disabled" />
  </el-select>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import type { ClusterScope } from './cluster-scope';

const props = defineProps<{ scope: ClusterScope; project?: boolean; allowedIds?: string[] }>();
const model = defineModel<string>();
const emit = defineEmits<{ change: [value: string] }>();
const value = computed<string>({
  get: () => props.scope.isDefaultTenant.value || options.value.some(item => item.value === model.value) ? model.value ?? '' : '',
  set: next => { model.value = next || ''; emit('change', model.value); },
});
const cascaderProps = computed(() => ({ emitPath: false, checkStrictly: Boolean(props.project) }));
const allowedClusters = computed(() => props.scope.clusters.value.filter(item => !props.allowedIds || props.allowedIds.includes(item.id)));
const options = computed(() => props.project
  ? props.scope.projectOptions.value.filter(item => item.label).map(item => ({ ...item, value: String(item.value) }))
  : allowedClusters.value.map(item => ({ value: item.id, label: props.scope.label({ cluster_id: item.id }), disabled: false })).filter(item => item.label));
const tree = computed(() => {
  if (props.project) return props.scope.treeOptions.value;
  const groups = new Map<string, { value: string; label: string; children: { value: string; label: string }[] }>();
  for (const item of allowedClusters.value) {
    const info = props.scope.displayMap.value.get(`${item.tenant_id}:${item.project_id}`);
    const label = item.name || info?.projectName;
    if (!label) continue;
    let group = groups.get(item.tenant_id);
    if (!group) {
      group = { value: `tenant:${item.tenant_id}`, label: info?.tenantName || '—', children: [] };
      groups.set(item.tenant_id, group);
    }
    group.children.push({ value: item.id, label });
  }
  return [...groups.values()];
});
</script>
