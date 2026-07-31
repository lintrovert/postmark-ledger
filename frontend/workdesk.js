(() => {
  const api=PostmarkUI.api, params=new URLSearchParams(location.search);
  const empty=()=>({name:'',address:'',postal_code:'',recipient:'工作人员',notes:'',latitude:'',longitude:''});
  Vue.createApp({
    mixins:[PostmarkLocale],
    data:()=>({view:params.get('view')||'tasks',tabs:[['tasks','寄送待办'],['presets','常用邮局'],['history','邮局寄送记录'],['replacements','补寄关联']],
      kinds:[['late','逾期未回收'],['missing','缺件待核对'],['pack','已回收待装包'],['ship','已装包待寄出']],kind:'late',days:30,
      fields:[['name','邮局名称',160],['address','收件地址',2000],['postal_code','邮政编码',20],['recipient','收件称谓',128],['notes','寄送备注',1000],['longitude','经度',16],['latitude','纬度',16]],
      writable:false,original:'',replacement:'',office:empty(),rows:[],more:false,page:1,loading:false,busy:false,message:'',version:0}),
    computed:{title(){return this.tabs.find(t=>t[0]===this.view)?.[1]||'寄送待办';}},
    methods:{
      mapUrl(r){return 'https://uri.amap.com/marker?'+new URLSearchParams({position:r.longitude+','+r.latitude,name:r.name,coordinate:'gaode'});},
      clear(){this.office=empty();},
      async load(page,notice=''){
        const v=++this.version;this.loading=true;this.rows=[];this.more=false;this.message='';this.page=page;
        try{
          const q=new URLSearchParams({view:this.view,page,kind:this.kind,days:this.days});
          if(this.view==='history'){q.set('name',this.office.name);q.set('address',this.office.address);}
          const data=await api('workdesk?'+q);
          if(v!==this.version)return;
          if(page>1&&!data.rows.length)return this.load(page-1,notice);
          this.rows=data.rows;this.more=data.more;this.message=notice;
        }catch(e){if(v===this.version)this.message=e.message;}finally{if(v===this.version)this.loading=false;}
      },
      async change(path,body,after){
        if(this.busy)return;this.busy=true;
        try{await api(path,{method:'POST',body:JSON.stringify(body)});after?.();await this.load(this.page,'已保存');}
        catch(e){this.message=e.message;}finally{this.busy=false;}
      },
      save(){return this.change('workdesk',{...this.office,action:'favorite'},this.clear);},
      remove(r){if(confirm(this.t('取消这条收藏？')))return this.change('workdesk',{action:'unfavorite',id:r.id,revision:r.revision});},
      link(){return this.change('workdesk',{action:'link',original:this.original,replacement:this.replacement},()=>{this.original=this.replacement='';});},
    },
    async mounted(){
      try{
        const s=await api('site?session=1');this.writable=!s.read_only_demo&&s.permissions?.manage_records!==false;
        const preset=params.get('preset'),id=params.get('office');
        if(preset||id){const r=await api('workdesk?'+new URLSearchParams(preset?{view:'preset',id:preset}:{view:'office',id}));
          if(!r)throw Error('网点已变更，请重新选择');this.office={...empty(),...r};}
        await this.load(1);
      }catch(e){this.message=e.message;}
    }
  }).component('page-cover',PostmarkPageCover).mount('#workdesk');
})();
