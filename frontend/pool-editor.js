window.PostmarkPool=(()=>{
 const {api,node,dates,today}=PostmarkUI,$=id=>document.getElementById(id);
 let data=null,items=[],members=[],dirty=false,busy=false,version=0,preview=null;let packageMode=false,selectedUnits=new Set(),scannedUnits=new Set(),pendingPackageToken=null;
 let scanQueue=Promise.resolve(),pendingScans=0,packageBarrier=null;
 const failedReceipts=new Map();
 function showFailedReceipts(){
  const notice=$('poolFailedReceipts');
  notice.hidden=failedReceipts.size===0;
  notice.textContent=notice.hidden?'':'请重新核对或扫描以下实物：'+[...failedReceipts.values()].join('；');
 }
 const labels={pending:'待发送',sending:'发送中',sent:'已提交发信服务',failed:'连接失败',unknown:'结果待核查'};
 const unitLabels={waiting:'待核收',missing:'缺失',lost:'遗失',damaged:'损坏',resend:'补寄',direct:'实寄，参与人直收',delivered:'参与人已签收',received:'已收到',batched:'待寄批次',sent:'已寄回'};
 function field(label,value,type,change,max=128){
  const wrap=node('label',label),input=document.createElement(type==='textarea'?'textarea':'input');if(type!=='textarea')input.type=type;else input.rows=2;
  input.value=value??'';if(type==='number'){input.min='0';input.max='1000';input.step='1';}else input.maxLength=max;
  input.oninput=()=>{change(type==='number'?Number(input.value):input.value);markDirty();summary();};wrap.append(input);return wrap;
 }
 function markDirty(){dirty=true;preview=null;$('poolPreview').replaceChildren();$('poolConfirm').hidden=true;}
 function summary(){
  $('poolSummary').replaceChildren();items.forEach((item,i)=>{const assigned=members.reduce((s,m)=>s+(m.quantities[i]||0),0);$('poolSummary').append(node('li',`${item.stamp_name||'邮戳'} / ${item.name||'载体'}：总计 ${item.quantity||0}，分配 ${assigned}，自留 ${(item.quantity||0)-assigned}`));document.querySelectorAll(`[data-item-index="${i}"]`).forEach(el=>el.firstChild.textContent=(item.stamp_name||'邮戳')+' / '+(item.name||'载体'));});
  $('poolCount').textContent=`${items.length} 种载体明细 · ${members.length} 位参与人`;
 }
 function render(){
  $('poolItems').replaceChildren();$('poolMembers').replaceChildren();
  items.forEach((item,i)=>{
   const card=node('div','','pm-pool-card');card.append(field('戳名',item.stamp_name,'text',v=>item.stamp_name=v,160),field('戳号（单戳留空）',item.stamp_number,'text',v=>item.stamp_number=v,32),field('载体类型，如戳卡／明信片',item.name,'text',v=>item.name=v,32),field('总件数',item.quantity,'number',v=>item.quantity=v));
   const modeLabel=node('label','寄送方式'),mode=document.createElement('select');mode.add(new Option('套寄（与戳卡同流程）','enclosed'));mode.add(new Option('实寄（明信片／信封直接给参与人）','direct'));mode.value=item.mailing_mode||'enclosed';mode.disabled=!!item.id;mode.onchange=()=>{item.mailing_mode=mode.value;markDirty();};modeLabel.append(mode);card.append(modeLabel);if(item.id)card.querySelectorAll('input[type=text]').forEach(el=>el.disabled=true);
   const remove=node('button','删除载体行','text-button');remove.type='button';remove.onclick=()=>{if(!confirm('删除此行及尚未寄出的逐件编码？'))return;items.splice(i,1);members.forEach(m=>m.quantities.splice(i,1));markDirty();render();};card.append(remove);$('poolItems').append(card);
  });
  members.forEach((member,i)=>{
   const card=node('div','','pm-pool-card');card.append(node('small',member.user_id||'保存后按邮箱生成稳定用户 ID','pm-wide'),field('参与人姓名',member.display_name,'text',v=>member.display_name=v),field('邮箱',member.email,'email',v=>member.email=v,254),field('回信地址',member.return_address,'textarea',v=>member.return_address=v,2000));
   items.forEach((item,j)=>{const entry=field((item.stamp_name||'邮戳')+' / '+(item.name||'载体'),member.quantities[j]||0,'number',v=>member.quantities[j]=v);entry.dataset.itemIndex=j;card.append(entry);});
   const remove=node('button','移除参与人','text-button');remove.type='button';remove.onclick=()=>{members.splice(i,1);markDirty();render();};card.append(remove);$('poolMembers').append(card);
  });
  for(const [id,key] of [['poolCodeDate','code_date'],['poolStampType','stamp_type'],['poolExpected','expected_send_date'],['poolWechat','contact_wechat'],['poolPhone','contact_phone'],['poolContactAddress','contact_address']])$(id).value=data.plan[key]||'';
  $('poolContactEnabled').checked=data.plan.contact_enabled;
  $('poolContents').disabled=data.locked;$('poolCodeDate').disabled=!!data.units.length;$('poolStampType').disabled=!!data.units.length;$('poolExpected').disabled=data.notice_locked;
  $('poolLockHint').textContent=data.locked?'已寄出或已开始核收，载体和分配已锁定。参与人仍可在寄回前修改自己的地址。':'单寄、合寄共用此明细；不分配给参与人的件归自己。编码一旦生成，不随日期或名称修改。';
  summary();renderUnits();renderNotices();$('poolPreview').replaceChildren();$('poolConfirm').hidden=true;preview=null;
 }
 function renderUnits(){
  $('poolUnits').replaceChildren();const missing=data.missing_count;
  $('poolReceiptStatus').textContent=missing?`缺失 ${missing} 件，待补收`:`套寄 ${data.managed_count} 件，实寄 ${data.direct_count} 件（不计入核收）；已收到 ${data.managed_count-data.waiting_count} 件，待核对 ${data.waiting_count} 件`;
  $('poolReceiptStatus').classList.toggle('pm-missing',missing>0);
  $('poolFinish').hidden=data.plan.inventory_closed||!data.units.length;$('poolFinish').disabled=!data.letter.sent_date;
  $('poolPrintUnits').href='shipments?units='+data.letter.id;$('poolPrintUnits').hidden=!data.units.length;
  for(const unit of data.units){
   const row=node('div','','pm-unit'+(unit.state==='missing'?' pm-missing':''));const owner=data.members.find(m=>m.id===unit.member_id);
   if(packageMode){const check=document.createElement('input');check.type='checkbox';check.checked=selectedUnits.has(unit.id);check.disabled=unit.mailing_mode==='direct'||unit.origin_status==='received';check.setAttribute('aria-label','核收 '+unit.code);check.onchange=()=>{if(check.checked)selectedUnits.add(unit.id);else selectedUnits.delete(unit.id);$('poolSelectionCount').textContent='已选 '+selectedUnits.size+' 件';};row.append(check);}row.append(node('strong',unit.code),node('span',(owner?.display_name||'自留')+' · '+unitLabels[unit.state]));const history=node('button','状态／历史','text-button');history.type='button';history.onclick=()=>UnitEventsUI.open(unit.id,data.letter.tenant_id||'root','origin',async()=>accept(await api(path())));row.append(history);if(!data.letter.sent_date){const remove=node('button','删除实物码','text-button');remove.type='button';remove.onclick=()=>act(async()=>{if(!confirm('删除此件？未打印时会重排，已打印则保留其他编号。'))return;accept(await api('unit-delete',{method:'DELETE',body:JSON.stringify({unit_id:unit.id,revision:data.letter.revision})}));});row.append(remove);}
   const qr=node('button','二维码','text-button');qr.type='button';qr.onclick=()=>{
    const existing=row.querySelector('.pm-unit-qr');if(existing){existing.remove();return;}
    const details=node('div','','pm-unit-qr'),url=QslQr.url({...data.letter,public_token:unit.public_token,unit:true}),link=node('a','打开公开信息页');link.href=url;link.target='_blank';link.rel='noopener';details.append(QslQr.create(url).svg,link);row.append(details);
   };row.append(qr);$('poolUnits').append(row);
  }
  $('poolSelectionCount').textContent=packageMode?'总包选择模式 · 已选 '+selectedUnits.size+' 件':'直接连续核收模式';$('poolConfirmSelection').hidden=!packageMode;
  $('poolMessages').replaceChildren();for(const message of data.messages){const box=node('div','','pm-pool-notice');box.append(node('small',(message.code||'总包留言')+' · '+message.created_at),node('p',message.message,'pm-pre'));$('poolMessages').append(box);}
 }
 function renderNotices(){
  $('poolNotices').replaceChildren();
  for(const member of data?.members||[]){if(!member.notice_status)continue;const row=node('div','','pm-pool-notice');row.append(node('strong',member.display_name+' · '+member.email),node('p',labels[member.notice_status]));if(member.last_error)row.append(node('p',member.last_error));
   const uncertain=member.notice_status==='unknown'||member.notice_status==='sending'&&member.stale;
   if(['pending','failed'].includes(member.notice_status)||uncertain){const button=node('button',uncertain?'核查后重试':member.notice_status==='pending'?'继续发送':'重试');button.type='button';button.disabled=busy||!data.mail_enabled;button.onclick=()=>act(async()=>{if(!confirm(uncertain?'请核查收件箱；再次发送可能重复，确定重试？':'向 '+member.email+' 发送通知？'))return;accept(await api(path(),{method:'POST',body:JSON.stringify({action:member.notice_status==='pending'?'dispatch':'retry',member_id:member.id,confirm_unknown:uncertain})}));});row.append(button);}
   $('poolNotices').append(row);
  }
 }
 const path=()=> 'letter-pool?letter_id='+data.letter.id;
 function accept(value){data=value;items=value.items.map(i=>({...i}));members=value.members.map(m=>({...m,quantities:items.map(item=>m.allocations.find(a=>a.item_id===item.id)?.quantity||0)}));dirty=false;render();
  if(failedReceipts.size){
   for(const unit of value.units)if(unit.origin_status==='received')failedReceipts.delete(unit.id);
   showFailedReceipts();
  }
  document.dispatchEvent(new CustomEvent('pool-saved',{detail:{...value.letter,has_units:value.units.length>0}}));}
 async function act(work){
  if(busy||pendingScans||!data)return;
  busy=true;$('poolBody').inert=true;try{await work();}catch(e){$('poolStatus').textContent=e.message;}finally{busy=false;$('poolBody').inert=false;renderNotices();}
 }
 async function open(letter){
  if(!$('poolEditor'))return;PostmarkScanner.stop();const request=++version;data=null;dirty=false;packageMode=false;selectedUnits.clear();scannedUnits.clear();failedReceipts.clear();showFailedReceipts();$('poolEditor').hidden=!letter;if(!letter)return;
  $('poolBody').inert=true;$('poolStatus').textContent='正在读取明细…';
  try{const value=await api('letter-pool?letter_id='+letter.id);if(request!==version)return;accept(value);$('poolStatus').textContent='';$('poolBody').inert=false;if(pendingPackageToken===letter.public_token){pendingPackageToken=null;$('poolOpenPackage').click();}}catch(e){if(request===version)$('poolStatus').textContent=e.message+' 请关闭后重新打开记录。';}
 }
 function mount(){
  if(!$('poolEditor'))return;dates($('poolEditor'));
  $('poolAddItem').onclick=()=>{items.push({name:'戳卡',stamp_name:data.letter.requested_postmark||'',stamp_number:'',quantity:1});members.forEach(m=>m.quantities.push(0));markDirty();render();};
  $('poolAddMember').onclick=()=>{members.push({display_name:'',email:'',return_address:'',quantities:items.map(()=>0)});markDirty();render();};
  for(const [id,key] of [['poolCodeDate','code_date'],['poolStampType','stamp_type'],['poolExpected','expected_send_date'],['poolWechat','contact_wechat'],['poolPhone','contact_phone'],['poolContactAddress','contact_address']])$(id).addEventListener('input',()=>{data.plan[key]=$(id).value;markDirty();});
  $('poolContactEnabled').onchange=()=>{data.plan.contact_enabled=$('poolContactEnabled').checked;markDirty();};
  $('poolSave').onclick=()=>act(async()=>{
   for(const id of ['poolCodeDate','poolExpected'])if(!$(id).reportValidity())return;
   const plan={...data.plan,code_date:PostmarkDateTime.parse($('poolCodeDate').value,true)?.date,expected_send_date:$('poolExpected').value?PostmarkDateTime.parse($('poolExpected').value,true)?.date:null};
   const input={revision:data.letter.revision,plan};if(!data.locked){input.items=items.map(({id=0,name,stamp_name,stamp_number,mailing_mode='enclosed',quantity})=>({id,name,stamp_name,stamp_number,mailing_mode,quantity}));input.members=members.map(({display_name,email,return_address,quantities})=>({display_name,email,return_address,quantities}));}
   accept(await api(path(),{method:'PUT',body:JSON.stringify(input)}));$('poolStatus').textContent='已保存明细和公开设置，未发送邮件。';
  });
  $('poolReload').onclick=()=>{if(busy||pendingScans||dirty&&!confirm('放弃未保存的明细并重新读取？'))return;open(data?.letter);};
  async function processScan(scan,session){
    if(session!==version)return;
    if(dirty||window.PostmarkLetterDirty?.())throw Error('请先保存修改，再继续核收。');
    if(scan.batch)throw Error('这是寄回参与人的总包，请使用参与人签收工具。');
    if(scan.package){if(scan.token!==data.letter.public_token){$('poolStatus').textContent='已停止扫描：这是其他总包，正在打开对应信息。';await window.PostmarkOpenPackage(scan.token);return;}
     const result=await api('unit-receive',{method:'POST',body:JSON.stringify({...scan,confirmed:true})});if(session!==version)return;packageMode=true;selectedUnits.clear();scannedUnits.clear();accept(result);$('poolStatus').textContent='总包已妥收。明细默认全不选，可勾选或连续扫码选择后统一确认。';return;
    }
    const unit=data.units.find(u=>scan.token?u.public_token===scan.token:u.code===scan.code);
    if(!unit){$('poolStatus').textContent='总包不匹配，未加入，继续扫描。';return;}
    if(scannedUnits.has(unit.id)||selectedUnits.has(unit.id)){ $('poolStatus').textContent='已扫描，未重复计数，继续扫描。';return; }
    if(unit.mailing_mode==='direct'){ $('poolStatus').textContent='实寄件由参与人直接签收，不计入总包核收。';return; }
    if(packageMode){scannedUnits.add(unit.id);if(unit.origin_status!=='received')selectedUnits.add(unit.id);renderUnits();$('poolStatus').textContent=unit.origin_status==='received'?'此件已签收，继续扫描。':'已选 '+selectedUnits.size+' 件，继续扫描；完成后统一确认。';return;}
    let result;
    try{
     result=await api('unit-receive',{method:'POST',body:JSON.stringify({...scan,confirmed:true})});
    }catch(error){
     if(session===version){failedReceipts.set(unit.id,unit.code);showFailedReceipts();}
     throw error;
    }
    if(session!==version)return;
    scannedUnits.add(unit.id);accept(result);$('poolStatus').textContent=unit.code+' 已签收，继续扫描。';
  }
  function scanValue(value){
   let scan;
   try{scan=PostmarkScanner.parse(value);}catch(error){$('poolStatus').textContent=error.message;return;}
   if(scan.package)PostmarkScanner.stop();
   if(!data||busy||packageBarrier===version){$('poolStatus').textContent='正在读取或核对总包，请稍后再扫。';return;}
   const session=version;
   if(scan.package)packageBarrier=session;
   pendingScans++;
   $('poolContents').inert=true;
   scanQueue=scanQueue.then(()=>processScan(scan,session)).catch(error=>{
    if(session===version)$('poolStatus').textContent=error.message;
   }).finally(()=>{
    pendingScans--;
    if(scan.package&&packageBarrier===session)packageBarrier=null;
    if(!pendingScans){$('poolContents').inert=false;if(session===version)$('poolScanCode').focus();}
   });
   return scanQueue;
  }
  $('poolScanForm').onsubmit=e=>{e.preventDefault();const input=$('poolScanCode'),value=input.value;input.value='';void scanValue(value);};
  $('poolCamera').onclick=()=>PostmarkScanner.camera($('poolVideo'),scanValue,message=>$('poolStatus').textContent=message);
  $('poolStopScan').onclick=()=>{PostmarkScanner.stop();$('poolStatus').textContent='已停止摄像头扫描。';};
  $('poolOpenPackage').onclick=()=>{void scanValue(QslQr.url(data.letter));};
  $('poolConfirmSelection').onclick=()=>act(async()=>{if(!selectedUnits.size)throw Error('请先勾选或扫描选择本包单件。');const result=await api('unit-receive',{method:'POST',body:JSON.stringify({token:data.letter.public_token,package:true,unit_ids:[...selectedUnits],confirmed:true})});selectedUnits.clear();accept(result);$('poolStatus').textContent='所选件已统一签收。';});
  $('poolFinish').onclick=()=>act(async()=>{if(dirty)throw Error('请先保存明细。');if(!confirm(`结束本封核收？尚未收到的 ${data.waiting_count} 件将标记缺失；此操作不发邮件。`))return;await api('letter-receive?token='+data.letter.public_token,{method:'POST',body:JSON.stringify({revision:data.letter.revision,returned_date:today()})});accept(await api(path()));$('poolStatus').textContent='已结束整封核收，未收到的件已标记缺失。';});
  $('poolPreviewButton').onclick=()=>act(async()=>{
   if(dirty)throw Error('请先保存明细。');preview=await api(path()+'&preview=1');$('poolPreview').replaceChildren();
   for(const notice of preview.notices){const details=node('details','');details.append(node('summary',notice.email+' · '+notice.subject),node('pre',notice.body,'pm-pre'));$('poolPreview').append(details);}
   $('poolConfirm').hidden=!preview.notices.some(n=>n.status==='draft');$('poolConfirm').disabled=!data.mail_enabled;$('poolStatus').textContent=data.mail_enabled?'请核对地址、逐件状态及预计寄回日期，再确认发送。':'可预览；通知或 SMTP 未启用，请检查邮件模板设置。';
  });
  $('poolConfirm').onclick=()=>act(async()=>{
   if(!preview||dirty||!confirm('确认向所列参与人发送回收及预计寄回通知？'))return;
   const queued=await api(path(),{method:'POST',body:JSON.stringify({action:'queue',revision:preview.revision,preview_digest:preview.digest,confirmed:true})});accept(queued);
   for(const member of queued.members)if(member.notice_status==='pending')accept(await api(path(),{method:'POST',body:JSON.stringify({action:'dispatch',member_id:member.id})}));
   $('poolStatus').textContent='通知已处理，请核对各参与人状态；已提交不代表已进入收件箱。';
  });
 }
 document.addEventListener('DOMContentLoaded',mount);
 return {open,queuePackage(token){pendingPackageToken=token;},get dirty(){return dirty;},get busy(){return busy||pendingScans>0;},close(){version++;dirty=false;window.PostmarkScanner?.stop();}};
})();
