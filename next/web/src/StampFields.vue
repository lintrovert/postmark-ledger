<script setup lang="ts">
import { ref, watch } from 'vue'
import { NInput, NCheckbox } from 'naive-ui'
import { categories, readStamp, writeStamp, type Kind } from './stampKinds'
const props=defineProps<{value:string;disabled?:boolean}>()
const emit=defineEmits<{'update:value':[string]}>()
const name=ref(''),kinds=ref<Kind[]>([])
let pending:string|undefined
function load(value:string){
  const parsed=readStamp(value)
  name.value=parsed.name
  kinds.value=parsed.kinds
}
watch(()=>props.value,v=>{if(v!==pending)load(v);pending=undefined},{immediate:true})
function update(){
  pending=writeStamp(name.value,kinds.value)
  emit('update:value',pending)
}
function normalize(){
  const parsed=readStamp(name.value)
  if(!parsed.kinds.length)return
  name.value=parsed.name
  kinds.value=[...new Set([...kinds.value,...parsed.kinds])]
  update()
}
function toggle(kind:Kind,on:boolean){
  kinds.value=on?[...kinds.value,kind]:kinds.value.filter(k=>k!==kind)
  update()
}
</script>
<template>
 <div class="stamp-fields">
  <div class="stamp-choices" role="group" aria-label="邮戳类别">
   <span>邮戳类别</span>
   <n-checkbox v-for="c in categories" :key="c.kind" :checked="kinds.includes(c.kind)" :disabled="disabled" @update:checked="v=>toggle(c.kind,v)">{{c.label}}</n-checkbox>
  </div>
  <label>戳名<n-input :value="name" :disabled="disabled" :maxlength="160" placeholder="如滕王阁，不指定可留空" @update:value="v=>{name=v;update()}" @blur="normalize"/></label>
  <slot/>
 </div>
</template>
<style scoped>
.stamp-fields{grid-column:1/-1;display:grid;gap:13px 16px;grid-template-columns:repeat(2,minmax(0,1fr))}
.stamp-choices{grid-column:1/-1;display:flex;align-items:center;flex-wrap:wrap;gap:8px 14px;font-size:13px;font-weight:500;color:var(--sub)}
.stamp-choices :deep(.n-checkbox__label){padding-right:0;font-size:13px}
@media(max-width:520px){.stamp-fields{grid-template-columns:minmax(0,1fr)}.stamp-choices span:first-child{width:100%}.stamp-choices{gap:7px 11px}}
</style>
