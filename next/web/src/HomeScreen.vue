<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { NButton, NModal } from 'naive-ui'
import { Share, SquarePlus, Smartphone, ArrowUpRight } from '@lucide/vue'
import { api, preview, siteName } from './core'

defineProps<{login?:boolean}>()
const emit=defineEmits<{open:[]}>()
const apple=/iPhone|iPad|iPod/.test(navigator.userAgent)||(/Macintosh/.test(navigator.userAgent)&&navigator.maxTouchPoints>1)
const touchIcon='/assets/apple-touch-icon.png'
const display=matchMedia('(display-mode: standalone)')
const installed=ref(display.matches||(navigator as Navigator&{standalone?:boolean}).standalone===true)
const visible=ref(false),entry=ref<URL>(),problem=ref('')
const here=computed(()=>entry.value?.origin===location.origin)
function displayChanged(){
 installed.value=display.matches||(navigator as Navigator&{standalone?:boolean}).standalone===true
 if(installed.value)visible.value=false
}
display.addEventListener?.('change',displayChanged)
onBeforeUnmount(()=>display.removeEventListener?.('change',displayChanged))

async function openGuide(){
 emit('open')
 visible.value=true;entry.value=undefined;problem.value=''
 try{
   const data=await api<{url:string}>('home-screen')
   const url=new URL(data.url,location.origin)
   if(!['https:','http:'].includes(url.protocol)||url.username||url.password||url.pathname!=='/'||url.search||url.hash!=='#home')throw Error('请检查站点地址。')
   entry.value=url
 }catch{problem.value='读取入口失败，请检查网络或联系站点管理员。'}
}
</script>
<template>
 <template v-if="apple&&!preview&&!installed">
  <button type="button" title="添加到主屏幕" aria-label="添加到主屏幕" :class="{'install-login':login}" @click="openGuide"><Smartphone/><span>添加到主屏幕</span></button>
  <n-modal v-model:show="visible" preset="card" title="添加到主屏幕" style="width:min(410px,calc(100vw - 32px));border-radius:16px;max-height:88dvh;overflow:auto">
    <div class="install-sheet">
     <p v-if="problem" class="danger" role="alert">{{problem}}</p>
     <small v-else-if="!entry" role="status">正在读取入口…</small>
     <template v-else>
      <div class="app-icon">
       <img :src="touchIcon" width="52" height="52" alt="">
       <div><strong>{{siteName}}</strong><small>{{entry.origin}}</small></div>
      </div>
      <p v-if="!here">请先在 Safari 打开上方站点，再将它添加到主屏幕。</p>
      <a v-if="!here" class="launch-link" :href="entry.href" rel="noreferrer">打开站点地址 <ArrowUpRight/></a>
      <ol v-else>
       <li><Share/><span>在 Safari 轻点「共享」。也可以从页面菜单找到它。</span></li>
       <li><SquarePlus/><span>选择「添加到主屏幕」。如果未显示，请在「编辑操作」中添加。</span></li>
       <li><Smartphone/><span>如有「作为网页 App 打开」选项，请保持开启，再点「添加」。</span></li>
      </ol>
      <small v-if="entry.protocol==='http:'">当前使用 HTTP。建议站点启用 HTTPS 后再添加。</small>
      <n-button block secondary @click="visible=false">知道了</n-button>
     </template>
    </div>
  </n-modal>
 </template>
</template>
<style scoped>
.install-login{display:flex;gap:6px;justify-content:center;align-items:center;color:var(--muted);font-size:13px;padding:10px 0 2px;border-top:1px solid var(--line)}
.install-sheet,.app-icon>div,.install-sheet ol{display:grid;gap:18px}
.install-sheet{overflow-wrap:anywhere;font-size:14px;line-height:1.65}
.app-icon,.install-sheet li,.launch-link{display:flex;align-items:center;gap:13px}
.app-icon img{border-radius:12px}.app-icon>div{gap:2px;min-width:0}.app-icon strong{font-size:17px}
.install-sheet ol{padding:0;margin:0;list-style:none}.install-sheet li{align-items:flex-start}
.install-sheet li svg{margin-top:2px;color:var(--blue);width:20px;height:20px}
.launch-link{gap:4px;justify-self:start}
</style>
