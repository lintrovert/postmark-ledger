(()=>{
 const {api,node,dates,today}=PostmarkUI,$=id=>document.getElementById(id);
 let rows=[],batchRows=[],selected=new Map(),busy=false,loading=false,page=1,batchPage=1,batchToken='',version=0,controller,selectionKey='',timer,scanQueue=Promise.resolve();
 let listMeta={page:1,pages:1,total:0},batchMeta={page:1,pages:1,total:0},counts={letters:0,total:0,batches:0,missing:0,ready:0,sent:0};
 const labels={waiting:'待核收',missing:'缺失',ready:'待安排寄回',batched:'待寄批次',sent:'已寄回',direct:'实寄直收',lost:'遗失',damaged:'损坏',resend:'补寄'};
 const query=(view,params={})=>'dispatch?'+new URLSearchParams({view,...params});
 function selectParticipant(row){
  if(![...$('dispatchUser').options].some(option=>option.value===row.participant_id))$('dispatchUser').add(new Option(row.display_name+' · '+row.email,row.participant_id));
  $('dispatchUser').value=row.participant_id;
 }
 function selection(){
  const picked=[...selected.values()],addresses=[...new Set(picked.map(r=>r.return_address))],key=picked.map(r=>r.id+':'+r.letter_revision).sort().join(',');
  $('dispatchCreate').disabled=busy||loading||!picked.length;
  $('dispatchAddressHint').textContent=picked.length?'已选 '+picked.length+' 件，来自 '+new Set(picked.map(r=>r.letter_id)).size+' 封信（含其他页）。'+(addresses.length>1?'所选件的地址不一致，请核对并明确填写本批地址。':''):'';
  if(key!==selectionKey){$('dispatchAddress').value=addresses.length===1?addresses[0]:'';selectionKey=key;}
  $('dispatchClear').disabled=busy||!picked.length;
 }
 function choose(row){
  if(selected.has(row.id))return false;
  const first=selected.values().next().value;
  if(first&&first.participant_id!==row.participant_id)throw Error('参与人不匹配，未装入。');
  if(selected.size>=100)throw Error('每批最多 100 件，请先装入当前所选件。');
  selected.set(row.id,row);return true;
 }
 function pagination(id,meta,change){
  const box=$(id),prev=node('button','上一页'),next=node('button','下一页');prev.type=next.type='button';prev.disabled=busy||loading||meta.page<=1;next.disabled=busy||loading||meta.page>=meta.pages;
  prev.onclick=()=>change(meta.page-1);next.onclick=()=>change(meta.page+1);
  box.replaceChildren(prev,node('span','第 '+meta.page+' / '+meta.pages+' 页 · 共 '+meta.total+(id==='dispatchPagination'?' 件':' 个批次')),next);
 }
 function render(){
  $('dispatchRows').replaceChildren();
  $('dispatchCounts').textContent=loading?'正在查询…':counts.letters+' 封来源信件 · '+counts.total+' 件 · '+counts.batches+' 个待寄批次 · 缺失 '+counts.missing+' 件 · 待安排 '+counts.ready+' 件 · 已寄回 '+counts.sent+' 件';
  for(const row of rows){const tr=node('tr',''),choice=node('td',''),input=document.createElement('input');input.type='checkbox';input.checked=selected.has(row.id);input.disabled=busy||loading||!row.can_batch;input.setAttribute('aria-label','选择 '+row.code);input.onchange=()=>{try{if(input.checked)choose(row);else selected.delete(row.id);$('dispatchStatus').textContent='';}catch(e){input.checked=false;$('dispatchStatus').textContent=e.message;}selection();};choice.append(input);
   const identity=node('td',''),link=node('a',row.code);link.href='letters?letter='+row.letter_id;identity.append(link,node('small',row.letter_no));tr.append(choice,identity,node('td',row.display_name+'\n'+row.email,'pm-pre'),node('td',row.stamp_name+(row.stamp_number?'（'+row.stamp_number+'）':'')+' / '+row.name),node('td',labels[row.state]+(row.batch_no?' · '+row.batch_no:''),row.state==='missing'?'pm-missing':''));$('dispatchRows').append(tr);}
  if(!rows.length){const tr=node('tr',''),td=node('td',loading?'正在加载…':'暂无匹配的逐件记录');td.colSpan=5;tr.append(td);$('dispatchRows').append(tr);}
  $('dispatchRefresh').disabled=busy||loading;$('dispatchSelect').disabled=$('dispatchQuickPack').disabled=busy||loading;
  for(const id of ['dispatchUser','dispatchState','dispatchSearch','dispatchScanCode','dispatchCamera'])$(id).disabled=busy;
  selection();renderBatches();pagination('dispatchPagination',listMeta,n=>{page=n;void refresh();});pagination('dispatchBatchPagination',batchMeta,n=>{batchPage=n;batchToken='';void refresh();});
 }
 function renderBatches(){
  $('dispatchBatches').replaceChildren();const batches=new Map();for(const row of batchRows)if(row.batch_id&&(!$('dispatchUser').value||row.participant_id===$('dispatchUser').value)){if(!batches.has(row.batch_id))batches.set(row.batch_id,[]);batches.get(row.batch_id).push(row);}
  for(const [id,units] of batches){const row=units[0],card=node('section','','pm-pool-card');const qrUrl=QslQr.url({record_kind:'postmark',return_batch:true,public_token:row.batch_token,tenant_id:row.owner==='root'?null:row.owner}),qr=node('div','','pm-unit-qr'),qrLink=node('a','打开寄回总包扫码页');qrLink.href=qrUrl;qrLink.target='_blank';qrLink.rel='noopener';qr.append(QslQr.create(qrUrl).svg,qrLink);const print=node('a','打印总包二维码／地址');print.href='shipments?batch='+row.batch_id;qr.append(print);card.append(qr);card.append(node('h3',row.batch_no+' · '+row.display_name+' · '+units.length+' 件','pm-wide'),node('p',row.batch_address,'pm-pre pm-wide'),node('p',units.map(u=>u.code).join('\n'),'pm-pre pm-wide'));
   if(row.batch_status==='sent')card.append(node('p','已寄出：'+row.dispatch_date+' · '+(row.tracking_number||'无单号'),'pm-wide'));
   else{
    const form=document.createElement('form');form.className='pm-toolbar pm-wide';const dateLabel=node('label','实际寄回日期'),date=document.createElement('input');date.setAttribute('data-date','');date.inputMode='numeric';date.maxLength=10;date.value=today();date.required=true;dateLabel.append(date);const trackLabel=node('label','单号（选填）'),track=document.createElement('input');track.maxLength=128;trackLabel.append(track);const send=node('button','登记已寄出','primary-button');send.type='submit';const cancel=node('button','取消待寄批次','text-button');cancel.type='button';send.disabled=cancel.disabled=busy||loading;form.append(dateLabel,trackLabel,send,cancel);dates(form);
    form.onsubmit=e=>{e.preventDefault();run(async()=>{if(!confirm('确认这 '+units.length+' 件已经实际寄出？登记后参与人不能再修改资料。'))return;await api('dispatch?id='+id,{method:'PUT',body:JSON.stringify({action:'send',revision:row.batch_revision,sent_date:PostmarkDateTime.parse(date.value,true)?.date,tracking_number:track.value})});await load({clear:true});});};
    cancel.onclick=()=>run(async()=>{if(!confirm('取消这个尚未寄出的批次？物品会回到待安排列表。'))return;await api('dispatch?id='+id,{method:'PUT',body:JSON.stringify({action:'cancel',revision:row.batch_revision})});await load({clear:true});});card.append(form);
   }$('dispatchBatches').append(card);
  }
 }
 let directoryController,directoryPage=1,directorySearch='';
 async function loadDirectory(search,requestedPage){
  directoryController?.abort();
  const controller=new AbortController();
  directoryController=controller;
  const prev=$('directoryPrev'),next=$('directoryNext'),status=$('directoryStatus');
  prev.disabled=next.disabled=true;
  status.textContent='正在查找参与人…';
  try{
   const data=await api(query('users',{q:search,page:requestedPage}),{signal:controller.signal});
   if(controller!==directoryController)return;
   const select=$('dispatchUser'),current=select.selectedOptions[0];
   const options=data.rows.map(person=>new Option(person.display_name+' · '+person.email,person.participant_id));
   if(current?.value&&!options.some(option=>option.value===current.value)){
    options.unshift(new Option(current.textContent,current.value));
   }
   const active=current?.value||'';
   select.replaceChildren(new Option('全部参与人',''),...options);
   select.value=active;
   directoryPage=data.page;
   directorySearch=search;
   status.textContent=data.total?'名单第 '+data.page+' / '+data.pages+' 页，共 '+data.total+' 人':'没有找到匹配的参与人';
   prev.disabled=data.page<=1;
   next.disabled=data.page>=data.pages;
  }catch(error){
   if(controller===directoryController&&error.name!=='AbortError')status.textContent=error.message+' 请重新查找。';
  }
 }
 $('directoryForm').onsubmit=event=>{
  event.preventDefault();
  void loadDirectory($('directorySearch').value.trim(),1);
 };
 $('directoryPrev').onclick=()=>loadDirectory(directorySearch,directoryPage-1);
 $('directoryNext').onclick=()=>loadDirectory(directorySearch,directoryPage+1);
 async function load({clear=false}={}){
  if(clear)selected.clear();clearTimeout(timer);controller?.abort();controller=new AbortController();const signal=controller.signal,current=++version;
  loading=true;rows=[];batchRows=[];render();
  const participant=$('dispatchUser').value;
  try{
   const [list,batches]=await Promise.all([
    api(query('list',{page,participant,state:$('dispatchState').value,q:$('dispatchSearch').value.trim()}),{signal}),
    api(query('batches',{page:batchPage,participant,token:batchToken}),{signal})
   ]);
   if(current!==version)return;
   rows=list.rows;listMeta=list;counts=list.counts;page=list.page;batchRows=batches.rows;batchMeta=batches;batchPage=batches.page;
  }catch(e){if(current===version&&e.name!=='AbortError'){counts={letters:0,total:0,batches:0,missing:0,ready:0,sent:0};throw e;}}
  finally{if(current===version){loading=false;render();}}
 }
 async function refresh(options){try{await load(options);}catch(e){$('dispatchStatus').textContent=e.message;}}
 async function run(work){if(busy||loading)return;busy=true;PostmarkScanner.stop();render();try{$('dispatchStatus').textContent='';await work();}catch(e){$('dispatchStatus').textContent=e.message;}finally{busy=false;render();}}
 function filters(){if(busy)return;page=1;batchPage=1;batchToken='';selected.clear();$('dispatchStatus').textContent='';void refresh();}
 $('dispatchRefresh').onclick=()=>{if(!busy){$('dispatchStatus').textContent='';void loadDirectory($('directorySearch').value.trim(),1);void refresh({clear:true});}};
 for(const id of ['dispatchUser','dispatchState'])$(id).onchange=filters;
 $('dispatchSearch').oninput=e=>{if(e.isComposing)return;clearTimeout(timer);controller?.abort();version++;loading=true;rows=[];batchRows=[];selected.clear();render();timer=setTimeout(filters,250);};
 $('dispatchSearch').oncompositionend=()=>$('dispatchSearch').dispatchEvent(new Event('input'));
 $('dispatchClear').onclick=()=>{selected.clear();render();};
 $('dispatchSelect').onclick=()=>{try{if(!$('dispatchUser').value)throw Error('请先选择一位参与人。');for(const row of rows.filter(r=>r.can_batch))choose(row);$('dispatchStatus').textContent='';}catch(e){$('dispatchStatus').textContent=e.message;}render();};
 $('dispatchQuickPack').onclick=()=>run(async()=>{const participant=$('dispatchUser').value;if(!participant)throw Error('请先选择一位参与人。');const picked=await api(query('ready',{participant}));if(!picked.length)throw Error('该用户暂无可寄件。');const addresses=[...new Set(picked.map(r=>r.return_address))];if(addresses.length!==1)throw Error('该用户的回信地址不一致，请先选择物品并明确填写本批地址。');await api('dispatch',{method:'POST',body:JSON.stringify({units:picked.map(r=>({id:r.id,revision:r.letter_revision})),return_address:addresses[0]})});batchPage=1;batchToken='';await load({clear:true});});
 $('dispatchCreate').onclick=()=>run(async()=>{const picked=[...selected.values()];if(!picked.length||new Set(picked.map(r=>r.participant_id)).size!==1)throw Error('请选择同一参与人的待寄件。');if(!$('dispatchAddress').value.trim())throw Error('请核对并填写本批回信地址。');await api('dispatch',{method:'POST',body:JSON.stringify({units:picked.map(r=>({id:r.id,revision:r.letter_revision})),return_address:$('dispatchAddress').value})});batchPage=1;batchToken='';await load({clear:true});});
 async function scanLoad(value){
  const scan=PostmarkScanner.parse(value);if(scan.package)PostmarkScanner.stop();
  scanQueue=scanQueue.catch(()=>{}).then(async()=>{
   if(busy)throw Error('正在保存，请稍后继续扫描。');const before=version;
   if(scan.package){
    if(!scan.batch)throw Error('扫描到原求戳总包，已停止；请在求戳信管理查看。');
    const result=await api(query('batches',{token:scan.token}));if(before!==version||busy)return;
    const row=result.rows[0];if(!row)throw Error('本账号未找到这个总包。');selected.clear();selectParticipant(row);batchToken=scan.token;page=batchPage=1;await load();$('dispatchStatus').textContent='已停止扫描，显示总包 '+row.batch_no+'，共 '+result.rows.length+' 件。';return;
   }
   const row=await api(query('unit',scan.token?{token:scan.token}:{code:scan.code}));if(before!==version||busy)return;
   if(selected.has(row.id)){$('dispatchStatus').textContent='已扫描，未重复计数，继续扫描。';return;}
   if(!row.can_batch)throw Error('此件不是可装入的套寄已收件。');
   if($('dispatchUser').value&&$('dispatchUser').value!==row.participant_id)throw Error('参与人不匹配，未装入。');
   choose(row);
   if($('dispatchUser').value!==row.participant_id){selectParticipant(row);page=batchPage=1;batchToken='';await load();}else render();
   $('dispatchStatus').textContent='已选择 '+selected.size+' 件，继续扫描，最后确认装入。';
  });
  try{await scanQueue;}catch(e){$('dispatchStatus').textContent=e.message;}
 }
 async function scan(value){try{await scanLoad(value);}catch(e){$('dispatchStatus').textContent=e.message;}}
 $('dispatchScanForm').onsubmit=e=>{e.preventDefault();const value=$('dispatchScanCode').value;$('dispatchScanCode').value='';void scan(value);};
 $('dispatchCamera').onclick=()=>PostmarkScanner.camera($('dispatchVideo'),scan,message=>$('dispatchStatus').textContent=message);$('dispatchStop').onclick=()=>PostmarkScanner.stop();
 void loadDirectory('',1);
 void refresh();
})();
