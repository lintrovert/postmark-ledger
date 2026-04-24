window.PostmarkOfficeLookup = {
  props:['name'],
  emits:['choose'],
  data:()=>({city:'',rows:[],preview:null,message:'',loading:false,controller:null}),
  computed:{
    embed(){
      if (!this.preview) return '';
      const [lng,lat]=this.preview.location.split(',');
      return 'https://www.amap.com/ssr/embed/place?'+new URLSearchParams({lng,lat,name:this.preview.name,zoom:'16',platform:'pc'});
    },
    marker(){
      return this.preview?'https://uri.amap.com/marker?'+new URLSearchParams({position:this.preview.location,name:this.preview.name,coordinate:'gaode',callnative:'0'}):'';
    }
  },
  watch:{name(){this.clear();},city(){this.clear();}},
  methods:{
    clear(){this.controller?.abort(); this.rows=[]; this.preview=null; this.message=''; this.loading=false;},
    async search(){
      this.clear();
      const keyword=(this.name || '').trim();
      if (!keyword || keyword.length>80){this.message='请在邮局名称栏填写 1 至 80 个字符。'; return;}
      const active=this.controller=new AbortController();
      this.loading=true;
      try {
        const rows=await PostmarkUI.api('post-offices',{method:'POST',body:JSON.stringify({keyword,city:this.city.trim()}),signal:active.signal});
        if (active.signal.aborted) return;
        this.rows=rows;
        this.message=rows.length?'找到 '+rows.length+' 个候选。请核对地址后选择，也可继续手填。':'未找到网点，可缩小城市范围、修改关键词或手动填写。';
      } catch(error){if (!active.signal.aborted) this.message=error.message;}
      finally {if (!active.signal.aborted) this.loading=false;}
    },
    async choose(row){
      this.$emit('choose',row);
      await this.$nextTick();
      this.rows=[]; this.preview=null;
      this.message='已填入网点资料，可继续修改。'+(!row.address?'该网点未提供街道地址，请核对收件地址。':'')+
        (!row.postal_code?'高德未提供邮编，请核对或手动填写。':'');
    }
  },
  mounted(){this.$el.closest('dialog')?.addEventListener('close',this.clear);},
  beforeUnmount(){this.controller?.abort(); this.$el.closest('dialog')?.removeEventListener('close',this.clear);},
  template:`<section class="office-lookup pm-wide" aria-label="高德邮局查询">
    <div class="pm-toolbar"><label class="pm-search">限定城市（选填）<input id="officeCity" type="search" maxlength="50" v-model="city" @input.stop @keydown.enter.prevent="search" placeholder="例如：北京"></label>
      <button type="button" id="officeSearch" @click="search" :disabled="loading">{{loading ? '正在查询…' : '高德查位置与邮编'}}</button></div>
    <p id="officeFeedback" role="status">{{message}}</p>
    <ul v-if="rows.length" class="office-candidates"><li v-for="(row,index) in rows" :key="row.id || index">
      <strong>{{row.name}}</strong><span>{{row.address || row.region || '未提供街道地址'}}</span><small>邮编：{{row.postal_code || '未提供'}}</small>
      <div class="pm-toolbar"><button v-if="row.location" type="button" @click="preview=row">查看地图</button>
      <button type="button" @click="choose(row)">填入此网点</button></div></li></ul>
    <div v-if="preview" class="office-map"><strong>{{preview.name}}</strong><iframe :src="embed" :title="preview.name+'的位置'" referrerpolicy="no-referrer"></iframe>
      <div class="pm-toolbar"><a :href="marker" target="_blank" rel="noopener noreferrer">在高德地图打开</a><button type="button" @click="preview=null">收起地图</button></div></div>
  </section>`
};
