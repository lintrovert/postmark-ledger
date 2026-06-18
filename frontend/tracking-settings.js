window.PostmarkTrackingSettings = {
  mixins:[window.PostmarkLocale],
  data:()=>({form:null,message:'',failed:false,busy:false,key:'',customer:''}),
  mounted(){this.load();},
  methods:{
    async load() {
      try {this.form=await accountRequest({},false,'tracking-settings'); this.message='';}
      catch(e){this.failed=true;this.message=e.message;}
    },
    async save(){
      this.busy=true; this.failed=false; this.message='';
      try {this.form=await accountRequest({method:'PUT',body:JSON.stringify({...this.form,key:this.key,customer:this.customer})},false,'tracking-settings'); this.key=''; this.customer=''; this.message='物流设置已保存';}
      catch(e){this.failed=true;this.message=e.message;} finally{this.busy=false;}
    }
  },
  template:`<section class="account-settings-section"><h2>{{t('求戳信物流查询')}}</h2>
    <form v-if="form" class="form" @submit.prevent="save"><fieldset class="mail-fields" :disabled="busy">
      <label>{{t('查询接口')}}<select v-model="form.provider" @change="key='';customer=''"><option value="">{{t('关闭接口')}}</option><option value="17track">17TRACK</option><option value="51tracking">51Tracking</option><option value="kuaidi100">{{t('快递100')}}</option></select></label>
      <label v-if="form.provider">{{t('接口密钥')}}<input v-model.trim="key" type="password" autocomplete="new-password" maxlength="256" :placeholder="t('首次配置请填写，留空沿用此接口的凭据')"></label>
      <label v-if="form.provider==='kuaidi100'">{{t('客户编号 Customer')}}<input v-model.trim="customer" type="password" autocomplete="off" maxlength="256" :placeholder="t('首次配置请填写')"></label>
      <label>{{t('中国邮政平信前缀')}}<input v-model="form.plain_prefixes" maxlength="512"><small>{{t('用逗号分隔。仅匹配 13 位纯数字单号，无单号也按平信处理。')}}</small></label>
      <label class="tracking-toggle"><input type="checkbox" v-model="form.auto_enabled"> {{t('自动查询已寄出的可跟踪邮件')}}</label>
      <label>{{t('自动查询间隔（分钟）')}}<input type="number" required min="30" max="10080" v-model.number="form.interval_minutes"></label>
      <label class="tracking-toggle"><input type="checkbox" v-model="form.participant_refresh"> {{t('允许已验证的本信参与人手动刷新')}}</label>
      <div class="form-actions"><button class="primary-button">{{t('保存物流设置')}}</button><span v-if="message" role="status" class="inline-feedback" :data-error="failed">{{t(message)}}</span></div></fieldset></form>
    <p v-if="!form && message" class="inline-feedback" data-error="true" role="status">{{t(message)}}</p><button v-if="!form && message" @click="load">{{t('重新读取')}}</button></section>`
};
