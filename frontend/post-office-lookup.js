window.PostmarkOfficeBook = {
  props:{international:Boolean},
  emits:['choose'],
  data:()=>({open:false, source:'spb-search', query:'', page:1, rows:[], more:false, busy:false, error:'', controller:null, timer:null}),
  watch:{international(value){this.switchSource(value?'address-book':'spb-search');}},
  methods:{
    switchSource(source){
      this.source=source;
      if (this.open) this.load(1);
    },
    submitSearch(event){
      if (event.isComposing || event.keyCode===229) return;
      event.preventDefault();
      this.load(1);
    },
    cancel(){
      clearTimeout(this.timer);
      this.controller?.abort();
    },
    toggle(){
      this.open = !this.open;
      if (!this.open) { this.cancel(); return; }
      this.source = this.international ? 'address-book' : 'spb-search';
      this.query = '';
      this.load(1);
      this.$nextTick(()=>this.$refs.search?.focus());
    },
    search(event){
      if (event.isComposing) return;
      this.cancel();
      this.rows = [];
      this.page = 1;
      this.more = false;
      this.error = '';
      this.busy = true;
      this.timer = setTimeout(()=>this.load(1),200);
    },
    async load(page){
      this.cancel();
      const request = this.controller = new AbortController();
      this.page = page;
      this.rows = [];
      this.more = false;
      this.busy = true;
      this.error = '';
      try {
        if (this.source==='spb-search' && !this.query.trim()) return;
        const result = await PostmarkUI.api('post-offices', {method:'POST', signal:request.signal,
          body:JSON.stringify({action:this.source, query:this.query.trim(), page})});
        if (request.signal.aborted) return;
        this.rows = result.rows;
        this.more = result.has_more;
      } catch (error) {
        if (!request.signal.aborted) this.error = error.message;
      } finally {
        if (!request.signal.aborted) this.busy = false;
      }
    },
    choose(row){
      this.$emit('choose',row);
      this.open = false;
      this.$refs.trigger.focus();
    }
  },
  beforeUnmount(){this.cancel();},
  template:`<section class="office-book pm-wide" aria-label="邮局地址簿">
    <button type="button" ref="trigger" :aria-expanded="open" aria-controls="officeBookList" @click="toggle">{{open ? '收起邮局地址簿' : '从邮局地址簿选择'}}</button>
    <div v-if="open" id="officeBookList">
      <label v-if="!international">搜索范围<select :value="source" @change.stop="switchSource($event.target.value)">
        <option value="spb-search">全国网点</option><option value="address-book">用过的邮局</option></select></label>
      <label class="pm-search">{{source==='spb-search'?'关键词':'搜索用过的邮局'}}<input ref="search" type="search" v-model="query" maxlength="200" placeholder="邮局名称、地址或邮编" @input.stop="search" @keydown.enter.stop="submitSearch"></label>
      <p v-if="busy" role="status">正在读取地址簿…</p>
      <p v-else-if="error" role="status">{{error}} <button type="button" @click="load(page)">重试</button></p>
      <p v-else-if="source==='spb-search' && !query.trim()" role="status">可输入地区、路名、网点名称或邮编，例如「南昌上海路」或「330029」。</p>
      <p v-else-if="!rows.length" role="status">{{query.trim() || page > 1 ? '没有符合条件的邮局。' : '还没有用过的邮局。保存含收件地址的求戳信后，就能在这里选用。'}}</p>
      <ul v-else class="office-candidates"><li v-for="row in rows" :key="JSON.stringify([row.name,row.address])">
        <button type="button" class="office-book-choice" @click="choose(row)"><strong>{{row.name}}</strong><span>{{row.address}}</span><small>{{row.postal_code ? '邮编 '+row.postal_code : '邮编待填'}}</small></button>
      </li></ul>
      <nav v-if="!busy && (page > 1 || more)" class="pm-toolbar" aria-label="地址簿翻页">
        <button type="button" :disabled="page <= 1" @click="load(page-1)">上一页</button><span>第 {{page}} 页</span>
        <button type="button" :disabled="!more" @click="load(page+1)">下一页</button>
      </nav>
    </div></section>`
};

