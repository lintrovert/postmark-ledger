<script lang="ts">
type OfficeRow={
  id:string|number,lookup_id?:string,revision:number,institution_name:string,address:string,postal_code:string,
  region?:string,edited?:boolean,recipient?:string,notes?:string,longitude?:number|string|null,latitude?:number|string|null
}
const exampleBase:OfficeRow[]=[
  {id:'office1',revision:0,institution_name:'胜利路邮政所',address:'江西省南昌市东湖区胜利路144号',postal_code:'330008',region:'江西省南昌市东湖区'},
  {id:'office2',revision:0,institution_name:'样例路邮政所',address:'示例市东区样例路1号',postal_code:'000001',region:'示例市东区'},
  {id:'office3',revision:0,institution_name:'样例路邮政所',address:'示例市西区样例路2号',postal_code:'000002',region:'示例市西区'}
]
const exampleDirectory=exampleBase.map(r=>({...r}))
const exampleFavorites:OfficeRow[]=[{...exampleBase[0],id:1,revision:1,recipient:'邮政工作人员',notes:'示例收藏'}]
let exampleNext=1
</script>

<script setup lang="ts">
import OfficeStamps from './OfficeStamps.vue'
import {ref,computed,onMounted,onBeforeUnmount,watch} from 'vue'
import {NButton,NInput,NCascader,NDrawer,NDrawerContent,NAlert,type CascaderOption} from 'naive-ui'
import {BookOpen,Star,MapPin,Search,ChevronRight,ChevronLeft,Plus,FileDown,RotateCcw,PenLine,Trash2,ArrowRight} from '@lucide/vue'
import {api,can,admin,preview,create,flash,type OfficeQuery} from './core'

