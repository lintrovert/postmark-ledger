(()=>{
 const {api,node}=PostmarkUI,$=id=>document.getElementById(id),dirty=new Set(),records=new Map(),scanned=new Set();
 const labels={waiting:'待核收',missing:'缺失',received:'待寄回',batched:'待寄批次',sent:'已寄回',delivered:'已签收',direct:'实寄，待直接签收',lost:'遗失',damaged:'损坏',resend:'补寄'};
 let busy=false,loading=false,verified=false,version=0,controller,timer,page=1,applied={q:'',state:''},meta={page:1,pages:1,total:0,unit_total:0},scanPending=0,scanQueue=Promise.resolve();
 const key=row=>row.owner+':'+row.letter_id;
 function controls(){
  $('myPoolRefresh').disabled=busy||loading||scanPending>0;
  for(const id of ['myPoolSearch','myPoolState'])$(id).disabled=busy||scanPending>0;
  $('myPoolPrev').disabled=busy||loading||scanPending>0||meta.page<=1;$('myPoolNext').disabled=busy||loading||scanPending>0||meta.page>=meta.pages;
  for(const ctx of records.values()){ctx.body.inert=busy||scanPending>0;ctx.toggle.disabled=busy||scanPending>0;}
  $('participantScan').disabled=busy||!verified;$('participantCamera').disabled=busy||!verified||scanPending>0;
  $('participantScanForm').querySelector('[type=submit]').disabled=busy||!verified;
 }
 function summary(ctx,row){
  const count=row.unit_count,missing=row.missing_count,sent=row.sent_count,delivered=row.delivered_count;
  ctx.summary.textContent='共 '+count+' 件 · 缺失 '+missing+' 件 · 已寄回 '+sent+' 件 · 已签收 '+delivered+' 件';
 }
 function renderDetail(ctx,row){
  dirty.delete(ctx.key);ctx.body.replaceChildren();summary(ctx,row);ctx.row=row;
  const form=document.createElement('form');form.className='pm-fields';
  const addressLabel=node('label','回信地址','pm-wide'),address=document.createElement('textarea');address.value=row.return_address;address.rows=2;address.maxLength=2000;address.required=true;address.disabled=!row.can_edit_address;addressLabel.append(address);form.append(addressLabel);
  const inputs=[];for(const item of row.items){const wrap=node('label',item.name),input=document.createElement('input');input.type='number';input.min=0;input.max=1000;input.step=1;input.value=item.quantity;input.disabled=!row.can_edit_quantity;input.required=true;wrap.append(input);form.append(wrap);inputs.push([item.item_id,input]);}
  const status=node('p','','pm-wide');status.setAttribute('role','status');const save=node('button','保存我的地址／数量','primary-button');save.type='submit';save.disabled=!row.can_edit_address;
  form.append(save,status);form.oninput=()=>dirty.add(ctx.key);
  form.onsubmit=async e=>{e.preventDefault();if(busy||scanPending)return;ctx.controller?.abort();busy=true;controls();
   const input={owner:row.owner,letter_id:row.letter_id,revision:row.revision,return_address:address.value};if(row.can_edit_quantity)input.quantities=inputs.map(([item_id,el])=>({item_id,quantity:Number(el.value)}));
   try{const data=await api('my-pool?unit_page='+ctx.unitPage,{method:'PUT',body:JSON.stringify(input)});if(records.get(ctx.key)!==ctx)return;renderDetail(ctx,data.rows[0]);$('myPoolStatus').textContent='已保存自己的资料。';}
   catch(e){status.textContent=e.message;}finally{busy=false;controls();}
  };
  const list=node('div','');
  ctx.body.append(form,list);
  renderUnits(ctx,list,row,status);
  controls();
 }
 function detailUrl(ctx,unitPage){
  return 'my-pool?'+new URLSearchParams({view:'detail',owner:ctx.row.owner,letter_id:ctx.row.letter_id,unit_page:unitPage});
 }
 function renderUnits(ctx,list,row,status){
  ctx.unitPage=row.unit_page||1;
  list.replaceChildren();
  if(row.unit_pages>1){
   const nav=node('div','','pm-toolbar'),prev=node('button','实物上一页'),next=node('button','实物下一页');
   prev.type=next.type='button';
   prev.disabled=ctx.unitPage===1;
   next.disabled=ctx.unitPage===row.unit_pages;
   nav.append(prev,node('span','实物第 '+ctx.unitPage+' / '+row.unit_pages+' 页'),next);
   list.append(nav);
   const turn=async step=>{
    ctx.controller?.abort();
    const current=new AbortController();
    ctx.controller=current;
    nav.inert=true;
    try{
     const data=await api(detailUrl(ctx,ctx.unitPage+step),{signal:current.signal});
     if(!list.isConnected||current!==ctx.controller||current.signal.aborted)return;
     const fresh=data.rows[0];
     if(fresh.revision!==ctx.row.revision){
      if(dirty.has(ctx.key)){status.textContent='参与资料已更新。当前草稿已保留，请核对后刷新。';return;}
      renderDetail(ctx,fresh);
     }else{
      renderUnits(ctx,list,fresh,status);
     }
    }catch(error){if(!current.signal.aborted)status.textContent=error.message;}
    finally{nav.inert=false;}
   };
   prev.onclick=()=>turn(-1);
   next.onclick=()=>turn(1);
  }
  for(const unit of row.units){
   const line=node('div','','pm-unit'+(unit.state==='missing'?' pm-missing':''));
   const info=[labels[unit.state],unit.batch_no,unit.dispatch_date,unit.tracking_number].filter(Boolean);
   const history=node('button','状态／历史','text-button');
   history.type='button';
   history.onclick=()=>{
    if(dirty.has(ctx.key)){status.textContent='请先保存本封信的地址或数量修改。';return;}
    UnitEventsUI.open(unit.unit_id,row.owner,'recipient',()=>openDetails(ctx,true));
   };
   line.append(node('strong',unit.code),node('span',info.join(' · ')),history);
   list.append(line);
  }
  if(!row.units.length)list.append(node('p','尚未分配实物'));
 }
 async function openDetails(ctx,refresh=false){
  if(records.get(ctx.key)!==ctx)return;
  if(ctx.open&&!refresh){
   if(dirty.has(ctx.key)&&!confirm('放弃这封信未保存的修改并收起？'))return;
   dirty.delete(ctx.key);ctx.open=false;ctx.controller?.abort();ctx.body.replaceChildren();ctx.body.hidden=true;ctx.toggle.textContent='查看明细／修改资料';ctx.toggle.setAttribute('aria-expanded','false');return;
  }
  ctx.open=true;ctx.body.hidden=false;ctx.toggle.textContent='收起明细';ctx.toggle.setAttribute('aria-expanded','true');ctx.controller?.abort();const current=new AbortController();ctx.controller=current;ctx.body.replaceChildren(node('p','正在读取明细…'));
  try{const data=await api(detailUrl(ctx,ctx.unitPage||1),{signal:current.signal});if(records.get(ctx.key)===ctx&&ctx.open&&ctx.controller===current)renderDetail(ctx,data.rows[0]);}
  catch(e){if(e.name==='AbortError'||records.get(ctx.key)!==ctx||ctx.controller!==current)return;const retry=node('button','重试明细','text-button');retry.type='button';retry.onclick=()=>openDetails(ctx,true);ctx.body.replaceChildren(node('p',e.message),retry);}
 }
 function render(data){
  verified=data.verified;meta=data;page=data.page;$('verifyPoolEmail').hidden=verified;
  $('myPoolStatus').textContent=!verified?'请先验证账号邮箱，再查看参与记录。':data.rows.length?'用户 ID：'+data.user_id:(applied.q||applied.state?'暂无符合条件的参与记录。':'邮箱已验证，暂无匹配记录。')+'用户 ID：'+data.user_id;
  $('myPoolCounts').textContent=verified?'本次查询共 '+data.total+' 封来源信件 · '+data.unit_total+' 件':'';
  $('myPoolPage').textContent='第 '+data.page+' / '+data.pages+' 页';
  for(const row of data.rows){const ctx={key:key(row),row,card:node('section','','pm-pool-card'),body:node('div','','pm-wide'),summary:node('p','','pm-wide'),toggle:node('button','查看明细／修改资料','text-button'),open:false};ctx.card.dataset.recordKey=ctx.key;ctx.toggle.type='button';ctx.toggle.setAttribute('aria-expanded','false');ctx.toggle.onclick=()=>void openDetails(ctx);ctx.body.hidden=true;summary(ctx,row);
   ctx.card.append(node('h2',row.letter_no+' · '+row.requested_postmark,'pm-wide'),node('p','发起人 ID：'+row.owner,'pm-wide'),ctx.summary,node('p','求戳信寄出：'+(row.sent_date||'尚未寄出')+'；预计寄回：'+(row.expected_send_date||'待安排'),'pm-wide'),ctx.toggle,ctx.body);records.set(ctx.key,ctx);$('myPoolRecords').append(ctx.card);
  }
 }
 function discard(){if(!dirty.size)return true;if(!confirm('放弃本页未保存的修改？'))return false;dirty.clear();return true;}
 async function load({internal=false,restore=[]}={}){
  if(!internal&&(busy||scanPending||!discard()))return false;
  clearTimeout(timer);$('myPoolSearch').value=applied.q;$('myPoolState').value=applied.state;controller?.abort();controller=new AbortController();const current=++version;
  for(const ctx of records.values())ctx.controller?.abort();records.clear();dirty.clear();$('myPoolRecords').replaceChildren();loading=true;$('myPoolStatus').textContent='正在读取参与记录…';controls();
  try{const data=await api('my-pool?'+new URLSearchParams({page,q:applied.q,state:applied.state}),{signal:controller.signal});if(current!==version)return false;render(data);
   await Promise.all(restore.map(({key,unitPage})=>{
    const ctx=records.get(key);
    if(ctx){ctx.unitPage=unitPage;return openDetails(ctx);}
   }));
   return true;
  }catch(e){if(current===version&&e.name!=='AbortError'){$('myPoolStatus').textContent=e.message;$('myPoolCounts').textContent='';}return false;}
  finally{if(current===version){loading=false;controls();}}
 }
 function filters(){if(busy||scanPending){clearTimeout(timer);timer=setTimeout(filters,250);return;}if(!discard()){$('myPoolSearch').value=applied.q;$('myPoolState').value=applied.state;return;}applied={q:$('myPoolSearch').value.trim(),state:$('myPoolState').value};page=1;void load();}
 $('myPoolSearch').oninput=e=>{if(e.isComposing)return;clearTimeout(timer);timer=setTimeout(filters,250);};$('myPoolSearch').oncompositionstart=()=>clearTimeout(timer);$('myPoolSearch').oncompositionend=()=>{clearTimeout(timer);timer=setTimeout(filters,250);};$('myPoolState').onchange=filters;
 for(const [id,step] of [['myPoolPrev',-1],['myPoolNext',1]])$(id).onclick=()=>{if(discard()){page=meta.page+step;void load();}};
 $('myPoolRefresh').onclick=()=>void load();
 async function receiveScan(value){
  let scan;try{scan=PostmarkScanner.parse(value,true);if(scan.package)PostmarkScanner.stop();if(busy)throw Error('正在保存，请稍后继续扫描。');if(dirty.size)throw Error('请先保存地址或数量修改。');if(!scan.token)throw Error('请扫描或粘贴二维码链接。');}
  catch(e){$('participantScanStatus').textContent=e.message;return;}
  scanPending++;controls();scanQueue=scanQueue.catch(()=>{}).then(async()=>{
   const scanKey=scan.owner+':'+scan.token;if(scanned.has(scanKey)){$('participantScanStatus').textContent='已扫描，不重复计数，继续扫描。';return;}
   if(scan.package){if(!scan.batch)throw Error('这是原求戳总包，请扫描寄回总包或属于您的单件。');if(!confirm('这是寄回总包，是否确认全部装入件已收到？'))return;}
   const result=await api('participant-receive',{method:'POST',body:JSON.stringify({owner:scan.owner,token:scan.token,batch:scan.batch,confirmed:true})});scanned.add(scanKey);$('participantScanStatus').textContent=result.message;
   const restore=[...records.values()].filter(c=>c.open).map(c=>({key:c.key,unitPage:c.unitPage}));
   await load({internal:true,restore});
  });
  try{await scanQueue;}catch(e){$('participantScanStatus').textContent=e.message;}finally{scanPending--;controls();$('participantScan').focus();}
 }
 $('participantScanForm').onsubmit=e=>{e.preventDefault();const value=$('participantScan').value;$('participantScan').value='';void receiveScan(value);};$('participantCamera').onclick=()=>PostmarkScanner.camera($('participantVideo'),receiveScan,message=>$('participantScanStatus').textContent=message);$('participantStop').onclick=()=>PostmarkScanner.stop();
 window.addEventListener('beforeunload',e=>{if(dirty.size){e.preventDefault();e.returnValue='';}});void load();
})();
