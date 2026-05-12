window.PostmarkSession = (() => {
  const key = 'postmark.browser-session';
  const validId = id => /^(?:[a-f0-9]{32}\.)?browser-[a-f0-9]{32}$/.test(id);
  function read() {
    try {
      const value=JSON.parse(localStorage.getItem(key));
      return value && validId(value.id) ? value : null;
    } catch { return null; }
  }
  // Pin the page to the account that opened it, including while a different tab signs in.
  const initial = read();
  const leaseKey = id => 'postmark.session-expiry.' + id;
  const api = action => (window.QSL_CONFIG?.apiBase || '/api').replace(/\/$/,'') + '/auth?action=' + action;
  let stopped = false;

  function save(data) {
    if (!validId(data?.browser_session) || !Number.isFinite(data.ttl) || typeof data.idle!=='boolean') throw Error('登录会话无效，请重新登录。');
    const previous = read();
    const session = {id:data.browser_session, idle:data.idle};
    sessionStorage.removeItem('qsl_admin_token');
    localStorage.setItem(leaseKey(session.id), String(Date.now()+1000*data.ttl));
    localStorage.setItem(key, JSON.stringify(session));
    if (previous && previous.id !== session.id) localStorage.removeItem(leaseKey(previous.id));
  }
  function clear() {
    stopped = true;
    sessionStorage.removeItem('qsl_admin_token');
    if (initial && read()?.id === initial.id) {
      localStorage.removeItem(key);
      localStorage.removeItem(leaseKey(initial.id));
    }
  }
  function token() {
    return initial?.id || sessionStorage.getItem('qsl_admin_token') || window.QSL_CONFIG?.adminToken || '';
  }
  function watch() {
    if (!initial) return;
    const expiryKey = leaseKey(initial.id);
    let expiryTimer, activityTimer, lastInput = 0, lastSent = 0;
    const expiry = () => Number(localStorage.getItem(expiryKey));
    function leave() {
      if (stopped) return;
      clear();
      sessionStorage.setItem('qsl_login_return', location.pathname.split('/').pop()+location.search);
      location.replace('login');
    }
    function schedule() {
      clearTimeout(expiryTimer);
      if (stopped) return;
      const remaining = expiry()-Date.now();
      if (remaining<=0) { leave(); return; }
      // A 30-day lease is longer than the maximum browser timer.
      expiryTimer=setTimeout(schedule,Math.min(remaining,86400000));
    }
    async function check(action, age=0) {
      const sent=Date.now();
      try {
        const response=await fetch(api(action),{method:'POST',cache:'no-store',keepalive:action==='activity',
          headers:{'Content-Type':'application/json','X-Admin-Token':initial.id},body:JSON.stringify({age_seconds:age})});
        if(stopped || read()?.id!==initial.id)return;
        if(response.status===401 || response.status===403){leave();return;}
        if(!response.ok)return;
        const {data}=await response.json();
        if(stopped || read()?.id!==initial.id || !Number.isFinite(data.ttl))return;
        const until=sent+data.ttl*1000;
        if(until>expiry())localStorage.setItem(expiryKey,String(until));
        schedule();
      } catch { /* Keep the last confirmed deadline when offline. */ }
    }
    function flush() {
      clearTimeout(activityTimer); activityTimer=0;
      if(stopped || !lastInput || read()?.id!==initial.id)return;
      const now=Date.now(), age=Math.floor((now-lastInput)/1000);
      lastInput=0;
      if(now>=expiry()){schedule();return;}
      lastSent=now;
      void check('activity',age);
    }
    function activity(event) {
      if(stopped || !event.isTrusted || document.hidden)return;
      const now=Date.now();
      if(now>=expiry()){schedule();return;}
      lastInput=now;
      if(now-lastSent>=15000)flush();
      else if(!activityTimer)activityTimer=setTimeout(flush,15000-(now-lastSent));
    }
    if(initial.idle){
      for(const type of ['pointerdown','pointermove','keydown','input','wheel','touchmove']){
        document.addEventListener(type,activity,{passive:true,capture:true});
      }
      window.addEventListener('pagehide',flush);
    }
    function resume() {
      if(read()?.id!==initial.id){leave();return;}
      schedule();
      if(!stopped)void check('session');
    }
    window.addEventListener('storage',event=>{
      if(read()?.id!==initial.id)leave();
      else if(event.key===expiryKey)schedule();
    });
    document.addEventListener('visibilitychange',()=>{if(document.hidden)flush();else resume();});
    window.addEventListener('pageshow',event=>{if(event.persisted)resume();});
    resume();
  }
  return {save,clear,token,watch};
})();
