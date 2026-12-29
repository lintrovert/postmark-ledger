<script setup lang="ts">
import { ref,computed,onMounted } from 'vue'
import { NButton,NInput,NSelect,NSwitch,NDrawer,NDrawerContent,NAlert,NInputNumber,NDropdown,NModal } from 'naive-ui'
import { BookOpen,MessageSquareText,Globe,ChevronRight,Search,Ellipsis } from '@lucide/vue'
import SearchSchedule from './SearchSchedule.vue'
import AISection from './AISection.vue'
import {uiText} from './locale'
import { api,preview } from './core'
import snapshot from '../../server/model_catalog.json'
type Provider=typeof snapshot[number]&{configured?:boolean,stored?:boolean,model?:string}
const providers=ref<Provider[]>(snapshot),provider=ref('bailian'),model=ref('qwen-flash')
const msg=ref(''),failed=ref(false),busy=ref(false),key=ref(''),enabled=ref(false),timeout=ref(25),mock=ref(preview),writable=ref(preview)
const searchSource=ref('off'),searchModel=ref('qwen-flash'),searchKey=ref('')
const searchProvider=computed(()=>providers.value.find(p=>p.id==='bailian'))
const searchModels=computed(()=>(searchProvider.value?.models||[]).filter(m=>m.available).map(m=>({label:m.name,value:m.id})))
const catalog=ref(false),search=ref('')
const chatOpen=ref(false),searchOpen=ref(false),savedChat=ref(''),savedSearch=ref('')
const current=computed(()=>providers.value.find(p=>p.id===provider.value)!)
const confirmRemove=ref(false),elapsed=ref('')
const keyActions=[{label:'移除已存密钥',key:'remove'}]
const options=computed(()=>providers.value.map(p=>({label:p.name,value:p.id})))
const available=computed(()=>current.value.models.filter(m=>m.available).map(m=>({label:m.name,value:m.id})))
const visible=computed(()=>current.value.models.filter(m=>(m.id+' '+m.name).toLowerCase().includes(search.value.trim().toLowerCase())))
const hint=computed(()=>mock.value?'演示环境不接收真实密钥':current.value.stored?'已加密保存，留空沿用':current.value.configured?'留空沿用此服务商的环境变量':'输入'+current.value.name+' 的密钥')
const chatState=computed(()=>JSON.stringify([provider.value,model.value,enabled.value,timeout.value]))
const searchState=computed(()=>JSON.stringify([searchSource.value,searchModel.value]))
const chatDirty=computed(()=>!!savedChat.value&&(chatState.value!==savedChat.value||!!key.value.trim()))
const searchDirty=computed(()=>!!savedSearch.value&&(searchState.value!==savedSearch.value||!!searchKey.value.trim()))
const chatLabel=computed(()=>!savedChat.value?'':current.value.name+' · '+(current.value.models.find(m=>m.id===model.value)?.name||model.value))
const searchLabel=computed(()=>!savedSearch.value?'':searchSource.value==='bailian'?'百炼 · '+(searchModels.value.find(m=>m.value===searchModel.value)?.label||searchModel.value):uiText('仅查图鉴和本站线索'))
function change(id:string){
  key.value='';confirmRemove.value=false;elapsed.value='';msg.value='';search.value='';provider.value=id
  model.value=current.value.model||available.value[0]?.value
}
function fill(r:any){
  providers.value=r.providers||snapshot
  change(r.provider||'bailian')
  model.value=r.model
  searchSource.value=r.search_provider||'off';searchModel.value=r.search_model||'qwen-flash';searchKey.value=''
  enabled.value=!!r.enabled;timeout.value=r.timeout||25;mock.value=!!r.mock;writable.value=!!r.writable
  savedChat.value=chatState.value;savedSearch.value=searchState.value
  if(r.warning){failed.value=true;msg.value=r.warning}
}
async function load(){
 if(preview){fill({enabled:true,mock:true,model:model.value,provider:provider.value,writable:true});return}
 busy.value=true
 try{fill(await api('agent/settings'))}catch(e){failed.value=true;msg.value=(e as Error).message}
 finally{busy.value=false}
}
async function testSearch(){
 if(busy.value||searchSource.value!=='bailian')return
 if(!mock.value&&!preview&&!confirm('仅发送固定公开词，测试将消耗百炼检索额度。继续吗？'))return
 busy.value=true;msg.value='';failed.value=false;elapsed.value=''
 try{
  const result=preview?{mock:true,message:'演示模式 · 未进行联网检索。'}:await api('agent/search-test',{confirm:true,search_model:searchModel.value,search_key:(provider.value==='bailian'?key.value:searchKey.value).trim()})
  msg.value=result.mock?result.message:'百炼返回 '+result.results+' 条来源，符合来源规则 '+result.usable+' 条，读到 '+result.articles+' 篇原文。'
  if(!result.mock&&!result.usable){msg.value+=' 本次没有可核对来源。';failed.value=true}
  elapsed.value=result.elapsed_ms?((result.elapsed_ms/1000).toFixed(2)+' 秒'):''
 }catch(e){failed.value=true;msg.value=(e as Error).message}finally{busy.value=false}
}
async function submit(action:'test'|'save'|'clear'){
 if(busy.value)return
 confirmRemove.value=false;elapsed.value=''
 busy.value=true;failed.value=false;msg.value=''
 const test=action==='test',clear=action==='clear'
 try{
  const body={...(!test&&!clear?{search_provider:searchSource.value,search_model:searchModel.value,search_key:provider.value!=='bailian'&&searchSource.value==='bailian'?searchKey.value.trim():''}:{}),enabled:clear?false:enabled.value,provider:provider.value,model:model.value,key:clear?'':key.value.trim(),clear_key:clear,timeout:timeout.value}
  if(test){
    const result=preview?{message:'演示模式 · 仅验证配置流程，未连接外部服务。'}:await api('agent/test',body)
    msg.value=result.mock||preview?result.message:current.value.name+' 连接成功，合成留言测试通过。'
    elapsed.value=result.elapsed_ms?((result.elapsed_ms/1000).toFixed(2)+' 秒'):''
  }else{
    if(preview)fill({...body,mock:true,writable:true})
    else fill(await api('agent/settings',body))
    msg.value=preview?'已更新本次预览。':'配置已保存。'
  }
 }catch(e){failed.value=true;msg.value=(e as Error).message}finally{busy.value=false}
}
onMounted(load)
</script>
<template>
<div class="ai-settings">
<form class="model-panel" @submit.prevent="submit('save')">
 <AISection class="ai-chat" :icon="MessageSquareText" title="理解留言" :detail="chatLabel" :enabled="savedChat?enabled:null" :dirty="chatDirty" @toggle="v=>chatOpen=v">
  <div class="row"><span>{{uiText('启用模型理解留言')}}</span><span class="spacer"/><n-switch v-model:value="enabled" :disabled="busy" aria-label="启用模型理解留言"/></div>
  <div class="grid2"><label>模型服务商<n-select :value="provider" :options="options" @update:value="change" :disabled="busy"/></label>
  <label>对话模型<n-select v-model:value="model" filterable :options="available" @update:value="msg=''" :disabled="busy"/></label></div>
  <button type="button" class="catalog" @click="catalog=true"><BookOpen/>查看模型库<span class="spacer"/><small>{{available.length}} / {{current.models.length}} 款适用于建单</small><ChevronRight/></button>
  <div class="key-field">
   <label :for="'key-'+provider">API Key</label>
   <n-input :key="provider" :input-props="{id:'key-'+provider}" v-model:value="key" @input="msg=''" type="password" autocomplete="new-password" :disabled="busy||mock" :placeholder="hint">
    <template #suffix v-if="current.stored&&writable">
     <n-dropdown trigger="click" placement="bottom-end" :options="keyActions" @select="confirmRemove=true">
      <button class="key-more" type="button" aria-label="密钥管理" title="密钥管理" :disabled="busy"><Ellipsis/></button>
     </n-dropdown>
    </template>
   </n-input>
  </div>
  <n-modal v-model:show="confirmRemove" preset="dialog" title="移除已存密钥？" positive-text="移除并停用" negative-text="取消" :positive-button-props="{type:'error'}" @positive-click="submit('clear')">
   将移除 {{current.name}} 的已存密钥，并停用站点寄信助手。其他服务商的密钥会保留。
  </n-modal>
  <small>密钥按服务商独立保存。测试连接只使用合成示例。</small>
  <div class="row"><span>请求超时（秒）</span><span class="spacer"/><n-input-number :style="{width:'125px'}" v-model:value="timeout" :clearable="false" :min="5" :max="60"/></div>
 </AISection>
 <AISection class="ai-search" :icon="Globe" title="网页查戳" :detail="searchLabel" :enabled="savedSearch?searchSource==='bailian':null" :dirty="searchDirty" @toggle="v=>searchOpen=v">
   <div class="grid2"><label>检索来源<n-select v-model:value="searchSource" :disabled="busy" :options="[{label:'百炼联网搜索',value:'bailian'},{label:'仅查图鉴和本站线索',value:'off'}]" @update:value="msg='';searchKey=''"/></label>
    <label v-if="searchSource==='bailian'">搜索模型<n-select v-model:value="searchModel" :disabled="busy" :options="searchModels" @update:value="msg=''"/></label>
   </div>
   <label v-if="searchSource==='bailian'&&provider!=='bailian'">百炼 API Key<n-input v-model:value="searchKey" :disabled="busy||mock" type="password" autocomplete="new-password" :placeholder="mock?'演示环境不接收真实密钥':searchProvider?.configured?'已配置百炼，留空沿用':'填写百炼独立密钥'"/></label>
   <small v-if="searchSource==='bailian'">识别到目标戳后自动查询公开网页，仅发送地区、地标和戳种。使用百炼额度，独立于理解留言的开关和计费。</small>
   <small v-else>仅查已审核图鉴和站内资料，不调用外部搜索服务。</small>
  <div class="actions search-test" v-if="searchSource==='bailian'"><n-button size="small" secondary :disabled="busy" @click="testSearch">测试联网检索</n-button></div>
 </AISection>
  <n-alert v-if="msg&&(chatOpen||searchOpen||failed)" :type="failed?'warning':'success'" role="status">{{msg}}<span v-if="elapsed" class="elapsed">{{elapsed}}</span></n-alert>
  <div class="actions save-row" v-if="chatOpen||searchOpen">

   <n-button v-if="chatOpen" @click="submit('test')" :loading="busy">测试连接</n-button><n-button type="primary" attr-type="submit" :disabled="busy||!writable">保存配置</n-button>
  </div>
  <small v-if="(chatOpen||searchOpen)&&!busy&&!writable">当前由环境变量管理，写入前需要配置站点加密主密钥。</small>
  <n-drawer v-model:show="catalog" width="min(100vw,480px)">
   <n-drawer-content :title="current.name+' · 模型库'" closable>
    <n-input v-model:value="search" clearable placeholder="搜索名称或模型 ID"><template #prefix><Search/></template></n-input>
    <p style="margin:14px 0"><small>仅启用支持结构化文本对话的模型。各模型额度与计费以服务商为准。</small></p>
    <button v-for="m in visible" type="button" class="catalog model-item" :key="m.id" :disabled="!m.available" @click="model=m.id;catalog=false;msg=''">
     <span><strong>{{m.name}}</strong><br><small>{{m.id}}</small></span><span class="spacer"/><small>{{m.available?(model===m.id?'当前选择':'选择'):'仅查看'}}</small>
    </button>
   </n-drawer-content>
  </n-drawer>
