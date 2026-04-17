(() => {
  const base = (window.QSL_CONFIG?.apiBase || '/api').replace(/\/$/, '');
  let token = window.QSL_CONFIG?.adminToken || sessionStorage.getItem('qsl_admin_token') || '';
  const byId = id => document.getElementById(id);
  const state = {cards: [], status: '', page: 1, selected: new Set(), labels: [], labelIndex: 0, labelCount: 0, labelGeneration: 0, generation: 0, printing: false, test: false, mode: 'qr', ownerStatus: 'idle', ownerAddress: '', ownerError: ''};
  const routeQuery=new URLSearchParams(location.search),special=routeQuery.has("units")||routeQuery.has("batch");
  let listMeta={total:0,pages:1,counts:{all:0,pending:0,sent:0,returned:0,delivered:0}},listController,filterTimer,bulkBusy=false;
  let ownerController;
  let loading = false, loadError = '';
  let mailEnabled=true,mailTimer,mailController,mailWatchVersion=0,mailReadVersion=0,mailPolls=0,mailPanelUsed=false;
  const mailBusy=new Set();
  const flow=card=>card.flow_status||card.status;
  const flowName=card=>({pending:'待寄出',sent:'寄出在途',received:'送达',delivered:'对方已签收',returned:'已回收'}[flow(card)]||flow(card));
  const printable=card=>!!card.id;
  const collator = new Intl.Collator('en', {numeric: true, sensitivity: 'base'});
  let filteredCache;
  const pageSize = () => Number(byId('shipmentPageSize').value) || 25;
  const dialog = byId('labelDialog'), root = byId('labelPrintRoot'), measure = byId('labelMeasure');
  const controls = ['labelPreset', 'labelWidth', 'labelHeight', 'labelDpi', 'labelCopies', 'labelOffsetX', 'labelOffsetY'];
  let ready = false;
  let media = 'label', envelopePages = [];
  const envelope = QslEnvelope.mount(byId('envelopeControls'), () => { if (media === 'envelope') build(); });
  const fromDate = QslDates.create('shipmentFrom', 'shipmentFromDate', false);
  const toDate = QslDates.create('shipmentTo', 'shipmentToDate', false);
  function node(tag, value, className = '') { const el = document.createElement(tag); el.textContent = value; el.className = className; return el; }
  function icon(name) { const img = document.createElement('img'); img.src = `/assets/vendor/lucide/${name}.svg`; img.width = img.height = 18; img.alt = ''; return img; }
  async function request(path, retried = false, options = {}) {
    {
      if(path.startsWith('shipments.php')){const query=new URLSearchParams(location.search),units=query.get('units'),batch=query.get('batch');path=batch?'return-print?batch_id='+encodeURIComponent(batch):units?'letter-units-print?letter_id='+encodeURIComponent(units):'letters?view=print';}
      if(path.startsWith('notifications.php')){path=path.replace('notifications.php','letter-mail').replace('card_ids=','letter_ids=');if(options.body){const body=JSON.parse(options.body);if(body.card_id!==undefined){body.letter_id=body.card_id;delete body.card_id;}if(body.card_ids){body.letter_ids=body.card_ids;delete body.card_ids;}options={...options,body:JSON.stringify(body)};}}
    }
    const {download=false,...fetchOptions}=options;
    const response = await fetch(`${base}/${path}`, {...fetchOptions, headers: {'Content-Type': 'application/json', 'X-Admin-Token': token}, cache: 'no-store'});
    if (response.status === 401 && !retried) {
      const site = await fetch(`${base}/site`).then(res => res.json());
      if (site.data?.account_login) {
        sessionStorage.setItem('qsl_login_return', 'shipments');
        if (new URLSearchParams(location.search).has('card')) sessionStorage.setItem('qsl_print_card', new URLSearchParams(location.search).get('card'));
        location.assign('login'); throw new Error(QslI18n.t('请先登录'));
      }
      const input = prompt(QslI18n.t('请输入管理员 Token'));
      if (input) { token = input.trim(); sessionStorage.setItem('qsl_admin_token', token); return request(path, true, options); }
    }
    if(download&&response.ok)return {blob:await response.blob(),count:Number(response.headers.get("X-Export-Count"))};
    const result = await response.json();
    if (!response.ok) throw new Error(result.error || QslI18n.t('寄送记录读取失败'));
    return result.data;
  }
  async function sendNotice(card){
    const choice=QslShipmentMail.action(card,mailEnabled),key=card.id;
    if(!choice||mailBusy.size||notificationBusy||state.printing)return;
    if(!confirm(choice.confirm?'发送结果不确定。请先核查收件箱及邮件服务日志；确认再次发送可能产生重复邮件，是否继续？':'向 '+card.notification_email+' 发送寄信通知？'))return;
    let feedback='';mailBusy.add(key);render();renderMailDetails();
    try{
      const result=await request('notifications.php',false,{method:'POST',body:JSON.stringify({card_id:card.id,action:choice.action,confirm_unknown:choice.confirm})});
      applyMailRows([{id:card.id,...result}]);await load();
      feedback=result.status==='sent'?'寄信通知已提交发信服务，尚不能确认收件箱送达。':result.last_error||QslShipmentMail.describe({notification_email:card.notification_email,notification_status:result.status});
      if(dialog.open){mailPanelUsed=true;await refreshMailStatus();}
    }catch(error){
      feedback='邮件操作未完成：'+error.message+' 请先刷新状态，勿连续重发。';
      if(dialog.open){mailPanelUsed=true;byId('labelMailError').textContent=feedback;await refreshMailStatus();}
      else await load();
    }finally{mailBusy.delete(key);render();renderMailDetails();byId('shipmentStatus').textContent=feedback;}
  }
  function applyMailRows(rows){
    for(const row of rows)for(const card of [...state.cards,...state.labels])if(Number(card.id)===Number(row.id)){
      card.notification_status=row.status;card.notification_unavailable=false;
      if(Object.hasOwn(row,'last_error'))card.notification_error=row.last_error||'';
      if(Object.hasOwn(row,'stale'))card.notification_stale=row.stale;
      for(const key of ['sent_at','attempted_at','attempts'])if(Object.hasOwn(row,key))card['notification_'+key]=row[key];
      for(const key of ['can_send','can_retry'])if(Object.hasOwn(row,key))card['notification_'+key]=row[key];
    }
  }
  async function refreshCardMail(card,button){
    button.disabled=true;let feedback='';
    try{
      const data=await request('notifications.php?action=status&card_ids='+card.id,true);
      if(!Array.isArray(data.rows))throw Error('邮件状态响应无效');mailEnabled=data.enabled;applyMailRows(data.rows);
      if(!data.rows.some(row=>Number(row.id)===Number(card.id)))card.notification_unavailable=true;
      feedback=card.call_sign+'：'+QslShipmentMail.describe(card);
    }catch(error){card.notification_unavailable=true;feedback='状态刷新失败：'+error.message+'；未自动重试发信。';}
    finally{render();renderMailDetails();byId('shipmentStatus').textContent=feedback;}
  }
  function renderMailDetails(){
    const panel=byId('labelMailPanel');panel.hidden=state.test||!printsQr()||!state.labels.some(card=>card.record_kind==='postcard');
    if(panel.hidden){clearTimeout(mailTimer);mailController?.abort();return;}
    const host=byId('labelMailRows');host.replaceChildren();const counts={};
    for(const card of state.labels){
      const row=node('div','','shipment-mail-row');row.dataset.cardId=card.id;
      const text=node('div','','shipment-mail-copy'),description=QslShipmentMail.describe(card);
      text.append(node('strong',(card.call_sign||'')+' · '+(card.record_no||'')),node('div',description,'shipment-mail-state'));
      row.dataset.state=card.notification_status==='sending'&&Boolean(Number(card.notification_stale))?'unknown':card.notification_status||'none';
      if(card.notification_email)text.append(node('small',card.notification_email));
      if(card.notification_error)text.append(node('div',card.notification_error,'shipment-mail-error'));
      if(card.notification_sent_at)text.append(node('small','提交时间：'+card.notification_sent_at+' UTC'));
      else if(card.notification_attempted_at)text.append(node('small','最近尝试：'+card.notification_attempted_at+' UTC'));
      if(card.notification_attempts)text.append(node('small','已尝试 '+card.notification_attempts+' 次'));
      row.append(text);const choice=QslShipmentMail.action(card,mailEnabled);
      if(choice){const button=node('button',choice.label,'text-button');button.type='button';button.disabled=state.printing||notificationBusy||mailBusy.size>0;button.onclick=()=>sendNotice(card);row.append(button);}
      host.append(row);counts[description]=(counts[description]||0)+1;
    }
    if(mailPanelUsed)byId('labelNotificationStatus').textContent=Object.entries(counts).map(([label,count])=>label+' '+count+' 条').join('；');
    byId('labelMailRefresh').disabled=state.printing||!state.labels.some(card=>card.id>0);
    byId('labelPrint').disabled=!ready||state.printing||mailBusy.size>0;
  }
  function stopMailWatch(){clearTimeout(mailTimer);mailWatchVersion++;mailReadVersion++;mailController?.abort();mailPolls=0;}
  async function refreshMailStatus(){
    clearTimeout(mailTimer);const watch=mailWatchVersion,read=++mailReadVersion;
    const ids=state.labels.filter(card=>card.id>0&&card.record_kind==='postcard').map(card=>card.id);if(!dialog.open||state.test||!printsQr()||!ids.length)return;
    mailController?.abort();mailController=new AbortController();byId('labelMailRefresh').disabled=true;
    const controller=mailController;let timedOut=false;const timeout=setTimeout(()=>{timedOut=true;controller.abort();},15000);
    try{
      const data=await request('notifications.php?action=status&card_ids='+ids.join(','),true,{signal:mailController.signal});
      if(watch!==mailWatchVersion||read!==mailReadVersion||!dialog.open||!printsQr())return;
      if(!Array.isArray(data.rows))throw Error('邮件状态响应无效');
      mailEnabled=data.enabled;applyMailRows(data.rows);
      for(const card of state.labels)if(!data.rows.some(row=>Number(row.id)===Number(card.id)))card.notification_unavailable=true;
      byId('labelMailError').textContent=data.enabled?'':'寄信通知未启用，请检查邮件设置及权限。';
      renderMailDetails();render();
      if(data.rows.some(row=>['pending','sending'].includes(row.status)&&!row.stale)&&mailPolls<5){const delay=[2000,4000,8000,10000,10000][mailPolls++];mailTimer=setTimeout(()=>{if(!document.hidden)void refreshMailStatus();},delay);}
    }catch(error){if(error.name==='AbortError'&&!timedOut||watch!==mailWatchVersion||read!==mailReadVersion)return;for(const card of [...state.cards,...state.labels])if(ids.includes(card.id))card.notification_unavailable=true;render();byId('labelMailError').textContent='状态刷新失败：'+(timedOut?'读取超时':error.message)+'；未自动重试发信。';}
    finally{clearTimeout(timeout);if(watch===mailWatchVersion&&read===mailReadVersion){renderMailDetails();byId('labelMailRefresh').disabled=false;}}
  }
  byId('labelMailRefresh').onclick=()=>{mailPanelUsed=true;mailPolls=0;void refreshMailStatus();};
  document.addEventListener('visibilitychange',()=>{if(document.hidden){clearTimeout(mailTimer);mailController?.abort();}else if(dialog.open&&mailPanelUsed&&mailPolls<5&&state.labels.some(card=>['pending','sending'].includes(card.notification_status)))void refreshMailStatus();});
  window.addEventListener('pagehide',stopMailWatch);
  function listQuery(extra={}) {return new URLSearchParams({view:"print",page:String(state.page),page_size:String(pageSize()),q:byId("shipmentSearch").value.trim(),status:state.status,from:byId("shipmentFromDate").value,to:byId("shipmentToDate").value,incoming:byId("shipmentIncoming").value,sort:byId("shipmentSort").value,...extra});}
  function filtered() {
    if(!special)return filterError()?[]:state.cards;
    const query = byId('shipmentSearch').value.trim().toUpperCase();
    if (filterError()) return [];
    const from = byId('shipmentFromDate').value, to = byId('shipmentToDate').value, incoming = byId('shipmentIncoming').value;
    const sort = byId('shipmentSort').value;
    const key = JSON.stringify([query, state.status, from, to, incoming, sort]);
    if (filteredCache?.source === state.cards && filteredCache.key === key) return filteredCache.cards;
    const cards = state.cards.filter(card => (!state.status || flow(card) === state.status)
      && (!query || `${card.record_no} ${card.call_sign}`.toUpperCase().includes(query))
      && (!from || card.sent_date && card.sent_date >= from) && (!to || card.sent_date && card.sent_date <= to)
      && (incoming === '' || Number(card.incoming_card_received) === Number(incoming)));
    cards.sort((a, b) => {
      const key = sort === 'call_asc' ? 'call_sign' : sort.startsWith('sent_') ? 'sent_date' : 'created_at';
      const left = String(a[key] || ''), right = String(b[key] || '');
      if (!left || !right) return left === right ? 0 : left ? -1 : 1;
      return collator.compare(left, right) * (sort.endsWith('_desc') ? -1 : 1);
    });
    filteredCache = {source: state.cards, key, cards};
    return cards;
  }
  function filterError() {
    for (const prefix of ['shipmentFrom', 'shipmentTo']) {
      if (['Year', 'Month', 'Day'].some(part => byId(prefix + part).value) && !byId(prefix + 'Date').value) return QslI18n.t('请填写完整有效的寄出日期，或清除日期筛选。');
    }
    if (byId('shipmentFromDate').value && byId('shipmentToDate').value && byId('shipmentFromDate').value > byId('shipmentToDate').value) return QslI18n.t('起始日期不能晚于截止日期。');
    return '';
  }
  function selection() {
    const matching = filtered(), printableMatching=matching.filter(printable), overLimit = state.selected.size > 100;
    byId('selectedCount').textContent = state.selected.size; byId('printSelected').disabled = loading || bulkBusy || !!loadError || !!filterError() || !state.selected.size || overLimit;
    byId('selectFiltered').disabled = loading || bulkBusy || !!loadError || !!filterError() || !(special?matching.length:listMeta.total) || (special?printableMatching.every(card => state.selected.has(card.id)):state.selected.size===listMeta.total);
    byId('selectFiltered').title = QslI18n.t('选择全部筛选结果（{0} 张）', [special?matching.length:listMeta.total]);
    byId('selectFiltered').setAttribute('aria-label', byId('selectFiltered').title);
    byId('shipmentBatchLimit').hidden = !overLimit;
    byId('shipmentBatchLimit').textContent = overLimit ? QslI18n.t('已选 {0} 张，每批最多打印 100 张。请减少选择后打印；仍可导出全部所选记录。', [state.selected.size]) : '';
    byId('clearSelected').disabled = loading || bulkBusy || !state.selected.size;
    const boxes = [...byId('shipmentRows').querySelectorAll('input[type=checkbox]:not(:disabled)')];
    byId('selectAll').disabled = loading || bulkBusy || !boxes.length;
    byId('selectAll').checked = !!boxes.length && boxes.every(el => el.checked);
    byId('selectAll').indeterminate = boxes.some(el => el.checked) && !byId('selectAll').checked;
    const visibleSelected = boxes.filter(el => el.checked).length;
    byId('shipmentSelection').textContent = QslI18n.t('已选 {0} 张', [state.selected.size]) + (state.selected.size > visibleSelected ? QslI18n.t('（其他页 {0} 张）', [state.selected.size - visibleSelected]) : '');
    boxes.forEach(box => box.closest('tr').classList.toggle('is-selected', box.checked));
    byId('shipmentExport').disabled = loading || bulkBusy || !!loadError || !!filterError() || (byId('shipmentExportScope').value === 'selected' ? !state.selected.size : !(special?matching.length:listMeta.total));
  }
  function render() {
    const cards = filtered(), pages = special?Math.max(1, Math.ceil(cards.length / pageSize())):listMeta.pages;
    state.page = Math.min(state.page, pages);
    const counts=special?{all:state.cards.length,...Object.fromEntries(['pending','sent','returned','delivered'].map(status=>[status,state.cards.filter(card=>flow(card)===status).length]))}:listMeta.counts;
    for(const [id,key] of [['countAll','all'],['countPending','pending'],['countSent','sent'],['countReceived','returned'],['countDelivered','delivered']])byId(id).textContent=loading?'…':loadError||filterError()?'—':counts[key];
    const rows = byId('shipmentRows'); rows.replaceChildren();
    for (const card of special?cards.slice((state.page - 1) * pageSize(), state.page * pageSize()):cards) {
      const row = document.createElement('tr'); row.dataset.cardId = card.id;
      const choice = document.createElement('input'); choice.type = 'checkbox'; choice.setAttribute('aria-label', QslI18n.t("选择 {0}", [card.record_no])); choice.checked = state.selected.has(card.id);
      choice.disabled = loading || bulkBusy || !printable(card);
      choice.onchange = () => { if(choice.checked&&state.selected.size>=100){choice.checked=false;byId("shipmentStatus").textContent="每批最多选择 100 条记录，请分批打印；全部筛选结果可直接导出。";}else choice.checked ? state.selected.add(card.id) : state.selected.delete(card.id); selection(); };
      const check = document.createElement('td'); check.append(choice); row.append(check);
      const identity=document.createElement('td');identity.append(node('strong',card.institution_name),node('small',card.letter_no),node('small',card.record_kind==='postcard'?'明信片':'求戳信'));row.append(identity);
      const status=document.createElement('td');status.append(node('span',flowName(card),'badge'));row.append(status);
      for (const value of [card.sent_date || '-', card.received_date || '-']) row.append(node('td', value));
      row.append(node('td',card.returned_date||'-'),node('td',card.created_at||'-'));
      if(card.notification_email){const mail=node('small','寄信邮件：'+QslShipmentMail.describe(card));mail.title=card.notification_email;identity.append(mail);if(card.notification_error)identity.append(node('small',card.notification_error,'shipment-mail-error'));if(card.notification_sent_at)identity.append(node('small',card.notification_sent_at+' UTC'));}
      const actions = document.createElement('td'), group = document.createElement('div'); group.className = 'shipment-row-actions';
      const edit=node('a','编辑');edit.href=(card.record_kind==='postcard'?'postcards':'letters')+'?letter='+encodeURIComponent(card.id);
      const print = document.createElement('button'); print.type = 'button'; print.className = 'icon-button'; print.title = QslI18n.t('打印标签或信封'); print.disabled = loading; print.setAttribute('aria-label', QslI18n.t("打印 {0}", [card.record_no])); print.append(icon('printer'));
      print.onclick = () => special?openLabels([card]):previewIds([card.id]);print.disabled=loading||bulkBusy||!printable(card);group.append(edit, print);
      const mailAction=QslShipmentMail.action(card,mailEnabled);
      if(card.id>0&&mailAction){const send=node('button',mailAction.label);send.type='button';send.disabled=mailBusy.size>0||notificationBusy;send.onclick=()=>sendNotice(card);group.append(send);}
      if(card.id>0&&card.notification_email&&(['pending','sending','failed','unknown'].includes(card.notification_status)||card.notification_unavailable)){const refresh=node('button','','icon-button');refresh.type='button';refresh.title='刷新邮件状态';refresh.setAttribute('aria-label','刷新邮件状态');refresh.append(icon('refresh-cw'));refresh.onclick=()=>refreshCardMail(card,refresh);group.append(refresh);}
      actions.append(group); row.append(actions); rows.append(row);
      ['选择','收件人 / 编号','状态','寄出日期','签收日期','回收日期','生成时间','操作'].forEach((label,index) => {
        const caption = node('span', QslI18n.t(label), 'shipment-cell-caption'); caption.setAttribute('aria-hidden','true'); row.children[index].prepend(caption);
      });
    }
    byId('shipmentPage').textContent = QslI18n.t("{0} / {1} · {2} 张", [state.page, pages, special?cards.length:listMeta.total]);
    byId('shipmentPrev').disabled = loading || state.page <= 1; byId('shipmentNext').disabled = loading || state.page >= pages;
    const activeFilters = ['shipmentFromDate','shipmentToDate','shipmentIncoming'].filter(id => byId(id).value).length + (byId('shipmentSort').value !== 'created_desc' ? 1 : 0);
    byId('shipmentFilterCount').textContent = activeFilters ? `(${activeFilters})` : '';
    byId('shipmentStatus').textContent = loading ? QslI18n.t('正在读取') : loadError || filterError() || (cards.length ? '' : QslI18n.t(state.cards.length ? '暂无符合条件的记录' : '暂无记录寄送记录'));
    byId('shipmentStatus').dataset.error = String(!!loadError || !!filterError());
    byId('shipmentRows').closest('table').setAttribute('aria-busy', String(loading)); selection();
  }
  async function load(force = false) {
    clearTimeout(filterTimer);listController?.abort();listController=new AbortController();const generation=++state.generation;
    if(force===true)state.selected.clear();
    state.cards=[];loadError='';
    if(filterError()){loading=false;byId('shipmentRefresh').disabled=false;render();return false;}
    loading=true;byId('shipmentRefresh').disabled=true;byId('shipmentTestLabel').disabled=true;render();
    try{
      const data=await request(special?'shipments.php':'letters?'+listQuery(),false,{signal:listController.signal});
      if(generation!==state.generation)return false;
      if(!Array.isArray(data.cards)||(!special&&(!data.counts||!Number.isInteger(data.total))))throw Error('寄送列表响应无效，请刷新。');
      state.cards=data.cards;if(!special){listMeta=data;state.page=data.page;}
      if(typeof data.mail_enabled==='boolean')mailEnabled=data.mail_enabled;
      byId('shipmentSyncStatus').textContent=data.sync_error||(!mailEnabled?'寄信通知未启用，请检查邮件模板开关和邮件配置。':'');
      byId('shipmentTestLabel').disabled=false;return true;
    }catch(error){if(generation!==state.generation||error.name==='AbortError')return false;state.cards=[];loadError=error.message;return false;}
    finally{if(generation===state.generation){loading=false;byId('shipmentRefresh').disabled=false;render();if(dialog.open&&mailPanelUsed&&!notificationBusy&&!mailBusy.size)void refreshMailStatus();}}
  }
  async function previewIds(ids){
    if(bulkBusy||loading)return;bulkBusy=true;const generation=state.generation;render();let error='';
    try{const data=await request('letters?'+new URLSearchParams({view:'print',ids:ids.join(',')}));if(generation===state.generation)await openLabels(data.cards);}
    catch(e){error=e.message;}
    finally{bulkBusy=false;render();if(error)byId('shipmentStatus').textContent=error;}
  }
  function preview() {
    const labels = root.querySelectorAll('.qsl-print-label'), copies = Number(byId('labelCopies').value);
    const source = media === 'envelope' ? envelopePages[state.labelIndex] : labels[state.labelIndex * copies];
    const target = byId('labelPreview'); target.replaceChildren();
    if (!source) return;
    const box = document.createElement('div'); box.className = 'label-preview-box';
    const clone = source.cloneNode(true); box.append(clone); target.append(box);
    const w = parseFloat(source.style.width) * 96 / 25.4, h = parseFloat(source.style.height) * 96 / 25.4;
    const scale = Math.min(2, Math.max(.1, (target.clientWidth - 32) / w), 380 / h);
    box.style.width = `${w * scale}px`; box.style.height = `${h * scale}px`; clone.style.transform = `scale(${scale})`;
    if (media === 'envelope') { envelope.show(state.labels[state.labelIndex], state.ownerAddress); envelope.bindPreview(clone); }
    byId('labelCounter').textContent = `${state.labelIndex + 1} / ${state.labelCount}`;
    byId('labelPrev').disabled = state.labelIndex === 0; byId('labelNext').disabled = state.labelIndex >= state.labelCount - 1;
  }
  function invalidate() {
    ready = false; byId('labelPrint').disabled = true; root.replaceChildren(); measure.replaceChildren(); byId('labelPreview').replaceChildren(); byId('labelSheets').textContent = '';
    byId('labelPrev').disabled = byId('labelNext').disabled = true; byId('labelCounter').textContent = '';
  }
  function includeReturn() { return media === 'label' && state.mode === 'address' && byId('labelIncludeReturn').checked; }
  function printsQr() { return media === 'envelope' ? envelope.hasQr() : state.mode === 'qr'; }
  function needsOwnerAddress() { return media === 'envelope' ? envelope.needsOwner(state.labels) : includeReturn() && state.labels.some(card => !String(card.return_address || '').trim()); }
  function readOwnerAddress() {
    const generation = state.labelGeneration;
    ownerController?.abort(); ownerController = new AbortController(); state.ownerStatus = 'loading';
    byId('labelReturnRetry').disabled = true;
    request('settings', false, {signal: ownerController.signal}).then(data => {
      if (generation !== state.labelGeneration) return;
      if (typeof data?.return_address !== 'string') throw new Error('默认回邮地址响应无效。');
      state.ownerAddress = data.return_address; state.ownerStatus = 'loaded'; state.ownerError = '';
    }).catch(error => {
      if (generation !== state.labelGeneration || error.name === 'AbortError') return;
      state.ownerStatus = 'failed'; state.ownerError = `无法读取默认回邮地址：${error.message}`;
    }).finally(() => { if (generation === state.labelGeneration && dialog.open) build(); });
  }
  function build() {
    invalidate(); byId('labelError').textContent = ''; byId('labelWarning').textContent = '';
    envelopePages = [];
    byId('labelControls').hidden = media !== 'label'; byId('envelopeControls').hidden = media !== 'envelope';
    byId('labelAddressOptions').hidden = media === 'envelope' ? !needsOwnerAddress() : state.mode !== 'address';
    byId('labelIncludeReturn').parentElement.hidden = media === 'envelope';
    byId('labelNotificationStatus').hidden = !printsQr();renderMailDetails();
    byId('labelReturnRetry').hidden = !needsOwnerAddress();
    byId('labelReturnRetry').disabled = state.ownerStatus === 'loading';
    if (!state.labels.length) return;
    try {
      if (media === 'envelope') { buildEnvelopes(); return; }
      if (controls.slice(1).some(id => !byId(id).value.trim())) throw new Error(QslI18n.t('请填写完整的打印设置。'));
      const options = QslLabel.settings(byId('labelWidth').value, byId('labelHeight').value, byId('labelDpi').value, byId('labelOffsetX').value, byId('labelOffsetY').value);
      const copies = Number(byId('labelCopies').value);
      if (!Number.isInteger(copies) || copies < 1 || copies > 20 || copies * state.labels.length * (includeReturn() ? 2 : 1) > 200) throw new Error(QslI18n.t('每张份数须为 1–20，本次最多打印 200 张标签。'));
      if (needsOwnerAddress()) {
        if (state.ownerStatus === 'idle') readOwnerAddress();
        if (state.ownerStatus === 'loading') { byId('labelWarning').textContent = '正在读取默认回邮地址'; return; }
        if (state.ownerStatus === 'failed') throw new Error(state.ownerError);
      }
      const pages = [];
      for (const card of state.labels) {
        const labels = state.mode === 'address' ? [QslAddressLabel.create(card, options, measure)] : [QslLabel.create(card, {...options, test: state.test}, measure)];
        if (includeReturn()) labels.push(QslAddressLabel.create(card, {...options, kind: 'return', returnAddress: String(card.return_address || '').trim() || state.ownerAddress}, measure));
        for (const label of labels) for (let i = 0; i < copies; i++) pages.push(label.cloneNode(true));
      }
      state.labelCount = pages.length / copies; state.labelIndex = Math.min(state.labelIndex, state.labelCount - 1);
      root.replaceChildren(...pages); measure.replaceChildren();
      byId('labelPageStyle').textContent = `@page { size: ${options.width}mm ${options.height}mm; margin: 0; }`;
      if (state.mode === 'qr' && !state.test && state.labels.some(card => ['127.0.0.1', 'localhost', '[::1]'].includes(new URL(QslQr.url(card)).hostname))) byId('labelWarning').textContent = QslI18n.t('当前签收地址为本机地址，外部收件人无法访问。');
      byId('labelSheets').textContent = QslI18n.t("{0} × {1} mm · {2} 张", [options.width, options.height, pages.length]);
      ready = true; byId('labelPrint').disabled = false; preview();
      try { localStorage.setItem('qsl_label_settings', JSON.stringify({...options, preset: byId('labelPreset').value})); } catch {}
    } catch (error) { invalidate(); byId('labelError').textContent = QslI18n.t(error.message); }
  }
  function buildEnvelopes() {
    envelope.show(state.labels[state.labelIndex], state.ownerAddress);
    const options = envelope.settings();
    if (options.copies * state.labels.length > 200) throw Error('本次最多打印 200 封。');
    const errors = [], pages = [];
    if (needsOwnerAddress()) {
      if (state.ownerStatus === 'idle') readOwnerAddress();
      if (state.ownerStatus === 'loading') byId('labelWarning').textContent = '正在读取默认回邮地址';
      if (state.ownerStatus === 'failed') errors.push(state.ownerError);
    }
    for (const card of state.labels) {
      const result = envelope.create(card, measure); envelopePages.push(result.page.cloneNode(true));
      if (result.error) errors.push(result.error);
      for (let i = 0; i < options.copies; i++) pages.push(result.page.cloneNode(true));
    }
    state.labelCount = state.labels.length; state.labelIndex = Math.min(state.labelIndex, state.labelCount - 1);
    measure.replaceChildren();
    byId('labelPageStyle').textContent = `@page { size: ${options.width}mm ${options.height}mm; margin: 0; }`;
    byId('labelSheets').textContent = `${options.width} × ${options.height} mm · ${pages.length} 封`;
    const waitingForOwner = needsOwnerAddress() && state.ownerStatus === 'loading';
    if (!errors.length && !waitingForOwner) { root.replaceChildren(...pages); ready = true; byId('labelPrint').disabled = false; }
    else if (!waitingForOwner) byId('labelError').textContent = errors.slice(0, 3).join('\n');
    preview();
    if(envelope.hasQr()&&!errors.length&&state.labels.some(card=>['127.0.0.1','localhost','[::1]'].includes(new URL(QslQr.url(card)).hostname)))byId('labelWarning').textContent=QslI18n.t('当前签收地址为本机地址，外部收件人无法访问。');
    try { envelope.save(); } catch {}
  }
  async function openLabels(cards, test = false) {
    if (!cards.length) return;
    if (cards.length > 100) { byId('shipmentStatus').textContent = QslI18n.t('每次最多选择 100 张记录。'); return; }
    stopMailWatch();mailPanelUsed=false;byId('labelNotificationStatus').textContent='';byId('labelMailError').textContent='';
    state.labels = cards; state.labelIndex = 0; state.test = test;
    media = 'label'; envelope.clear(); envelopePages = [];
    for (const button of document.querySelectorAll('[data-print-media]')) { button.disabled = test; button.setAttribute('aria-pressed', String(button.dataset.printMedia === media)); }
    byId('labelPrint').lastChild.textContent = '打印标签';
    state.labelGeneration++; ownerController?.abort(); state.ownerStatus = 'idle'; state.ownerAddress = ''; state.ownerError = ''; state.mode = 'qr';
    byId('labelType').value = 'qr'; byId('labelType').disabled = test; byId('labelIncludeReturn').checked = false;
    byId('labelTitle').textContent = test ? QslI18n.t('打印校准标签') : QslI18n.t('二维码标签');
    if (test) byId('labelCopies').value = '1';
    if (!dialog.open) dialog.showModal();
    invalidate(); byId('labelError').textContent = QslI18n.t('正在准备标签');
    await document.fonts.ready;
    if (dialog.open) build();
  }
  for (const button of document.querySelectorAll('[data-status]')) button.onclick = () => {
    state.status = button.dataset.status; state.page = 1; state.selected.clear();
    for (const tab of document.querySelectorAll('[data-status]')) tab.setAttribute('aria-pressed', String(tab === button)); void load();
  };
  function changeFilter(delay=0) {
    clearTimeout(filterTimer);listController?.abort();state.generation++;state.page=1;state.selected.clear();state.cards=[];loading=true;loadError='';byId('shipmentExportStatus').textContent='';render();filterTimer=setTimeout(()=>void load(),delay);
  }
  byId('shipmentSearch').oninput=e=>{if(!e.isComposing)changeFilter(250);};
  byId('shipmentSearch').oncompositionend=()=>changeFilter(250);
  for(const event of ['input','paste','focusout'])byId('shipmentFilters').addEventListener(event,e=>{if(e.target.tagName==='INPUT')changeFilter(200);});
  byId('shipmentIncoming').onchange=()=>changeFilter();
  byId('shipmentSort').onchange=()=>{state.page=1;void load();};
  byId('shipmentPageSize').onchange=()=>{state.page=1;void load();};
  byId('clearSelected').onclick=()=>{state.selected.clear();render();};
  byId('selectFiltered').onclick=async()=>{
    if(loading||bulkBusy)return;
    if((special?filtered().length:listMeta.total)>100){byId('shipmentStatus').textContent='筛选结果超过 100 条，请缩小范围或跨页分批勾选；导出全部筛选结果不受此限制。';return;}
    bulkBusy=true;const generation=state.generation;render();let error='';
    try{const data=special?{cards:filtered()}:await request('letters?'+listQuery({page:'1',page_size:'100'}));
      if(generation!==state.generation)return;if(data.total>100)throw Error('筛选结果已超过 100 条，请刷新后分批选择。');state.selected=new Set(data.cards.filter(printable).map(card=>card.id));
    }catch(e){error=e.message;}finally{bulkBusy=false;render();if(error)byId('shipmentStatus').textContent=error;}
  };
  byId('shipmentReset').onclick = () => {
    fromDate.set(''); toDate.set(''); byId('shipmentSearch').value = ''; byId('shipmentIncoming').value = ''; byId('shipmentSort').value = 'created_desc'; state.status = '';
    for (const tab of document.querySelectorAll('[data-status]')) tab.setAttribute('aria-pressed', String(tab.dataset.status === ''));
    changeFilter();
  };
  byId('shipmentExportScope').onchange = () => { byId('shipmentExportStatus').textContent = ''; selection(); };
  byId('shipmentExport').onclick=async()=>{
    if(byId('shipmentExport').disabled)return;
    const selected=byId('shipmentExportScope').value==='selected';bulkBusy=true;render();
    try{
      if(special){const cards=filtered().filter(card=>!selected||state.selected.has(card.id));QslShipmentExport.download(cards);byId('shipmentExportStatus').textContent='已生成 '+cards.length+' 条记录的 CSV';}
      else{const params=selected?new URLSearchParams({view:'export',ids:[...state.selected].join(',')}):listQuery({view:'export'});
        const result=await request('letters?'+params,false,{download:true});QslShipmentExport.downloadBlob(result.blob,result.count);byId('shipmentExportStatus').textContent='已生成 '+result.count+' 条记录的 CSV';}
    }catch(e){byId('shipmentExportStatus').textContent=e.message;}
    finally{bulkBusy=false;render();}
  };
  byId('shipmentTestLabel').onclick = () => {
    const now = new Date(), pad = n => String(n).padStart(2, '0');
    const created = `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())} ${pad(now.getHours())}:${pad(now.getMinutes())}:${pad(now.getSeconds())}`;
    openLabels([{id: 'test', call_sign: QslI18n.t('打印测试'), record_no: 'TEST-PRINT-0001', created_at: created}], true);
  };
  byId('shipmentPrev').onclick = () => { state.page--; special?render():void load(); };
  byId('shipmentNext').onclick = () => { state.page++; special?render():void load(); };
  byId('shipmentRefresh').onclick = () => load(true);
  byId('selectAll').onchange = event => {
    const cards=(special?filtered().slice((state.page-1)*pageSize(),state.page*pageSize()):filtered()).filter(printable);
    if(event.target.checked&&new Set([...state.selected,...cards.map(c=>c.id)]).size>100){event.target.checked=false;byId('shipmentStatus').textContent='每批最多选择 100 条记录，请分批打印。';return;}
    for(const card of cards)event.target.checked?state.selected.add(card.id):state.selected.delete(card.id);
    render();
  };
  byId('printSelected').onclick = () => { if (!byId('printSelected').disabled) special?openLabels(filtered().filter(card => state.selected.has(card.id))):previewIds([...state.selected]); };
  window.addEventListener('qsl-language-change', render);
  byId('labelClose').onclick = () => { invalidate(); dialog.close(); };
  dialog.addEventListener('close', () => { stopMailWatch();state.labelGeneration++; ownerController?.abort(); invalidate(); envelope.clear(); envelopePages = []; state.labels = []; state.test = false; state.ownerAddress = ''; state.ownerStatus = 'idle'; });
  for (const button of document.querySelectorAll('[data-print-media]')) button.onclick = () => {
    media = button.dataset.printMedia; state.labelIndex = 0;
    for (const tab of document.querySelectorAll('[data-print-media]')) tab.setAttribute('aria-pressed', String(tab === button));
    byId('labelTitle').textContent = media === 'envelope' ? '信封打印' : state.mode === 'address' ? '地址标签' : '二维码标签';
    byId('labelPrint').lastChild.textContent = media === 'envelope' ? '打印信封' : '打印标签'; build();
  };
  byId('labelType').onchange = () => {
    state.mode = byId('labelType').value; state.labelIndex = 0;
    byId('labelTitle').textContent = state.mode === 'address' ? '地址标签' : QslI18n.t('二维码标签'); build();
  };
  byId('labelIncludeReturn').onchange = build;
  byId('labelReturnRetry').onclick = () => { state.ownerStatus = 'idle'; state.ownerAddress = ''; state.ownerError = ''; build(); };
  byId('labelPrev').onclick = () => { state.labelIndex--; preview(); };
  byId('labelNext').onclick = () => { state.labelIndex++; preview(); };
  byId('labelPreset').onchange = () => {
    const custom = byId('labelPreset').value === 'custom';
    byId('labelWidth').disabled = byId('labelHeight').disabled = !custom;
    if (!custom) { const [w, h] = byId('labelPreset').value.split('x'); byId('labelWidth').value = w; byId('labelHeight').value = h; }
    build();
  };
  for (const id of controls.slice(1)) byId(id).addEventListener('input', build);
  byId('labelResetOffset').onclick = () => { byId('labelOffsetX').value = '0'; byId('labelOffsetY').value = '0'; build(); };
  let notificationBusy = false;
  async function notifyPrint(cards) {
    if (notificationBusy || !cards.length) return;
    const version=mailWatchVersion;notificationBusy = true;mailPanelUsed=true;byId('labelNotificationStatus').textContent = QslI18n.t('正在安排寄信通知');renderMailDetails();
    const post = data => request('notifications.php', false, {method: 'POST', body: JSON.stringify(data)});
    try {
      const queued = await post({action: 'print', card_ids: cards.map(card => card.id)});
      let submitted = 0, unresolved = 0;
      for (const item of queued) {
        applyMailRows([item]);
        if(item.status==='sent'){for(const card of [...state.cards,...state.labels])if(Number(card.id)===Number(item.id))card.notification_status='sent';submitted++;continue;}
        if(['failed','unknown','sending'].includes(item.status)){unresolved++;continue;}
        if (item.status !== 'pending') continue;
        const result = await post({action: 'dispatch', card_id: item.id});
        for(const card of [...state.cards,...state.labels])if(Number(card.id)===Number(item.id)){card.notification_status=result.status;card.notification_error=result.last_error;}
        if (result.status === 'sent') submitted++; else unresolved++;
      }
      if(version===mailWatchVersion)byId('labelNotificationStatus').textContent = QslI18n.t("通知已提交 {0} 条", [submitted]) + (unresolved ? QslI18n.t("，{0} 条需在寄送记录中核查", [unresolved]) : '');
    } catch (error) { if(version===mailWatchVersion)byId('labelMailError').textContent='邮件操作未完成：'+error.message+'；请刷新状态后决定是否重试。'; }
    finally {notificationBusy = false;render();if(version===mailWatchVersion&&dialog.open){renderMailDetails();await refreshMailStatus();}}
  }
  byId('labelPrint').onclick = async () => {
    if (state.printing||mailBusy.size) return;
    if (notificationBusy && printsQr()) { byId('labelNotificationStatus').textContent = QslI18n.t('上一批寄信通知仍在处理，请稍后再打印。'); return; }
    build(); if (!ready) return;
    state.printing = true;
    const locked=[...dialog.querySelectorAll('input,select,textarea,button')].map(el=>[el,el.disabled]);locked.forEach(([el])=>el.disabled=true);
    byId('labelClose').disabled=true;byId('labelPrint').disabled=true;
    try {
      if(!state.test&&printsQr()){const ids=[...new Set(state.labels.filter(c=>c.record_kind==='postmark').map(c=>c.letter_id||c.id))];if(ids.length)await request('letter-print-mark',false,{method:'POST',body:JSON.stringify({letter_ids:ids,units:state.labels.filter(c=>c.unit).map(c=>({token:c.public_token,code:c.record_no}))})});}
      const notices = state.test || !printsQr() || !mailEnabled ? [] : state.labels.filter(card => card.notification_email && card.notification_can_send!==false && ['draft', 'pending'].includes(card.notification_status));
      if(!state.test&&printsQr()){mailPanelUsed=true;mailPolls=0;renderMailDetails();if(notices.length)void notifyPrint(notices);else void refreshMailStatus();}window.print();
    } catch(error){byId('labelError').textContent=error.message;}
    finally { locked.forEach(([el,disabled])=>el.disabled=disabled);state.printing=false;byId('labelClose').disabled=false;byId('labelPrint').disabled=!ready;renderMailDetails();if(!state.test)void load(); }
  };
  dialog.addEventListener('cancel',event=>{if(state.printing)event.preventDefault();});
  // Print media hides the measuring host; use the already validated screen layout.
  window.addEventListener('beforeprint', () => { if (!dialog.open || !ready) invalidate(); });
  new ResizeObserver(() => { if (dialog.open && (ready || envelopePages.length)) preview(); }).observe(byId('labelPreview'));
  try {
    const saved = JSON.parse(localStorage.getItem('qsl_label_settings'));
    if (saved) {
      const valid = QslLabel.settings(saved.width, saved.height, saved.dpi, saved.offsetX, saved.offsetY);
      byId('labelWidth').value = valid.width; byId('labelHeight').value = valid.height; byId('labelDpi').value = valid.dpi;
      byId('labelOffsetX').value = valid.offsetX; byId('labelOffsetY').value = valid.offsetY;
      const value = `${valid.width}x${valid.height}`;
      byId('labelPreset').value = ['40x30', '50x30', '60x40', '60x80'].includes(value) ? value : 'custom';
      byId('labelWidth').disabled = byId('labelHeight').disabled = byId('labelPreset').value !== 'custom';
    }
  } catch {}
  load().then(loaded => {
    if (!loaded) return;
    if(new URLSearchParams(location.search).has('units')||new URLSearchParams(location.search).has('batch')){if(state.cards.length)openLabels(state.cards);return;}
    const id = new URLSearchParams(location.search).get('card') || sessionStorage.getItem('qsl_print_card'); sessionStorage.removeItem('qsl_print_card');
    if (!id) return;
    void previewIds([id]);
  });
})();
