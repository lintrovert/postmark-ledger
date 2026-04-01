(() => {
 const $=id=>document.getElementById(id),token=new URLSearchParams(location.search).get('token')||'',path='letter-receive.php?token='+encodeURIComponent(token);let row;
 PostmarkUI.dates($('recoverForm'));$('returnedDate').value=PostmarkUI.today();
 function show(data){row=data;$('institution').textContent=data.institution_name;$('reference').textContent=data.letter_no;$('letterDetails').replaceChildren(...[['所求邮戳',data.requested_postmark||'—'],['寄出日期',data.sent_date||'尚未寄出']].flatMap(([k,v])=>[PostmarkUI.node('dt',k),PostmarkUI.node('dd',v)]));$('recoverForm').hidden=!!data.returned_date||!data.sent_date;$('recoverStatus').textContent=data.returned_date?'已于 '+data.returned_date+' 登记回收。':data.sent_date?'':'请先登记寄出日期。';$('editLink').hidden=false;$('editLink').href='index.html?letter='+data.id;}
 $('recoverForm').onsubmit=async e=>{e.preventDefault();const button=e.submitter;button.disabled=true;try{show(await PostmarkUI.api(path,{method:'POST',body:JSON.stringify({revision:row.revision,returned_date:PostmarkDateTime.parse($('returnedDate').value,true)?.date})}));}catch(error){$('recoverStatus').textContent=error.message;}finally{button.disabled=false;}};
 if(!/^[a-f0-9]{32}$/.test(token)){$('institution').textContent='回收二维码无效';return;}
 PostmarkUI.api(path).then(show).catch(e=>{$('institution').textContent='无法读取求戳信';$('recoverStatus').textContent=e.message;});
})();
