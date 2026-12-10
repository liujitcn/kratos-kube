<template>
  <div class="certificate-page">
    <el-card shadow="never"><el-radio-group v-model="status"><el-radio-button v-for="item in statuses" :key="item" :value="item">{{ t(`manager.kube.cert_${item || 'all'}`) }}</el-radio-button></el-radio-group></el-card>
    <div class="certificate-table"><KubeTable :key="status" :config="config" /></div>
  </div>
</template>
<script setup lang="ts">
import { computed, ref } from 'vue';
import { t } from '@liujitcn/kratos-admin-core';
import KubeTable from '../../../components/kube/KubeTable.vue';
import { resourceInfoTable } from '../../../components/kube/resource_info';
import type { Row } from '../../../components/kube/types';
defineOptions({ name: 'KubeCertificates' });
const statuses = ['', 'expiring', 'expired', 'valid', 'unknown'];
const status = ref('');
const config = computed(() => ({...resourceInfoTable, fields:['name','cluster_id','namespace','dns_names','certificate_not_after','certificate_days','certificate_state'], filters:{certificate_only:true,certificate_status:status.value}, page:async (req: Parameters<typeof resourceInfoTable.page>[0]) => {
  const result = await resourceInfoTable.page(req);
  return {...result,items:result.items.map((row:Row) => {
    let summary: Record<string,unknown> = {};
    try {summary=JSON.parse(String(row.summary || '{}')) ?? {};} catch {}
    const expiry=String(summary.certificate_not_after || '');
    const timestamp=Date.parse(expiry);
    const days=(timestamp-Date.now())/86400000;
    const state=!Number.isFinite(days)?'unknown':days<=0?'expired':days<=30?'expiring':'valid';
    return {...row,dns_names:Array.isArray(summary.dns_names)?summary.dns_names.join(', '):'—',certificate_not_after:expiry || '—',certificate_days:Number.isFinite(days)?Math.ceil(days):'—',certificate_state:t(`manager.kube.cert_${state}`)};
  })};
}}));
</script>
<style scoped>
.certificate-page {height:100%;display:flex;flex-direction:column;gap:12px;}
.certificate-table {flex:1;min-height:0;}
</style>
