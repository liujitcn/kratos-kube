<template>
  <div v-if="typeof value === 'number' && Number.isFinite(value)" class="kube-usage"><el-progress :percentage="Math.max(0, Math.min(100, value))" :show-text="false" :status="value >= 85 ? 'exception' : undefined" /><span>{{ value.toFixed(1) }}%</span></div>
  <span v-else>—</span>
</template>
<script setup lang="ts">
defineProps<{value?: number}>();
</script>
<style scoped>
.kube-usage { display: flex; gap: 6px; align-items: center; }
.kube-usage .el-progress { flex: 1; }
.kube-usage span { min-width: 42px; font-size: 12px; }
</style>
