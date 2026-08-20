window.PostmarkDownloadedAreas = {
  mixins:[PostmarkLocale],
  props: {scope: {type:String, default:'all'}, revision: {type:Number, default:0}},
  emits:['choose'],
  data:()=>({path:[], children:[], loading:false, error:'', request:null}),
  watch:{scope:'load', revision:'load'},
  mounted(){this.load();},
  beforeUnmount(){this.request?.abort();},
  methods:{
    async load(){
      this.request?.abort();
      const active=this.request=new AbortController();
      this.loading=true; this.error=''; this.children=[];
      try {
        const data=await PostmarkUI.api('office-directory?downloaded=1&scope='+encodeURIComponent(this.scope),{signal:active.signal});
        if(active.signal.aborted)return;
        this.path=data.path; this.children=data.children;
      } catch(error){if(!active.signal.aborted)this.error=error.message;}
      finally{if(!active.signal.aborted)this.loading=false;}
    }
  },
  template:`<section class="downloaded-browser" :aria-label="t('已收录地区')">
    <div class="area-heading"><strong>{{t('已收录地区')}}</strong>
      <nav :aria-label="t('区域路径')"><template v-for="(part,index) in path" :key="part.scope">
        <span v-if="index" aria-hidden="true">/</span>
        <button v-if="part.scope!==scope" type="button" @click="$emit('choose',part.scope)">{{part.scope==='all'?t('全国'):part.name}}</button>
        <b v-else aria-current="location">{{part.scope==='all'?t('全国'):part.name}}</b>
      </template></nav><slot></slot>
    </div>
    <p v-if="loading" role="status">{{t('正在读取区域…')}}</p>
    <p v-else-if="error" role="status">{{t(error)}} <button type="button" @click="load">{{t('重试')}}</button></p>
    <div v-else-if="children?.length" class="area-choices">
      <button type="button" v-for="child in children" :key="child.scope" @click="$emit('choose',child.scope)">
        {{child.name}} <span>{{child.count}}</span><i aria-hidden="true">›</i>
      </button>
    </div>
    <p v-else-if="scope==='all'">{{t('暂无已收录地区')}}</p>
  </section>`
};

window.PostmarkCatalogPager = {
  mixins:[PostmarkLocale],
  props:['page','total','busy'],
  emits:['turn'],
  template:`<nav v-if="total" class="catalog-pager" :aria-label="t('网点翻页')">
    <span>{{t('显示 {0}–{1} 条，共 {2} 条',[(page-1)*10+1,Math.min(page*10,total),total])}}</span>
    <div v-if="total>10"><button type="button" :aria-label="t('上一页')" :disabled="busy || page<=1" @click="$emit('turn',page-1)">‹</button>
      <b>{{page}} / {{Math.ceil(total/10)}}</b>
      <button type="button" :aria-label="t('下一页')" :disabled="busy || page*10>=total" @click="$emit('turn',page+1)">›</button></div>
  </nav>`
};
