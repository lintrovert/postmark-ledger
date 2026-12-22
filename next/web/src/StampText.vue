<script setup lang="ts">
import { computed } from 'vue'
import { stampSummary } from './stampKinds'
const props=defineProps<{value?:string}>()
const summary=computed(()=>stampSummary(props.value||''))
</script>
<template>
 <span class="stamp-text" :title="value">
  <span v-if="summary.name" class="stamp-name">{{summary.name}}</span>
  <span v-for="tag in summary.tags" :key="tag.kind" :class="['stamp-tag',tag.kind]" :aria-label="tag.label" :title="tag.label">{{tag.tag}}</span>
  <template v-if="!value">待补充</template>
 </span>
</template>
<style scoped>
.stamp-text{display:flex;flex-wrap:wrap;align-items:center;gap:5px;min-width:0;max-width:100%}
.stamp-name{max-width:100%;overflow:hidden;text-overflow:ellipsis}
.stamp-tag{padding:2px 7px;border-radius:5px;font-weight:500;font-size:12px;line-height:17px;background:var(--hover);color:var(--sub);white-space:nowrap}
.scenic{background:#e5f4ed;color:#206b54}.culture{background:#fbede4;color:#99502f}
:root[data-theme=dark] .scenic{background:#213e39;color:#9eddc7}:root[data-theme=dark] .culture{background:#4b332b;color:#f6bea4}
</style>
