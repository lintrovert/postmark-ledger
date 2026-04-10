(() => {
 const $=id=>document.getElementById(id),{api,node,image}=PostmarkUI;let page=1,pages=1,total=0,version=0,controller,observer,urls=[],timer,loading=false,failed=false;
 function clear(){version++;controller?.abort();observer?.disconnect();urls.forEach(URL.revokeObjectURL);urls=[];$('gallery').replaceChildren();}
 function pagination(){
  const prev=node('button','上一页'),next=node('button','下一页');prev.disabled=loading||failed||page<=1;next.disabled=loading||failed||page>=pages;prev.onclick=()=>{page--;load();};next.onclick=()=>{page++;load();};$('galleryPagination').replaceChildren(prev,node('span',page+' / '+pages+' · '+total+' 封'),next);
 }
 function render(rows,run,signal){
  const queue=[];let active=0;
  function pump(){while(active<4&&queue.length&&run===version){const task=queue.shift();active++;task().finally(()=>{active--;pump();});}}
  function enqueue(task){queue.push(task);pump();}
  const tasks=new Map();
  if('IntersectionObserver' in window)observer=new IntersectionObserver(entries=>{if(run!==version)return;for(const entry of entries)if(entry.isIntersecting){observer.unobserve(entry.target);enqueue(tasks.get(entry.target));}},{rootMargin:'160px'});
  for(const row of rows){
   const article=node('article','','pm-gallery-item'),preview=node('div','','pm-gallery-preview'),img=document.createElement('img'),feedback=node('p','等待加载缩略图…'),retry=node('button','重试图片');
   img.alt=row.requested_postmark||row.postcard_subject||row.institution_name;img.loading='lazy';img.hidden=true;retry.type='button';retry.hidden=true;feedback.setAttribute('role','status');preview.append(img,feedback,retry);
   const link=node('a',row.institution_name);link.href=(row.record_kind==='postcard'?'postcards':'letters')+'?letter='+row.id;
   article.append(preview,link,node('p',row.returned_date||row.delivered_date||row.created_at.slice(0,10)),node('small',row.letter_no+' · '+row.image_count+' 张'));$('gallery').append(article);
   const task=async()=>{
    if(run!==version)return;retry.hidden=true;retry.disabled=true;feedback.hidden=false;feedback.textContent='正在加载缩略图…';
    try{const url=await image(row.image_id,false,{signal});if(run!==version){URL.revokeObjectURL(url);return;}urls.push(url);img.src=url;img.hidden=false;feedback.hidden=true;}
    catch(e){if(run!==version||e.name==='AbortError')return;feedback.textContent=e.message;retry.hidden=false;}
    finally{if(run===version)retry.disabled=false;}
   };
   retry.onclick=()=>{retry.disabled=true;enqueue(task);};tasks.set(article,task);if(observer)observer.observe(article);else enqueue(task);
  }
 }
 async function load(){
  clearTimeout(timer);clear();const run=version;controller=new AbortController();const signal=controller.signal;loading=true;failed=false;pagination();$('galleryReload').disabled=true;$('gallery').setAttribute('aria-busy','true');$('galleryStatus').textContent='正在读取…';
  const query=new URLSearchParams({gallery:'1',page:String(page),page_size:'24',kind:$('galleryKind').value,q:$('gallerySearch').value.trim()});
  try{const result=await api('letter-images?'+query,{signal});if(run!==version)return;page=result.page;pages=result.pages;total=result.total;render(result.rows,run,signal);$('galleryStatus').textContent=total?'':$('gallerySearch').value.trim()||$('galleryKind').value?'没有符合条件的图片，请调整搜索或类别。':'暂无已上传的图片';}
  catch(e){if(run!==version||e.name==='AbortError')return;failed=true;$('galleryStatus').textContent=e.message+' 请点击刷新重试。';}
  finally{if(run===version){loading=false;pagination();$('galleryReload').disabled=false;$('gallery').setAttribute('aria-busy','false');}}
 }
 function search(){clearTimeout(timer);clear();page=1;loading=true;failed=false;pagination();$('galleryReload').disabled=true;$('gallery').setAttribute('aria-busy','true');$('galleryStatus').textContent='正在搜索…';timer=setTimeout(load,250);}
 $('galleryKind').onchange=()=>{page=1;load();};$('gallerySearch').addEventListener('input',e=>{if(!e.isComposing)search();});$('gallerySearch').addEventListener('compositionend',search);$('galleryReload').onclick=load;
 window.addEventListener('pagehide',()=>{clearTimeout(timer);clear();});load();
})();