type List={
  installed:boolean,can_import?:boolean,can_manage:boolean,matched:number,count:number,
  areas?:CascaderOption[],rows:OfficeRow[],has_more:boolean
}
type Preset=OfficeRow&{name:string}
type FavoritePage={rows:Preset[],has_more:boolean}
type Mode='edit'|'favorite'
const inFavorites=ref(false),busy=ref(false),saving=ref(false),error=ref(''),editError=ref('')
const installed=ref(true),canImport=ref(false),canManage=ref(false)
const rows=ref<OfficeRow[]>([]),allCount=ref(0),matches=ref(0),more=ref(false),currentPage=ref(1)
const areas=ref<CascaderOption[]>([]),region=ref<string|null>(null),keyword=ref(''),applied=ref('')
const selected=ref<OfficeRow>(),writing=ref(false),mode=ref<Mode>('favorite')
const empty=():OfficeRow=>({id:'',revision:0,institution_name:'',address:'',postal_code:'',recipient:'',notes:''})
const form=ref<OfficeRow>(empty())
const inventory=ref<OfficeQuery>()
watch(selected,()=>{inventory.value=undefined},{flush:'sync'})
function listStamps(r:OfficeRow){
 if(!inFavorites.value)inventory.value={office:r.institution_name,region:r.region,office_id:r.lookup_id}
}
const manager=computed(()=>admin.value&&canManage.value&&!inFavorites.value)
const personal=computed(()=>can('manage_records'))
const title=computed(()=>mode.value==='edit'?'修订共享名录':inFavorites.value&&form.value.id?'编辑收藏':'收藏网点')
let sequence=0
function exampleList():List{
  const options:CascaderOption[]=[
    {label:'江西省',value:'江西省',children:[{label:'南昌市',value:'江西省南昌市',children:[{label:'东湖区',value:'江西省南昌市东湖区'}]}]},
    {label:'示例市',value:'示例市',children:[{label:'东区',value:'示例市东区'},{label:'西区',value:'示例市西区'}]}
  ]
  const data=exampleDirectory.filter(r=>(!region.value||r.region?.startsWith(region.value))&&
    applied.value.replace(/南昌(?=胜利路)/,'南昌 ').split(/\s+/).every(k=>[r.institution_name,r.address,r.region,r.postal_code].join(' ').includes(k)))
  return {installed:true,can_manage:admin.value,matched:data.length,count:exampleDirectory.length,areas:options,rows:data,has_more:false}
}
async function load(reset=false){
  if(reset){currentPage.value=1;applied.value=keyword.value.trim()}
  const seq=++sequence
  busy.value=true;error.value='';selected.value=undefined
  try{
    if(inFavorites.value){
      const page=preview?{rows:exampleFavorites.map(r=>({...r,name:r.institution_name})),has_more:false}:
        await api<FavoritePage>('workdesk?view=presets&page='+currentPage.value)
      if(seq!==sequence)return
      rows.value=page.rows.map(r=>({...r,id:Number(r.id),revision:Number(r.revision),institution_name:r.name}))
      more.value=page.has_more
    }else{
      const params=new URLSearchParams({query:applied.value,page:String(currentPage.value),region:region.value||''})
      if(!areas.value.length)params.set('areas','1')
      const data=preview?exampleList():await api<List>('office-directory?'+params)
      if(seq!==sequence)return
      installed.value=data.installed;canImport.value=!!data.can_import;canManage.value=data.can_manage
      if(data.areas)areas.value=data.areas
      rows.value=data.rows;allCount.value=data.count;matches.value=data.matched;more.value=data.has_more
    }
    selected.value=rows.value[0]
  }catch(e){
    if(seq===sequence){error.value=(e as Error).message;rows.value=[];more.value=false}
  }finally{if(seq===sequence)busy.value=false}
}
function tab(favorites:boolean){
  inFavorites.value=favorites;keyword.value='';region.value=null;rows.value=[]
  void load(true)
}
function turn(delta:number){currentPage.value+=delta;void load()}
function edit(kind:Mode,r?:OfficeRow){
  mode.value=kind;form.value={...empty(),...r}
  if(kind==='favorite'&&!inFavorites.value){form.value.id='';form.value.revision=0}
  writing.value=true;editError.value=''
}
function choose(r:OfficeRow){
  create({region:r.region||'',keyword:r.institution_name,nearby:false,total_quantity:null,return_request:'',warnings:[],
    items:[{participant:'',name:'明信片',stamp_name:'',quantity:1}]},
    [{institution_name:r.institution_name,address:r.address,postal_code:r.postal_code,
      source:inFavorites.value?'我的收藏':'邮局名录',detail:r.edited?'本站修订':''}])
}
async function save(){
  if(saving.value)return
  const f=form.value
  const name=f.institution_name.trim(),address=f.address.trim(),postal_code=f.postal_code.trim()
  if(!name||!address||mode.value==='edit'&&postal_code&&!/^\d{6}$/.test(postal_code)){
    editError.value='请检查网点名称、地址及邮编。共享名录的邮编必须留空或填写六位数字。';return
  }
  if(mode.value==='edit'&&!confirm('这项修订将影响所有账号的名录搜索结果。确认保存？'))return
  saving.value=true;editError.value=''
  try{
    if(mode.value==='edit'){
      if(preview){
        const row=exampleDirectory.find(r=>r.id===f.id)
        if(row)Object.assign(row,{institution_name:name,address,postal_code,revision:f.revision+1,edited:true})
      }else await api('office-directory',{action:'edit',id:f.id,revision:f.revision,name,address,postal_code})
    }else{
      if(preview){
        if(exampleFavorites.some(r=>r.id!==f.id&&r.institution_name===name&&r.address===address))throw Error('该网点已收藏。')
        const row={...f,id:f.id||++exampleNext,institution_name:name,address,postal_code,revision:f.revision+1}
        const idx=exampleFavorites.findIndex(v=>v.id===f.id)
        if(idx>=0)exampleFavorites[idx]=row
        else exampleFavorites.unshift(row)
      }else await api('workdesk',{action:'favorite',...(f.id?{id:Number(f.id),revision:f.revision}:{}),
        name,address,postal_code,recipient:f.recipient||'',notes:f.notes||'',
        longitude:f.longitude==null?null:Number(f.longitude),latitude:f.latitude==null?null:Number(f.latitude)})
    }
    writing.value=false;flash(mode.value==='edit'?'已修订共享名录。':'已保存到我的收藏。')
    if(mode.value==='edit'||inFavorites.value)await load()
  }catch(e){editError.value=(e as Error).message}finally{saving.value=false}
}
async function revert(r:OfficeRow){
  if(saving.value||!confirm(inFavorites.value?'从我的收藏中移除此网点？':'确认恢复公开名录中的原始网点资料？这将撤销本站共享修订。'))return
  saving.value=true
  try{
    if(preview){
      if(inFavorites.value){
        const i=exampleFavorites.findIndex(v=>v.id===r.id)
        if(i>=0)exampleFavorites.splice(i,1)
      }else{
        const i=exampleDirectory.findIndex(v=>v.id===r.id)
        if(i>=0)exampleDirectory[i]={...exampleBase[i],revision:r.revision+1}
      }
    }else if(inFavorites.value)await api('workdesk',{action:'unfavorite',id:r.id,revision:r.revision})
    else await api('office-directory',{action:'restore',id:r.id,revision:r.revision})
    if(rows.value.length===1&&currentPage.value>1)currentPage.value--
    await load()
    flash(inFavorites.value?'已移除收藏。':'已恢复名录原始资料。')
  }catch(e){flash((e as Error).message)}finally{saving.value=false}
}
async function install(){
  if(saving.value||preview||!confirm('从服务器随附的公开版压缩包初始化名录？此过程不会覆盖已有文件。'))return
  saving.value=true
  try{
    await api('office-directory',{action:'import'})
    await load(true)
    flash('名录初始化完成。')
  }catch(e){error.value=(e as Error).message}finally{saving.value=false}
}
onMounted(()=>{void load()})
onBeforeUnmount(()=>{sequence++})
</script>

