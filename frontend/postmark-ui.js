window.PostmarkUI = (() => {
  const base=(window.QSL_CONFIG?.apiBase||'../backend/api').replace(/\/$/,'');
  const token=()=>sessionStorage.getItem('qsl_admin_token')||window.QSL_CONFIG?.adminToken||'';
  const node=(tag,text,cls='')=>{const el=document.createElement(tag);el.textContent=text;el.className=cls;return el;};
  async function api(path,{publicRequest=false,...options}={}) {
    const headers=new Headers(options.headers||{});
    if(!publicRequest)headers.set('X-Admin-Token',token());
    if(options.body && !(options.body instanceof FormData))headers.set('Content-Type','application/json');
    const response=await fetch(base+'/'+path,{...options,headers,cache:'no-store'});
    if(response.status===401&&!publicRequest) {
      sessionStorage.setItem('qsl_login_return',location.pathname.split('/').pop()+location.search);
      location.assign('login.html');throw new Error('请先登录自己的账号。');
    }
    let result;try{result=await response.json();}catch{throw new Error('服务响应异常，请检查本地服务与安装状态。');}
    if(!response.ok)throw new Error(result.error||'操作失败，请重试。');
    return result.data;
  }
  async function image(id,full=false) {
    const r=await fetch(base+'/letter-images.php?id='+encodeURIComponent(id)+(full?'':'&size=thumb'),{headers:{'X-Admin-Token':token()},cache:'no-store'});
    if(!r.ok)throw new Error('图片读取失败。');return URL.createObjectURL(await r.blob());
  }
  function dates(root) {
    root.querySelectorAll('[data-date]').forEach(el=>{
      const sync=()=>{const parsed=PostmarkDateTime.parse(el.value,true);el.setCustomValidity(el.value&&!parsed?'请填写有效日期，例如 20261117。':'');return parsed;};
      el.addEventListener('input',sync);el.addEventListener('blur',()=>{const p=sync();if(p)el.value=p.date;});
    });
  }
  function today(){const d=new Date();return [d.getFullYear(),String(d.getMonth()+1).padStart(2,'0'),String(d.getDate()).padStart(2,'0')].join('-');}
  const status=row=>({pending:'待寄出',sent:'寄出在途',delivered:'已签收',returned:'已回收'}[row.status]||row.status);
  return {api,image,node,dates,today,status};
})();
