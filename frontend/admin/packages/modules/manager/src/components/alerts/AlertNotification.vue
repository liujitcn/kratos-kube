<template>
  <el-select v-if="users.length" :model-value="selection.users" multiple filterable clearable
    :placeholder="t('manager.kube.field.notification_users')" @update:model-value="model = selection.setUsers($event)">
    <el-option v-for="item in users" :key="item.value" v-bind="item" />
  </el-select>
  <el-select :model-value="selection.phases" multiple clearable :placeholder="t('manager.kube.field.notification_phases')"
    @update:model-value="model = selection.setPhases($event)">
    <el-option v-for="phase in ['firing', 'resolved']" :key="phase" :value="phase" :label="t(`manager.kube.notification.${phase}`)" />
  </el-select>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
import { notificationUsers } from '../../api/manager/admin/v1/display_names';
import type { SelectOptionResponse_Option } from '@liujitcn/kratos-admin-core/rpc/common/v1/common';
import { notificationSelection } from '../shared/forms';

const props = defineProps<{ tenantId: string }>();
const model = defineModel<string>({ required: true });
const users = ref<SelectOptionResponse_Option[]>([]);
const selection = computed(() => notificationSelection(model.value, users.value.map(item => item.value)));
watch(() => props.tenantId, async (tenantId, _, onCleanup) => {
  users.value = [];
  if (!tenantId) return;
  let cancelled = false;
  onCleanup(() => { cancelled = true; });
  try {
    const options = await notificationUsers(tenantId);
    if (!cancelled) users.value = options;
  } catch { /* 请求层已展示错误，保留原通知配置。 */ }
}, { immediate: true });
</script>