<template>
<section class="directory">
  <div class="directory-bar">
    <div class="directory-view">
      <button :aria-pressed="!inFavorites" @click="tab(false)"><BookOpen/>共享名录</button>
      <button :aria-pressed="inFavorites" @click="tab(true)"><Star/>我的收藏</button>
    </div>
    <span class="spacer"/>
    <n-button v-if="inFavorites&&personal" type="primary" @click="edit('favorite')"><template #icon><Plus/></template>添加收藏</n-button>
    <small v-else-if="!inFavorites&&installed">共 {{allCount.toLocaleString()}} 家网点</small>
  </div>
  <form v-if="!inFavorites&&installed" class="directory-search panel" @submit.prevent="load(true)">
    <label>地区
      <n-cascader :options="areas" :value="region" :show-path="true" clearable filterable check-strategy="all" placeholder="全国"
        @update:value="v=>{region=typeof v==='string'?v:null;load(true)}"/>
    </label>
    <label>网点名称、街道或邮编
      <n-input v-model:value="keyword" clearable maxlength="200" placeholder="例如，南昌 胜利路" @clear="keyword='';load(true)"/>
    </label>
    <n-button attr-type="submit" type="primary" :loading="busy"><template #icon><Search/></template>查询名录</n-button>
  </form>
  <n-alert v-if="error" type="error">{{error}} <button class="linky" @click="load()">重试</button></n-alert>
  <small v-if="preview">离线原型使用少量演示资料，修订与收藏会在刷新后重置。</small>
  <div v-if="!inFavorites&&!installed" class="panel directory-empty">
    <BookOpen/><h2>尚未初始化本机名录</h2>
    <p v-if="manager">{{canImport?'已找到本站的公开版初始化包。':'请配置名录文件路径和公开版初始化包。'}}</p>
    <p v-else>请联系站点管理员导入名录。你也可以在我的收藏中手动添加网点。</p>
    <n-button v-if="manager&&canImport" type="primary" :loading="saving" @click="install"><template #icon><FileDown/></template>初始化名录</n-button>
  </div>
  <div v-else class="directory-grid">
    <section class="panel directory-list">
      <header class="ledger-head"><h2>{{inFavorites?'我的收藏':'查询结果'}}</h2><span class="spacer"/><small v-if="!inFavorites">{{matches.toLocaleString()}} 家</small></header>
      <button v-for="r in rows" :key="r.id" class="directory-row" :aria-pressed="selected?.id===r.id" @click="selected=r">
        <MapPin/><span><strong>{{r.institution_name}}</strong> <small v-if="r.edited">本站修订</small>
          <small class="address">{{[r.postal_code,r.address].filter(Boolean).join(' · ')}}</small></span>
        <ChevronRight/>
      </button>
      <p v-if="!rows.length" class="empty">{{busy?'正在查询…':inFavorites?'还没有收藏。可从共享名录选择网点收藏。':'未找到匹配网点，请减少关键词或选择其他地区。'}}</p>
      <footer v-if="more||currentPage>1" class="pager">
        <n-button size="small" :disabled="busy||currentPage===1" @click="turn(-1)"><ChevronLeft/>上一页</n-button>
        <small>第 {{currentPage}} 页</small>
        <n-button size="small" :disabled="busy||!more" @click="turn(1)">下一页<ChevronRight/></n-button>
      </footer>
    </section>
    <section v-if="selected" class="panel directory-detail">
      <small>{{inFavorites?'我的收藏':selected.region}}</small>
      <h2>{{selected.institution_name}}</h2>
      <dl>
        <dt>地址</dt><dd>{{selected.address||'待核实'}}</dd>
        <dt>邮编</dt><dd>{{selected.postal_code||'待核实'}}</dd>
        <template v-if="selected.recipient"><dt>收件人</dt><dd>{{selected.recipient}}</dd></template>
        <template v-if="selected.notes"><dt>备注</dt><dd>{{selected.notes}}</dd></template>
      </dl>
      <div class="directory-bar" v-if="personal">
        <n-button type="primary" @click="choose(selected)">用此网点建单<ArrowRight/></n-button>
        <n-button v-if="!inFavorites" @click="listStamps(selected)">查本局邮戳</n-button>
        <n-button @click="edit('favorite',selected)"><template #icon><Star/></template>{{inFavorites?'编辑收藏':'收藏网点'}}</n-button>
        <button class="linky" v-if="inFavorites" :disabled="saving" @click="revert(selected)"><Trash2/>取消收藏</button>
      </div>
      <OfficeStamps v-if="inventory&&!inFavorites" :query="inventory" compact/>
      <small v-else>寄出前请核对地址、邮编和实际办理业务。{{inFavorites?'收藏为个人副本，名录修订不会自动同步。':''}}</small>
      <div class="directory-admin directory-bar" v-if="manager">
        <button class="linky" @click="edit('edit',selected)"><PenLine/>修订共享名录</button>
        <button v-if="selected.edited" class="linky" :disabled="saving" @click="revert(selected)"><RotateCcw/>恢复原始资料</button>
      </div>
    </section>
  </div>
