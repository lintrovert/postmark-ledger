window.PostmarkCarriers={'china-post':'中国邮政（自动识别平信或挂号件）',sf:'顺丰速运',yto:'圆通速递',zto:'中通快递',ups:'UPS',fedex:'FedEx'};
window.PostmarkTracking = {
  mixins:[window.PostmarkLocale],
  props: {letterId:Number, owner:String, participant:Boolean, batchNo:String, leg:{type:String,default:'outbound'}},
  data:()=>({snapshot:null, message:'', busy:false, expanded:false, request:0}),
  computed:{
    buttonLabel(){const names={outbound:['查看寄出物流','收起寄出物流'],return:['查看回邮物流','收起回邮物流'],batch:['查看批次物流','收起批次物流']};return this.t(names[this.leg][Number(this.expanded)]);}
  },
  methods:{
    failure(code){return this.t(({credentials:'接口认证失败，请检查凭据或授权',quota:'接口额度不足',number:'请核对承运商与单号',rate:'查询过于频繁',no_trace:'承运商暂无轨迹',network:'无法连接物流服务',provider:'物流服务未能返回结果'})[code]||'物流服务未能返回结果');},
    async read(refresh=false) {
      const seq=++this.request;
      this.busy=true; this.message='';
      const params=new URLSearchParams({leg:this.leg});
      if(this.batchNo)params.set('batch_no',this.batchNo);else params.set('id',this.letterId);
      if (this.owner) params.set('owner',this.owner);
      if (this.participant) params.set('participant','1');
      try {
        const snapshot=await PostmarkUI.api('letter-tracking?'+params,refresh?{method:'POST',body:'{}'}:{});
        if (seq===this.request) this.snapshot=snapshot;
      } catch (e) {
        if (seq===this.request && refresh) {
          try {const data=await PostmarkUI.api('letter-tracking?'+params);if(seq===this.request)this.snapshot=data;} catch {}
        }
        if (seq===this.request) this.message=e.message;
      }
      finally { if (seq===this.request) this.busy=false; }
    },
    toggle() { this.expanded=!this.expanded; if (this.expanded) this.read(); },
    localTime(value) {return new Date(value).toLocaleString(this.viewLanguage);}
  },
  template:`<section class="pm-wide editor-group tracking-panel">
    <button class="text-button" type="button" :aria-expanded="expanded" @click="toggle">{{buttonLabel}}</button>
    <div v-if="expanded" class="tracking-body" :aria-busy="busy">
      <template v-if="snapshot"><strong>{{t(snapshot.carrier)}} · {{t(snapshot.service)}}</strong>
        <span v-if="snapshot.number">{{snapshot.number}}</span>
        <p v-if="snapshot.reason">{{t(snapshot.reason)}}</p>
        <template v-if="snapshot.service!=='平信'"><p>{{snapshot.updated_at?t('本站缓存 · 更新于 {0}。物流轨迹非实时更新。',[localTime(snapshot.updated_at)]):t('尚无更新时间。物流轨迹非实时更新。')}}</p>
        <strong v-if="snapshot.result">{{t(snapshot.result.status)}}</strong>
        <ol v-if="snapshot.result?.events.length"><li v-for="(event,i) in snapshot.result.events" :key="i"><time>{{event.time}}</time> {{event.description}} <small v-if="event.location">{{event.location}}</small></li></ol>
        <p v-if="snapshot.last_error" role="status">{{t('最近查询失败')}} · {{failure(snapshot.last_error)}}</p>
        <small v-if="snapshot.refresh_after">{{t('下次可手动刷新')}} · {{localTime(snapshot.refresh_after)}}</small>
        <small v-if="snapshot.auto_due">{{t('预计下次自动查询')}} · {{localTime(snapshot.auto_due)}}</small>
        <button v-if="snapshot.can_refresh" type="button" :disabled="busy" @click="read(true)">{{t('刷新物流')}}</button></template>
      </template>
      <p v-if="busy" role="status">{{t('正在查询…')}}</p><p v-if="message" role="alert">{{t(message)}}</p>
      <button v-if="message && !snapshot" type="button" :disabled="busy" @click="read()">{{t('重试')}}</button>
    </div></section>`
};
