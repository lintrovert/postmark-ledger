window.PostmarkShipmentList = {
  mount({request,special,mail,openLabels,calibrate,sendNotice,refreshCardMail,afterLoad}) {
    const tabs=[
      {status:'',label:'全部',id:'countAll'}, {status:'pending',label:'待寄出',id:'countPending'},
      {status:'sent',label:'旅途中',id:'countSent'}, {status:'delivered',label:'已签收',id:'countDelivered'},
      {status:'returned',label:'已回收',id:'countReceived'}
    ];
    const dateColumns=[['sent_date','寄出日期'],['received_date','签收日期'],['returned_date','回收日期'],['created_at','生成时间']];
    const collator=new Intl.Collator('en',{numeric:true,sensitivity:'base'});
    const flow=card=>card.flow_status || card.status;
    let controller,timer,generation=0,fromDate,toDate;
    return Vue.createApp({
      data:()=>({tabs,dateColumns,mail,cards:[],selected:new Set(),refreshing:new Set(),meta:{total:0,pages:1,counts:{}},
        search:'',status:'',incoming:'',sort:'created_desc',from:'',to:'',size:25,page:1,exportScope:'filtered',
        loading:false,busy:false,calibrationReady:false,error:'',dateError:'',feedback:'',syncMessage:'',syncFailed:false,exportMessage:'',language:QslI18n.language}),
      computed:{
        matching(){
          if (this.dateError) return [];
          if (!special) return this.cards;
          const q=this.search.trim().toUpperCase();
          const rows=this.cards.filter(card=>(!this.status || flow(card)===this.status) &&
            (!q || (card.record_no+' '+card.call_sign).toUpperCase().includes(q)) &&
            (!this.from || card.sent_date && card.sent_date>=this.from) && (!this.to || card.sent_date && card.sent_date<=this.to) &&
            (this.incoming==='' || Number(card.incoming_card_received)===Number(this.incoming)));
          const key=this.sort==='call_asc'?'call_sign':this.sort.startsWith('sent_')?'sent_date':'created_at';
          return rows.sort((a,b)=>{
            const left=String(a[key] || ''),right=String(b[key] || '');
            if (!left || !right) return left===right?0:left?-1:1;
            return collator.compare(left,right)*(this.sort.endsWith('_desc')?-1:1);
          });
        },
        pages(){return special?Math.max(1,Math.ceil(this.matching.length/this.size)):this.meta.pages;},
        total(){return special?this.matching.length:this.meta.total;},
        visible(){return special?this.matching.slice((this.page-1)*this.size,this.page*this.size):this.matching;},
        counts(){
          if (!special) return this.meta.counts;
          const counts={all:this.cards.length,pending:0,sent:0,delivered:0,returned:0};
          for (const card of this.cards){const key=flow(card); if (key in counts) counts[key]++;}
          return counts;
        },
        selectable(){return this.visible.filter(card=>card.id);},
        visibleCount(){return this.selectable.filter(card=>this.selected.has(card.id)).length;},
        allChecked(){return !!this.selectable.length && this.visibleCount===this.selectable.length;},
        someChecked(){return this.visibleCount>0;},
        allFiltered(){return special?this.matching.filter(c=>c.id).every(c=>this.selected.has(c.id)):this.selected.size===this.total;},
        locked(){return this.busy || this.loading || !!this.error || !!this.dateError;},
        selectTitle(){return this.tr('选择全部筛选结果（{0} 张）',[this.total]);},
        selectionText(){
          const other=this.selected.size-this.visibleCount;
          return this.tr('已选 {0} 张',[this.selected.size])+(other?this.tr('（其他页 {0} 张）',[other]):'');
        },
        filterCount(){return [this.from,this.to,this.incoming].filter(Boolean).length+Number(this.sort!=='created_desc');},
        statusText(){return this.loading?this.tr('正在读取'):this.error || this.dateError || (this.matching.length?'':this.tr('暂无符合条件的记录'));}
      },
      methods:{
        tr(text,args){void this.language; return QslI18n.t(text,args);},
        changeLanguage(){this.language=QslI18n.language;},
        flow, flowName(card){return ({pending:'待寄出',sent:'寄出在途',received:'送达',delivered:'对方已签收',returned:'已回收'})[flow(card)] || flow(card);},
        describe:QslShipmentMail.describe, mailAction(card){return QslShipmentMail.action(card,mail.enabled);},
        canRefreshMail(card){return card.id>0 && card.notification_email && (['pending','sending','failed','unknown'].includes(card.notification_status) || card.notification_unavailable);},
        async refreshMail(card){
          if (this.refreshing.has(card.id)) return;
          this.refreshing.add(card.id);
          try {await refreshCardMail(card);} finally {this.refreshing.delete(card.id);}
        },
        sendNotice,calibrate,
        params(extra={}){return new URLSearchParams({view:'print',page:String(this.page),page_size:String(this.size),q:this.search.trim(),status:this.status,
          from:this.from,to:this.to,incoming:this.incoming,sort:this.sort,...extra});},
        readDates(){
          const form=document.getElementById('shipmentFilters');
          this.from=form.querySelector('#shipmentFromDate').value;
          this.to=form.querySelector('#shipmentToDate').value;
          this.dateError='';
          for (const prefix of ['shipmentFrom','shipmentTo']){
            if (['Year','Month','Day'].some(part=>form.querySelector('#'+prefix+part).value) && !form.querySelector('#'+prefix+'Date').value){
              this.dateError=this.tr('请填写完整有效的寄出日期，或清除日期筛选。'); return;
            }
          }
          if (this.from && this.to && this.from>this.to) this.dateError=this.tr('起始日期不能晚于截止日期。');
        },
        dateChanged(event){if (event.target.tagName==='INPUT') this.changeFilter(200);},
        searchChanged(event){if (!event.isComposing) this.changeFilter(250);},
        setStatus(status){this.status=status; this.changeFilter();},
        resetFilters(){
          fromDate.set(''); toDate.set(''); this.search=''; this.status=''; this.incoming=''; this.sort='created_desc'; this.changeFilter();
        },
        changeFilter(delay=0){
          clearTimeout(timer); controller?.abort(); generation++;
          this.readDates(); this.page=1; this.selected.clear(); this.cards=[]; this.loading=true; this.error='';
          this.exportMessage=''; this.feedback=''; timer=setTimeout(()=>this.reload(),delay);
        },
        turn(page){this.page=page; if (!special) this.reload();},
        async reload(clear=false){
          clearTimeout(timer); controller?.abort();
          const active=controller=new AbortController(); generation++;
          if (clear) this.selected.clear();
          this.cards=[]; this.error=''; this.feedback=''; this.syncMessage=''; this.syncFailed=false; this.readDates();
          if (this.dateError){this.loading=false; return false;}
          this.loading=true; this.calibrationReady=false;
          try {
            const data=await request(special?'shipments.php':'letters?'+this.params(),false,{signal:active.signal});
            if (active.signal.aborted) return false;
            if (!Array.isArray(data.cards) || (!special && (!data.counts || !Number.isInteger(data.total)))) throw Error('寄送列表响应无效，请刷新。');
            this.cards=data.cards;
            if (!special){this.meta=data; this.page=data.page;} else this.page=Math.min(this.page,this.pages);
            if (typeof data.mail_enabled==='boolean') mail.enabled=data.mail_enabled;
            this.syncFailed=!!data.sync_error;
            this.syncMessage=data.sync_error || (!mail.enabled?'寄信通知未启用，请检查邮件模板开关和邮件配置。':'');
            this.calibrationReady=true; return true;
          } catch(error){if (!active.signal.aborted) this.error=error.message; return false;}
          finally {if (!active.signal.aborted){this.loading=false; afterLoad();}}
        },
        toggleOne(card,input){
          if (input.checked && this.selected.size>=100){input.checked=false; this.feedback='每批最多选择 100 条记录，请分批打印；全部筛选结果可直接导出。'; return;}
          if (input.checked) this.selected.add(card.id); else this.selected.delete(card.id);
        },
        togglePage(input){
          if (input.checked && new Set([...this.selected,...this.selectable.map(c=>c.id)]).size>100){
            input.checked=this.allChecked; input.indeterminate=this.someChecked && !this.allChecked; this.feedback='每批最多选择 100 条记录，请分批打印。'; return;
          }
          for (const card of this.selectable) input.checked?this.selected.add(card.id):this.selected.delete(card.id);
        },
        async selectFiltered(){
          if (this.locked) return;
          if (this.total>100){this.feedback='筛选结果超过 100 条，请缩小范围或跨页分批勾选；导出全部筛选结果不受此限制。'; return;}
          const current=generation; this.busy=true;
          try {
            const data=special?{cards:this.matching}:await request('letters?'+this.params({page:'1',page_size:'100'}));
            if (current!==generation) return;
            if (data.total>100) throw Error('筛选结果已超过 100 条，请刷新后分批选择。');
            this.selected=new Set(data.cards.filter(c=>c.id).map(c=>c.id)); this.feedback='';
          } catch(error){if (generation===current) this.feedback=error.message;} finally {this.busy=false;}
        },
        async previewIds(ids){
          if (this.locked) return;
          const current=generation; this.busy=true; this.feedback='';
          try {
            const data=await request('letters?'+new URLSearchParams({view:'print',ids:ids.join(',')}));
            if (current===generation) await openLabels(data.cards);
          } catch(error){if (current===generation) this.feedback=error.message;} finally {this.busy=false;}
        },
        previewOne(card){return special?openLabels([card]):this.previewIds([card.id]);},
        previewSelected(){return special?openLabels(this.matching.filter(c=>this.selected.has(c.id))):this.previewIds([...this.selected]);},
        async exportCsv(){
          if (this.locked) return;
          const selected=this.exportScope==='selected'; this.busy=true;
          try {
            let count;
            if (special){const data=await request('shipments.php?export=1');const visible=new Set(this.matching.map(c=>c.id));const rows=data.cards.filter(c=>visible.has(c.id)&&(!selected||this.selected.has(c.id)));QslShipmentExport.download(rows); count=rows.length;}
            else {
              const query=selected?new URLSearchParams({view:'export',ids:[...this.selected].join(',')}):this.params({view:'export'});
              const data=await request('letters?'+query,false,{download:true});
              QslShipmentExport.downloadBlob(data.blob,data.count); count=data.count;
            }
            this.exportMessage='已生成 '+count+' 条记录的 CSV';
          } catch(error){this.exportMessage=error.message;} finally {this.busy=false;}
        }
      },
      mounted(){
        fromDate=QslDates.create('shipmentFrom','shipmentFromDate',false);
        toDate=QslDates.create('shipmentTo','shipmentToDate',false);
        window.addEventListener('qsl-language-change',this.changeLanguage);
      },
      beforeUnmount(){window.removeEventListener('qsl-language-change',this.changeLanguage); controller?.abort(); clearTimeout(timer);}
    }).component('page-cover', window.PostmarkPageCover).mount('#shipmentApp');
  }
};
