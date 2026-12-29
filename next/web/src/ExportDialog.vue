<script setup lang="ts">
import {ref,computed,watch,onBeforeUnmount} from 'vue'
import {NModal,NSelect,NInput,NButton} from 'naive-ui'
import {uiText,uiCount} from './locale'
import {api,flash} from './core'
import ChoiceStrip from './ChoiceStrip.vue'

const props=defineProps<{ids:number[]}>()
const emit=defineEmits<{close:[];brief:[]}>()
const mode=ref(props.ids.length?0:2),q=ref(''),kind=ref(''),status=ref(''),from=ref(''),to=ref('')
const busy=ref(false),error=ref(''),total=ref<number>()
const params=computed(()=>{
 const p=new URLSearchParams()
 if(mode.value===1)p.set('ids',props.ids.join(','))
 if(mode.value===2)for(const [k,v] of Object.entries({q:q.value.trim(),kind:kind.value,status:status.value,from:from.value,to:to.value}))if(v)p.set(k,v)
 return p.toString()
})
let timer:number,seq=0
let current:AbortController|undefined
watch([params,mode],()=>{
 const ticket=++seq
 clearTimeout(timer);current?.abort();error.value='';total.value=undefined
 if(!mode.value||mode.value===1&&!props.ids.length)return
 if(from.value&&to.value&&from.value>to.value&&mode.value===2){error.value='结束日期不能早于开始日期。';return}
 timer=window.setTimeout(async()=>{
  current=new AbortController()
  try{
   const r=await api('letters?view=print&page_size=1&'+params.value,undefined,'GET',current.signal)
   if(ticket===seq)total.value=r.total
  }catch(e){if(ticket===seq)error.value=(e as Error).message}
 },180)
},{immediate:true})
onBeforeUnmount(()=>{seq++;clearTimeout(timer);current?.abort()})
async function download(){
 if(busy.value)return
 if(mode.value===0){emit('brief');return}
 if(!total.value)return
 busy.value=true;error.value=''
 try{
  const pin=sessionStorage.getItem('postmark-browser')
  const res=await fetch('/api/letters?view=export&'+params.value,{credentials:'same-origin',cache:'no-store',headers:pin?{'X-Admin-Token':pin}:{}})
  if(!res.ok||!res.headers.get('Content-Type')?.startsWith('text/csv'))throw Error((await res.json().catch(()=>null))?.error||'无法导出，请检查登录和权限。')
  if(Number(res.headers.get('X-Export-Count'))!==total.value)throw Error('记录数量发生变化，请重新核对导出范围。')
  const a=document.createElement('a')
  a.href=URL.createObjectURL(await res.blob());a.download='邮迹-信件明细-'+total.value+'.csv'
  a.click();setTimeout(()=>URL.revokeObjectURL(a.href),30000)
  flash('已导出 '+total.value+' 条信件明细');emit('close')
 }catch(e){error.value=(e as Error).message}finally{busy.value=false}
}
</script>
<template>
<n-modal :show="true" preset="card" title="导出 CSV" style="width:min(500px,94vw)" :mask-closable="!busy" :closable="!busy" :close-on-esc="!busy" @update:show="v=>{if(!v&&!busy)emit('close')}">
 <div class="stack">
  <div :inert="busy" class="stack">
   <ChoiceStrip v-if="ids.length" label="导出范围" :options="['简表 · 已选','明细 · 已选','按条件筛选']" :value="mode" @update:value="v=>mode=v"/>
   <template v-if="mode===2">
    <n-input v-model:value="q" maxlength="200" clearable placeholder="单号、邮局、邮戳或主题"/>
    <div class="grid2">
     <label>记录类型<n-select v-model:value="kind" :options="[{label:uiText('全部类型'),value:''},{label:uiText('求戳信'),value:'postmark'},{label:uiText('明信片'),value:'postcard'}]"/></label>
     <label>状态<n-select v-model:value="status" :options="[{label:uiText('全部状态'),value:''},{label:uiText('待寄出'),value:'pending'},{label:uiText('在途中'),value:'sent'},{label:uiText('已签收'),value:'delivered'},{label:uiText('已回收'),value:'returned'}]"/></label>
     <label>寄出日期起<input type="date" v-model="from"/></label><label>寄出日期止<input type="date" v-model="to"/></label>
    </div>
   </template>
  </div>
  <small v-if="mode">17 列明细包含地址、单号、通知邮箱和备注。仅导出有权查看的记录，请妥善保管。</small>
  <small v-else>6 列寄送简表，仅含已选卡片的短号、原单号、收件人、地址、邮编和邮戳。</small>
  <p class="danger" role="alert" v-if="error">{{error}}</p>
  <div class="row"><span>{{mode?total===undefined?'核对范围中…':uiCount(total,'total'):uiCount(ids.length,'selected')}}</span><span class="spacer"/>
   <n-button @click="emit('close')" :disabled="busy">取消</n-button><n-button type="primary" :disabled="mode!==0&&!total" :loading="busy" @click="download">确认导出</n-button>
  </div>
 </div>
</n-modal>
</template>
<style scoped>input[type=date]{width:100%;min-width:0;border:1px solid var(--line);background:var(--paper);color:inherit;min-height:38px;padding:6px 10px;border-radius:7px}</style>
