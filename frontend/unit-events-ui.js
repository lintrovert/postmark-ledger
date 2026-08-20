window.UnitEventsUI=(()=>{
 const t=QslI18n.t;
 const {api,node}=PostmarkUI,labels={received:'签收',lost:'遗失',damaged:'损坏',resend:'补寄'};
 async function open(unitId,owner,stage,after){
  let dialog=document.getElementById('unitEventsDialog');if(dialog)dialog.remove();dialog=node('dialog','','pm-dialog');dialog.id='unitEventsDialog';dialog.dataset.i18nSkip='';const title=node('h2',t('逐件状态与历史')),close=node('button',t('关闭')),status=node('p',''),list=node('div',''),add=node('div','','pm-toolbar'),select=document.createElement('select'),button=node('button',t('登记状态'),'primary-button');
  for(const [value,label] of Object.entries(labels))select.add(new Option(t(label),value));add.append(select,button);dialog.append(title,close,add,status,list);document.body.append(dialog);close.onclick=()=>dialog.close();dialog.showModal();
  const common={unit_id:unitId,owner};
  async function load(){const data=await api('unit-events?unit_id='+unitId+'&owner='+encodeURIComponent(owner));list.replaceChildren();for(const event of data.events){const row=node('div','','pm-pool-notice');row.append(node('strong',t(event.stage==='origin'?'原包核收':'参与人签收')+' · '+t(labels[event.status]||event.status)+(Number(event.deleted)?t('（已撤销）'):'')),node('p',t('{0} · 登记人 {1}',[event.event_date,event.actor])));
    if(event.can_edit){const editSelect=document.createElement('select');for(const [value,label] of Object.entries(labels))editSelect.add(new Option(t(label),value));editSelect.value=event.status;const edit=node('button',t('保存状态')),revoke=node('button',t('撤销登记'));edit.onclick=()=>work(async()=>{await api('unit-events',{method:'PUT',body:JSON.stringify({...common,event_id:event.id,status:editSelect.value})});await load();await after?.();});revoke.disabled=!!Number(event.deleted);revoke.onclick=()=>{if(!confirm(t('撤销这条状态登记？实物编码和操作历史会保留。')))return;return work(async()=>{await api('unit-events',{method:'DELETE',body:JSON.stringify({...common,event_id:event.id})});await load();await after?.();});};row.append(editSelect,edit,revoke);}list.append(row);}
   const details=node('details','');details.append(node('summary',t('操作历史 · {0} 条',[data.audit.length])));for(const audit of data.audit)details.append(node('p',audit.created_at+' · '+audit.actor+' · '+t({create:'登记',edit:'修改',revoke:'撤销'}[audit.action]||audit.action)));list.append(details);
  }
  let busy=false;async function work(fn){if(busy)return;busy=true;add.inert=list.inert=true;try{await fn();status.textContent=t('状态已更新。');}catch(e){status.textContent=t(e.message);}finally{busy=false;add.inert=list.inert=false;}}
  button.onclick=()=>work(async()=>{await api('unit-events',{method:'POST',body:JSON.stringify({...common,stage,status:select.value})});await load();await after?.();});try{await load();}catch(e){status.textContent=t(e.message);}
 }
 return {open};
})();
