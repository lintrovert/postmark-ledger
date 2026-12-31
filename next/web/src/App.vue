<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, ref, watch } from 'vue'
import {numberFor} from './printText'
import { ArrowLeft } from '@lucide/vue'
import { navItems,activeSettings,inSettings } from './navigation'
import {applyLocale,uiLocale,uiDateLocale,uiText,uiLanguage,productName} from './locale'
import { NConfigProvider,NButton,NInput,NModal,NPopconfirm,darkTheme,zhCN,dateZhCN } from 'naive-ui'
import { PanelsTopLeft, Mails, Send, Images, MapPinned, Printer, Inbox, BookOpen, Shell, LogOut, SlidersHorizontal, PanelLeft, Search, Moon, Sun, ArrowRight, UserRound, ExternalLink, Stamp, LayoutGrid, Globe, X, ChevronRight } from '@lucide/vue'
import { api, siteName, preview, user, demoSession, admin, page, go, flash, refresh, records, show, toast, can, lastRow,drawer,draft,choices,selected } from './core'
import HomeScreen from './HomeScreen.vue'
import ReleaseNotes from './ReleaseNotes.vue'
import {eligible as bookAccess,opened as bookOpened} from './stampBook'
const StampBook=defineAsyncComponent(()=>import('./StampBook.vue'))
watch(drawer,visible=>{if(visible)bookOpened.value=false})
const Desk=defineAsyncComponent(()=>import('./Desk.vue'))
const Settings=defineAsyncComponent(()=>import('./Settings.vue'))
const RecordDrawer=defineAsyncComponent(()=>import('./RecordDrawer.vue'))
const Library=defineAsyncComponent(()=>import('./Library.vue'))
const Auth=defineAsyncComponent(()=>import('./Auth.vue'))
const PublicAtlas=defineAsyncComponent(()=>import('./Atlas.vue'))
const PublicReceipt=defineAsyncComponent(()=>import('./PublicReceipt.vue'))
const Setup=defineAsyncComponent(()=>import('./DatabasePanel.vue'))
const setupPage=location.pathname==='/setup'
const mapPage=location.pathname==='/stamp-map'
const publicPage=setupPage||mapPage||['/parcel','/confirm','/return-parcel'].includes(location.pathname.replace(/\/$/,''))
const busy=ref(!preview)
const mobileOpen=ref(false), compact=ref(false), dark=ref(false)
const searchOpen=ref(false),search=ref('')
const groups=[
  {title:'工作空间',items:[['home','工作台',LayoutGrid],['letters','求戳信',Mails],['postcards','明信片',PanelsTopLeft],['dispatch','合寄与寄回',Send],['mine','我的参与',Inbox]]},
  {title:'工具与资料',items:[['atlas','找戳与地图',MapPinned],['offices','邮局地址簿',BookOpen],['gallery','回收图库',Images],['print','寄送与打印',Printer]]}
] as const
const entries=groups.flatMap(x=>[...x.items])
function permitted(p:string){
 if(p==='mine')return true
 if(p==='print')return can('cards')&&can('print_labels')
 if(p==='gallery')return can('cards')&&can('gallery')
 return can('cards')
}
const title=computed(()=>({admin:'系统管理',account:'个人设置'}[page.value]||entries.find(e=>e[0]===page.value)?.[1]||'工作台'))
const matches=ref<typeof records.value>([])
const filtered=computed(()=>!preview&&search.value.trim()?matches.value:records.value.filter(r=>[r.letter_no,numberFor(r),r.institution_name,r.requested_postmark].join(' ').includes(search.value.trim())).slice(0,6))
watch(search,(val,_,cancel)=>{
  matches.value=[]
  if(!val.trim()||preview||!can('cards'))return
  let expired=false
  const timer=window.setTimeout(async()=>{
    try{const res=await api('letters?view=list&page_size=8&q='+encodeURIComponent(val.trim()));if(!expired)matches.value=res.rows}
    catch(e){flash((e as Error).message)}
  },200)
  cancel(()=>{clearTimeout(timer);expired=true})
})
const vars=computed(()=>({
 common:{
  primaryColor:dark.value?'#aab7ff':'#4359cd',
  primaryColorHover:dark.value?'#c2cbff':'#354bc2',
  primaryColorPressed:dark.value?'#93a4fa':'#293ca4',
  primaryColorSuppl:dark.value?'#aab7ff':'#5368df',
  borderRadius:'8px',fontFamily:'inherit',heightMedium:'38px'
 },
 Button:{fontWeight:'550',paddingMedium:'0 15px'},Input:{heightMedium:'40px'}
}))
function navigate(p:string){go(p);mobileOpen.value=false;searchOpen.value=false}
function toggleMenu(){if(innerWidth<=850) mobileOpen.value=!mobileOpen.value;else compact.value=!compact.value}
async function identify(signingIn=false){
  if(publicPage||!preview&&location.pathname==='/password-reset'&&location.hash.includes('token=')){busy.value=false;return}
  try{
    if(!preview)user.value=await api('site?session=1')
    // 登录后只在工作区首次显示时导航，不能在列表返回时覆盖用户刚打开的页面。
    if(signingIn&&user.value)navigate(can('cards')?'home':'account')
    if(user.value&&can('cards'))await refresh()
  }catch(e){if(user.value||signingIn)flash((e as Error).message)}finally{busy.value=false}
}
async function signedIn(){busy.value=true;await identify(true)}
async function menu(key:string){
  if(key==='logout'){if(!preview)try{await api('auth?action=logout',{})}catch(e){flash((e as Error).message);return};user.value=null;navigate('home');return}
  if(key==='switch'){user.value=demoSession(!admin.value);navigate('home');flash(admin.value?'管理员视角':'普通用户视角');return}
  navigate(key)
}
watch(dark,()=>{
  document.documentElement.dataset.theme=dark.value?'dark':'light'
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content',dark.value?'#20232e':'#ffffff')
})
watch(user,u=>{
 if(u?.site_name)siteName.value=u.site_name
 if(u?.language)applyLocale(u.language)
 if(!u){
   if(!preview)records.value=[]
   drawer.value=false;lastRow.value=undefined;selected.value=undefined;draft.value=undefined;choices.value=[];search.value='';sessionStorage.removeItem('guide')
 }else if(u.theme)dark.value=u.theme==='dark'||u.theme==='system'&&matchMedia('(prefers-color-scheme:dark)').matches
})
watch([title,siteName,user,activeSettings,uiLanguage],()=>{
 document.querySelector('meta[name="apple-mobile-web-app-title"]')?.setAttribute('content',siteName.value)
 document.querySelector('link[rel=manifest]')?.setAttribute('href','/manifest.webmanifest'+(uiLanguage.value==='zh'?'':'?lang='+uiLanguage.value))
 if(!publicPage)document.title=user.value?uiText(inSettings.value?activeSettings.value[1]:title.value)+' · '+siteName.value:siteName.value
},{immediate:true})
onMounted(()=>{
  void identify()
  if(!preview&&!publicPage){
    let last=Date.now()
    const activity=()=>{
      if(!user.value||Date.now()-last<60000)return
      last=Date.now()
      void api('auth?action=activity',{age_seconds:0}).catch(()=>{})
    }
    for(const evt of ['pointerdown','keydown'])window.addEventListener(evt,activity,{passive:true})
  }
  window.addEventListener('keydown',e=>{
    if((e.metaKey||e.ctrlKey)&&e.key.toLowerCase()==='k'&&user.value){e.preventDefault();searchOpen.value=true}
    if(e.key==='Escape')mobileOpen.value=false
  })
})
</script>
<template>
<n-config-provider :theme="dark?darkTheme:null" :theme-overrides="vars" :locale="uiLocale" :date-locale="uiDateLocale">
<main v-if="setupPage" class="auth setup-shell"><section class="panel setup-card"><div class="brand"><span class="brandmark"><Stamp/></span><b>{{productName}}</b><small>首次安装</small></div><Setup setup/></section></main>
<main v-else-if="mapPage"><PublicAtlas :review="false"/></main>
<PublicReceipt v-else-if="publicPage"/>
<template v-else-if="!user"><Auth v-if="!busy" @signed-in="signedIn"/><div class="auth" v-else>正在读取工作空间…</div></template>
<div v-else class="shell" :class="{compact,mobileOpen}">
  <div v-if="mobileOpen" class="shade" @click="mobileOpen=false"></div>
  <aside class="sidebar">
    <button class="brand" @click="navigate('home')"><span class="brandmark"><Stamp :size="21"/></span><b :title="siteName">{{siteName}}</b></button>
    <nav v-if="inSettings" aria-label="设置导航">
      <div class="navgroup setting-group">
        <button class="back" @click="navigate('home')" title="返回工作台"><ArrowLeft/><span>返回工作台</span></button>
        <small>{{title}}</small>
        <button v-for="[key,label,icon] in navItems" :key="key" :title="label" :class="{current:key===activeSettings[0]}" @click="navigate(page+'/'+key)">
          <component :is="icon"/><span>{{label}}</span>
        </button>
      </div>
    </nav>
    <nav v-else><div v-for="group in groups" :key="group.title" class="navgroup">
      <small>{{group.title}}</small>
      <button v-for="[p,t,icon] in group.items" v-show="permitted(p)" :key="p" :title="t" :class="{current:page===p}" @click="navigate(p)">
        <component :is="icon"/><span>{{t}}</span>
      </button>
    </div></nav>
    <div class="navbottom">
      <HomeScreen @open="mobileOpen=false"/>
      <button v-if="admin && page!=='admin'" title="系统管理" @click="navigate('admin')"><SlidersHorizontal/><span>系统管理</span></button>
      <button v-if="preview" @click="menu('switch')" title="切换预览账号"><UserRound/><span>{{admin?'预览普通用户视角':'预览管理员视角'}}</span></button>
      <div class="user-bar">
        <button class="profile" title="个人设置" aria-label="个人设置" :class="{current:page==='account'}" @click="navigate('account/profile')">
          <i>{{(user.display_name||user.username).slice(0,1)}}</i>
          <span><strong>{{user.display_name||user.username}}</strong><small>个人设置</small></span>
        </button>
        <n-popconfirm positive-text="退出" negative-text="取消" @positive-click="menu('logout')">
          <template #trigger><button class="sign-out" aria-label="退出登录" title="退出登录"><LogOut/></button></template>
          确定退出当前账号？
        </n-popconfirm>
      </div>
    </div>
  </aside>
  <div class="workspace">
    <header class="topbar">
      <button class="square" aria-label="展开或收起导航" @click="toggleMenu"><PanelLeft/></button>
      <nav v-if="inSettings" class="crumb setting-path" aria-label="当前位置">
        <span>{{title}}</span><ChevronRight/><b>{{activeSettings[1]}}</b>
      </nav>
      <div class="spacer"></div>
      <button class="global-search" aria-label="搜索" @click="searchOpen=true"><Search/><span>搜索信件、网点</span><kbd>Ctrl K</kbd></button>
      <ReleaseNotes/>
      <button class="square" aria-label="切换外观" @click="dark=!dark"><Sun v-if="dark"/><Moon v-else/></button>
      <span v-if="preview" class="sample">设计预览</span>
    </header>
    <main>
      <Desk v-if="['home','letters','postcards'].includes(page)&&permitted(page)" :key="page"/>
      <Settings v-else-if="page==='account'||page==='admin'&&admin" :key="page" :is-system="page==='admin'" @theme="dark=$event"/>
      <Library v-else-if="entries.some(e=>e[0]===page)&&permitted(page)" :key="page" :title="title"/>
      <div v-else class="panel empty"><p>无法访问此页面</p><n-button @click="navigate('home')">返回工作台</n-button></div>
    </main>
  </div>
  <StampBook v-if="bookAccess" :key="user?.username"/>
  <RecordDrawer v-if="drawer"/>
  <n-modal v-model:show="searchOpen" preset="card" title="搜索" style="width:min(560px,94vw)">
    <n-input v-model:value="search" clearable autofocus placeholder="输入信件编号、网点或戳名"/>
    <button v-for="r in filtered" :key="r.id" class="search-result" @click="show(r);searchOpen=false"><Mails/>{{r.institution_name}} · {{r.requested_postmark}}<span class="spacer"/><ArrowRight/></button>
    <p v-if="!filtered.length">没有匹配的信件</p>
  </n-modal>
</div>
<Transition><div class="toast" v-if="toast" role="status">{{toast}}</div></Transition>
</n-config-provider>
</template>
