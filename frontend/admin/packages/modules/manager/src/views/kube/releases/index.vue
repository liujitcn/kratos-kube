<template>
  <el-tabs v-model="mode" class="delivery-tabs">
    <el-tab-pane name="managed" :label="t('manager.kube.application.managed')"><ApplicationManagement v-if="mode === 'managed'" :initial-application-id="registeredId" /></el-tab-pane>
    <el-tab-pane name="discovered" :label="t('manager.kube.application.discovered')">
      <template v-if="mode === 'discovered'">
        <el-tabs v-model="view"><el-tab-pane v-for="item in views" :key="item" :name="item" :label="t(`manager.kube.delivery_${item}`)" /></el-tabs>
        <KubeTable :key="view" :config="config" />
      </template>
      <el-dialog v-model="registerVisible" :title="t('manager.kube.application.register_discovered')" width="520px">
        <el-alert :title="t('manager.kube.application.external_hint')" type="info" :closable="false" />
        <el-form class="kube-field-form" label-position="right" label-width="var(--kube-label-width)" :disabled="registering">
          <el-form-item :label="t('manager.kube.application.name')"><el-input v-model="registration.name" maxlength="100" /></el-form-item>
          <el-form-item :label="t('manager.kube.application.code')"><el-input v-model="registration.code" maxlength="64" /></el-form-item>
        </el-form>
        <template #footer><el-button @click="registerVisible=false">{{ t('common.action.cancel') }}</el-button><el-button type="primary" :loading="registering" :disabled="!registration.code || !registration.name" @click="register">{{ t('common.action.save') }}</el-button></template>
      </el-dialog>
    </el-tab-pane>
  </el-tabs>
</template>
<script setup lang="ts">
import { computed, reactive, ref } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
import KubeTable from '../../../components/resources/KubeTable.vue';
import ApplicationManagement from '../../../components/applications/ApplicationManagement.vue';
import { deliveryInfoTable } from '../../../components/resources/resource_info';
import type { Row } from '../../../components/shared/types';
import { clusterServiceService } from '../../../api/manager/admin/v1/cluster_service';
defineOptions({ name:'KubeReleases' });
const mode=ref('managed');
const views=['all','helm','gitops','manifest'];
const view=ref('all');
const registeredId=ref('');
const registerVisible=ref(false);
const registering=ref(false);
const registration=reactive({resource_id:'',code:'',name:''});
const config=computed(()=>({...deliveryInfoTable, fields:view.value==='all'?deliveryInfoTable.fields.map(field=>field==='delivery_source'?'delivery_method':field):deliveryInfoTable.fields, filters:{delivery_view:view.value},rowActions:[{key:'kube:application:save',label:'manager.kube.application.register_discovered',visible:(row:Row)=>Boolean(row.namespace&&!row.removed_at),run:async(row:Row)=>{Object.assign(registration,{resource_id:row.id,code:`external-${row.id}`,name:String(row.name).slice(0,100)});registerVisible.value=true;}}]}));
async function register() {
  registering.value=true;
  try {
    const detail=await clusterServiceService.RegisterDiscoveredClusterService(registration);
    registeredId.value=detail.application?.id??'';
    registerVisible.value=false;
    mode.value='managed';
  } finally { registering.value=false; }
}
</script>
<style scoped>
.delivery-tabs{height:100%;display:flex;flex-direction:column;}.delivery-tabs :deep(.el-tabs__content){flex:1;min-height:0;}.delivery-tabs :deep(.el-tab-pane){height:100%;}
</style>
