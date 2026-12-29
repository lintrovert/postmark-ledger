<script setup lang="ts">
import {computed,onMounted,onBeforeUnmount,ref,watch} from 'vue'
import {NButton,NDrawer,NDrawerContent,NInput,NInputNumber,NSelect,NPopconfirm} from 'naive-ui'
import {api,can,go,flash} from './core'
import {entries,alerts,opened,tab,editor,original,reloadBook,editEntry,fresh,unavailable,bookError,type Tab,type EntryRow} from './stampBook'
import {uiText} from './locale'
import {dayInChina,mailSummary} from './stampTime'
import OfficeStamps from './OfficeStamps.vue'
import OfficeStats from './OfficeStats.vue'
const status:Record<string,string>={wanted:'想求',sent:'已寄',got:'已收',missing:'尚缺'}
const types:Record<string,string>={wish:'收藏邮戳',note:'攻略线索',branch:'关注邮局',area:'关注地区',subject:'关注戳种'}
const options=(map:Record<string,string>)=>Object.entries(map).map(([value,label])=>({value,label:uiText(label)}))
const kindOptions=['普通日戳','风景日戳','文化日戳'].map(label=>({label,value:label}))
const views:{key:Tab;label:string}[]=[{key:'list',label:'我的收藏'},{key:'alerts',label:'订阅提醒'},{key:'stats',label:'回信统计'},{key:'import',label:'导入攻略'}]
const excerpt=ref(''),source=ref(''),place=ref(''),word=ref(''),filter=ref(''),problem=ref(''),busy=ref(false),hint=ref('')
const query=ref<{office:string;region:string}>(),take=ref(24)
const watchOnly=computed(()=>!!editor.value&&['branch','area','subject'].includes(editor.value.type))
const filtered=computed(()=>entries.value.filter(({body:b})=>(!filter.value||filter.value==='watch'&&['area','branch','subject'].includes(b.type)||b.state===filter.value&&['wish','note'].includes(b.type))&&[b.region,b.office,b.stamp_name,b.stamp_kind,b.note].join(' ').includes(word.value.trim())))
watch(()=>editor.value?.type,(value,old)=>{
 if(!editor.value||!old||!value||old===value||original.value)return
 if(value==='area'||value==='branch'){editor.value.stamp_name='';editor.value.stamp_kind=''}
 if(value==='area')editor.value.office=''
})
const today=dayInChina()
let timer:number
onMounted(()=>{void reloadBook();timer=window.setInterval(()=>{if(!document.hidden&&!editor.value)void reloadBook()},600000)})
onBeforeUnmount(()=>clearInterval(timer))
watch([opened,tab,editor],()=>{problem.value='';query.value=undefined;if(!editor.value)hint.value='';if(!opened.value)excerpt.value=source.value=place.value=''})
watch([filter,word],()=>take.value=24)
function closeEditor(){editor.value=undefined;original.value=undefined}
async function save(remove?:EntryRow){
 if(busy.value)return
 busy.value=true;problem.value=''
 try{
  const r=remove||original.value
  if(!r&&editor.value&&entries.value.some(x=>['type','region','office','stamp_name','stamp_kind','stamp_no'].every(k=>(x.body as any)[k]===(editor.value as any)[k])&&(x.body.type!=='note'||x.body.source_url===editor.value?.source_url)))throw Error('已经保存过这条记录，请回到我的收藏进行编辑。')
  await api('stamp-book',{key:r?.key||'',revision:r?.revision||0,...(remove?{}:{entry:editor.value})},remove?'DELETE':'POST')
  closeEditor()
  tab.value='list';filter.value=word.value=''
  await reloadBook()
  flash(remove?'已移除':'已保存到我的集戳')
 }catch(e){problem.value=(e as Error).message}finally{busy.value=false}
}
async function extract(ai=false,online=false){
 if(busy.value||ai&&!confirm('仅发送去除链接后的公开文字给已配置的对话模型，可能产生费用。已移除私人资料？'))return
 busy.value=true;problem.value=''
 try{
  const r=await api('agent/import',{text:excerpt.value,link:source.value,region:place.value,use_model:ai,read_public:online})
  editEntry(r.entry)
  hint.value=r.reference_only?'已保留公开链接。可返回粘贴摘录后提取。':[
   r.mode==='model'?'已用模型整理':r.mode==='article'?'已读取公开资料':r.mode==='mock'?'本机模拟':'本地整理',
   r.office?'名录匹配 · '+r.office.institution_name+' '+r.office.postal_code:'网点待核实',
   r.names?.length>1?'原文含多枚戳，先核对第一枚。其他图案有 '+r.names.slice(1,8).join('、'):'',
   r.mail?'摘录提示 · '+mailSummary({mail:r.mail}).replace('公告受理函寄','原文提及可函寄，仍待核实'):''
  ].filter(Boolean).join('。')
 }catch(e){problem.value=(e as Error).message}finally{busy.value=false}
}
function lookup(r:EntryRow){
 if(!r.body.office||!can('manage_records'))return
 query.value={office:r.body.office,region:r.body.region}
}
function search(r:EntryRow){
 sessionStorage.setItem('guide',JSON.stringify({region:r.body.region,keyword:r.body.stamp_name,stamp_kind:r.body.stamp_kind,stamp_name:r.body.stamp_name}))
 opened.value=false;go('atlas')
}
</script>
<template>
<n-drawer v-model:show="opened" width="min(600px, 100vw)" :mask-closable="!busy" :close-on-esc="!busy">
 <n-drawer-content :title="editor?types[editor.type]:'我的集戳'" :closable="!busy" :native-scrollbar="false">
  <div class="stack stamp-book">
   <div v-if="editor" class="stack" :inert="busy">
    <small v-if="hint">{{hint}} 仅作个人线索。</small>
    <label v-if="!original">保存方式<n-select v-model:value="editor.type" :options="options(types)"/></label>
    <div class="grid2">
     <label>地区<n-input v-model:value="editor.region" :readonly="!!original" placeholder="城市或区县"/></label>
     <label v-if="editor.type!=='area'">邮局<n-input v-model:value="editor.office" :readonly="!!original" placeholder="填写网点名称"/></label>
     <template v-if="!watchOnly||editor.type==='subject'">
      <label>戳名<n-input v-model:value="editor.stamp_name" :readonly="!!original" placeholder="图案或关键词"/></label>
      <label>类别<n-select v-model:value="editor.stamp_kind" :disabled="!!original" :options="[{label:'不限',value:''},...kindOptions]"/></label>
     </template>
     <template v-if="!watchOnly">
      <label>戳号<n-input v-model:value="editor.stamp_no" :readonly="!!original" placeholder="可选"/></label>
      <label>进度<n-select v-model:value="editor.state" :options="options(status)"/></label>
      <label>启用日期<input type="date" v-model="editor.valid_from"/></label>
      <label>截止日期<input type="date" v-model="editor.valid_until"/></label>
      <label>提前提醒（天）<n-input-number v-model:value="editor.remind_days" :min="0" :max="180" :precision="0"/></label>
     </template>
    </div>
    <small v-if="watchOnly">匹配订阅后新增或修订的已审核图鉴和近期查戳结果。只在站内提醒，不会自动调用付费搜索。</small>
    <label v-else>公开出处<n-input v-model:value="editor.source_url" :readonly="!!original&&editor.type==='note'" placeholder="可选，公开原文链接"/></label>
    <label>个人笔记<n-input type="textarea" :rows="2" v-model:value="editor.note" :maxlength="600" placeholder="只对本人可见"/></label>
   </div>
   <template v-else>
    <div class="book-tabs"><button v-for="v in views" :key="v.key" :aria-pressed="tab===v.key" @click="tab=v.key" :disabled="busy">{{v.label}}</button></div>
    <p v-if="bookError" role="alert" class="danger">{{bookError}}</p>
    <template v-if="tab==='list'">
     <div class="book-filter">
      <n-input v-model:value="word" clearable placeholder="搜索戳名、邮局或地区"/>
      <n-select v-model:value="filter" :options="[{label:uiText('全部'),value:''},...options(status),{label:uiText('订阅'),value:'watch'}]"/>
     </div>
     <div class="actions" v-if="can('manage_records')"><n-button type="primary" secondary @click="editEntry(fresh())">添加收藏</n-button><n-button @click="editEntry(fresh('area'))">新增订阅</n-button></div>
     <template v-if="query"><button class="linky" @click="query=undefined">返回收藏</button><OfficeStamps :query="query"/></template>
     <template v-else>
      <small v-if="!filtered.length">还没有匹配的收藏。查戳时可直接加入想求清单。</small>
      <div v-for="r in filtered.slice(0,take)" :key="r.key" class="book-row">
       <div class="row"><b>{{r.body.stamp_name||r.body.office||r.body.region||r.body.stamp_kind||'公开攻略'}}</b><span class="spacer"/><small>{{['wish','note'].includes(r.body.type)?uiText(status[r.body.state]):uiText(types[r.body.type])}}</small></div>
       <small>{{[r.body.region,r.body.stamp_name&&r.body.office,r.body.stamp_kind,r.body.stamp_no].filter(Boolean).join(' · ')}}</small>
       <small v-if="r.body.valid_from||r.body.valid_until">{{r.body.valid_from||'未注明'}} 至 {{r.body.valid_until||'未注明'}} {{r.body.valid_until&&r.body.valid_until<today?'· 已过期':''}}</small>
       <p v-if="r.body.note">{{r.body.note}}</p>
       <div class="actions" v-if="can('manage_records')">
        <button v-if="r.body.office" class="linky" @click="lookup(r)">查本局邮戳</button>
        <button v-else-if="r.body.stamp_name" class="linky" @click="search(r)">查网点</button>
        <a v-if="r.body.source_url" :href="r.body.source_url" target="_blank" rel="noopener noreferrer">出处</a>
        <button class="linky" @click="editEntry(r.body,r)">编辑</button>
        <n-popconfirm @positive-click="save(r)"><template #trigger><button class="linky">移除</button></template>移除此条个人记录？</n-popconfirm>
       </div>
      </div>
      <button v-if="filtered.length>take" class="linky" @click="take+=24">继续查看</button>
     </template>
    </template>
    <template v-else-if="tab==='alerts'">
     <div class="actions"><n-button v-if="can('manage_records')" @click="editEntry(fresh('area'))">新增订阅</n-button><n-button @click="reloadBook">刷新提醒</n-button></div>
     <small>仅站内提醒。按订阅匹配新图鉴和本人近期检索，按收藏日期提醒启用与停用。</small>
     <p v-if="unavailable">图鉴暂时不可用，已保留日期提醒。</p>
     <small v-if="!alerts.length">当前没有匹配的提醒。</small>
     <div class="book-row" v-for="a in alerts" :key="a.id"><b>{{a.title}}</b><small>{{a.message}}</small></div>
    </template>
    <OfficeStats v-else-if="tab==='stats'"/>
    <template v-else-if="can('manage_records')">
     <label>公开攻略链接<n-input v-model:value="source" :maxlength="2048" placeholder="小红书、邮政公告或公开报道"/></label>
     <label>所在地区<n-input v-model:value="place" :maxlength="52" placeholder="可选，帮助区分同名网点"/></label>
     <label>公开文字<n-input type="textarea" v-model:value="excerpt" :rows="6" :maxlength="4000" placeholder="粘贴戳名、邮局、开放日期和函寄条件，移除私人信息"/></label>
     <small>可读取公开邮政公告或小红书完整笔记链接。短链接、登录后内容请粘贴摘录。导入后仅本人可见。</small>
     <div v-if="source.trim()&&!excerpt.trim()" class="actions"><n-button :disabled="busy" @click="extract(false,true)">读取公开原文</n-button><small>不发送账号和聊天记录</small></div>
     <div class="actions"><n-button :loading="busy" type="primary" @click="extract()">{{!excerpt.trim()&&source.trim()?'仅收藏出处':'本地整理'}}</n-button><n-button :disabled="busy||!excerpt.trim()" @click="extract(true)">用模型提取</n-button></div>
    </template>
   </template>
   <p class="danger" role="alert" v-if="problem">{{problem}}</p>
  </div>
  <template #footer v-if="editor"><div class="actions"><n-button :disabled="busy" @click="closeEditor">返回</n-button><n-button type="primary" :loading="busy" @click="save()">保存到我的集戳</n-button></div></template>
 </n-drawer-content>
</n-drawer>
</template>
<style scoped>
.stamp-book{overflow-wrap:anywhere}.book-tabs{display:flex;justify-content:space-between;gap:5px;border-bottom:1px solid var(--line)}
.book-tabs button{font-size:14px;color:var(--sub);padding:8px 1px 12px;border-bottom:2px solid transparent}
.book-tabs button[aria-pressed=true]{font-weight:600;color:var(--blue);border-color:currentColor}
.book-row{display:grid;gap:7px;line-height:1.6;border-bottom:1px solid var(--line);padding-bottom:14px}.book-row .row{flex-wrap:wrap}.book-row .actions{gap:14px}
.book-filter{display:grid;grid-template-columns:minmax(0,1fr) 106px;gap:10px}.book-row p{white-space:pre-line}
input[type=date]{width:100%;background:var(--paper);min-width:0;color:inherit;border:1px solid var(--line);padding:7px;border-radius:8px;min-height:38px}
@media(max-width:420px){.book-tabs button{font-size:12px}}
</style>
