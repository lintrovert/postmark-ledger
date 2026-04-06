(()=>{
 const {api,node}=PostmarkUI,$=id=>document.getElementById(id),params=new URLSearchParams(location.search),token=params.get('token')||'';
 const query=new URLSearchParams({token});if(params.get('unit')==='1')query.set('unit','1');if(params.get('tenant'))query.set('tenant',params.get('tenant'));
 const path='postmark-public.php?'+query;
 $('parcelMessage').hidden=true;
 api(path,{publicRequest:true}).then(data=>{
  $('parcelTitle').textContent=(data.package?'总包':'单件')+'求戳信息';
  const l=data.letter;for(const [label,value] of [['求戳信',l.letter_no],['寄出日期',l.sent_date||'尚未寄出'],['所求邮戳',l.requested_postmark],['求戳机构',l.institution_name],...(l.participant_mode?[['回收时间',l.returned_date],['发起人 ID',l.sender_id]]:[['求戳地址',l.address]])])$('parcelInfo').append(node('dt',label),node('dd',value||'—','pm-pre'));
  const groups=new Map();for(const item of data.items){const key=(item.stamp_name||l.requested_postmark)+(item.stamp_number?'（'+item.stamp_number+'）':'')+' / '+item.carrier;groups.set(key,(groups.get(key)||0)+1);const row=node('div','','pm-unit');row.append(node('strong',item.display_code),node('span',key+(item.mailing_mode==='direct'?' · 实寄':' · 套寄')+(l.participant_mode?' · 回收 '+(item.received_date||l.returned_date||'—')+' · 分发 '+(item.dispatch_date||'—'):'')));$('parcelItems').append(row);}
  $('parcelCount').textContent='共 '+data.items.length+' 件。'+[...groups].map(([k,n])=>k+'：'+n+' 件').join('；');
  for(const [key,label] of [['wechat','微信号'],['phone','手机号'],['address','联系地址']])if(data.contact[key]){$('parcelContact').hidden=false;$('parcelContacts').append(node('dt',label),node('dd',data.contact[key],'pm-pre'));}
  $('parcelMessage').hidden=false;
 }).catch(e=>$('parcelStatus').textContent=e.message);
 $('parcelMessage').onsubmit=async e=>{e.preventDefault();const button=e.submitter;button.disabled=true;try{const data=await api(path,{publicRequest:true,method:'POST',body:JSON.stringify({message:$('message').value})});$('messageStatus').textContent=data.message;$('message').value='';}catch(e){$('messageStatus').textContent=e.message;}finally{button.disabled=false;}};
})();
