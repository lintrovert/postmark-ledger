<script setup lang="ts">
import { computed,onBeforeUnmount,onMounted,ref,watch } from 'vue'
import { NButton,NModal } from 'naive-ui'
import { Bell,ChevronRight } from '@lucide/vue'
import { admin, go, user } from './core'
import { productName } from './locale'
import { displayVersion, news, refreshNews, resetNews } from './releases'

const open=ref(false),seen=ref<string[]>([])
const candidate=computed(()=>admin.value?news.value?.available:undefined)
const entry=computed(()=>candidate.value||news.value?.current)
const marker=computed(()=>'postrace-release-read:'+user.value?.username)
const unread=computed(()=>!!entry.value&&!seen.value.includes(entry.value.version))
function mark(){
 if(!entry.value)return
 seen.value=[...new Set([entry.value.version,...seen.value])].slice(0,20)
 try{localStorage.setItem(marker.value,seen.value.join(','))}catch{}
}
function show(){mark();open.value=true}
function manage(){open.value=false;go('admin/updates')}
watch(()=>user.value?.username,()=>{
 resetNews()
 try{seen.value=(localStorage.getItem(marker.value)||'').split(',')}catch{seen.value=[]}
 void refreshNews()
},{immediate:true})
let lastCheck=Date.now(),timer:number|undefined
function sync(){
 if(!news.value?.monitor||document.visibilityState!=='visible'||Date.now()-lastCheck<60000)return
 lastCheck=Date.now()
 void refreshNews()
}
onMounted(()=>{
 if(admin.value)timer=window.setInterval(sync,65000)
 window.addEventListener('pointerdown',sync,{passive:true})
 window.addEventListener('keydown',sync)
 document.addEventListener('visibilitychange',sync)
})
onBeforeUnmount(()=>{
 clearInterval(timer)
 window.removeEventListener('pointerdown',sync)
 window.removeEventListener('keydown',sync)
 document.removeEventListener('visibilitychange',sync)
 resetNews()
})
</script>
<template>
 <template v-if="entry">
  <button class="square release-bell" :class="{unread}" title="更新日志" aria-label="更新日志" @click="show"><Bell/><span v-if="unread" class="notice-dot"/></button>
  <n-modal v-model:show="open" preset="card" :title="candidate?'发现新版本':'更新日志'" style="width:min(450px,calc(100vw - 30px));border-radius:15px;max-height:85dvh;overflow-y:auto">
   <div class="release-message">
    <strong>{{productName}} {{displayVersion(entry.version)}} <small v-if="entry.channel">{{entry.channel==='beta'?'Beta':'稳定版'}}</small></strong>
    <p data-i18n-skip>{{entry.notes}}</p>
    <div class="actions">
     <n-button v-if="candidate" @click="open=false">稍后</n-button>
     <n-button v-else @click="open=false">知道了</n-button>
     <span class="spacer"/>
     <n-button v-if="admin" :type="candidate?'primary':'default'" @click="manage">{{candidate?'查看更新':'系统更新'}} <ChevronRight/></n-button>
    </div>
   </div>
  </n-modal>
 </template>
</template>
<style scoped>
.release-bell{position:relative}
.notice-dot{position:absolute;top:5px;right:5px;width:7px;height:7px;border-radius:50%;background:var(--blue);box-shadow:0 0 0 2px var(--paper)}
.release-message{display:grid;gap:18px}
.release-message strong{font-size:16px}.release-message small{margin-inline-start:6px}
.release-message p{white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.85;color:var(--sub)}
.release-message .actions{padding-top:16px;border-top:1px solid var(--line)}
</style>