</form>
<SearchSchedule v-if="!preview"/>
</div>
</template>
<style scoped>
.key-field{display:grid;gap:8px}.key-more{display:grid;place-items:center;width:28px;height:28px;border-radius:6px;color:var(--muted)}.key-more:hover{background:var(--hover);color:var(--ink)}.elapsed{display:inline-block;margin-left:8px;white-space:nowrap;font-variant-numeric:tabular-nums}.save-row{justify-content:flex-end}
.ai-settings{min-width:0;margin-block:-12px}
.ai-settings>.ai-fold,.ai-search{border-top:1px solid var(--line)}
.model-panel{display:grid;min-width:0;grid-template-columns:minmax(0,1fr)}
.model-panel>.n-alert{margin:0 0 12px}
.save-row,.search-test{justify-content:flex-end}.save-row{padding-bottom:16px}.model-panel>small{margin-bottom:16px}
@media(max-width:500px){.ai-settings{margin-block:-7px}}
.catalog{display:flex;align-items:center;color:var(--blue);gap:8px;border-radius:8px;padding:11px 13px;font-size:13px;background:var(--soft);text-align:left}.catalog svg{width:16px}.catalog small{font-size:12px}
.catalog:hover:not(:disabled){background:var(--tint)}.model-item{width:100%;border-radius:0;border-bottom:1px solid var(--line);background:none;padding:13px 5px;overflow-wrap:anywhere}
.model-item:disabled{color:var(--muted)}.model-item small:last-child{flex-shrink:0}
@media(max-width:620px){.catalog{flex-wrap:wrap}.model-panel .row{flex-wrap:wrap}.save-row .spacer{display:none}}
</style>
