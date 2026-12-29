<script setup lang="ts">
import {computed,ref} from 'vue'
import {NButton} from 'naive-ui'
import {MapPin,ExternalLink,BookmarkPlus} from '@lucide/vue'
import {can,create,drawer,flash,type Draft,type Office,type StampLocation} from './core'
import {entries,editEntry,eligible,fresh} from './stampBook'
import {canRequestStamp,stampTime} from './stampTime'
import {fromAtlas} from './stampKinds'
import {uiText} from './locale'
import {placeLabels,holdingLabels,policyLabels} from './locations'

const props=defineProps<{places?:StampLocation[];draft?:Draft}>()
const emit=defineEmits<{select:[office:Office]}>()
const expanded=ref(false)
const shown=computed(()=>expanded.value?props.places:props.places?.slice(0,4))
const safe=(s?:string)=>!!s&&/^https:\/\/[^/]+\//.test(s)
const allowed=(v:StampLocation)=>!!v.mail_office?.address&&v.holding_status==='active'&&v.stamp.mail?.status==='accepted'&&!!v.stamp.stamp_name&&canRequestStamp(v.stamp)
function save(v:StampLocation){
 const item=v.stamp
 const note=[v.venue_name,v.location_detail,v.access_note,holdingLabels[v.holding_status]].filter(Boolean).join(' · ')
 const body=fresh('note',{office:v.location_name,region:v.region,stamp_name:item.stamp_name,stamp_kind:item.stamp_kind,stamp_no:item.stamp_no||'',valid_from:item.valid_from||'',valid_until:item.valid_until||'',source_url:item.link?.url||'',note})
 const old=entries.value.find(e=>e.body.type==='note'&&e.body.office===body.office&&e.body.region===body.region&&e.body.stamp_name===body.stamp_name&&e.body.stamp_kind===body.stamp_kind&&e.body.stamp_no===body.stamp_no&&e.body.source_url===body.source_url)
 if(old)flash('已在收藏中，可修改进度或提醒')
 editEntry(old?.body||body,old)
}
function request(v:StampLocation){
 const target=v.mail_office
 if(!target||!allowed(v)||drawer.value||!can('manage_records'))return
 if(props.draft){emit('select',target);return}
 const item=v.stamp
 const name=fromAtlas(item.stamp_name,item.stamp_kind)+(item.stamp_no?'（戳号 '+item.stamp_no+'）':'')
 const d:Draft={region:target.region||v.region,keyword:item.stamp_name.slice(0,64),stamp_name:item.stamp_name,stamp_kind:item.stamp_kind,nearby:false,total_quantity:null,return_request:'',warnings:[],items:[{name:'明信片',quantity:1,participant:'本人',stamp_name:name}]}
 create(d,[target],false,target,[item])
}
</script>
<template>
<section v-if="places?.length" class="stamp-places" :aria-label="uiText('现场盖戳点')">
 <article v-for="(v,i) in shown" :key="[v.region,v.location_name,v.stamp.stamp_name,i].join('|')" class="stamp-place">
  <div class="place-title">
   <MapPin :size="16" aria-hidden="true"/>
   <strong data-i18n-skip>{{v.location_name}}</strong>
   <small class="place-tag">{{uiText(placeLabels[v.location_type])}}</small>
   <small v-if="v.venue_type&&v.venue_type!==v.location_type">{{uiText(placeLabels[v.venue_type])}}</small>
  </div>
  <div class="place-region" data-i18n-skip>{{[v.region,v.venue_name].filter(Boolean).join(' · ')}}</div>
  <span v-if="v.location_detail" data-i18n-skip>{{v.location_detail}}</span>
  <small v-if="v.access_note||v.stamp.mail?.hours" data-i18n-skip>{{[v.stamp.mail?.hours,v.access_note].filter(Boolean).join(' · ')}}</small>
  <div class="place-mark">
   <b v-if="v.stamp.stamp_name" data-i18n-skip>{{[v.stamp.stamp_name,v.stamp.stamp_kind,v.stamp.stamp_no].filter(Boolean).join(' · ')}}</b>
   <span v-if="!v.stamp.stamp_name">{{uiText('已收录地点，具体邮戳尚未证实')}}</span>
   <span v-else>{{uiText(holdingLabels[v.holding_status])}}</span>
  </div>
  <small v-if="v.stamp.valid_from||v.stamp.valid_until||v.stamp.period_review">{{stampTime(v.stamp)}}</small>
  <div class="receiving-office" v-if="allowed(v)&&v.mail_office">
   <b>{{uiText('指定函寄邮局')}} · {{v.mail_office.institution_name}}</b>
   <small data-i18n-skip>{{v.mail_office.postal_code}}　{{v.mail_office.address}}</small>
   <n-button v-if="can('manage_records')" size="small" type="primary" secondary @click="request(v)">{{uiText('使用指定邮局')}}</n-button>
  </div>
  <small v-else>{{uiText(policyLabels[v.stamp.mail?.status||'unknown'])}} · {{uiText('现场位置不作收件地址')}}</small>
  <div class="place-links">
   <a v-if="safe(v.stamp.link?.url)" :href="v.stamp.link?.url" :title="v.stamp.link?.title" target="_blank" rel="noopener noreferrer nofollow">{{uiText('查看原文')}} <ExternalLink :size="13"/></a>
   <button v-if="eligible&&can('manage_records')" type="button" @click="save(v)"><BookmarkPlus :size="14"/>{{uiText('收藏地点')}}</button>
  </div>
 </article>
 <button v-if="places.length>4" class="linky" type="button" @click="expanded=!expanded">{{expanded?uiText('收起'):uiText('展开全部')}} · {{places.length}}</button>
</section>
</template>
<style scoped>
.stamp-places{display:grid;gap:10px;min-width:0;overflow-wrap:anywhere}
.stamp-place{display:grid;gap:5px;min-width:0;padding:14px 16px;border-radius:12px;background:var(--paper);border:1px solid var(--line);font-size:13px;color:var(--sub);line-height:1.58}
.place-title,.place-mark,.place-links{display:flex;align-items:center;gap:5px 9px;flex-wrap:wrap;min-width:0}
.place-title strong{min-width:0;color:var(--ink);font-size:15px;font-weight:600}
.place-title svg{flex-shrink:0;color:var(--blue)}
.place-tag{padding:2px 7px;border-radius:6px;background:var(--tint);color:var(--blue);font-size:12px}
.place-region{color:var(--muted)}
.place-mark{border-top:1px solid var(--line);margin-top:5px;padding-top:9px}
.place-mark b,.receiving-office b{color:var(--ink);font-weight:550}
.receiving-office{display:grid;justify-items:start;gap:4px}
.place-links{gap:6px 16px;margin-top:3px}
.place-links a,.place-links button{display:inline-flex;align-items:center;gap:5px;text-decoration:none;color:var(--blue);font-size:13px;min-height:30px}
.place-links a:hover,.place-links button:hover{text-decoration:underline}
@media(max-width:480px){.stamp-place{padding:12px}.place-links button,.place-links a{min-height:34px}}
</style>
