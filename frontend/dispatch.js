(() => {
  const {api} = PostmarkUI;
  const emptyPage = () => ({page:1,pages:1,total:0});
  const emptyCounts = () => ({letters:0,total:0,batches:0,missing:0,ready:0,sent:0});
  const query = (view, params) => 'dispatch?' + new URLSearchParams({view,...params});
  const labels = {waiting:'待核收',missing:'缺失',lost:'遗失',damaged:'损坏',resend:'补寄',direct:'实寄直收',ready:'待安排寄回',batched:'待寄批次',sent:'已寄回'};
  let controller, directoryController, timer, scanQueue = Promise.resolve(), scanContext = 0;
  function showQr(element, binding) {
    if (binding.value !== binding.oldValue) element.replaceChildren(QslQr.create(binding.value).svg);
  }
  function groupBatches(rows) {
    const groups=new Map();
    for(const row of rows){
      if(!row.batch_id)continue;
      if(!groups.has(row.batch_id))groups.set(row.batch_id,{row,units:[],url:QslQr.url({
        return_batch:true,public_token:row.batch_token,tenant_id:row.owner==='root'?null:row.owner
      })});
      groups.get(row.batch_id).units.push(row);
    }
    return [...groups.values()];
  }
  const batchBrowser={
    mixins:[window.PostmarkLocale],components:{'letter-tracking':window.PostmarkTracking},template:'#returnBatchTemplate', props:['grouped','flatRows','locked'], emits:['send','cancel'],
    directives:{qr:{mounted:showQr,updated:showQr},dateFields:{mounted:PostmarkUI.dates}},
    data:()=>({carriers:window.PostmarkCarriers,owners:[],directory:emptyPage(),queryText:'',submitted:'',ownerId:'',batchId:null,
      matches:[],page:emptyPage(),pin:null,drafts:new Map(),feedback:'',errorBatch:null,ownersError:'',rowsError:'',
      ownersBusy:false,rowsBusy:false,ownerRequest:0,rowsRequest:0}),
    computed:{
      people(){return this.grouped?(this.pin?[this.pin]:this.owners):[{participant_id:'all'}];},
      groups(){return groupBatches(this.grouped?this.matches:this.flatRows);}
    },
    watch:{grouped:{immediate:true,handler(value){
      this.ownerRequest++;this.rowsRequest++;this.pin=null;this.ownerId='';this.batchId=null;this.feedback='';
      this.matches=[];this.rowsBusy=false;
      if(value)this.findOwners(1);
    }}},
    methods:{
      async findOwners(page,search=this.submitted){
        const request=++this.ownerRequest;
        this.ownersBusy=true;this.ownersError='';this.submitted=search;this.directory.page=page;
        try{
          const result=await api(query('batch_users',{page,q:search}));
          if(request!==this.ownerRequest)return;
          this.owners=result.rows;this.directory=result;
          if(!this.pin && !this.owners.some(person=>person.participant_id===this.ownerId))this.closeOwner();
        }catch(error){if(request===this.ownerRequest)this.ownersError=error.message;}
        finally{if(request===this.ownerRequest)this.ownersBusy=false;}
      },
      closeOwner(){this.rowsRequest++;this.ownerId='';this.batchId=null;this.matches=[];this.rowsBusy=false;this.rowsError='';},
      toggleOwner(person){
        if(this.ownerId===person.participant_id){this.closeOwner();return;}
        this.ownerId=person.participant_id;this.batchId=null;this.readBatches(1);
      },
      async readBatches(page){
        const request=++this.rowsRequest;
        this.rowsBusy=true;this.rowsError='';this.matches=[];this.page.page=page;
        try{
          const result=await api(query('batches',{participant:this.ownerId,page,token:this.pin?.batch_token||''}));
          if(request!==this.rowsRequest)return;
          this.page=result;this.matches=result.rows;
          if(!result.rows.some(row=>row.batch_id===this.batchId))this.batchId=null;
        }catch(error){if(request===this.rowsRequest)this.rowsError=error.message;}
        finally{if(request===this.rowsRequest)this.rowsBusy=false;}
      },
      showScan(result){
        this.rowsRequest++;this.rowsBusy=false;this.rowsError='';this.feedback='';
        this.pin=result.rows[0];this.ownerId=this.pin.participant_id;this.batchId=this.pin.batch_id;
        this.matches=result.rows;this.page=result;
      },
      clearScan(){this.pin=null;this.closeOwner();this.findOwners(this.directory.page);},
      async refresh(){
        if(!this.grouped)return;
        await this.findOwners(this.directory.page);
        if(this.ownerId)await this.readBatches(this.page.page);
        if(this.pin && !this.rowsError && !this.matches.length)this.clearScan();
      },
      draft(id){
        if(!this.drafts.has(id))this.drafts.set(id,{date:PostmarkUI.today(),tracking:'',carrier:'china-post'});
        return this.drafts.get(id);
      },
      normalizeDate(id){
        const draft=this.draft(id),parsed=PostmarkDateTime.parse(draft.date,true);
        if(parsed)draft.date=parsed.date;
      }
    }
  };
  Vue.createApp({
    mixins:[PostmarkLocale],
    components:{BatchBrowser:batchBrowser,WorkflowPager:{
      mixins:[PostmarkLocale],props:['meta','locked','noun'], emits:['turn'],
      template:`<div class="pm-toolbar workflow-pager"><button :disabled="locked || meta.page<=1" @click="$emit('turn',meta.page-1)">{{t('上一页')}}</button>
      <span>{{t(noun==='件'?'第 {0} / {1} 页 · 共 {2} 件':'第 {0} / {1} 页 · 共 {2} 个批次',[meta.page,meta.pages,meta.total])}}</span><button :disabled="locked || meta.page>=meta.pages" @click="$emit('turn',meta.page+1)">{{t('下一页')}}</button></div>`
    }},
    data:() => ({
      labels, list:emptyPage(), batchList:emptyPage(), counts:emptyCounts(), rows:[], batchRows:[],
      selected:new Map(), participant:'', state:'', search:'', address:'', busy:false, loading:false,
      message:'', page:1, batchPage:1, batchToken:'', directoryText:'', directoryQuery:'', directoryMessage:'',
      directoryPage:1, directoryPages:1, directoryBusy:false, directoryFailed:false, people:[],
      grouped:matchMedia('(max-width:600px)').matches, expanded:false, addressEdited:false, addressPanel:false, quickAddresses:[], pendingScans:0, packagePending:false
    }),
    computed:{
      workspaces(){return this.grouped ? this.people : [{participant_id:'all'}];},
      picked(){return [...this.selected.values()];},
      addresses(){return [...new Set(this.picked.map(row=>row.return_address))];},
      hint(){
        if (!this.selected.size) return '';
        return this.t('已选 {0} 件，来自 {1} 封信（含其他页）。',[this.selected.size,new Set(this.picked.map(row=>row.letter_id)).size])+
          (this.addresses.length>1 ? this.t('所选件的地址不一致，请核对并明确填写本批地址。') : '');
      },
    },
    watch:{picked(){
      if (!this.selected.size) {this.addressEdited=false; this.address='';}
      else if (!this.addressEdited) this.address=this.addresses.length===1 ? this.addresses[0] : '';
    }},
    methods:{
      changeView(grouped){
        if(this.grouped===grouped || this.busy)return;
        this.stop(); scanContext++; this.grouped=grouped;
        if(grouped && !this.participant && this.picked.length)this.selectParticipant(this.picked[0]);
        this.expanded=!!this.participant;this.quickAddresses=[];
        this.page=this.batchPage=1; this.batchToken=''; this.state=this.search=this.message='';
        this.directoryText=''; this.directoryQuery=''; this.people=this.people.filter(p=>p.participant_id===this.participant);
        this.findPeople(1); this.load();
      },
      togglePerson(person){
        if(this.busy)return;
        if(this.participant===person.participant_id){this.expanded=!this.expanded;return;}
        if(this.selected.size && !confirm(this.t('切换参与人会清空当前已选件，继续切换？')))return;
        this.participant=person.participant_id; this.expanded=true; this.filters();
      },
      selectParticipant(row){
        if (!this.people.some(p=>p.participant_id===row.participant_id)) this.people.unshift(row);
        this.participant=row.participant_id;
      },
      async findPeople(page, text=this.directoryText.trim()){
        directoryController?.abort();
        const active=directoryController=new AbortController();
        this.directoryBusy=true; this.directoryFailed=false;
        this.directoryMessage='正在查找参与人…';
        try {
          const result=await api(query(this.grouped?'ready_users':'users',{q:text,page}),{signal:active.signal});
          if (active.signal.aborted) return;
          const selected=this.people.find(p=>p.participant_id===this.participant);
          this.people=result.rows;
          if (selected && !this.people.some(p=>p.participant_id===selected.participant_id)) this.selectParticipant(selected);
          this.directoryQuery=text;
          this.directoryPage=result.page;
          this.directoryPages=result.pages;
          this.directoryMessage=result.total?['名单第 {0} / {1} 页，共 {2} 人',result.page,result.pages,result.total]:'没有找到匹配的参与人';
        } catch(error){if (!active.signal.aborted) {this.directoryFailed=true;this.directoryMessage=error.message;}}
        finally {if (!active.signal.aborted) this.directoryBusy=false;}
      },
      async load(){
        clearTimeout(timer);
        controller?.abort();
        const active=controller=new AbortController();
        this.loading=true;
        this.rows=[];
        this.batchRows=[];
        try {
          const participant=this.participant, options={signal:active.signal};
          const [list,batches]=await Promise.all([
            this.grouped && !participant ? {...emptyPage(),rows:[],counts:emptyCounts()} :
              api(query('list',{participant,page:this.page,page_size:this.grouped?5:25,state:this.grouped?'ready':this.state,q:this.search.trim()}),options),
            this.grouped ? {...emptyPage(),rows:[]} : api(query('batches',{participant:this.batchToken?'':participant,page:this.batchPage,token:this.batchToken}),options)
          ]);
          if (active.signal.aborted) return;
          this.rows=list.rows; this.list=list; this.counts=list.counts; this.page=list.page;
          const person=this.people.find(p=>p.participant_id===participant);
          if(this.grouped && person){person.ready_count=list.total;person.source_letters=list.counts.letters;}
          this.batchRows=batches.rows; this.batchList=batches; this.batchPage=batches.page;
        } catch(error){
          if (!active.signal.aborted) {this.counts=emptyCounts(); this.message=error.message; return false;}
        } finally {if (!active.signal.aborted) this.loading=false;}
        return !active.signal.aborted;
      },
      refresh(){this.message=''; if(!this.grouped)this.selected.clear(); this.findPeople(this.directoryPage,this.directoryQuery); return this.load();},
      turnList(page){this.page=page; return this.load();},
      turnBatch(page){this.batchPage=page; this.batchToken=''; return this.load();},
      filters(){this.stop(); scanContext++; this.addressPanel=false; this.addressEdited=false; this.address=''; this.quickAddresses=[]; this.page=this.batchPage=1; this.batchToken=''; this.selected.clear(); this.message=''; return this.load();},
      searchChanged(event){
        if (event.isComposing) return;
        clearTimeout(timer); controller?.abort(); scanContext++;
        this.rows=[]; this.batchRows=[]; this.selected.clear(); this.loading=true;
        timer=setTimeout(()=>this.filters(),250);
      },
      choose(row){
        if (this.selected.has(row.id)) return;
        const first=this.selected.values().next().value;
        if (first && first.participant_id!==row.participant_id) throw Error('参与人不匹配，未装入。');
        if (this.selected.size>=100) throw Error('每批最多 100 件，请先装入当前所选件。');
        this.selected.set(row.id,row);
      },
      check(row,input){
        try {if (input.checked) this.choose(row); else this.selected.delete(row.id); this.message='';}
        catch(error){input.checked=false; this.message=error.message;}
      },
      selectPage(){
        try {
          if (!this.participant) throw Error('请先选择一位参与人。');
          this.rows.filter(row=>row.can_batch).forEach(this.choose);
          this.message='';
        } catch(error){this.message=error.message;}
      },
      async run(work){
        if (this.busy || this.loading || this.pendingScans) return;
        this.busy=true; this.stop(); this.message='';
        let focus;
        try {await work();} catch(error){this.message=error.message; focus=error.field;} finally {this.busy=false;}
        if(focus){await this.$nextTick();document.getElementById(focus)?.focus();}
      },
      async pack(rows,address){
        await api('dispatch',{method:'POST',body:JSON.stringify({units:rows.map(r=>({id:r.id,revision:r.letter_revision})),return_address:address})});
        await this.packed(rows.length,1);
      },
      async packed(count,batches){
        this.batchPage=1; this.batchToken=''; this.addressPanel=false; this.addressEdited=false; this.address=''; this.quickAddresses=[]; this.selected.clear();
        const loaded=await this.load();
        this.message=[loaded?'已装入 {0} 件，已建立 {1} 个待寄批次。':'已装入 {0} 件，已建立 {1} 个待寄批次。请刷新列表查看。',count,batches];
        if(this.grouped)await this.findPeople(this.directoryPage,this.directoryQuery);
        await this.$refs.returns.refresh();
      },
      quickPack(){return this.run(async()=>{
        if (!this.participant) throw Error('请先选择一位参与人。');
        const result=await api(query('ready',{participant:this.participant,multi:'1'}));
        const rows=Array.isArray(result)?result:null;
        const total=rows?rows.length:result.total;
        if (!total) throw Error('该用户暂无可寄件。');
        const addresses=rows?[...new Set(rows.map(row=>row.return_address))]:result.addresses;
        if (!this.addressEdited && (addresses.length!==1 || !addresses[0]?.trim())){
          this.quickAddresses=addresses.filter(Boolean); this.addressPanel=true;
          throw Object.assign(Error('请先核对并填写本批回信地址，再装入全部待寄件。'),{field:'dispatchAddress'});
        }
        const address=this.addressEdited ? this.address.trim() : addresses[0];
        if(!address)throw Error('请填写本批回信地址。');
        if(rows){await this.pack(rows,address);return;}
        const person=this.people.find(p=>p.participant_id===this.participant);
        if((!this.grouped || person?.ready_count!==total) && !confirm(this.t('将全部 {0} 件分成 {1} 个待寄批次，确认装入？',[total,result.batches])))return;
        const saved=await api('dispatch',{method:'POST',body:JSON.stringify({action:'pack_all',participant:this.participant,digest:result.digest,return_address:address})});
        await this.packed(saved.count,saved.batch_count);
      });},
      createBatch(){return this.run(async()=>{
        if (!this.picked.length || new Set(this.picked.map(r=>r.participant_id)).size!==1) throw Error('请选择同一参与人的待寄件。');
        if (!this.address.trim()) throw Error('请核对并填写本批回信地址。');
        await this.pack(this.picked,this.address);
      });},
      changeBatch(batch,details,question,success){
        const browser=this.$refs.returns;
        return this.run(async()=>{
          if(!confirm(this.noticeText(question)))return;
          const row=batch.row;
          browser.feedback='';browser.errorBatch=null;
          try{
            await api('dispatch?id='+row.batch_id,{method:'PUT',body:JSON.stringify({revision:row.batch_revision,...details})});
          }catch(error){
            browser.errorBatch=row.batch_id;browser.feedback=error.message;return;
          }
          browser.drafts.delete(row.batch_id);browser.feedback=[success,row.batch_no];
          await this.load();
          if(this.grouped)await this.findPeople(this.directoryPage,this.directoryQuery);
          await browser.refresh();
        });
      },
      sendBatch(batch,form){
        const date=PostmarkDateTime.parse(form.elements.date.value,true)?.date;
        if(!date){
          form.elements.date.setCustomValidity(this.t('请填写有效日期，例如 20261119。'));
          form.elements.date.reportValidity();
          return;
        }
        return this.changeBatch(batch,{action:'send',sent_date:date,tracking_number:form.elements.tracking.value,carrier:form.elements.carrier.value},
          ['确认这 {0} 件已经实际寄出？登记后参与人不能再修改资料。',batch.units.length],'{0} 已登记寄出。');
      },
      cancelBatch(batch){
        return this.changeBatch(batch,{action:'cancel'},'取消这个尚未寄出的批次？物品会回到待安排列表。','{0} 已取消，装入的件已回到待寄列表。');
      },
      stop(){PostmarkScanner.stop();},
      camera(){PostmarkScanner.camera(document.getElementById('dispatchVideo'),this.scan,text=>{this.message=text;});},
      submitScan(event){const form=event.currentTarget, value=form.elements.code.value; form.reset(); return this.scan(value);},
      async scan(value){
        let scan;
        try {scan=PostmarkScanner.parse(value);} catch(error){this.message=error.message;return;}
        if(scan.package)this.stop();
        if(this.busy || this.packagePending)return;
        const context=scanContext;
        if(scan.package)this.packagePending=true;
        this.pendingScans++;
        try {
          scanQueue=scanQueue.catch(()=>{}).then(()=>context===scanContext && this.addScan(scan,context));
          await scanQueue;
        } catch(error){if(context===scanContext)this.message=error.message;}
        finally{this.pendingScans--;if(scan.package)this.packagePending=false;}
      },
      async addScan(scan,context){
        if (this.busy) throw Error('正在保存，请稍后继续扫描。');
        if (scan.package){
          if (!scan.batch) throw Error('扫描到原求戳总包，已停止；请在求戳信管理查看。');
          const result=await api(query('batches',{token:scan.token}));
          if (context!==scanContext || this.busy) return;
          const row=result.rows[0];
          if (!row) throw Error('本账号未找到这个总包。');
          if(!this.participant && !this.selected.size)this.selectParticipant(row);
          this.expanded=true; this.batchPage=1;
          if(this.grouped)this.$refs.returns.showScan(result);else this.batchToken=scan.token;
          if (this.grouped || await this.load()) {this.message=['已停止扫描，显示总包 {0}，共 {1} 件。',row.batch_no,result.rows.length];
            await this.$nextTick();document.getElementById('dispatchBatches').scrollIntoView({block:'start'});}
          return;
        }
        const row=await api(query('unit',scan.token?{token:scan.token}:{code:scan.code}));
        if (context!==scanContext || this.busy) return;
        if (this.selected.has(row.id)){this.message='已扫描，未重复计数，继续扫描。'; return;}
        if (!row.can_batch) throw Error('此件不是可装入的套寄已收件。');
        if (this.participant && this.participant!==row.participant_id) throw Error('参与人不匹配，未装入。');
        this.choose(row);
        if (this.participant!==row.participant_id){
          this.selectParticipant(row); this.page=this.batchPage=1; this.batchToken='';
          if (!await this.load()) return;
        }
        this.message=['已选择 {0} 件，继续扫描，最后确认装入。',this.selected.size];
      }
    },
    async mounted(){this.findPeople(1);await this.load();const token=new URLSearchParams(location.search).get('batch');if(/^[a-f0-9]{32}$/.test(token||''))await this.addScan({package:true,batch:true,token},scanContext);},
    beforeUnmount(){clearTimeout(timer); scanContext++; controller?.abort(); directoryController?.abort(); this.stop();}
  }).component('page-cover', window.PostmarkPageCover).mount('#dispatchApp');
})();