window.PostmarkOfficeLookup = {
  components:{DownloadedAreas:PostmarkDownloadedAreas,CatalogPager:PostmarkCatalogPager},
  props:['name'],
  emits:['choose'],
  data:()=>({city:'',rows:[],preview:null,message:'',loading:false,controller:null,
    catalog:null,catalogTerm:null,catalogQuery:'',catalogScope:'all',catalogPage:1,official:null,mapChoice:null,officialMessage:'',officialBusy:false,officialRequest:null,showOfficial:false}),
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
    clear(){
      this.controller?.abort(); this.rows=[]; this.preview=null; this.message=''; this.loading=false;
      this.officialRequest?.abort(); this.catalogTerm=null; this.catalogScope='all'; this.catalog=null; this.official=null; this.mapChoice=null;
      this.officialMessage=''; this.officialBusy=false; this.showOfficial=false;
    },
    chooseScope(scope){this.catalogScope=scope;this.officialSearch(1);},
    async officialSearch(page=1){
      this.officialRequest?.abort();
      const active=this.officialRequest=new AbortController();
      this.showOfficial=true;
      this.officialBusy=true;
      this.officialMessage='';
      if(this.catalogTerm===null)this.catalogTerm=[this.city,this.name].filter(Boolean).join(' ').trim();
      {
        if(page===1)this.catalogQuery=this.catalogTerm.trim();
        this.catalog=null;this.official=null;
      }
      const body={action:'spb-search',query:this.catalogQuery,scope:this.catalogScope,page};
      try {
        const result=await PostmarkUI.api('post-offices',{method:'POST',body:JSON.stringify(body),signal:active.signal});
        if (active.signal.aborted) return;
        this.catalog=result; this.catalogPage=page;
      } catch(error){if (!active.signal.aborted) this.officialMessage=error.message;}
      finally {if (!active.signal.aborted) this.officialBusy=false;}
    },
    async favorite(row){
      const [longitude,latitude]=String(row.location||'').split(',');
      try{
        await PostmarkUI.api('workdesk',{method:'POST',body:JSON.stringify({action:'favorite',name:row.name,address:row.address,postal_code:row.postal_code||'',recipient:'工作人员',longitude,latitude})});
        this.message=QslI18n.t('已收藏网点及坐标');
      }catch(error){this.message=QslI18n.t(error.message);}
    },
    useOfficial(){
      this.$emit('choose',{...this.official,postal_source:'spb'});
    },
    async search(){
      this.controller?.abort(); this.rows=[]; this.preview=null; this.message=''; this.mapChoice=null;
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
        (!row.postal_code?'未提供邮编，也未匹配到地区通用邮编，可手动填写。':'');
    }
  },
  mounted(){this.$el.closest('dialog')?.addEventListener('close',this.clear);},
  beforeUnmount(){this.controller?.abort(); this.officialRequest?.abort(); this.$el.closest('dialog')?.removeEventListener('close',this.clear);},
  template:`<section class="office-lookup pm-wide" aria-label="高德邮局查询">
    <div class="pm-toolbar"><label class="pm-search">限定城市（选填）<input id="officeCity" type="search" maxlength="50" v-model="city" @input.stop @keydown.enter.prevent="search" placeholder="例如：北京"></label>
      <button type="button" id="officeSearch" @click="search" :disabled="loading">{{loading ? '正在查询…' : '高德查位置与邮编'}}</button>
      <button type="button" @click="officialSearch(1)" :disabled="officialBusy">查邮局地址簿</button>
    </div>
    <p id="officeFeedback" role="status">{{message}}</p>
    <ul v-if="rows.length" class="office-candidates"><li v-for="(row,index) in rows" :key="row.id || index">
      <strong>{{row.name}}</strong><span>{{row.address || row.region || '未提供街道地址'}}</span><small>邮编：{{row.postal_code || '未提供'}}<template v-if="row.postal_area"> · {{row.postal_area}}通用邮编</template><template v-else-if="row.postal_source === 'office'"> · 网点邮编</template></small>
      <div class="pm-toolbar"><button v-if="row.location" type="button" @click="preview=row">查看地图</button>
      <button v-if="row.location && row.address" type="button" @click="favorite(row)">收藏网点及坐标</button>
      <button type="button" @click="mapChoice=row;showOfficial=true">加入对照</button>
      <button type="button" @click="choose(row)">填入此网点</button></div></li></ul>
    <div v-if="preview" class="office-map"><strong>{{preview.name}}</strong><iframe :src="embed" :title="preview.name+'的位置'" referrerpolicy="no-referrer"></iframe>
      <div class="pm-toolbar"><a :href="marker" target="_blank" rel="noopener noreferrer">在高德地图打开</a><button type="button" @click="preview=null">收起地图</button></div></div>
    <section v-if="showOfficial" class="spb-search" aria-label="邮局地址簿">
      <downloaded-areas :scope="catalogScope" @choose="chooseScope"></downloaded-areas>
      <div class="catalog-search"><label><span class="catalog-sr">筛选网点</span><input type="search" v-model="catalogTerm" @input.stop @keydown.enter.prevent="officialSearch(1)" placeholder="网点名称、街道或邮编"></label><button type="button" @click="officialSearch(1)">搜索</button></div>
      <p v-if="catalog" role="status">找到 {{catalog.matched}} 个网点 · {{'名录共 '+catalog.count+' 个网点'}}
        <span v-if="!catalog.rows.length">。可以换一个地名或邮编试试。</span></p>
      <ul v-if="catalog?.rows.length" class="spb-results"><li v-for="row in catalog.rows" :key="row.id">
        <button type="button" @click="official=row"><span class="office-entry"><strong>{{row.name}}</strong><span>{{row.address || row.region}}</span></span><span class="office-postal"><small>邮编</small> {{row.postal_code || '待补充'}}</span></button></li></ul>
      <catalog-pager v-if="catalog" :page="catalogPage" :total="catalog.matched" :busy="officialBusy" @turn="officialSearch"></catalog-pager>
      <p role="status">{{officialBusy ? '正在读取…' : officialMessage}}</p>
      <div v-if="official || mapChoice" class="spb-compare">
        <article v-if="official"><h4>{{official.edited ? '邮局地址簿 · 人工修订' : ('邮局地址簿')}}</h4><strong>{{official.name}}</strong><p>{{official.address || official.region}}</p><p>网点邮编：{{official.postal_code || '未提供'}}</p>
          <button type="button" @click="useOfficial">{{official.edited ? '采用修订资料' : ('采用网点资料')}}</button></article>
        <article v-if="mapChoice"><h4>高德地图</h4><strong>{{mapChoice.name}}</strong><p>{{mapChoice.address || mapChoice.region}}</p><p>{{mapChoice.postal_area ? mapChoice.postal_area+'通用邮编' : '网点邮编'}}：{{mapChoice.postal_code || '未提供'}}</p>
          <button type="button" @click="choose(mapChoice)">采用高德资料</button></article>
      </div>
    </section>
  </section>`
};
