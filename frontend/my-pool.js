(()=>{
 const {api,node}=PostmarkUI,$=id=>document.getElementById(id);let dirty=false,busy=false;
 const labels={waiting:'待核收',missing:'缺失',received:'待寄回',batched:'待寄批次',sent:'已寄回',delivered:'已签收',direct:'实寄，待直接签收',lost:'遗失',damaged:'损坏',resend:'补寄'};
 function render(data){
  dirty=false;$('myPoolRecords').replaceChildren();$('verifyPoolEmail').hidden=data.verified;
  $('myPoolStatus').textContent=!data.verified?'请先验证账号邮箱，再查看参与记录。':data.rows.length?'用户 ID：'+data.user_id:'邮箱已验证，暂无匹配记录。用户 ID：'+data.user_id;
  for(const row of data.rows){
   const card=node('section','','pm-pool-card'),title=node('h2',row.letter_no+' · '+row.requested_postmark,'pm-wide'),form=document.createElement('form');form.className='pm-fields pm-wide';
   card.append(title,node('p',`共 ${row.units.length} 件 · 缺失 ${row.units.filter(u=>u.state==='missing').length} 件 · 已寄回 ${row.units.filter(u=>u.state==='sent').length} 件`,'pm-wide'),node('p','求戳信寄出：'+(row.sent_date||'尚未寄出')+'；预计寄回：'+(row.expected_send_date||'待安排'),'pm-wide'));
   const addressLabel=node('label','回信地址','pm-wide'),address=document.createElement('textarea');address.value=row.return_address;address.rows=2;address.maxLength=2000;address.required=true;address.disabled=!row.can_edit_address;addressLabel.append(address);form.append(addressLabel);
   const inputs=[];for(const item of row.items){const wrap=node('label',item.name),input=document.createElement('input');input.type='number';input.min=0;input.max=1000;input.step=1;input.value=item.quantity;input.disabled=!row.can_edit_quantity;input.required=true;wrap.append(input);form.append(wrap);inputs.push([item.item_id,input]);}
   const status=node('p','','pm-wide');status.setAttribute('role','status');const save=node('button','保存我的地址／数量','primary-button');save.type='submit';save.disabled=!row.can_edit_address;
   form.append(save,status);form.oninput=()=>dirty=true;
   form.onsubmit=async e=>{e.preventDefault();if(busy)return;busy=true;save.disabled=true;$('myPoolRefresh').disabled=true;form.inert=true;
    const input={owner:row.owner,letter_id:row.letter_id,revision:row.revision,return_address:address.value};if(row.can_edit_quantity)input.quantities=inputs.map(([item_id,el])=>({item_id,quantity:Number(el.value)}));
    try{const data=await api('my-pool.php',{method:'PUT',body:JSON.stringify(input)});render(data);$('myPoolStatus').textContent='已保存自己的资料。';}catch(e){status.textContent=e.message;save.disabled=false;}finally{busy=false;form.inert=false;$('myPoolRefresh').disabled=false;}
   };
   const list=node('div','','pm-wide');for(const unit of row.units){const line=node('div','','pm-unit'+(unit.state==='missing'?' pm-missing':''));line.append(node('strong',unit.code),node('span',labels[unit.state]+(unit.batch_no?' · '+unit.batch_no:'')+(unit.dispatch_date?' · '+unit.dispatch_date:'')+(unit.tracking_number?' · '+unit.tracking_number:'')));const history=node('button','状态／历史','text-button');history.type='button';history.onclick=()=>UnitEventsUI.open(unit.unit_id,row.owner,'recipient',async()=>render(await api('my-pool.php')));line.append(history);list.append(line);}card.append(form,list);$('myPoolRecords').append(card);
  }
 }
 async function load(){if(busy||dirty&&!confirm('放弃未保存的修改并刷新？'))return;$('myPoolRefresh').disabled=true;try{render(await api('my-pool.php'));}catch(e){$('myPoolStatus').textContent=e.message;}finally{$('myPoolRefresh').disabled=false;}}
 let scanning=false;const scanned=new Set();async function receiveScan(value){if(scanning)return;scanning=true;try{if(dirty)throw Error('请先保存地址或数量修改。');const scan=PostmarkScanner.parse(value,true);if(!scan.token)throw Error('请扫描或粘贴二维码链接。');if(scan.package){PostmarkScanner.stop();if(!scan.batch)throw Error('这是原求戳总包，请扫描寄回总包或属于您的单件。');if(!confirm('这是寄回总包，是否确认全部装入件已收到？'))return;}const key=scan.owner+':'+scan.token;if(scanned.has(key)){$('participantScanStatus').textContent='已扫描，不重复计数，继续扫描。';return;}const result=await api('participant-receive.php',{method:'POST',body:JSON.stringify({owner:scan.owner,token:scan.token,batch:scan.batch,confirmed:true})});scanned.add(key);$('participantScanStatus').textContent=result.message;render(await api('my-pool.php'));}catch(e){$('participantScanStatus').textContent=e.message;}finally{scanning=false;$('participantScan').value='';$('participantScan').focus();}}
 $('participantScanForm').onsubmit=e=>{e.preventDefault();void receiveScan($('participantScan').value);};$('participantCamera').onclick=()=>PostmarkScanner.camera($('participantVideo'),receiveScan,message=>$('participantScanStatus').textContent=message);$('participantStop').onclick=()=>PostmarkScanner.stop();
 window.addEventListener('beforeunload',e=>{if(dirty){e.preventDefault();e.returnValue='';}});$('myPoolRefresh').onclick=load;load();
})();
