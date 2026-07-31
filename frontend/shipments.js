(() => {
  const base = (window.QSL_CONFIG?.apiBase || '/api').replace(/\/$/, '');
  let token = PostmarkSession.token();
  const byId = id => document.getElementById(id);
  const state = {labels: [], labelIndex: 0, labelCount: 0, labelGeneration: 0, printing: false, test: false, mode: 'qr', ownerStatus: 'idle', ownerAddress: '', ownerError: ''};
  const routeQuery=new URLSearchParams(location.search),special=routeQuery.has("units")||routeQuery.has("batch");
  let ownerController;
  let mailTimer,mailController,mailWatchVersion=0,mailReadVersion=0,mailPolls=0,mailPanelUsed=false;
  const mail=Vue.reactive({enabled:true,notifying:false,busy:new Set()});
  const dialog = byId('labelDialog'), root = byId('labelPrintRoot'), measure = byId('labelMeasure');
  const controls = ['labelPreset', 'labelWidth', 'labelHeight', 'labelDpi', 'labelCopies', 'labelOffsetX', 'labelOffsetY'];
  let ready = false, buildVersion = 0;
  let media = 'label', envelopePages = [];
  const envelope = QslEnvelope.mount(byId('envelopeControls'), () => { if (media === 'envelope') build(); });
  function node(tag, value, className = '') { const el = document.createElement(tag); el.textContent = value; el.className = className; return el; }
  async function request(path, retried = false, options = {}) {
    {
      if(path.startsWith('shipments.php')){const query=new URLSearchParams(location.search),units=query.get('units'),batch=query.get('batch');const exporting=path.endsWith('?export=1');path=batch?'return-print?batch_id='+encodeURIComponent(batch):units?'letter-units-print?letter_id='+encodeURIComponent(units):'letters?view=print';if(exporting)path+='&export=1';}
      if(path.startsWith('notifications.php')){path=path.replace('notifications.php','letter-mail').replace('card_ids=','letter_ids=');if(options.body){const body=JSON.parse(options.body);if(body.card_id!==undefined){body.letter_id=body.card_id;delete body.card_id;}if(body.card_ids){body.letter_ids=body.card_ids;delete body.card_ids;}options={...options,body:JSON.stringify(body)};}}
    }
    const {download=false,...fetchOptions}=options;
    const response = await fetch(`${base}/${path}`, {...fetchOptions, headers: {'Content-Type': 'application/json', 'X-Admin-Token': token}, cache: 'no-store'});
    if (response.status === 401 && !retried) {
      const site = await fetch(`${base}/site`).then(res => res.json());
      if (site.data?.account_login) {
        sessionStorage.setItem('qsl_login_return', special ? 'shipments'+location.search : 'shipments');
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
    const choice=QslShipmentMail.action(card,mail.enabled),key=card.id;
    if(!choice||mail.busy.size||mail.notifying||state.printing)return;
    if(!confirm(choice.confirm?'发送结果不确定。请先核查收件箱及邮件服务日志；确认再次发送可能产生重复邮件，是否继续？':'向 '+card.notification_email+' 发送寄信通知？'))return;
    let feedback='';mail.busy.add(key);renderMailDetails();
    try{
      const result=await request('notifications.php',false,{method:'POST',body:JSON.stringify({card_id:card.id,action:choice.action,confirm_unknown:choice.confirm})});
      applyMailRows([{id:card.id,...result}]);await list.reload();
      feedback=result.status==='sent'?'寄信通知已提交发信服务，尚不能确认收件箱送达。':result.last_error||QslShipmentMail.describe({notification_email:card.notification_email,notification_status:result.status});
      if(dialog.open){mailPanelUsed=true;await refreshMailStatus();}
    }catch(error){
      feedback='邮件操作未完成：'+error.message+' 请先刷新状态，勿连续重发。';
      if(dialog.open){mailPanelUsed=true;byId('labelMailError').textContent=feedback;await refreshMailStatus();}
      else await list.reload();
    }finally{mail.busy.delete(key);renderMailDetails();list.feedback=feedback;}
  }
  function applyMailRows(rows){
    for(const row of rows)for(const card of [...list.cards,...state.labels])if(Number(card.id)===Number(row.id)){
      card.notification_status=row.status;card.notification_unavailable=false;
      if(Object.hasOwn(row,'last_error'))card.notification_error=row.last_error||'';
      if(Object.hasOwn(row,'stale'))card.notification_stale=row.stale;
      for(const key of ['sent_at','attempted_at','attempts'])if(Object.hasOwn(row,key))card['notification_'+key]=row[key];
      for(const key of ['can_send','can_retry'])if(Object.hasOwn(row,key))card['notification_'+key]=row[key];
    }
  }
  async function refreshCardMail(card){
    let feedback='';
    try{
      const data=await request('notifications.php?action=status&card_ids='+card.id,true);
      if(!Array.isArray(data.rows))throw Error('邮件状态响应无效');mail.enabled=data.enabled;applyMailRows(data.rows);
      if(!data.rows.some(row=>Number(row.id)===Number(card.id)))card.notification_unavailable=true;
      feedback=card.call_sign+'：'+QslShipmentMail.describe(card);
    }catch(error){card.notification_unavailable=true;feedback='状态刷新失败：'+error.message+'；未自动重试发信。';}
    finally{renderMailDetails();list.feedback=feedback;}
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
      row.append(text);const choice=QslShipmentMail.action(card,mail.enabled);
      if(choice){const button=node('button',choice.label,'text-button');button.type='button';button.disabled=state.printing||mail.notifying||mail.busy.size>0;button.onclick=()=>sendNotice(card);row.append(button);}
      host.append(row);counts[description]=(counts[description]||0)+1;
    }
    if(mailPanelUsed)byId('labelNotificationStatus').textContent=Object.entries(counts).map(([label,count])=>label+' '+count+' 条').join('；');
    byId('labelMailRefresh').disabled=state.printing||!state.labels.some(card=>card.id>0);
    byId('labelPrint').disabled=!ready||state.printing||mail.busy.size>0;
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
      mail.enabled=data.enabled;applyMailRows(data.rows);
      for(const card of state.labels)if(!data.rows.some(row=>Number(row.id)===Number(card.id)))card.notification_unavailable=true;
      byId('labelMailError').textContent=data.enabled?'':'寄信通知未启用，请检查邮件设置及权限。';
      renderMailDetails();
      if(data.rows.some(row=>['pending','sending'].includes(row.status)&&!row.stale)&&mailPolls<5){const delay=[2000,4000,8000,10000,10000][mailPolls++];mailTimer=setTimeout(()=>{if(!document.hidden)void refreshMailStatus();},delay);}
    }catch(error){if(error.name==='AbortError'&&!timedOut||watch!==mailWatchVersion||read!==mailReadVersion)return;for(const card of [...list.cards,...state.labels])if(ids.includes(card.id))card.notification_unavailable=true;byId('labelMailError').textContent='状态刷新失败：'+(timedOut?'读取超时':error.message)+'；未自动重试发信。';}
    finally{clearTimeout(timeout);if(watch===mailWatchVersion&&read===mailReadVersion){renderMailDetails();byId('labelMailRefresh').disabled=false;}}
  }
  byId('labelMailRefresh').onclick=()=>{mailPanelUsed=true;mailPolls=0;void refreshMailStatus();};
  document.addEventListener('visibilitychange',()=>{if(document.hidden){clearTimeout(mailTimer);mailController?.abort();}else if(dialog.open&&mailPanelUsed&&mailPolls<5&&state.labels.some(card=>['pending','sending'].includes(card.notification_status)))void refreshMailStatus();});
  window.addEventListener('pagehide',stopMailWatch);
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
    buildVersion++;
    ready = false; byId('labelPrint').disabled = true; root.replaceChildren(); measure.replaceChildren(); byId('labelPreview').replaceChildren(); byId('labelSheets').textContent = '';
    byId('labelPrev').disabled = byId('labelNext').disabled = true; byId('labelCounter').textContent = '';
  }
  function includeReturn() { return media === 'label' && state.mode === 'address' && byId('labelIncludeReturn').checked; }
  function printsQr() { return media === 'envelope' ? envelope.hasQr() : state.mode !== 'address'; }
  function labelTitle() {
    if(state.mode==='parcel')return '总包二维码和地址';
    return state.mode==='address'?'地址标签':QslI18n.t('二维码标签');
  }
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
  function applyPaperSize({width, height}) {
    byId('labelPageStyle').textContent = `@page { size: ${width}mm ${height}mm; margin: 0; }`;
  }
  async function build() {
    invalidate(); byId('labelError').textContent = ''; byId('labelWarning').textContent = '';
    const version = buildVersion;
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
      options.rotation = Number(byId('labelRotation').value);
      const copies = Number(byId('labelCopies').value);
      if (!Number.isInteger(copies) || copies < 1 || copies > 20 || copies * state.labels.length * (includeReturn() || state.mode==='parcel' ? 2 : 1) > 200) throw new Error(QslI18n.t('每张份数须为 1–20，本次最多打印 200 张标签。'));
      if (needsOwnerAddress()) {
        if (state.ownerStatus === 'idle') readOwnerAddress();
        if (state.ownerStatus === 'loading') { byId('labelWarning').textContent = '正在读取默认回邮地址'; return; }
        if (state.ownerStatus === 'failed') throw new Error(state.ownerError);
      }
      const pages = [];
      for (const card of state.labels) {
        const labels = state.mode === 'address' ? [QslAddressLabel.create(card, options, measure)] : [QslLabel.create(card, {...options, test: state.test}, measure)];
        if(state.mode==='parcel')labels.push(QslAddressLabel.create(card, options, measure));
        if (includeReturn()) labels.push(QslAddressLabel.create(card, {...options, kind: 'return', returnAddress: String(card.return_address || '').trim() || state.ownerAddress}, measure));
        for (const label of labels) {
          if (options.rotation) {
            await QslLabel.rasterize(label, options);
            if (version !== buildVersion) return;
          }
          for (let i = 0; i < copies; i++) pages.push(label.cloneNode(true));
          label.remove();
        }
      }
      state.labelCount = pages.length / copies; state.labelIndex = Math.min(state.labelIndex, state.labelCount - 1);
      root.replaceChildren(...pages); measure.replaceChildren();
      if (options.rotation) {
        await Promise.all(Array.from(root.querySelectorAll('.label-print-bitmap'), image => image.decode()));
        if (version !== buildVersion) return;
      }
      applyPaperSize(options);
      if (printsQr() && !state.test && state.labels.some(card => ['127.0.0.1', 'localhost', '[::1]'].includes(new URL(QslQr.url(card)).hostname))) byId('labelWarning').textContent = QslI18n.t('当前签收地址为本机地址，外部收件人无法访问。');
      byId('labelSheets').textContent = QslI18n.t("{0} × {1} mm · {2} 张", [options.width, options.height, pages.length]);
      ready = true; byId('labelPrint').disabled = false; preview();
      try { localStorage.setItem('qsl_label_settings', JSON.stringify({...options, preset: byId('labelPreset').value})); } catch {}
    } catch (error) {
      if (version !== buildVersion) return;
      invalidate(); byId('labelError').textContent = QslI18n.t(error.message);
    }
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
      const result = envelope.create(card, measure, state.test); envelopePages.push(result.page.cloneNode(true));
      if (result.error) errors.push(result.error);
      for (let i = 0; i < options.copies; i++) pages.push(result.page.cloneNode(true));
    }
    state.labelCount = state.labels.length; state.labelIndex = Math.min(state.labelIndex, state.labelCount - 1);
    measure.replaceChildren();
    applyPaperSize(options);
    byId('labelSheets').textContent = `${options.width} × ${options.height} mm · ${pages.length} 封`;
    const waitingForOwner = needsOwnerAddress() && state.ownerStatus === 'loading';
    if (!errors.length && !waitingForOwner) { root.replaceChildren(...pages); ready = true; byId('labelPrint').disabled = false; }
    else if (!waitingForOwner) byId('labelError').textContent = errors.slice(0, 3).join('\n');
    preview();
    if(!state.test&&envelope.hasQr()&&!errors.length&&state.labels.some(card=>['127.0.0.1','localhost','[::1]'].includes(new URL(QslQr.url(card)).hostname)))byId('labelWarning').textContent=QslI18n.t('当前签收地址为本机地址，外部收件人无法访问。');
    try { envelope.save(); } catch {}
  }
  async function openLabels(cards, test = false) {
    if (!cards.length) return;
    if (cards.length > 100) { list.feedback = QslI18n.t('每次最多选择 100 张记录。'); return; }
    stopMailWatch();mailPanelUsed=false;byId('labelNotificationStatus').textContent='';byId('labelMailError').textContent='';
    state.labels = cards; state.labelIndex = 0; state.test = test;
    media = 'label'; envelope.clear(); envelopePages = [];
    for (const button of document.querySelectorAll('[data-print-media]')) { button.setAttribute('aria-pressed', String(button.dataset.printMedia === media)); }
    byId('labelPrint').lastChild.textContent = '打印标签';
    state.labelGeneration++; ownerController?.abort(); state.ownerStatus = 'idle'; state.ownerAddress = ''; state.ownerError = ''; state.mode = 'qr';
    const parcel=cards.every(card=>card.return_batch===true);
    const parcelOption=byId('labelType').querySelector('[value="parcel"]');
    parcelOption.hidden=parcelOption.disabled=!parcel;
    if(parcel)state.mode='parcel';
    byId('labelType').value = state.mode; byId('labelType').disabled = test; byId('labelIncludeReturn').checked = false;
    byId('labelTitle').textContent = test ? QslI18n.t('打印校准标签') : labelTitle();
    if (test) byId('labelCopies').value = '1';
    if (!dialog.open) dialog.showModal();
    invalidate(); byId('labelError').textContent = QslI18n.t('正在准备标签');
    await document.fonts.ready;
    if (dialog.open) build();
  }
  function calibrate() {
    const now = new Date(), pad = n => String(n).padStart(2, '0');
    const created = `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())} ${pad(now.getHours())}:${pad(now.getMinutes())}:${pad(now.getSeconds())}`;
    openLabels([{id: 'test', call_sign: QslI18n.t('打印测试'), record_no: 'TEST-PRINT-0001', address: '示例路 1 号（信封校准）', postal_code: '330000', return_address: '校准寄件人 · 示例路 2 号', created_at: created}], true);
  };
  byId('labelClose').onclick = () => { invalidate(); dialog.close(); };
  dialog.addEventListener('close', () => { stopMailWatch();state.labelGeneration++; ownerController?.abort(); invalidate(); envelope.clear(); envelopePages = []; state.labels = []; state.test = false; state.ownerAddress = ''; state.ownerStatus = 'idle'; });
  for (const button of document.querySelectorAll('[data-print-media]')) button.onclick = () => {
    media = button.dataset.printMedia; state.labelIndex = 0;
    for (const tab of document.querySelectorAll('[data-print-media]')) tab.setAttribute('aria-pressed', String(tab === button));
    byId('labelTitle').textContent = state.test ? (media === 'envelope' ? '打印校准信封' : QslI18n.t('打印校准标签')) : media === 'envelope' ? '信封打印' : labelTitle();
    byId('labelPrint').lastChild.textContent = media === 'envelope' ? '打印信封' : '打印标签'; build();
  };
  byId('labelType').onchange = () => {
    state.mode = byId('labelType').value; state.labelIndex = 0;
    byId('labelTitle').textContent = labelTitle(); build();
  };
  byId('labelIncludeReturn').onchange = build;
  byId('labelRotation').onchange = build;
  byId('labelReturnRetry').onclick = () => { state.ownerStatus = 'idle'; state.ownerAddress = ''; state.ownerError = ''; build(); };
  byId('labelPrev').onclick = () => { state.labelIndex--; preview(); };
  byId('labelNext').onclick = () => { state.labelIndex++; preview(); };
  byId('labelPreset').onchange = () => {
    const custom = byId('labelPreset').value === 'custom';
    if (!custom) { const [w, h] = byId('labelPreset').value.split('x'); byId('labelWidth').value = w; byId('labelHeight').value = h; }
    build();
  };
  for (const id of controls.slice(1)) byId(id).addEventListener('input', () => {
    if (id === 'labelWidth' || id === 'labelHeight') byId('labelPreset').value = 'custom';
    build();
  });
  byId('labelResetOffset').onclick = () => { byId('labelOffsetX').value = '0'; byId('labelOffsetY').value = '0'; build(); };

  async function notifyPrint(cards) {
    if (mail.notifying || !cards.length) return;
    const version=mailWatchVersion;mail.notifying = true;mailPanelUsed=true;byId('labelNotificationStatus').textContent = QslI18n.t('正在安排寄信通知');renderMailDetails();
    const post = data => request('notifications.php', false, {method: 'POST', body: JSON.stringify(data)});
    try {
      const queued = await post({action: 'print', card_ids: cards.map(card => card.id)});
      let submitted = 0, unresolved = 0;
      for (const item of queued) {
        applyMailRows([item]);
        if(item.status==='sent'){for(const card of [...list.cards,...state.labels])if(Number(card.id)===Number(item.id))card.notification_status='sent';submitted++;continue;}
        if(['failed','unknown','sending'].includes(item.status)){unresolved++;continue;}
        if (item.status !== 'pending') continue;
        const result = await post({action: 'dispatch', card_id: item.id});
        for(const card of [...list.cards,...state.labels])if(Number(card.id)===Number(item.id)){card.notification_status=result.status;card.notification_error=result.last_error;}
        if (result.status === 'sent') submitted++; else unresolved++;
      }
      if(version===mailWatchVersion)byId('labelNotificationStatus').textContent = QslI18n.t("通知已提交 {0} 条", [submitted]) + (unresolved ? QslI18n.t("，{0} 条需在寄送记录中核查", [unresolved]) : '');
    } catch (error) { if(version===mailWatchVersion)byId('labelMailError').textContent='邮件操作未完成：'+error.message+'；请刷新状态后决定是否重试。'; }
    finally {mail.notifying = false;if(version===mailWatchVersion&&dialog.open){renderMailDetails();await refreshMailStatus();}}
  }
  byId('labelPrint').onclick = async () => {
    if (state.printing||mail.busy.size) return;
    if (mail.notifying && printsQr()) { byId('labelNotificationStatus').textContent = QslI18n.t('上一批寄信通知仍在处理，请稍后再打印。'); return; }
    if (!ready) return;
    state.printing = true;
    const locked=[...dialog.querySelectorAll('input,select,textarea,button')].map(el=>[el,el.disabled]);locked.forEach(([el])=>el.disabled=true);
    byId('labelClose').disabled=true;byId('labelPrint').disabled=true;
    try {
      if(!state.test&&printsQr()){const ids=[...new Set(state.labels.filter(c=>c.record_kind==='postmark').map(c=>c.letter_id||c.id))];if(ids.length)await request('letter-print-mark',false,{method:'POST',body:JSON.stringify({letter_ids:ids,units:state.labels.filter(c=>c.unit).map(c=>({token:c.public_token,code:c.record_no}))})});}
      const notices = state.test || !printsQr() || !mail.enabled ? [] : state.labels.filter(card => card.notification_email && card.notification_can_send!==false && ['draft', 'pending'].includes(card.notification_status));
      if(!state.test&&printsQr()){mailPanelUsed=true;mailPolls=0;renderMailDetails();if(notices.length)void notifyPrint(notices);else void refreshMailStatus();}window.print();
    } catch(error){byId('labelError').textContent=error.message;}
    finally { locked.forEach(([el,disabled])=>el.disabled=disabled);state.printing=false;byId('labelClose').disabled=false;byId('labelPrint').disabled=!ready;renderMailDetails();if(!state.test)void list.reload(); }
  };
  dialog.addEventListener('cancel',event=>{if(state.printing)event.preventDefault();});
  // Print media hides the measuring host; use the already validated screen layout.
  window.addEventListener('beforeprint', () => { if (!dialog.open || !ready) invalidate(); });
  new ResizeObserver(() => { if (dialog.open && (ready || envelopePages.length)) preview(); }).observe(byId('labelPreview'));
  try {
    const saved = JSON.parse(localStorage.getItem('qsl_label_settings'));
    if (saved) {
      const valid = QslLabel.settings(saved.width, saved.height, saved.dpi, saved.offsetX, saved.offsetY);
      if ([-90,90].includes(saved.rotation)) byId('labelRotation').value = String(saved.rotation);
      byId('labelWidth').value = valid.width; byId('labelHeight').value = valid.height; byId('labelDpi').value = valid.dpi;
      byId('labelOffsetX').value = valid.offsetX; byId('labelOffsetY').value = valid.offsetY;
      const value = `${valid.width}x${valid.height}`;
      byId('labelPreset').value = ['40x30', '50x30', '60x40', '60x80'].includes(value) ? value : 'custom';
    }
  } catch {}
  const list=PostmarkShipmentList.mount({
    request,special,mail,openLabels,calibrate,sendNotice,refreshCardMail,
    afterLoad(){if (dialog.open && mailPanelUsed && !mail.notifying && !mail.busy.size) void refreshMailStatus();}
  });
  list.reload().then(loaded => {
    if (!loaded) return;
    if(new URLSearchParams(location.search).has('units')||new URLSearchParams(location.search).has('batch')){if(list.cards.length)openLabels(list.cards);return;}
    const id = new URLSearchParams(location.search).get('card') || sessionStorage.getItem('qsl_print_card'); sessionStorage.removeItem('qsl_print_card');
    if (!id) return;
    void list.previewIds([id]);
  });
})();
