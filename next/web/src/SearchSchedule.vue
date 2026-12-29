<script setup lang="ts">
import {ref} from 'vue'
import {NButton,NInput,NInputNumber,NSwitch,NCheckbox} from 'naive-ui'
import {uiFill,uiText} from './locale'
import {api,flash} from './core'
const settings=ref<any>(),password=ref(''),consent=ref(false),busy=ref(false),error=ref('')
async function run(save=false){
 if(busy.value)return
 const d=settings.value
 busy.value=true;error.value=''
 try{
  settings.value=await api('search-schedule',save?{...d.policy,current_password:password.value,consent:consent.value,revision:d.revision}:undefined,save?'PUT':'GET')
  if(save)flash('定期检索设置已保存')
 }catch(e){error.value=(e as Error).message}finally{busy.value=false;password.value='';consent.value=false}
}
</script>
<template>
<details class="schedule" @toggle="e=>{password='';if((e.target as HTMLDetailsElement).open)run()}">
 <summary>定期联网查戳</summary>
 <div class="stack" v-if="settings" :inert="busy">
  <div class="row">允许成员订阅定期检索<span class="spacer"/><n-switch v-model:value="settings.policy.enabled" aria-label="允许定期检索"/></div>
  <small>默认关闭。只有成员主动勾选的公开选题才使用百炼，按站点统一限制次数。已有的本站提醒不收费。</small>
  <template v-if="settings.policy.enabled">
   <div class="grid2">
    <label>每天开始时间（北京时间，整点）<n-input-number v-model:value="settings.policy.hour" :min="0" :max="23" :precision="0" :clearable="false"/></label>
    <label>间隔天数<n-input-number v-model:value="settings.policy.interval_days" :min="1" :max="30" :precision="0" :clearable="false"/></label>
    <label>全站每日上限<n-input-number v-model:value="settings.policy.daily_limit" :min="1" :max="100" :precision="0" :clearable="false"/></label>
   </div>
   <n-checkbox v-model:checked="consent">已知晓百炼费用并同意在限额内执行</n-checkbox>
  </template>
  <small>{{uiFill('今日已安排 {0} 次',settings.usage.used)}} {{settings.usage.last}} {{uiText(settings.usage.result||'')}} {{settings.demo?' · '+uiText('演示不实际联网'):''}}</small>
  <label>验证管理员密码<n-input type="password" v-model:value="password" :input-props="{autocomplete:'current-password'}"/></label>
  <div class="actions"><n-button type="primary" :disabled="!password||settings.policy.enabled&&!consent" @click="run(true)">保存定期检索</n-button><n-button @click="run()">刷新状态</n-button></div>
 </div>
 <p role="alert" class="danger" v-if="error">{{error}}</p>
</details>
</template>
<style scoped>.schedule{margin-top:18px;padding-top:16px;border-top:1px solid var(--line)}summary{font-weight:550;cursor:pointer}.stack{margin-top:16px}</style>
