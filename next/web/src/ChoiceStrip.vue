<script setup lang="ts">
defineProps<{value:number;options:readonly string[];label:string;disabled?:boolean}>()
defineEmits<{'update:value':[number]}>()
</script>
<template>
 <div class="strip-field"><span>{{label}}</span>
  <div class="choice-strip" role="group" :aria-label="label">
   <button v-for="(text,i) in options" :key="text" :disabled="disabled" type="button" :aria-pressed="value===i" @click="$emit('update:value',i)"><slot :index="i"/>{{text}}</button>
  </div>
 </div>
</template>
<style scoped>
.strip-field{display:grid;gap:7px;font-weight:550;color:var(--sub);font-size:13px}
.choice-strip{display:flex;align-items:stretch;gap:3px;background:var(--hover);padding:3px;border-radius:9px}
.choice-strip button{min-height:32px;border-radius:7px;flex:1;display:flex;align-items:center;justify-content:center;gap:7px;font-weight:500;color:var(--muted)}
.choice-strip button[aria-pressed=true]{background:var(--paper);color:var(--blue);box-shadow:0 1px 3px #101b3924}
.choice-strip button:hover{color:var(--blue)}
.choice-strip :deep(svg.lucide){width:16px;height:16px}
</style>
