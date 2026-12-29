<script setup lang="ts">
import {ref,computed,watch} from 'vue'
import {NCheckbox} from 'naive-ui'
import {requestFacts,numberFor,type PrintCard} from './printText'
const props=defineProps<{letters:PrintCard[]}>()
const checked=ref<string[]>([])
const cards=computed(()=>props.letters.map(c=>{
 const f=requestFacts(c)
 const items=[
   f.contents||'实物数量已核对',
   '求戳信和逐项加盖要求',
   ...(f.lines.length&&f.lines.every(l=>l.direct)?['实寄件已写好地址并贴足邮资']:['回邮信封、回邮地址和邮资']),
   '外封收件地址与寄出邮资'
 ]
 if(f.lines.some(l=>l.stamp.includes('备用')))items.splice(1,0,'备用件已单独标明')
 return {id:c.id,number:numberFor(c),title:c.institution_name,stamp:f.summary,items}
}))
const count=computed(()=>cards.value.reduce((n,c)=>n+c.items.length,0))
watch(()=>JSON.stringify(props.letters),()=>{checked.value=[]})
function check(key:string,on:boolean){checked.value=on?[...new Set([...checked.value,key])]:checked.value.filter(k=>k!==key)}
</script>
<template>
<details class="check-pack" v-if="cards.length">
 <summary>装封检查 <span>{{checked.length}} / {{count}}</span></summary>
 <div v-for="c in cards" :key="c.id" class="pack-body">
   <b v-if="cards.length>1">{{c.number}} · {{c.title}}</b>
   <small v-if="c.stamp">{{c.stamp}}</small>
   <n-checkbox v-for="(v,i) in c.items" :key="i" :checked="checked.includes(c.id+'-'+i)" @update:checked="on=>check(c.id+'-'+i,on)">{{v}}</n-checkbox>
 </div>
 <small>只作本次装封提示，不影响打印、寄出或核收状态。</small>
</details>
</template>
<style scoped>.check-pack{font-size:13px;line-height:1.6;border-top:1px solid var(--line);padding-top:12px;overflow-wrap:anywhere}.check-pack summary{cursor:pointer;font-weight:550}.check-pack summary span{float:right;color:var(--muted);font-variant-numeric:tabular-nums}.pack-body{display:grid;gap:9px;margin:14px 0}</style>
