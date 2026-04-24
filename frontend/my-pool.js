(() => {
  const {api}=PostmarkUI;
  const labels={waiting:'待核收',missing:'缺失',received:'待寄回',batched:'待寄批次',sent:'已寄回',delivered:'已签收',direct:'实寄，待直接签收',lost:'遗失',damaged:'损坏',resend:'补寄'};
  const key=row=>row.owner+':'+row.letter_id;
  let controller, timer, scanQueue=Promise.resolve();
  const scanned=new Set();
  Vue.createApp({
    data:()=>({labels, records:new Map(), busy:false, pending:0, verified:null, loading:false,
      page:1,pages:1,search:'',state:'',applied:{q:'',state:''},message:'',counts:'',scanMessage:''}),
    computed:{
      locked(){return this.busy || this.pending>0;},
      dirty(){return [...this.records.values()].some(ctx=>ctx.dirty);}
    },
    methods:{
      discard(){return !this.dirty || confirm('放弃本页未保存的修改？');},
      cancelSearch(){clearTimeout(timer);},
      searchChanged(event){if (!event.isComposing){clearTimeout(timer); timer=setTimeout(this.filter,250);}},
      filter(){
        clearTimeout(timer);
        if (this.locked){timer=setTimeout(this.filter,250); return;}
        if (!this.discard()){this.search=this.applied.q; this.state=this.applied.state; return;}
        this.applied={q:this.search.trim(),state:this.state}; this.page=1; this.fetchPage();
      },
      turn(step){if (!this.locked && this.discard()){this.page+=step; this.fetchPage();}},
      load(){if (!this.locked && this.discard()) return this.fetchPage();},
      async fetchPage(restore=[]){
        clearTimeout(timer); controller?.abort();
        const active=controller=new AbortController();
        for (const ctx of this.records.values()) ctx.controller?.abort();
        this.records.clear(); this.search=this.applied.q; this.state=this.applied.state;
        this.loading=true; this.message='正在读取参与记录…';
        try {
          const data=await api('my-pool?'+new URLSearchParams({page:this.page,...this.applied}),{signal:active.signal});
          if (active.signal.aborted) return;
          this.verified=data.verified; this.page=data.page; this.pages=data.pages;
          const empty=this.applied.q || this.applied.state ? '暂无符合条件的参与记录。' : '邮箱已验证，暂无匹配记录。';
          this.message=!data.verified?'请先验证账号邮箱，再查看参与记录。':(data.rows.length?'':empty)+'用户 ID：'+data.user_id;
          this.counts=data.verified?'本次查询共 '+data.total+' 封来源信件 · '+data.unit_total+' 件':'';
          for (const row of data.rows) this.records.set(key(row),{key:key(row),row,open:false,detail:null,unitPage:1,
            reading:false,turning:false,dirty:false,controller:null,error:'',feedback:'',address:'',quantities:{}});
          await Promise.all(restore.map(({key,unitPage})=>{
            const ctx=this.records.get(key);
            if (ctx) {ctx.unitPage=unitPage; return this.openDetails(ctx);}
          }));
        } catch(error){if (!active.signal.aborted){this.message=error.message; this.counts='';}}
        finally {if (!active.signal.aborted) this.loading=false;}
      },
      toggle(ctx){
        if (!ctx.open) return this.openDetails(ctx);
        if (ctx.dirty && !confirm('放弃这封信未保存的修改并收起？')) return;
        ctx.controller?.abort(); ctx.open=false; ctx.dirty=false; ctx.detail=null;
      },
      accept(ctx,row){
        ctx.row=row; ctx.detail=row; ctx.unitPage=row.unit_page || 1; ctx.address=row.return_address;
        ctx.quantities=Object.fromEntries(row.items.map(item=>[item.item_id,item.quantity]));
        ctx.dirty=false; ctx.feedback='';
      },
      async read(ctx,page){
        ctx.controller?.abort();
        const active=ctx.controller=new AbortController();
        const query=new URLSearchParams({view:'detail',owner:ctx.row.owner,letter_id:ctx.row.letter_id,unit_page:page});
        try {
          const data=await api('my-pool?'+query,{signal:active.signal});
          if (!active.signal.aborted && this.records.get(ctx.key)===ctx) return data.rows[0];
        } catch(error){if (!active.signal.aborted) throw error;}
      },
      async openDetails(ctx){
        if (this.records.get(ctx.key)!==ctx) return;
        ctx.open=true; ctx.reading=true; ctx.turning=false; ctx.error='';
        const request=this.read(ctx,ctx.unitPage), active=ctx.controller;
        try {const row=await request; if (row) this.accept(ctx,row);}
        catch(error){ctx.error=error.message;}
        finally {if (ctx.controller===active) ctx.reading=false;}
      },
      async turnUnits(ctx,step){
        if (ctx.turning || this.locked) return;
        ctx.turning=true;
        try {
          const row=await this.read(ctx,ctx.unitPage+step);
          if (!row) return;
          if (row.revision!==ctx.row.revision){
            if (ctx.dirty) ctx.feedback='参与资料已更新。当前草稿已保留，请核对后刷新。';
            else this.accept(ctx,row);
          } else {ctx.detail=row; ctx.unitPage=row.unit_page;}
        } catch(error){ctx.feedback=error.message;}
        finally {ctx.turning=false;}
      },
      async save(ctx){
        if (this.locked || !ctx.row.can_edit_address) return;
        ctx.controller?.abort(); this.busy=true;
        try {
          const {owner,letter_id,revision,can_edit_quantity}=ctx.row;
          const input={owner,letter_id,revision,return_address:ctx.address};
          if (can_edit_quantity) input.quantities=ctx.row.items.map(i=>({item_id:i.item_id,quantity:Number(ctx.quantities[i.item_id])}));
          const data=await api('my-pool?unit_page='+ctx.unitPage,{method:'PUT',body:JSON.stringify(input)});
          if (this.records.get(ctx.key)===ctx){this.accept(ctx,data.rows[0]); this.message='已保存自己的资料。';}
        } catch(error){ctx.feedback=error.message;}
        finally {this.busy=false;}
      },
      history(ctx,unit){
        if (ctx.dirty){ctx.feedback='请先保存本封信的地址或数量修改。'; return;}
        UnitEventsUI.open(unit.unit_id,ctx.row.owner,'recipient',()=>this.openDetails(ctx));
      },
      submitScan(event){const input=event.currentTarget.elements.code,value=input.value; input.value=''; return this.scan(value);},
      stop(){PostmarkScanner.stop();},
      camera(){PostmarkScanner.camera(this.$refs.video,this.scan,text=>{this.scanMessage=text;});},
      async scan(value){
        let scan;
        try {
          scan=PostmarkScanner.parse(value,true);
          if (scan.package) this.stop();
          if (this.busy) throw Error('正在保存，请稍后继续扫描。');
          if (this.dirty) throw Error('请先保存地址或数量修改。');
          if (!scan.token) throw Error('请扫描或粘贴二维码链接。');
          if (!this.verified) throw Error('请先验证账号邮箱，再登记签收。');
        } catch(error){this.scanMessage=error.message; return;}
        this.pending++;
        scanQueue=scanQueue.catch(()=>{}).then(async()=>{
          const id=scan.owner+':'+scan.token;
          if (scanned.has(id)){this.scanMessage='已扫描，不重复计数，继续扫描。'; return;}
          if (scan.package){
            if (!scan.batch) throw Error('这是原求戳总包，请扫描寄回总包或属于您的单件。');
            if (!confirm('这是寄回总包，是否确认全部装入件已收到？')) return;
          }
          const result=await api('participant-receive',{method:'POST',body:JSON.stringify({owner:scan.owner,token:scan.token,batch:scan.batch,confirmed:true})});
          scanned.add(id); this.scanMessage=result.message;
          const restore=[...this.records.values()].filter(c=>c.open).map(c=>({key:c.key,unitPage:c.unitPage}));
          await this.fetchPage(restore);
        });
        try {await scanQueue;} catch(error){this.scanMessage=error.message;}
        finally {this.pending--; this.$refs.scanInput?.focus();}
      },
      beforeLeave(event){if (this.dirty){event.preventDefault(); event.returnValue='';}}
    },
    mounted(){window.addEventListener('beforeunload',this.beforeLeave); this.fetchPage();},
    beforeUnmount(){window.removeEventListener('beforeunload',this.beforeLeave); clearTimeout(timer); controller?.abort();
      for (const ctx of this.records.values()) ctx.controller?.abort(); this.stop();}
  }).mount('#participationApp');
})();
