window.PostmarkScanner=(()=>{
 let stream=null,generation=0;
 function parse(value,participant=false){
  value=value.trim();if(!value)throw Error('请扫描二维码或输入完整编码。');
  if(/^https?:\/\//i.test(value)){
   const url=new URL(value);if(url.origin!==location.origin||url.username||url.password)throw Error('此二维码不是当前站点的二维码。');
   if(!['/parcel','/return-parcel'].includes(url.pathname))throw Error('此链接不是求戳信总包或单件二维码。');
   const token=url.searchParams.get('token');if(!/^[a-f0-9]{32}$/.test(token||''))throw Error('二维码凭据无效。');
   const session=PostmarkSession.token(),tenant=/^([a-f0-9]{32})\./.exec(session)?.[1]||'';
   if(!participant&&(url.searchParams.get('tenant')||'')!==tenant)throw Error('此二维码不属于当前登录账号。');
   const batch=url.pathname.endsWith('/return-parcel');
   return {token,package:batch||url.searchParams.get('unit')!=='1',batch,owner:url.searchParams.get('tenant')||'root'};
  }
  return {code:value};
 }
 function stop(){generation++;stream?.getTracks().forEach(track=>track.stop());stream=null;document.querySelectorAll('video[data-scanner]').forEach(el=>{el.srcObject=null;el.hidden=true;});}
 async function camera(video,onCode,onError){
  stop();if(!window.BarcodeDetector){onError('此浏览器不支持摄像头识码，请用扫码枪或粘贴二维码链接／完整编码。');return;}
  const current=generation;
  try{
   const media=await navigator.mediaDevices.getUserMedia({video:{facingMode:'environment'},audio:false});
   if(current!==generation){media.getTracks().forEach(track=>track.stop());return;}
   stream=media;video.srcObject=media;video.hidden=false;
   await video.play();
   if(current!==generation)return;
   const detector=new BarcodeDetector({formats:['qr_code']});
   let previous='',last=0;
   const detect=async()=>{
    if(current!==generation)return;
    try{
     const result=await detector.detect(video);
     if(current!==generation)return;
     const value=result[0]?.rawValue;
     if(value&&(value!==previous||Date.now()-last>1500)){
      previous=value;last=Date.now();
      await onCode(value);
     }
    }catch(error){if(current===generation)onError(error.message||'扫描未完成');}
    if(current===generation)setTimeout(detect,200);
   };
   void detect();
  }catch{
   if(current!==generation)return;
   stop();onError('摄像头不可用，请允许权限，或使用扫码枪／完整编码。');
  }
 }
 window.addEventListener('pagehide',stop);return {parse,camera,stop};
})();
