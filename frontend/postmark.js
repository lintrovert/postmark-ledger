(() => {
 const {api,node,image}=PostmarkUI,$=id=>document.getElementById(id),kind=document.querySelector('[data-kind]').dataset.kind;
 const form=$('letterForm'),dialog=$('editor');let current=null,dirty=false,busy=false,urls=[],imageVersion=0;
 let opener=null;
 const scrollArea=dialog.querySelector('.editor-scroll');
 function editorMessage(text,state='error'){
  $('editorStatus').dataset.state=state;
  $('editorStatus').textContent=text;
 }
 function fitViewport(){
  const viewport=window.visualViewport;
  if(!viewport || !dialog.open)return;
  dialog.style.setProperty('--editor-height',viewport.height+'px');
  dialog.style.setProperty('--editor-top',viewport.offsetTop+'px');
 }
 const list = PostmarkRecordList.mount(kind, open);
 function markEdited(){
  dirty=true;
  if(['validation','success'].includes($('editorStatus').dataset.state))editorMessage('');
 }
 const fields = PostmarkRecordFields.mount(kind,markEdited);
 const assistant=kind==='postmark'?window.PostmarkLetterAi?.mount(fields,markEdited,editorMessage):null;
 window.PostmarkLetterDirty=()=>dirty;window.PostmarkOpenPackage=async token=>{
  if(dirty||window.PostmarkPool?.dirty){editorMessage('请先保存修改，再打开扫描到的总包。');return;}
  try{const row=await api('letters?token='+encodeURIComponent(token));if(row.record_kind!==kind)throw Error('此总包不属于当前记录类型。');if(dirty||window.PostmarkPool?.dirty)throw Error('请先保存修改，再打开总包。');window.PostmarkPool?.queuePackage(token);open(row);}catch(error){editorMessage(error.message);}
 };
 document.addEventListener('pool-package-scan',event=>window.PostmarkOpenPackage(event.detail));
 document.addEventListener('pool-saved',e=>{if(current?.id!==e.detail.id)return;current={...current,...e.detail};fields.returnLocked=!!e.detail.has_units;if(!dirty)for(const name of ['returned_date','sent_date'])if(form.elements[name])fields.draft[name]=current[name]||'';void load();});
 function message(text){list.message=text;}
 function load(){return list.reload();}
 function clearImages(){imageVersion++;urls.forEach(URL.revokeObjectURL);urls=[];$('recordImages').replaceChildren();}
 async function loadImages(){
  clearImages();const version=imageVersion,row=current;if(!row)return;
  $('imageForm').hidden=kind==='postmark'&&!row.returned_date;$('imageStatus').textContent=$('imageForm').hidden?'登记回收后可上传图片。':'';
  try{
   const images=await api('letter-images?letter_id='+row.id);
   for(const item of images){
    const url=await image(item.id);if(version!==imageVersion){URL.revokeObjectURL(url);return;}urls.push(url);
    const figure=node('figure',''),img=document.createElement('img');img.src=url;img.alt=row.requested_postmark||row.postcard_subject||row.institution_name;
    const view=node('a','查看原图');view.href=url;view.target='_blank';view.rel='noopener';view.onclick=async e=>{e.preventDefault();try{const full=await image(item.id,true);if(version!==imageVersion){URL.revokeObjectURL(full);return;}urls.push(full);const win=window.open(full,'_blank');if(!win)$('imageStatus').textContent='请允许打开图片窗口。';}catch(error){$('imageStatus').textContent=error.message;}};
    const remove=node('button','删除图片');remove.type='button';remove.onclick=async()=>{if(!confirm('删除这张图片？'))return;remove.disabled=true;try{await api('letter-images?id='+item.id,{method:'DELETE'});if(version===imageVersion)await loadImages();}catch(e){$('imageStatus').textContent=e.message;remove.disabled=false;}};
    const caption=node('figcaption','');caption.append(view,remove);figure.append(img,caption);$('recordImages').append(figure);
   }
  }catch(e){if(version===imageVersion)$('imageStatus').textContent=e.message;}
 }
 function open(row){
  current=row||null;fields.reset(current);dirty=false;
  assistant?.reset(!row);
  $('editorTitle').textContent=row?row.letter_no:'新增'+(kind==='postcard'?'明信片':'求戳信');$('editorStatus').textContent='';$('deleteLetter').hidden=!row;$('printLetter').hidden=!row;$('savedDetails').hidden=!row;clearImages();
  if(row){
   $('printLetter').href='shipments?card='+row.id;$('recordQr').replaceChildren(QslQr.create(QslQr.url(row)).svg);
   $('qrPurpose').textContent=kind==='postcard'?'收件人扫码签收':'总包二维码：公开求戳资料与留言；不自动核收';
   $('qrLink').href=QslQr.url(row);$('qrLink').textContent=kind==='postcard'?'打开签收页面':'打开总包信息';$('visitorMessage').textContent=row.visitor_message?'收件人留言：'+row.visitor_message:'';loadImages();
  }
  if(kind==='postmark')window.PostmarkPool?.open(row);
  if(!dialog.open){
   opener=document.activeElement;
   dialog.showModal();scrollArea.scrollTop=0;fitViewport();
   window.visualViewport?.addEventListener('resize',fitViewport);
   window.visualViewport?.addEventListener('scroll',fitViewport);
  }
 }
 function dismiss(){
  dirty=false;fields.reset(null);clearImages();window.PostmarkPool?.close();
  assistant?.reset(false);
  window.visualViewport?.removeEventListener('resize',fitViewport);
  window.visualViewport?.removeEventListener('scroll',fitViewport);
  dialog.close();
  const target=opener?.isConnected && opener!==document.body ? opener :
   [...document.querySelectorAll('#records [data-edit-record]')].find(button=>button.dataset.editRecord===String(current?.id)) || $('newLetter');
  target.focus({preventScroll:true});
 }
 function close(){if(busy||window.PostmarkPool?.busy)return;if((dirty||window.PostmarkPool?.dirty)&&!confirm('放弃尚未保存的修改？'))return;dismiss();}
 $('closeEditor').onclick=close;dialog.addEventListener('cancel',e=>{e.preventDefault();close();});form.addEventListener('input',markEdited);
 window.addEventListener('beforeunload',e=>{if(dirty||window.PostmarkPool?.dirty){e.preventDefault();e.returnValue='';}});
 form.onsubmit=async e=>{
  e.preventDefault();if(busy||window.PostmarkPool?.busy)return;if(window.PostmarkPool?.dirty){editorMessage('请先保存明细，再保存信件资料。');return;}
  const first=fields.firstInvalid();
  if(first){
   editorMessage('请检查标出的字段。','validation');
   await Vue.nextTick();
   const input=form.elements[first];input.focus({preventScroll:true});
   input.closest('label').scrollIntoView({block:'center'});return;
  }
  const data=Object.fromEntries(new FormData(form));data.record_kind=kind;
  form.querySelectorAll('[data-date]').forEach(el=>{data[el.name]=el.value?PostmarkDateTime.parse(el.value,true)?.date:null;});if(current)data.revision=current.revision;
  if(assistant)assistant.saving=true;
  busy=true;$('editorFields').disabled=true;$('saveLetter').disabled=true;
  try{
   if(!current && assistant && !await assistant.prepare(data))return;
   editorMessage('正在保存…','pending');
   const saved=await api('letters'+(current?'?id='+current.id:''),{method:current?'PUT':'POST',body:JSON.stringify(data)});
   dirty=false;open(saved);editorMessage('已保存','success');await load();
  }
  catch(error){editorMessage(error.message);}finally{busy=false;if(assistant)assistant.saving=false;$('editorFields').disabled=false;$('saveLetter').disabled=false;}
 };
 $('deleteLetter').onclick=async()=>{
  if(busy||window.PostmarkPool?.busy||!current||!confirm('删除此记录及关联图片？此操作不可撤销。'))return;busy=true;
  try{await api('letters?id='+current.id,{method:'DELETE',body:JSON.stringify({revision:current.revision})});await load();dismiss();}catch(e){editorMessage(e.message);}finally{busy=false;}
 };
 $('imageForm').onsubmit=async e=>{
  e.preventDefault();if(!current||busy)return;const file=$('imageFile').files[0];if(!file)return;if(file.size>8*1024*1024){$('imageStatus').textContent='图片不得超过 8MB。';return;}
  const data=new FormData();data.append('image',file);busy=true;$('uploadImage').disabled=true;$('imageStatus').textContent='正在上传…';
  try{await api('letter-images?letter_id='+current.id,{method:'POST',body:data});$('imageForm').reset();await loadImages();}
  catch(error){$('imageStatus').textContent=error.message;}finally{busy=false;$('uploadImage').disabled=false;}
 };
 load().then(async()=>{const params=new URLSearchParams(location.search),preset=params.get('preset');
   if(kind==='postmark' && /^\d+$/.test(preset||'')){
     try{const r=await api('workdesk?view=preset&id='+preset);if(!r)throw Error('收藏已移除');if(dirty||dialog.open)return;
       open(null);fields.applyPreset(r);
     }catch(e){message(e.message);}return;
   }
   const stamp=params.get('stamp');
   if(kind==='postmark' && /^[a-f0-9]{32}$/.test(stamp||'')){
     try {
       const view=params.get('view')==='mine'?'mine':'shared';
       const {rows}=await api('stamp-atlas?'+new URLSearchParams({view,id:stamp}));if(!rows.length)throw Error('邮戳不存在或尚未共享。');
       if(dirty||dialog.open)return;const r=rows[0];open(null);fields.changeScope(r.scope);
       fields.draft.destination_country=r.country;fields.draft.institution_name=r.office_name;
       fields.draft.address=r.address;fields.draft.postal_code=r.postal_code;fields.draft.requested_postmark=r.stamp_name+(r.stamp_no?'（'+r.stamp_no+'）':'');markEdited();
     }catch(e){message(e.message);}return;
   }
   const value=params.get('letter');if(!value)return;try{if(!/^[1-9][0-9]*$/.test(value))throw Error('记录编号无效。');const row=await api('letters?id='+value);if(row.record_kind!==kind)throw Error('此记录属于另一种寄信类型，请打开对应管理页面。');if(!dialog.open)open(row);}catch(e){message(e.message);}});
})();
