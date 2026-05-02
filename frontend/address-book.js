(() => {
  const api=PostmarkUI.api;
  Vue.createApp({
    mixins:[PostmarkLocale],
    components:{DownloadedAreas:PostmarkDownloadedAreas,CatalogPager:PostmarkCatalogPager},
    data:()=>({demo:true,info:{},term:'',scope:'all',matched:0,coverageRevision:0,rows:[],page:1,more:false,count:0,draft:null,busy:false,loading:false,noticeArgs:[],noticeArea:'catalog',noticeError:false,noticeTimer:null,message:'',searchNote:'',searchTimer:null,searchController:null}),
    watch:{
      term(){
        this.cancelSearch();
        this.showSearchPending(1);
        this.searchTimer=setTimeout(()=>this.search(1),200);
      }
    },
    methods:{
      chooseScope(scope){this.scope=scope;this.search(1);},
      cancelSearch(){
        clearTimeout(this.searchTimer);
        this.searchController?.abort();
      },
      showSearchPending(page){
        this.rows=[];this.matched=0;this.page=page;this.loading=true;this.searchNote='正在查询…';
      },
      async search(page){
        this.cancelSearch();
        const active=this.searchController=new AbortController();
        this.showSearchPending(page);
        try {
          const result=await api('post-offices',{method:'POST',signal:active.signal,
            body:JSON.stringify({action:'spb-search',query:this.term.trim(),scope:this.scope,page})});
          if(active.signal.aborted)return;
          if(!result.rows.length && page>1 && result.matched<=(page-1)*10) return this.search(Math.max(1,Math.ceil(result.matched/10)));
          this.matched=result.matched; this.rows=result.rows; this.more=result.has_more; this.count=result.count; this.searchNote='';
        } catch(error){if(!active.signal.aborted)this.searchNote=error.message;}
        finally {if(!active.signal.aborted)this.loading=false;}
      },
      feedback(message,area,error=false,args=[]){
        this.noticeArgs=args;
        clearTimeout(this.noticeTimer);
        this.message=message; this.noticeArea=area; this.noticeError=error;
        if(!error)this.noticeTimer=setTimeout(()=>{this.message='';},4500);
      },
      async command(body){
        if(this.busy)return false;
        this.busy=true;
        try { await api('office-directory',{method:'POST',body:JSON.stringify(body)});this.feedback('已保存网点修订。','catalog');return true; }
        catch(error){this.feedback(error.message,'catalog',true);return false;}
        finally{this.busy=false;}
      },
      edit(row){this.draft={...row};this.message='';this.$nextTick(()=>this.$refs.editName?.focus());},
      async saveEdit(action){
        if(await this.command({...this.draft,action})){this.draft=null;this.coverageRevision++;await this.search(this.page);}
      }
    },
    mounted(){
      api('site?session=1').then(s=>{this.demo=!!s.read_only_demo;}).catch(()=>{});
      api('office-directory').then(info=>{this.info=info;}).catch(e=>this.feedback(e.message,'catalog',true));
      this.search(1);
    },
    beforeUnmount(){this.cancelSearch();clearTimeout(this.noticeTimer);}
  }).component('page-cover',window.PostmarkPageCover).mount('#directoryApp');
})();
