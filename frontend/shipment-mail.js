window.QslShipmentMail = (() => {
  const labels={none:'无寄卡通知',draft:'尚未触发',pending:'待发送',sending:'发送中',sent:'已提交发信服务',failed:'发送失败',unknown:'发送结果待核查'};
  function describe(card){
    if(!card.notification_email)return '未填写通知邮箱';
    if(card.notification_unavailable)return '无法读取通知状态，请刷新核查';
    if(card.notification_status==='sending'&&Boolean(Number(card.notification_stale)))return '发送超时，结果待核查';
    return labels[card.notification_status||'none']||'状态未知，请刷新核查';
  }
  function action(card,enabled=true){
    if(!enabled||card.notification_unavailable||!card.notification_email||(card.plan&&(card.plan.approval!=='approved'||!card.plan.replied&&!card.plan.scheduled)))return null;
    const status=card.notification_status,stale=Boolean(Number(card.notification_stale));
    if(['draft','pending'].includes(status)&&card.notification_can_send===false)return null;
    if(['failed','unknown','sending'].includes(status)&&card.notification_can_retry===false)return null;
    if(status==='sending'&&!stale)return null;
    if(status==='failed')return {label:'重试邮件',action:'retry',confirm:false};
    if(status==='unknown'||status==='sending'&&stale)return {label:'核查后重试',action:'retry',confirm:true};
    if(status==='pending')return {label:'继续发送',action:'dispatch',confirm:false};
    if(status==='draft')return {label:'发送邮件',action:'send',confirm:false};
    return null;
  }
  return {describe,action};
})();
