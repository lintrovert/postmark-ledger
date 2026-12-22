<script setup lang="ts">
import { computed, useId } from 'vue'
import { stampFor, type StampInput } from './landmarks'
import { scenes, type Layer } from './stampArt'

const props=defineProps<{record:StampInput}>()
const design=computed(()=>stampFor(props.record))
const daily=computed(()=>design.value?.kind==='daily')
const uid=useId()
const clip='landmark-'+uid
const mask='stampsheet-'+uid
const combined=computed(()=>design.value?.kind==='combined')
const art=computed<Layer[]>(()=>design.value?.place.scene ? scenes[design.value.place.scene] : [])
const palette=computed(()=>{
  if (daily.value) return {sky:'#fff',far:'#e3e7ed',mid:'#8597a7',ink:'#334c62',light:'#fff',red:'#425b72',gold:'#a5b2be',water:'#f1f4f6'}
  if (['westlake','orchard','dam','islands','wuzhen','shaoxing','yangshuo','elephant'].includes(design.value?.place.scene||'')) {
    return {sky:'#fff8de',far:'#c0d9bd',mid:'#6fab98',ink:'#15575a',light:'#fffcea',red:'#ad583b',gold:'#ed9153',water:'#b1ded0'}
  }
  if (['bell','jinli','palace','pingyao','cave','crescent','kilns','anyi'].includes(design.value?.place.scene||'')) {
    return {sky:'#fff0ce',far:'#ebc7ab',mid:'#ca8362',ink:'#533645',light:'#fff4cf',red:'#aa4539',gold:'#f1ad54',water:'#d4d1b6'}
  }
  return {sky:'#eaf4fb',far:'#b3cedb',mid:'#6f9aa8',ink:'#1d4659',light:'#fff3d5',red:'#b84a36',gold:'#eea14d',water:'#b5dae1'}
})
</script>
<template>
  <svg v-if="design" class="stamp" viewBox="0 0 108 88" role="img" :aria-label="design.label+'示意图'"
     :data-place="design.place.code" :data-type="design.kind" :data-landmark="daily?undefined:design.place.name">
    <title>{{design.label}}（插图）</title>
    <defs>
      <clipPath :id="clip">
        <rect x="7" y="8" width="94" height="72"/>
      </clipPath>
      <mask v-if="!daily" :id="mask" maskUnits="userSpaceOnUse" x="0" y="0" width="108" height="88">
        <rect x="1" y="1" width="106" height="86" fill="white"/>
        <path d="M1 1H107V87H1Z" fill="none" stroke="black" stroke-linecap="round" stroke-width="5" stroke-dasharray=".1 8"/>
      </mask>
    </defs>
    <template v-if="daily">
      <g :stroke="palette.ink" :fill="palette.ink" text-anchor="middle" font-weight="650">
        <circle cx="54" cy="44" r="41" fill="#fff" stroke-width="3.5"/>
        <circle cx="54" cy="44" r="36" fill="none" stroke-width="1.8"/>
        <path d="M20 33H88M20 56H88" stroke-width="2.5"/>
        <text x="54" y="29" :font-size="Math.min(17,48/design.caption.length)" stroke="none">{{design.caption}}</text>
        <text x="55" y="51" font-size="17" letter-spacing="3" stroke="none">日戳</text>
        <path d="M42 64L46 68M66 64L62 68" stroke-width="2.6"/>
        <circle cx="54" cy="68" r="2.3"/>
      </g>
    </template>
    <g v-else :transform="combined?'translate(0 1) scale(.85)':undefined">
    <g :mask="'url(#'+mask+')'">
      <rect x="1" y="1" width="106" height="86" :fill="palette.sky" :stroke="palette.mid" stroke-width="3"/>
      <rect x="6" y="7" width="96" height="74" fill="none" :stroke="palette.ink" stroke-width="2"/>
    </g>
    <g :clip-path="'url(#'+clip+')'">
      <svg x="6" y="8" width="96" height="72" viewBox="0 0 96 72" preserveAspectRatio="none">
        <image v-if="design.place.picture" :href="design.place.picture" width="96" height="72" preserveAspectRatio="xMidYMid slice"/>
        <g v-else>
          <rect width="96" height="72" :fill="palette.sky"/>
          <path v-for="(layer,i) in art" :key="i" :d="layer.d" :fill="layer.stroke?'none':palette[layer.tone]"
            :stroke="layer.stroke?palette[layer.tone]:'none'" :stroke-width="layer.stroke" fill-rule="evenodd" stroke-linecap="round" stroke-linejoin="round"/>
        </g>
      </svg>
    </g>
    </g>
    <g v-if="combined" transform="translate(83 62) rotate(-12)" stroke="#29445b">
      <circle r="23" stroke="white" stroke-width="5" fill="white"/>
      <circle r="22" fill="white" stroke-width="3.6"/>
      <path d="M-18 -11H18M-18 11H18" stroke-width="2.6"/>
      <path d="M-6 -7H6V7H-6ZM-6 0H6" fill="none" stroke-width="2.8"/>
    </g>
  </svg>
</template>
<style scoped>
.stamp{display:block;width:var(--stamp-size,52px);max-width:100%;aspect-ratio:108/88;flex:none;overflow:visible}
</style>
