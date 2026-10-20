(() => {
  const api=PostmarkUI.api;
  const guest=location.pathname==='/stamp-map';
  const readAtlas=(q,options={})=>api('stamp-atlas?'+q+(guest?'&public=1':''),guest?{...options,publicRequest:true,credentials:'omit'}:options);
  const reasons={imprint:'戳图不清晰或不完整',inscription:'戳名、戳号或戳文需要核对',office:'网点或位置需要核对',classification:'邮戳类别或戳具需要核对',duplicate:'已有相同邮戳',other:'其他原因'};
  const decisions={validated:'系统校验通过',approve:'审核通过',reject:'退回投稿',revoke:'撤下共享'};
  const categories=[
    ['office_kind','网点类型',['邮政支局','邮政所','邮政代办所','主题邮局','临时邮局','集邮门市部','其他']],
    ['stamp_kind','邮戳类别',['普通日戳','风景日戳','纪念邮戳','主题邮局日戳','临时日戳','其他']],
    ['device','戳具类型',['回墨','储墨','光敏','钢戳','胶戳','机盖','其他']]
  ];
  // Translate only the built-in vocabulary. Free text is part of the philatelic record.
  function mapCategory(value,options,t,decode=false,multiple=false){
    const convert=part=>{
      const key=options.find(item=>decode ? t(item)===part.trim() : item===part.trim());
      return key ? part.replace(part.trim(),()=>decode?key:t(key)) : part;
    };
    return multiple ? value.split(/([、,，/])/).map(convert).join('') : convert(value);
  }
  const CategoryInput={
    mixins:[PostmarkLocale],props:['modelValue','kind','options','placeholder'],
    emits:['update:modelValue'],computed:{
      display:{
        get(){return mapCategory(this.modelValue||'',this.options,this.t,false,this.kind==='device');},
        set(value){this.$emit('update:modelValue',mapCategory(value,this.options,this.t,true,this.kind==='device'));}
      }
    },template:`<input v-model="display" :list="'options-'+kind" :placeholder="placeholder" maxlength="60">`
  };
  const AtlasLanguage={
    mixins:[PostmarkLocale],
    methods:{change(event){QslI18n.setLanguage(event.target.value);}},
    template:`<select :aria-label="t('界面语言')" :value="viewLanguage" @change="change"><option value="zh">中文</option><option value="en">English</option><option value="ja">日本語</option><option value="fr">Français</option><option value="ru">Русский</option></select>`
  };
  const filters=()=>({scope:'',country:'',province:'',city:'',district:'',office_kind:'',stamp_kind:'',device:'',query:''});
  function readRoute(areas){
    const q=new URLSearchParams(location.search),filter=filters();
    for(const key of Object.keys(filter)){
      const max=key==='query'?160:key==='country'?100:60;
      filter[key]=Array.from((q.get(key)||'').trim()).slice(0,max).join('');
    }
    if(!['domestic','international'].includes(filter.scope))filter.scope='';
    if(filter.scope!=='international')filter.country='';
    if(filter.scope==='international'||!Object.hasOwn(areas,filter.province))filter.province='';
    const cities=areas[filter.province]?.cities||{};
    if(!Object.hasOwn(cities,filter.city))filter.city='';
    if(!Object.hasOwn(cities[filter.city]?.districts||{},filter.district))filter.district='';
    const view=!guest && ['mine','review'].includes(q.get('view'))?q.get('view'):'shared';
    const page=Number(q.get('page'));
    return {filter,view,page:Number.isInteger(page)&&page>=1&&page<=1000000?page:1};
  }
  function routePath(path,filter,view,page){
    const q=new URLSearchParams();
    for(const [key,value] of Object.entries(filter))if(value)q.set(key,value);
    if(view!=='shared')q.set('view',view);
    if(page>1)q.set('page',String(page));
    return path+(q.size?'?'+q:'');
  }
  const blank=()=>({scope:'domestic',country:'',province:'',city:'',district:'',office_name:'',office_kind:'',address:'',postal_code:'',stamp_name:'',stamp_no:'',stamp_kind:'',device:'',upper_ring:'',lower_ring:'',longitude:'',latitude:''});
  const fieldNames={scope:'范围',country:'国家／地区',province:'省份',city:'城市',district:'区县',office_kind:'网点类型',office_name:'邮局／机构',address:'地址',postal_code:'邮编',stamp_name:'戳名',stamp_no:'戳号／标号',stamp_kind:'邮戳类别',device:'戳具类型',upper_ring:'上环戳文',lower_ring:'下环戳文',id:'编号',query:'关键词'};
  const AreaFields={mixins:[PostmarkLocale],props:['model','areas'],emits:['change'],methods:{
    pick(key,value){this.model[key]=value;if(key==='province')this.model.city='';if(key!=='district')this.model.district='';this.$emit('change');}
  },template:`<label>{{t('省份')}}<select :value="model.province" @change="pick('province',$event.target.value)"><option value="">{{t('全部／未指定')}}</option><option v-for="(v,id) in areas" :value="id">{{v.name}}</option></select></label>
  <label>{{t('城市')}}<select :disabled="!model.province" :value="model.city" @change="pick('city',$event.target.value)"><option value="">{{t('全部／未指定')}}</option><option v-for="(v,id) in areas[model.province]?.cities" :value="id">{{v.name}}</option></select></label>
  <label>{{t('区县')}}<select :disabled="!model.city" :value="model.district" @change="pick('district',$event.target.value)"><option value="">{{t('全部／未指定')}}</option><option v-for="(v,id) in areas[model.province]?.cities[model.city]?.districts" :value="id">{{[v].flat()[0]}}</option></select></label>`};
  const AssetView={mixins:[PostmarkLocale],props:['path','label'],emits:['open'],data:()=>({url:'',error:'',request:null}),watch:{path:{immediate:true,handler:'read'}},beforeUnmount(){this.clear();},methods:{
    clear(){this.request?.abort();if(this.url)URL.revokeObjectURL(this.url);this.url='';},
    async read(){this.clear();this.error='';const req=this.request=new AbortController();try{
      const response=await fetch('/api/stamp-atlas?'+this.path,{credentials:guest?'omit':'same-origin',headers:guest?{}:{'X-Admin-Token':PostmarkSession.token()},cache:'no-store',signal:req.signal});
      if(!response.ok)throw Error((await response.json()).error||'图片未载入');
      const blob=await response.blob();if(!req.signal.aborted)this.url=URL.createObjectURL(blob);
    }catch(e){if(!req.signal.aborted)this.error=e.message;}}
  },template:`<div class="atlas-asset"><button v-if="url && path.includes('image=thumb')" class="atlas-thumb" @click="$emit('open')" :aria-label="t('查看戳图：{0}',[label])"><img :src="url" :alt="label"></button><img v-else-if="url" :src="url" :alt="label"><small v-else-if="error">{{t(error)}} <button @click="read">{{t('重试')}}</button></small></div>`};
  Vue.createApp({mixins:[PostmarkLocale],components:{AreaFields,AssetView,CategoryInput,AtlasLanguage,PageCover:PostmarkPageCover},
    data:()=>({guest,reasons,decisions,decision:null,reasonCode:'',decisionError:'',historyFor:null,events:[],historyError:'',historyMore:false,historyRequest:null,guestOpen:false,categories,areas:{},filter:filters(),view:'shared',typing:false,ready:false,copyResult:'',manualLink:'',
      states:{private:'仅自己可见',pending:'待审核',approved:'已共享',rejected:'已退回'},rows:[],page:1,more:false,editable:false,removable:false,gallery:false,admin:false,loading:false,error:'',feedback:'',
      form:null,busy:false,file:null,editError:'',choices:[],lookupNote:'',picture:null,locationCard:null,showMap:true,mapPath:'',request:null,lookupRequest:null,timer:null}),
    computed:{views(){const v=[['shared','共享邮戳'],['mine','我的邮戳']];if(guest)return [v[0]];if(this.admin)v.push(['review','投稿审核']);return v;},mapped(){return this.rows.some(r=>r.longitude!=null);},
      hasFilters(){return Object.values(this.filter).some(Boolean);},
      shareLink(){return location.origin+routePath(this.guestOpen?'/stamp-map':'/stamp-atlas',this.filter,'shared',this.page);}
    },
    watch:{picture(r){if(r)this.$nextTick(()=>this.$refs.viewer.showModal());}},
    methods:{
      message(text){
        const prefix='字段内容无效或过长：';
        if(text.startsWith(prefix)){
          const field=text.slice(prefix.length);
          return this.t('“{0}”无效或过长。',[this.t(fieldNames[field]||field)]);
        }
        return this.t(text);
      },
      classification(r){return categories.map(([key,,options])=>mapCategory(r[key]||'',options,this.t,false,key==='device')).filter(Boolean).join(' · ');},
      showLocation(r){this.locationCard=r;this.showMap=true;this.$nextTick(()=>this.$refs.location?.scrollIntoView({block:'nearest'}));},
      place(r){if(r.scope==='international')return r.country||this.t('中国大陆以外');const p=this.areas[r.province],c=p?.cities[r.city];return [...new Set([p?.name,c?.name,[c?.districts[r.district]].flat()[0]].filter(Boolean))].join(' / ')||this.t('中国大陆');},
      embed(r){return 'https://www.amap.com/ssr/embed/place?'+new URLSearchParams({lng:r.longitude,lat:r.latitude,name:r.office_name||r.stamp_name,zoom:16,platform:'pc'});},
      amap(r){return 'https://uri.amap.com/marker?'+new URLSearchParams({position:r.longitude+','+r.latitude,name:r.office_name||r.stamp_name,coordinate:'gaode'});},
      resetRegion(r){r.province=r.city=r.district=r.country='';},
      syncRoute(page,replace){
        const path=routePath(location.pathname,this.filter,this.view,page);
        this.manualLink=this.copyResult='';this.page=page;
        if(path!==location.pathname+location.search+location.hash){
          if(replace)window.history.replaceState(null,'',path);
          else window.history.pushState(null,'',path);
        }
      },
      async restoreRoute(){
        const state=readRoute(this.areas);
        this.filter=state.filter;this.view=state.view;this.feedback='';this.typing=false;
        this.syncRoute(state.page,true);
        await this.load(state.page);
      },
      async initialize(){
        this.loading=true;this.error='';
        try {
          this.areas=await readAtlas('areas=1');
          const office=new URLSearchParams(location.search).get('office');
          this.ready=true;
          window.addEventListener('popstate',this.restoreRoute);
          await this.restoreRoute();
          if(office && this.editable){
            const row=await api('workdesk?'+new URLSearchParams({view:'office',id:office}));
            if(row && !this.form){this.edit();this.choose({...row,region:row.address});}
          }
        }catch(error){this.loading=false;this.error=error.message;}
      },
      search(event){
        if(event?.isComposing)return;
        this.syncRoute(1,this.typing);this.typing=true;
        clearTimeout(this.timer);this.request?.abort();this.loading=true;
        this.rows=[];this.more=false;this.locationCard=null;this.error='';
        this.timer=setTimeout(()=>this.load(1),220);
      },
      navigate(page){this.typing=false;this.syncRoute(page,false);return this.load(page);},
      clearFilters(){this.filter=filters();this.navigate(1);},
      switchView(v){this.view=v;this.feedback='';this.navigate(1);},
      async copyLink(){
        const url=this.shareLink;
        try{await navigator.clipboard.writeText(url);if(this.view==='shared'&&url===this.shareLink)this.copyResult='已复制筛选链接。';}
        catch{
          if(this.view!=='shared'||url!==this.shareLink)return;
          this.manualLink=url;await this.$nextTick();this.$refs.shareField?.select();
        }
      },
      assetPath(r,size){return new URLSearchParams({view:this.view,id:r.id,image:size,revision:r.revision,...(guest?{public:'1'}:{})}).toString();},
      async load(page){
        clearTimeout(this.timer);this.request?.abort();const req=this.request=new AbortController();
        this.loading=true;this.rows=[];this.more=false;this.error='';this.locationCard=null;
        const q=new URLSearchParams({...this.filter,view:this.view,page});
        try{const d=await readAtlas(q,{signal:req.signal});if(req.signal.aborted)return;
          Object.assign(this,{admin:d.admin,guestOpen:d.guest_open,editable:d.editable,removable:d.removable,gallery:d.gallery,rows:d.rows,page,more:d.more,mapPath:q+'&map=1'+(guest?'&public=1':'')});
          if(!d.rows.length && page>1){this.syncRoute(1,true);return this.load(1);}
        }catch(e){if(!req.signal.aborted)this.error=e.message;}finally{if(!req.signal.aborted)this.loading=false;}
      },
      edit(r){this.form=r?.visibility==='rejected'?{...blank(),id:r.id,revision:r.revision,resubmit:true}:r?{...r}:blank();this.file=null;this.editError='';this.clearLookup();this.$nextTick(()=>this.$refs.editor.showModal());},
      cancelEditor(e){if(this.busy)e.preventDefault();else this.clearLookup();},
      close(){this.clearLookup();this.$refs.editor.close();this.form=null;this.file=null;},
      changeScope(){this.resetRegion(this.form);this.form.longitude=this.form.latitude='';this.clearLookup();},
      clearLookup(){this.lookupRequest?.abort();this.choices=[];this.lookupNote='';},
      async lookup(kind){this.clearLookup();const f=this.form,req=this.lookupRequest=new AbortController(),scope=f.district?'d:'+f.city+':'+f.district:f.city?'c:'+f.city:f.province||'all';
        if(kind==='map'&&!f.office_name){this.lookupNote='请先填写邮局名称。';return;}
        const payload=kind==='map'?{keyword:f.office_name,city:this.areas[f.province]?.cities[f.city]?.name||''}:{action:'spb-search',scope,query:f.office_name,page:1};
        this.lookupNote='正在查询…';try{const d=await api('post-offices',{method:'POST',body:JSON.stringify(payload),signal:req.signal});if(req.signal.aborted)return;
          this.choices=Array.isArray(d)?d:d.rows;this.lookupNote=this.choices.length?'请选择相符网点，可继续手动修改。':'没有匹配网点，可手动填写。';
        }catch(e){if(!req.signal.aborted)this.lookupNote=e.message;}
      },
      choose(r){const f=this.form,parts=(r.location||'').split(',');f.office_name=r.name;f.address=r.address||'';f.postal_code=r.postal_code||'';
        f.longitude=parts[0]||'';f.latitude=parts[1]||'';
        const text=r.region||r.address||'';
        const prov=Object.entries(this.areas).find(([,a])=>text.startsWith(a.name));
        if(prov){f.province=prov[0];const city=Object.entries(prov[1].cities).find(([,a])=>text.includes(a.name));f.city=city?.[0]||'';
          f.district=Object.entries(city?.[1]?.districts||{}).find(([,names])=>[names].flat().some(n=>text.includes(n)))?.[0]||'';}
        if(/支局$/.test(r.name))f.office_kind='邮政支局';else if(/邮政所$/.test(r.name))f.office_kind='邮政所';this.clearLookup();
      },
      async save(){if(this.busy)return;if(this.file?.size>8*1024*1024){this.editError='图片最多 8 MB。';return;}
        this.busy=true;this.editError='';const body=new FormData();for(const k of Object.keys(blank()))body.append(k,this.form[k]??'');
        if(this.form.resubmit)body.append('action','resubmit');
        if(this.form.id){body.append('id',this.form.id);body.append('revision',this.form.revision);}
        if(this.file)body.append('photo',this.file);
        try{await api('stamp-atlas',{method:'POST',body});this.close();this.filter=filters();this.view='mine';this.feedback='已提交审核。通过后可查看戳图和资料。';await this.navigate(1);}
        catch(e){this.editError=e.message;}finally{this.busy=false;}
      },
      async togglePublic(){if(this.busy||!confirm(this.t(this.guestOpen?'关闭访客地图？':'允许未登录访客查看所有已审核通过的戳图和网点资料？')))return;
        this.busy=true;try{await api('stamp-atlas',{method:'POST',body:JSON.stringify({action:'policy',guest_open:!this.guestOpen})});await this.load(1);}
        catch(e){this.feedback=e.message;}finally{this.busy=false;}
      },
      review(action,row){
        this.reasonCode='';this.decisionError='';this.decision={action,row};this.$refs.decision.showModal();
      },
      async submitDecision(){
        if(this.busy||!this.decision||!this.reasonCode)return;
        const {action,row}=this.decision;this.busy=true;this.decisionError='';
        try{
          await api('stamp-atlas',{method:'POST',body:JSON.stringify({action,id:row.id,revision:row.revision,reason_code:this.reasonCode})});
          this.$refs.decision.close();this.feedback=action==='reject'?'已退回投稿。':'已撤下共享。';await this.load(this.page);
        }catch(e){this.decisionError=e.message;}finally{this.busy=false;}
      },
      async history(row,more=false){
        this.historyRequest?.abort();const req=this.historyRequest=new AbortController();this.historyError='';
        if(!more){this.events=[];this.historyMore=false;this.historyFor=row;this.$refs.history.showModal();}
        try{
          const q=new URLSearchParams({history:'1'});if(row)q.set('id',row.id);
          if(more)q.set('before',this.events[this.events.length-1].id);
          const d=await readAtlas(q,{signal:req.signal});
          if(!req.signal.aborted){this.events.push(...d.events);this.historyMore=d.more;}
        }catch(e){if(!req.signal.aborted)this.historyError=e.message;}
        finally{if(!req.signal.aborted)this.historyRequest=null;}
      },
      closeHistory(){this.historyRequest?.abort();this.historyRequest=null;this.historyFor=null;},
      async action(action,r){if(this.busy||!confirm(this.t(({delete:'删除这枚邮戳及其共享副本？',approve:'确认共享此投稿？'})[action])))return;
        this.busy=true;try{await api('stamp-atlas',{method:'POST',body:JSON.stringify({action,id:r.id,revision:r.revision})});this.feedback='操作已保存。';await this.load(this.page);}
        catch(e){this.feedback=e.message;}finally{this.busy=false;}
      }
    },
    mounted(){this.initialize();},
    beforeUnmount(){window.removeEventListener('popstate',this.restoreRoute);clearTimeout(this.timer);this.request?.abort();this.historyRequest?.abort();this.clearLookup();}
  }).mount('#atlas');
})();
