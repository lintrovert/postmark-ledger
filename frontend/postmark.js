(() => {
 const {api,node,dates,image,status}=PostmarkUI,$=id=>document.getElementById(id),kind=document.querySelector('[data-kind]').dataset.kind;
 const form=$('letterForm'),dialog=$('editor');let rows=[],current=null,dirty=false,busy=false,page=1,urls=[],imageVersion=0,loadVersion=0,total=0,pages=1,loading=false,loadError='',loadController,searchTimer;
 dates(form);
 function message(text){$('pageStatus').textContent=text;}
 function filtered(){const q=$('search').value.trim().toLocaleLowerCase();return rows.filter(r=>(!$('statusFilter').value||r.status===$('statusFilter').value)&&[r.letter_no,r.institution_name,r.requested_postmark,r.postcard_subject,r.tracking_number].join(' ').toLocaleLowerCase().includes(q));}
 function render(){
  const list=filtered(),pages=Math.max(1,Math.ceil(list.length/25));page=Math.min(page,pages);$('records').replaceChildren();
  for(const row of list.slice((page-1)*25,page*25)){
   const tr=node('tr',''),identity=node('td','');identity.append(node('strong',row.institution_name),node('small',row.letter_no));tr.append(identity);
   for(const value of [row.requested_postmark||row.postcard_subject||'—',status(row),row.sent_date||'—',(kind==='postcard'?row.delivered_date:row.returned_date)||'—'])tr.append(node('td',value));
   const actions=node('td',''),edit=node('button','编辑'),print=node('a','打印');edit.type='button';edit.onclick=()=>open(row);print.href='shipments.html?card='+row.id;actions.className='pm-row-actions';actions.append(edit,print);tr.append(actions);$('records').append(tr);
  }
  if(!list.length){const tr=node('tr',''),td=node('td','暂无记录');td.colSpan=6;tr.append(td);$('records').append(tr);}
  const prev=node('button','上一页'),next=node('button','下一页');prev.disabled=page===1;next.disabled=page===pages;prev.onclick=()=>{page--;render();};next.onclick=()=>{page++;render();};$('pagination').replaceChildren(prev,node('span',page+' / '+pages+' · '+list.length+' 封'),next);
 }
 async function load(){const version=++loadVersion;$('refresh').disabled=true;message('正在读取…');try{const result=await api('letters.php?kind='+kind);if(version!==loadVersion)return;rows=result;render();message('');}catch(e){if(version===loadVersion)message(e.message);}finally{if(version===loadVersion)$('refresh').disabled=false;}}
 function clearImages(){imageVersion++;urls.forEach(URL.revokeObjectURL);urls=[];$('recordImages').replaceChildren();}
 async function loadImages(){
  clearImages();const version=imageVersion,row=current;if(!row)return;
  $('imageForm').hidden=kind==='postmark'&&!row.returned_date;$('imageStatus').textContent=$('imageForm').hidden?'登记回收后可上传图片。':'';
  try{
   const images=await api('letter-images.php?letter_id='+row.id);
   for(const item of images){
    const url=await image(item.id);if(version!==imageVersion){URL.revokeObjectURL(url);return;}urls.push(url);
    const figure=node('figure',''),img=document.createElement('img');img.src=url;img.alt=row.requested_postmark||row.postcard_subject||row.institution_name;
    const view=node('a','查看原图');view.href=url;view.target='_blank';view.rel='noopener';view.onclick=async e=>{e.preventDefault();try{const full=await image(item.id,true);if(version!==imageVersion){URL.revokeObjectURL(full);return;}urls.push(full);const win=window.open(full,'_blank');if(!win)$('imageStatus').textContent='请允许打开图片窗口。';}catch(error){$('imageStatus').textContent=error.message;}};
    const remove=node('button','删除图片');remove.type='button';remove.onclick=async()=>{if(!confirm('删除这张图片？'))return;remove.disabled=true;try{await api('letter-images.php?id='+item.id,{method:'DELETE'});if(version===imageVersion)await loadImages();}catch(e){$('imageStatus').textContent=e.message;remove.disabled=false;}};
    const caption=node('figcaption','');caption.append(view,remove);figure.append(img,caption);$('recordImages').append(figure);
   }
  }catch(e){if(version===imageVersion)$('imageStatus').textContent=e.message;}
 }
 function open(row){
  current=row||null;form.reset();form.querySelectorAll('input,textarea').forEach(el=>{el.setCustomValidity('');el.value=row?.[el.name]||'';});dirty=false;
  $('editorTitle').textContent=row?row.letter_no:'新增'+(kind==='postcard'?'明信片':'求戳信');$('editorStatus').textContent='';$('deleteLetter').hidden=!row;$('printLetter').hidden=!row;$('savedDetails').hidden=!row;clearImages();
  if(row){
   $('printLetter').href='shipments.html?card='+row.id;$('recordQr').replaceChildren(QslQr.create(QslQr.url(row)).svg);
   $('qrPurpose').textContent=kind==='postcard'?'收件人扫码签收':'本人登录后扫码登记回收';
   $('qrLink').href=QslQr.url(row);$('qrLink').textContent=kind==='postcard'?'打开签收页面':'打开回收登记';$('visitorMessage').textContent=row.visitor_message?'收件人留言：'+row.visitor_message:'';loadImages();
  }
  if(!dialog.open)dialog.showModal();
 }
 function close(){if(busy)return;if(dirty&&!confirm('放弃尚未保存的修改？'))return;dialog.close();clearImages();}
 $('closeEditor').onclick=close;dialog.addEventListener('cancel',e=>{e.preventDefault();close();});form.addEventListener('input',()=>{dirty=true;});
 window.addEventListener('beforeunload',e=>{if(dirty){e.preventDefault();e.returnValue='';}});
 form.onsubmit=async e=>{
  e.preventDefault();if(busy)return;const data=Object.fromEntries(new FormData(form));data.record_kind=kind;
  form.querySelectorAll('[data-date]').forEach(el=>{data[el.name]=el.value?PostmarkDateTime.parse(el.value,true)?.date:null;});if(current)data.revision=current.revision;
  busy=true;$('editorFields').disabled=true;$('saveLetter').disabled=true;$('editorStatus').textContent='正在保存…';
  try{const saved=await api('letters.php'+(current?'?id='+current.id:''),{method:current?'PUT':'POST',body:JSON.stringify(data)});dirty=false;open(saved);$('editorStatus').textContent='已保存';await load();}
  catch(error){$('editorStatus').textContent=error.message;}finally{busy=false;$('editorFields').disabled=false;$('saveLetter').disabled=false;}
 };
 $('deleteLetter').onclick=async()=>{
  if(busy||!current||!confirm('删除此记录及关联图片？此操作不可撤销。'))return;busy=true;
  try{await api('letters.php?id='+current.id,{method:'DELETE',body:JSON.stringify({revision:current.revision})});dirty=false;dialog.close();clearImages();await load();}catch(e){$('editorStatus').textContent=e.message;}finally{busy=false;}
 };
 $('imageForm').onsubmit=async e=>{
  e.preventDefault();if(!current||busy)return;const file=$('imageFile').files[0];if(!file)return;if(file.size>8*1024*1024){$('imageStatus').textContent='图片不得超过 8MB。';return;}
  const data=new FormData();data.append('image',file);busy=true;$('uploadImage').disabled=true;$('imageStatus').textContent='正在上传…';
  try{await api('letter-images.php?letter_id='+current.id,{method:'POST',body:data});$('imageForm').reset();await loadImages();}
  catch(error){$('imageStatus').textContent=error.message;}finally{busy=false;$('uploadImage').disabled=false;}
 };
 $('newLetter').onclick=()=>open();$('refresh').onclick=load;for(const id of ['search','statusFilter'])$(id).addEventListener('input',()=>{page=1;render();});
 load().then(()=>{const id=Number(new URLSearchParams(location.search).get('letter'));const row=rows.find(r=>r.id===id);if(row)open(row);});
})();
