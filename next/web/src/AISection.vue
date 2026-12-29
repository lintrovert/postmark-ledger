<script setup lang="ts">
import {ref,type Component} from 'vue'
import {ChevronRight} from '@lucide/vue'
import {uiText} from './locale'

defineProps<{title:string;icon:Component;detail?:string;enabled?:boolean|null;dirty?:boolean}>()
const emit=defineEmits<{toggle:[boolean]}>()
const expanded=ref(false)
function toggle(e:Event){
 expanded.value=(e.currentTarget as HTMLDetailsElement).open
 emit('toggle',expanded.value)
}
</script>
<template>
<details class="ai-fold" @toggle="toggle">
 <summary>
  <span class="section-icon"><component :is="icon" :size="18" aria-hidden="true"/></span>
  <span class="section-name"><strong>{{uiText(title)}}</strong><small v-if="detail" :title="detail">{{detail}}</small></span>
  <span v-if="dirty" class="state unsaved">{{uiText('未保存')}}</span>
  <span v-else-if="enabled!=null" class="state" :class="{enabled}">{{uiText(enabled?'已启用':'已关闭')}}</span>
  <ChevronRight class="chevron" :size="16" aria-hidden="true"/>
 </summary>
 <div class="ai-fold-body" v-if="expanded"><slot/></div>
</details>
</template>
<style scoped>
.ai-fold{min-width:0}
summary{display:flex;align-items:center;gap:13px;min-height:76px;list-style:none;cursor:pointer;color:var(--ink);padding:13px 0;line-height:1.5}
summary::-webkit-details-marker{display:none}
summary:focus-visible{outline:2px solid var(--blue);outline-offset:2px;border-radius:6px}
.section-icon{display:grid;place-items:center;flex:0 0 34px;height:34px;background:var(--soft);color:var(--sub);border-radius:10px}
summary:hover .section-icon,.ai-fold[open] .section-icon{background:var(--tint);color:var(--blue)}
.section-name{display:grid;gap:3px;min-width:0;flex:1}
.section-name strong{font-weight:600;font-size:14px}
.section-name small{font-size:12px;color:var(--muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.state{display:inline-flex;align-items:center;gap:6px;font-size:12px;color:var(--muted);flex:none}
.state::before{content:'';width:6px;height:6px;border-radius:50%;background:currentColor;opacity:.6}
.state.enabled{color:var(--blue)}.state.enabled::before{opacity:1}.state.unsaved{color:var(--sub)}
.chevron{flex:none;color:var(--muted);transition:transform .15s}
.ai-fold[open] .chevron{transform:rotate(90deg)}
.ai-fold-body{display:grid;gap:14px;min-width:0;padding:4px 0 18px}
@media(max-width:500px){summary{gap:9px;min-height:70px}.section-icon{height:30px;flex-basis:30px}.section-name small{white-space:normal;overflow-wrap:anywhere}.state{gap:4px}}
@media(prefers-reduced-motion:reduce){.chevron{transition:none}}
</style>
