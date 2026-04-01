(() => {
 const $=id=>document.getElementById(id),params=new URLSearchParams(location.search),token=params.get('token')||'',tenant=params.get('tenant');
 const query=new URLSearchParams({token});if(tenant)query.set('tenant',tenant);const path='letter-public.php?'+query;
 function show(data){
  $('subject').textContent=data.postcard_subject||'明信片';$('reference').textContent=data.letter_no;
  $('confirmForm').hidden=!!data.delivered_date||!data.sent_date;
  $('publicStatus').textContent=data.delivered_date?'已于 '+data.delivered_date+' 签收，谢谢！':data.sent_date?'请确认已收到这张明信片。':'这张明信片尚未登记寄出。';
  $('returnDetails').hidden=!data.delivered_date||!data.return_address;$('returnAddress').textContent=data.return_address||'';
 }
 $('confirmForm').onsubmit=async e=>{e.preventDefault();const button=e.submitter;button.disabled=true;try{show(await PostmarkUI.api(path,{publicRequest:true,method:'POST',body:JSON.stringify({message:$('message').value})}));}catch(error){$('publicStatus').textContent=error.message;}finally{button.disabled=false;}};
 if(!/^[a-f0-9]{32}$/.test(token)){$('subject').textContent='二维码无效';return;}
 PostmarkUI.api(path,{publicRequest:true}).then(show).catch(e=>{$('subject').textContent='无法读取明信片';$('publicStatus').textContent=e.message;});
})();