</section>
<n-drawer v-model:show="writing" width="min(460px,100vw)" :mask-closable="!saving">
  <n-drawer-content :title="title" :closable="!saving">
    <div class="directory-form">
      <n-alert v-if="editError" type="error">{{editError}}</n-alert>
      <small>{{mode==='edit'?'共享修订对本站所有用户可见，请勿填写私人地址或联系方式。':'仅保存到当前账号。收藏后可在我的收藏中查看。'}}</small>
      <label>网点名称<n-input v-model:value="form.institution_name" maxlength="160" placeholder="营业网点全称"/></label>
      <label>地址<n-input v-model:value="form.address" type="textarea" :rows="3" maxlength="2000" placeholder="网点完整地址"/></label>
      <label>邮编<n-input v-model:value="form.postal_code" :maxlength="mode==='edit'?6:20" placeholder="选填"/></label>
      <template v-if="mode==='favorite'">
        <label>收件人<n-input v-model:value="form.recipient" maxlength="128" placeholder="选填"/></label>
        <label>备注<n-input v-model:value="form.notes" type="textarea" maxlength="1000" placeholder="选填"/></label>
      </template>
    </div>
    <template #footer><n-button type="primary" :loading="saving" @click="save">{{mode==='edit'?'保存共享修订':'保存收藏'}}</n-button></template>
  </n-drawer-content>
</n-drawer>
</template>
<style scoped>
.directory,.directory-form{display:grid;gap:17px;min-width:0}
.directory-bar,.directory-view,.directory-view button,.directory-row{display:flex;align-items:center;gap:10px}
.directory-bar{flex-wrap:wrap}.directory-view{gap:3px;border:1px solid var(--line);padding:3px;border-radius:10px;background:var(--soft)}
.directory-view button{gap:7px;font-size:13px;border-radius:7px;padding:7px 13px;color:var(--muted)}
.directory-view button[aria-pressed=true]{color:var(--blue);font-weight:600;box-shadow:var(--shade);background:var(--paper)}
.directory-search{display:grid;grid-template-columns:minmax(190px,1fr) minmax(220px,1.45fr) auto;align-items:end;gap:14px;padding:20px 24px}
.directory-search label,.directory-form label{display:grid;gap:7px;color:var(--sub);font-size:13px;min-width:0}
.directory-grid{display:grid;grid-template-columns:minmax(0,1.12fr) minmax(0,1fr);gap:18px;align-items:start}
.directory-list{overflow:hidden}.directory-row{width:100%;padding:16px 21px;text-align:left;border-top:1px solid var(--line);align-items:flex-start;line-height:1.55}
.directory-row svg{width:16px;color:var(--muted);margin-top:2px}.directory-row[aria-pressed=true] svg:first-child{color:var(--blue)}
.directory-row>span{flex:1;overflow-wrap:anywhere}.address{display:block;margin-top:4px}.directory-row:hover{background:var(--hover)}
.directory-row[aria-pressed=true]{background:var(--tint);box-shadow:inset 3px 0 0 var(--blue)}
.directory-detail{padding:24px;display:grid;gap:15px;position:sticky;top:18px;overflow-wrap:anywhere}
.directory-detail h2{font-size:20px}.directory-detail dl{display:grid;gap:12px;grid-template-columns:62px minmax(0,1fr);margin:0 0 6px}
.directory-detail dt{color:var(--muted)}.directory-detail dd{margin:0;white-space:pre-wrap}
.directory-admin{padding-top:14px;border-top:1px solid var(--line)}
.directory-empty{display:grid;gap:14px;justify-items:center;text-align:center;padding:48px 24px}
.directory-empty>svg{width:37px;height:37px;color:var(--blue)}
@media(max-width:860px){.directory-grid{grid-template-columns:minmax(0,1fr)}.directory-search{grid-template-columns:minmax(0,1fr) auto;padding:17px}.directory-search label:first-child{grid-column:1/-1}
.directory-list{max-height:340px;overflow:auto}.directory-detail{position:static;padding:19px}.directory-row{padding:14px 17px}}
</style>
