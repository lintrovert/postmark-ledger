(() => {
 const $=id=>document.getElementById(id);let rows=[],urls=[],version=0,limit=24;
 async function render(){
  const run=++version;urls.forEach(URL.revokeObjectURL);urls=[];$('gallery').replaceChildren();
  const q=$('gallerySearch').value.toLocaleLowerCase(),kind=$('galleryKind').value,list=rows.filter(r=>(!kind||r.record_kind===kind)&&[r.institution_name,r.letter_no,r.requested_postmark,r.postcard_subject].join(' ').toLocaleLowerCase().includes(q));$('galleryMore').hidden=list.length<=limit;
  $('galleryStatus').textContent=list.length?'':'暂无已上传的图片';
  for(const row of list.slice(0,limit)){
   const article=PostmarkUI.node('article','','pm-gallery-item'),img=document.createElement('img');img.alt=row.requested_postmark||row.postcard_subject||row.institution_name;img.loading='lazy';
   const link=PostmarkUI.node('a',row.institution_name);link.href=(row.record_kind==='postcard'?'postcards':'index')+'.html?letter='+row.id;article.append(img,link,PostmarkUI.node('p',row.returned_date||row.delivered_date||row.created_at.slice(0,10)),PostmarkUI.node('small',row.letter_no));$('gallery').append(article);
   try{const url=await PostmarkUI.image(row.image_id);if(run!==version){URL.revokeObjectURL(url);return;}urls.push(url);img.src=url;}catch(e){if(run===version)img.replaceWith(PostmarkUI.node('p',e.message));}
  }
 }
 async function load(){$('galleryReload').disabled=true;$('galleryStatus').textContent='正在读取…';try{rows=await PostmarkUI.api('letter-images.php?gallery=1');await render();}catch(e){$('galleryStatus').textContent=e.message;}finally{$('galleryReload').disabled=false;}}
 $('galleryKind').onchange=()=>{limit=24;render();};let timer;$('gallerySearch').oninput=()=>{clearTimeout(timer);timer=setTimeout(()=>{limit=24;render();},200);};$('galleryReload').onclick=load;$('galleryMore').onclick=()=>{limit+=24;render();};window.addEventListener('pagehide',()=>{version++;urls.forEach(URL.revokeObjectURL);});load();
})();
