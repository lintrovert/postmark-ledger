(() => {
  const {api} = PostmarkUI;
  const emptyPage = () => ({page:1,pages:1,total:0});
  const emptyCounts = () => ({letters:0,total:0,batches:0,missing:0,ready:0,sent:0});
  const query = (view, params) => 'dispatch?' + new URLSearchParams({view,...params});
  const labels = {waiting:'待核收',missing:'缺失',lost:'遗失',damaged:'损坏',resend:'补寄',direct:'实寄直收',ready:'待安排寄回',batched:'待寄批次',sent:'已寄回'};
  let controller, directoryController, timer, scanQueue = Promise.resolve(), version = 0;
  function showQr(element, binding) {
    if (binding.value !== binding.oldValue) element.replaceChildren(QslQr.create(binding.value).svg);
  }
  Vue.createApp({
    directives:{qr:{mounted:showQr, updated:showQr}, dateFields:{mounted(form){
      form.elements.date.value=PostmarkUI.today();
      PostmarkUI.dates(form);
    }}},
    components:{WorkflowPager:{
      props:['meta','locked','noun'], emits:['turn'],
      template:`<div class="pm-toolbar workflow-pager"><button :disabled="locked || meta.page<=1" @click="$emit('turn',meta.page-1)">上一页</button>
      <span>第 {{meta.page}} / {{meta.pages}} 页 · 共 {{meta.total}} {{noun}}</span><button :disabled="locked || meta.page>=meta.pages" @click="$emit('turn',meta.page+1)">下一页</button></div>`
    }},
    data:() => ({
      labels, list:emptyPage(), batchList:emptyPage(), counts:emptyCounts(), rows:[], batchRows:[],
      selected:new Map(), participant:'', state:'', search:'', address:'', busy:false, loading:false,
      message:'', page:1, batchPage:1, batchToken:'', directoryText:'', directoryQuery:'', directoryMessage:'',
      directoryPage:1, directoryPages:1, directoryBusy:false, people:[]
    }),
    computed:{
      picked(){return [...this.selected.values()];},
      addresses(){return [...new Set(this.picked.map(row=>row.return_address))];},
      hint(){
        if (!this.selected.size) return '';
        return '已选 '+this.selected.size+' 件，来自 '+new Set(this.picked.map(row=>row.letter_id)).size+' 封信（含其他页）。'+
          (this.addresses.length>1 ? '所选件的地址不一致，请核对并明确填写本批地址。' : '');
      },
      batches(){
        const byId=new Map();
        for (const row of this.batchRows) {
          if (!row.batch_id || (this.participant && row.participant_id!==this.participant)) continue;
          if (!byId.has(row.batch_id)) byId.set(row.batch_id,{row,units:[],url:QslQr.url({record_kind:'postmark',
            return_batch:true,public_token:row.batch_token,tenant_id:row.owner==='root'?null:row.owner})});
          byId.get(row.batch_id).units.push(row);
        }
        return [...byId.values()];
      }
    },
    watch:{picked(){this.address=this.addresses.length===1 ? this.addresses[0] : '';}},
    methods:{
      selectParticipant(row){
        if (!this.people.some(p=>p.participant_id===row.participant_id)) this.people.unshift(row);
        this.participant=row.participant_id;
      },
      async findPeople(page, text=this.directoryText.trim()){
        directoryController?.abort();
        const active=directoryController=new AbortController();
        this.directoryBusy=true;
        this.directoryMessage='正在查找参与人…';
        try {
          const result=await api(query('users',{q:text,page}),{signal:active.signal});
          if (active.signal.aborted) return;
          const selected=this.people.find(p=>p.participant_id===this.participant);
          this.people=result.rows;
          if (selected) this.selectParticipant(selected);
          this.directoryQuery=text;
          this.directoryPage=result.page;
          this.directoryPages=result.pages;
          this.directoryMessage=result.total?'名单第 '+result.page+' / '+result.pages+' 页，共 '+result.total+' 人':'没有找到匹配的参与人';
        } catch(error){if (!active.signal.aborted) this.directoryMessage=error.message+' 请重新查找。';}
        finally {if (!active.signal.aborted) this.directoryBusy=false;}
      },
      async load(){
        clearTimeout(timer);
        controller?.abort();
        const active=controller=new AbortController();
        version++;
        this.loading=true;
        this.rows=[];
        this.batchRows=[];
        try {
          const participant=this.participant, options={signal:active.signal};
          const [list,batches]=await Promise.all([
            api(query('list',{participant,page:this.page,state:this.state,q:this.search.trim()}),options),
            api(query('batches',{participant,page:this.batchPage,token:this.batchToken}),options)
          ]);
          if (active.signal.aborted) return;
          this.rows=list.rows; this.list=list; this.counts=list.counts; this.page=list.page;
          this.batchRows=batches.rows; this.batchList=batches; this.batchPage=batches.page;
        } catch(error){
          if (!active.signal.aborted) {this.counts=emptyCounts(); this.message=error.message; return false;}
        } finally {if (!active.signal.aborted) this.loading=false;}
        return !active.signal.aborted;
      },
      refresh(){this.message=''; this.selected.clear(); this.findPeople(1); return this.load();},
      turnList(page){this.page=page; return this.load();},
      turnBatch(page){this.batchPage=page; this.batchToken=''; return this.load();},
      filters(){this.page=this.batchPage=1; this.batchToken=''; this.selected.clear(); this.message=''; return this.load();},
      searchChanged(event){
        if (event.isComposing) return;
        clearTimeout(timer); controller?.abort(); version++;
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
        if (this.busy || this.loading) return;
        this.busy=true; this.stop(); this.message='';
        try {await work();} catch(error){this.message=error.message;} finally {this.busy=false;}
      },
      async pack(rows,address){
        await api('dispatch',{method:'POST',body:JSON.stringify({units:rows.map(r=>({id:r.id,revision:r.letter_revision})),return_address:address})});
        this.batchPage=1; this.batchToken=''; this.selected.clear(); await this.load();
      },
      quickPack(){return this.run(async()=>{
        if (!this.participant) throw Error('请先选择一位参与人。');
        const rows=await api(query('ready',{participant:this.participant}));
        if (!rows.length) throw Error('该用户暂无可寄件。');
        const addresses=new Set(rows.map(row=>row.return_address));
        if (addresses.size!==1) throw Error('该用户的回信地址不一致，请先选择物品并明确填写本批地址。');
        await this.pack(rows,rows[0].return_address);
      });},
      createBatch(){return this.run(async()=>{
        if (!this.picked.length || new Set(this.picked.map(r=>r.participant_id)).size!==1) throw Error('请选择同一参与人的待寄件。');
        if (!this.address.trim()) throw Error('请核对并填写本批回信地址。');
        await this.pack(this.picked,this.address);
      });},
      async changeBatch(row,details){
        await api('dispatch?id='+row.batch_id,{method:'PUT',body:JSON.stringify({revision:row.batch_revision,...details})});
        this.selected.clear(); await this.load();
      },
      sendBatch(batch,form){return this.run(async()=>{
        if (!confirm('确认这 '+batch.units.length+' 件已经实际寄出？登记后参与人不能再修改资料。')) return;
        await this.changeBatch(batch.row,{action:'send',sent_date:PostmarkDateTime.parse(form.elements.date.value,true)?.date,tracking_number:form.elements.tracking.value});
      });},
      cancelBatch(batch){return this.run(async()=>{
        if (confirm('取消这个尚未寄出的批次？物品会回到待安排列表。')) await this.changeBatch(batch.row,{action:'cancel'});
      });},
      stop(){PostmarkScanner.stop();},
      camera(){PostmarkScanner.camera(this.$refs.video,this.scan,text=>{this.message=text;});},
      submitScan(event){const input=event.currentTarget.elements.code, value=input.value; input.value=''; return this.scan(value);},
      async scan(value){
        try {
          const scan=PostmarkScanner.parse(value);
          if (scan.package) this.stop();
          scanQueue=scanQueue.catch(()=>{}).then(()=>this.addScan(scan));
          await scanQueue;
        } catch(error){this.message=error.message;}
      },
      async addScan(scan){
        if (this.busy) throw Error('正在保存，请稍后继续扫描。');
        const before=version;
        if (scan.package){
          if (!scan.batch) throw Error('扫描到原求戳总包，已停止；请在求戳信管理查看。');
          const result=await api(query('batches',{token:scan.token}));
          if (before!==version || this.busy) return;
          const row=result.rows[0];
          if (!row) throw Error('本账号未找到这个总包。');
          this.selected.clear(); this.selectParticipant(row); this.batchToken=scan.token; this.page=this.batchPage=1;
          if (await this.load()) this.message='已停止扫描，显示总包 '+row.batch_no+'，共 '+result.rows.length+' 件。';
          return;
        }
        const row=await api(query('unit',scan.token?{token:scan.token}:{code:scan.code}));
        if (before!==version || this.busy) return;
        if (this.selected.has(row.id)){this.message='已扫描，未重复计数，继续扫描。'; return;}
        if (!row.can_batch) throw Error('此件不是可装入的套寄已收件。');
        if (this.participant && this.participant!==row.participant_id) throw Error('参与人不匹配，未装入。');
        this.choose(row);
        if (this.participant!==row.participant_id){
          this.selectParticipant(row); this.page=this.batchPage=1; this.batchToken='';
          if (!await this.load()) return;
        }
        this.message='已选择 '+this.selected.size+' 件，继续扫描，最后确认装入。';
      }
    },
    mounted(){this.findPeople(1); this.load();},
    beforeUnmount(){clearTimeout(timer); controller?.abort(); directoryController?.abort(); this.stop();}
  }).mount('#dispatchApp');
})();
