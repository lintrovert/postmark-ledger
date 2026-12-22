<script setup lang="ts">
import {ref,watch} from 'vue'
import {NButton,NInput,NImage,NImageGroup,NPopconfirm} from 'naive-ui'
import {ImagePlus,Images,Trash2} from '@lucide/vue'
import {api,preview,can,flash} from './core'
const props=defineProps<{letter?:number}>()
const photos=ref<any[]>([]),busy=ref(false),keyword=ref(''),page=ref(1),more=ref(false)
async function load(){
 if(preview)return
 busy.value=true
 try{
   const data=await api('letter-images?'+(props.letter?'letter_id='+props.letter:new URLSearchParams({gallery:'1',q:keyword.value,page:String(page.value)})))
   photos.value=data.rows||data;more.value=!!data.has_more
 }catch(e){flash((e as Error).message)}finally{busy.value=false}
}
watch(()=>props.letter,load,{immediate:true})
async function upload(e:Event){
 const el=e.target as HTMLInputElement
 const file=el.files?.[0];el.value=''
 if(!file || !props.letter || preview)return
 if(file.size>8*1024**2){flash('图片不能超过 8 MB');return}
 busy.value=true
 try{const data=new FormData();data.set('image',file);await api('letter-images?letter_id='+props.letter,data);await load()}catch(e){flash((e as Error).message)}finally{busy.value=false}
}
async function remove(id:number){try {await api('letter-images?id='+id,null,'DELETE');await load()}catch(e){flash((e as Error).message)}}
</script>
<template>
<section :class="['photos',{'panel':!letter}]">
 <div class="row">
   <h3 v-if="letter">回收图片 · {{photos.length}} / 6</h3>
   <form v-else @submit.prevent="page=1;load()" class="row"><n-input v-model:value="keyword" placeholder="查找网点、编号、戳名" clearable/><n-button attr-type="submit" :loading="busy">查找</n-button></form>
   <span class="spacer"/>
   <label class="upload" v-if="letter&&can('manage_records')&&!preview&&photos.length<6"><ImagePlus/>添加图片<input type="file" :disabled="busy" accept="image/jpeg,image/png" @change="upload"/></label>
 </div>
 <n-image-group><div class="tiles">
   <div v-for="photo in photos" :key="photo.id"><n-image width="100%" height="140" object-fit="cover" :src="'/api/letter-images?size=thumb&id='+photo.id" :preview-src="'/api/letter-images?id='+photo.id"/>
     <div class="row"><small>{{photo.institution_name}}</small><span class="spacer"/><n-popconfirm v-if="can('remove_records')" @positive-click="remove(photo.id)"><template #trigger><button class="square" aria-label="删除图片"><Trash2/></button></template>删除这张图片？</n-popconfirm></div>
   </div>
 </div></n-image-group>
 <div v-if="!photos.length&&!busy&&!letter" class="empty"><Images/><p>暂无回收图片</p><small>打开已回收的信件即可添加图片</small></div>
 <div v-if="more||page>1" class="pager"><n-button :disabled="page===1" @click="page--;load()">上一页</n-button>{{page}}<n-button :disabled="!more" @click="page++;load()">下一页</n-button></div>
</section>
</template>
<style scoped>.photos.panel{padding:20px}.upload{display:flex;align-items:center;color:var(--blue);cursor:pointer}.upload input{display:none}.tiles{display:grid;gap:14px;grid-template-columns:repeat(auto-fill,minmax(min(175px,100%),1fr));margin-top:12px}.tiles :deep(img){border-radius:8px}</style>
