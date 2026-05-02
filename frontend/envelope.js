window.QslEnvelope = (() => {
  const presets = {'176x125':'3号 / B6', '220x110':'5号 / DL', '230x120':'ZL', '229x162':'C5', '324x229':'C4', '162x114':'C6'};
  const defaults = () => ({width:220, height:110, offsetX:0, offsetY:0, postalMode:'fixed', pitch:7, sender:false, postal:false,
    blocks:{recipient:{x:55,y:36,width:151,font:14,line:1.6}, sender:{x:110,y:77,width:98,font:10,line:1.5}, postal:{x:22,y:10,width:170,font:18,line:1.5}, qr:{x:8,y:60,width:32,font:7,line:1.4}}, chars:[]});
  function mount(host, changed) {
    let layout = defaults(), edits = new Map(), card, owner = '', selected = 'recipient', lastError = '', content = 'both';
    try {
      const saved = JSON.parse(localStorage.getItem('qsl_envelope_layout'));
      if (saved) {
        const candidate = {...defaults(), ...saved, blocks:{...defaults().blocks,...saved.blocks}};
        if(!saved.blocks?.qr) candidate.blocks.qr.y=candidate.height-50;
        validate(candidate);
        layout = layoutData(candidate);
      }
    } catch {}
    const controls = {};
    function field(id, title, type, value, options) {
      const label = document.createElement('label'); label.textContent = title;
      const el = document.createElement(type === 'select' ? 'select' : type === 'textarea' ? 'textarea' : 'input');
      el.id = `envelope${id}`; controls[id] = el;
      if (el.tagName === 'INPUT') el.type = type;
      if (options) for (const [key, text] of Object.entries(options)) { const option = document.createElement('option'); option.value = key; option.textContent = text; el.append(option); }
      if (type === 'number') { el.step = '.1'; el.inputMode = 'decimal'; }
      if (type === 'checkbox') { el.checked = !!value; label.className = 'checkbox-label'; } else el.value = value;
      label.append(el); host.append(label); return el;
    }
    host.className = 'envelope-controls';
    field('Content','信封内容','select','both',{both:'地址 + 二维码',address:'仅地址',qr:'仅二维码'}).onchange=()=>{
      content=controls.Content.value;
      if(content==='qr')selected='qr';else if(content==='address'&&selected==='qr')selected='recipient';
      syncEditor();changed();
    };
    controls.Content.parentElement.classList.add('envelope-content-mode');
    field('Preset','信封尺寸','select','220x110',Object.fromEntries([...Object.entries(presets).map(([k,v])=>[k,`${v} · ${k.replace('x',' × ')} mm`]),['custom','自定义']]));
    controls.Preset.parentElement.classList.add('envelope-size');
    for (const [id,title,key] of [['Width','宽（mm）','width'],['Height','高（mm）','height'],['OffsetX','水平偏移（mm）','offsetX'],['OffsetY','垂直偏移（mm）','offsetY']]) {
      field(id,title,'number',layout[key]).oninput = () => { layout[key] = Number(controls[id].value || NaN); changed(); };
    }
    field('Copies','每封份数','number',1).step = '1'; controls.Copies.min = '1'; controls.Copies.max = '20'; controls.Copies.oninput = changed;
    field('Sender','打印寄件地址','checkbox',layout.sender).onchange = () => {layout.sender=controls.Sender.checked; changed();};
    field('Postal','打印邮编','checkbox',layout.postal).onchange = () => {layout.postal=controls.Postal.checked; changed();};
    field('PostalMode','邮编排版','select',layout.postalMode,{text:'连续文字',fixed:'固定间距',manual:'逐字手工排版'}).onchange = () => { layout.postalMode=controls.PostalMode.value; changed(); };
    field('Pitch','邮编中心间距（mm）','number',layout.pitch).oninput = () => {layout.pitch=Number(controls.Pitch.value || NaN); changed();};
    field('Element','编辑项目','select','recipient',{recipient:'收件地址',sender:'寄件地址',postal:'邮编',qr:'二维码'}).onchange = () => {selected=controls.Element.value; syncEditor(); changed();};
    field('Text','打印内容','textarea','').maxLength = 10000;
    controls.Text.parentElement.classList.add('envelope-text');
    controls.Text.oninput = () => { if (!card) return; const edit=edits.get(card.id)||{}; edit[selected]=controls.Text.value; edits.set(card.id,edit); changed(); };
    for (const [id,title,key] of [['X','左距（mm）','x'],['Y','上距（mm）','y'],['BlockWidth','文本宽（mm）','width'],['Font','字号（pt）','font'],['Line','行距倍数','line']]) {
      field(id,title,'number',0).oninput = () => {layout.blocks[selected][key]=Number(controls[id].value || NaN); changed();};
    }
    controls.Font.min='6'; controls.Font.max='48'; controls.Line.min='1'; controls.Line.max='3';
    const reset = document.createElement('button'); reset.type='button'; reset.className='icon-button'; reset.id='envelopeReset'; reset.title='重置当前尺寸布局'; reset.setAttribute('aria-label',reset.title);
    const img=document.createElement('img'); img.src='/assets/vendor/lucide/refresh-cw.svg'; img.width=img.height=18; img.alt=''; reset.append(img); host.append(reset);
    reset.onclick=()=>{const {width,height}=layout; layout=defaults(); layout.width=width;layout.height=height; arrange(); sync(); changed();};
    controls.Preset.onchange=()=>{if(controls.Preset.value!=='custom'){[layout.width,layout.height]=controls.Preset.value.split('x').map(Number);arrange();sync();}else controls.Width.disabled=controls.Height.disabled=false;changed();};
    function arrange() {
      layout.blocks.recipient={x:Math.round(layout.width*.25),y:Math.round(layout.height*.33),width:Math.round(layout.width*.69),font:14,line:1.6};
      layout.blocks.sender={x:Math.round(layout.width*.5),y:Math.round(layout.height*.7),width:Math.round(layout.width*.44),font:10,line:1.5};
      layout.blocks.postal={x:22,y:10,width:layout.width-44,font:18,line:1.5}; layout.chars=[];
      layout.blocks.qr={x:8,y:layout.height-50,width:32,font:7,line:1.4};
    }
    function textFor(item, key) {
      if (edits.get(item.id)?.[key] !== undefined) return edits.get(item.id)[key];
      if(key==='recipient') return `${item.call_sign || ''}\n${item.address || ''}`.trim();
      if(key==='sender') return String(item.return_address || '').trim() || owner;
      return String(item.postal_code || item.postcode || '');
    }
    function syncEditor(preserveInput = false) {
      controls.Content.value=content;
      controls.Text.parentElement.hidden=selected==='qr';
      controls.BlockWidth.parentElement.firstChild.textContent=selected==='qr'?'二维码边长（mm）':'文本宽（mm）';
      for(const option of controls.Element.options)option.disabled=content==='qr'?option.value!=='qr':content==='address'&&option.value==='qr';
      for(const id of ['Sender','Postal','PostalMode','Pitch'])controls[id].disabled=content==='qr';
      controls.Element.value=selected;
      if(!preserveInput || document.activeElement!==controls.Text) controls.Text.value=card?textFor(card,selected):'';
      for(const [id,key]of [['X','x'],['Y','y'],['BlockWidth','width'],['Font','font'],['Line','line']]) {
        if(!preserveInput || document.activeElement!==controls[id]) controls[id].value=layout.blocks[selected][key];
      }
    }
    function sync() {
      const size=`${layout.width}x${layout.height}`; controls.Preset.value=presets[size]?size:'custom';
      controls.Width.value=layout.width;controls.Height.value=layout.height;
      controls.Width.disabled=controls.Height.disabled=controls.Preset.value!=='custom';
      controls.OffsetX.value=layout.offsetX;controls.OffsetY.value=layout.offsetY;
      controls.Sender.checked=layout.sender;controls.Postal.checked=layout.postal;controls.PostalMode.value=layout.postalMode;controls.Pitch.value=layout.pitch; syncEditor();
    }
    function settings() { validate(layout); const copies=Number(controls.Copies.value); if(!Number.isInteger(copies)||copies<1||copies>20)throw Error('每封份数须为 1–20。');return {...layout,copies}; }
    function create(item, container, test = false) {
      const page=document.createElement('section'); page.className='qsl-print-label qsl-envelope';page.dataset.i18nSkip='';page.dataset.cardId=item.id;
      page.style.width=`${layout.width}mm`;page.style.height=`${layout.height}mm`;container.append(page);
      const problems=[];
      if(content!=='qr'&&!String(item.address||'').trim()&&!edits.get(item.id)?.recipient?.trim())problems.push('缺少收件地址');
      for(const key of ['recipient','sender','postal']) {
        if(content==='qr')break;
        if(key==='sender'&&!layout.sender||key==='postal'&&!layout.postal)continue;
        const text=textFor(item,key).replace(/\r\n?/g,'\n').trim(), b=layout.blocks[key];
        if(!text)problems.push(`缺少${{recipient:'收件地址',sender:'寄件地址',postal:'邮编'}[key]}`);
        if(text.length>10000||key==='postal'&&text.length>20)problems.push('打印内容过长');
        const el=document.createElement('div');el.className='envelope-block';el.dataset.block=key;
        el.style.cssText=`left:${b.x+layout.offsetX}mm;top:${b.y+layout.offsetY}mm;width:${b.width}mm;font-size:${b.font}pt;line-height:${b.line}`;
        if(key==='postal'&&layout.postalMode!=='text'){
          el.style.height=`${b.font*b.line*25.4/72}mm`;
          [...text].forEach((char,i)=>{const digit=document.createElement('span');digit.textContent=char;digit.dataset.char=i;
            const pos=layout.postalMode==='manual'&&layout.chars[i]?layout.chars[i]:{x:i*layout.pitch,y:0};
            digit.style.cssText=`position:absolute;left:${pos.x}mm;top:${pos.y}mm;width:${layout.pitch}mm;text-align:center;white-space:pre`;el.append(digit);});
        }else el.textContent=text;
        page.append(el);
      }
      if(content!=='address') {
        if(!/^\d{4}-\d{2}-\d{2}[ T]\d{2}:\d{2}:\d{2}$/.test(String(item.created_at||'')))problems.push('卡片生成时间缺失或格式不正确，无法打印二维码');
        const b=layout.blocks.qr, el=document.createElement('div');el.className='envelope-block envelope-qr';el.dataset.block='qr';
        el.style.cssText=`left:${b.x+layout.offsetX}mm;top:${b.y+layout.offsetY}mm;width:${b.width}mm;font-size:${b.font}pt;line-height:${b.line}`;
        try {
          const url=test ? QslQr.calibrationValue : QslQr.url(item), {svg,modules}=QslQr.create(url);
          if(b.width<20||b.width>80||b.width/modules<.4)problems.push('二维码过小或尺寸无效，请使用 20–80 mm 边长并保证每模块至少 0.4 mm');
          svg.style.width=svg.style.height=`${b.width}mm`;svg.style.display='block';el.append(svg);page.dataset.url=url;
        } catch(error) { problems.push(error.message); }
        const caption=document.createElement('div');caption.className='envelope-qr-caption';caption.textContent=`${item.record_no || ''}\n${item.created_at || ''}\n${test?'仅供打印校准':item.record_kind==='postcard'?'收到请扫码签收':'本人回收后扫码登记'}`;
        el.append(caption);page.append(el);
      }
      const bounds=page.getBoundingClientRect();
      const occupied=[];
      const qr=page.querySelector('.envelope-qr');
      if(qr) occupied.push(qr.getBoundingClientRect());
      for(const el of page.children){const r=document.createRange();r.selectNodeContents(el);const rect=el.getBoundingClientRect();
        if([...r.getClientRects(),rect].some(r=>r.width&&r.height&&(r.left<bounds.left-.25||r.right>bounds.right+.25||r.top<bounds.top-.25||r.bottom>bounds.bottom+.25)))problems.push('内容或偏移超出信封边界');
        if(el===qr)continue;
        const textRects=[];
        const walker=document.createTreeWalker(el,NodeFilter.SHOW_TEXT);
        while(walker.nextNode()){
          const range=document.createRange();range.selectNodeContents(walker.currentNode);
          const rects=[...range.getClientRects()].filter(r=>r.width&&r.height);
          if(rects.some(a=>[...occupied,...textRects].some(b=>a.left<b.right-.25&&a.right>b.left+.25&&a.top<b.bottom-.25&&a.bottom>b.top+.25)))problems.push('地址、邮编或二维码重叠，请调整位置');
          textRects.push(...rects);
        }
        occupied.push(...textRects);
      }
      lastError=problems.length?`${item.record_no}：${[...new Set(problems)].join('；')}。`:'';
      return {page,error:lastError};
    }
    function bindPreview(page) {
      for(const el of page.querySelectorAll('.envelope-block')){
        el.classList.toggle('envelope-selected',el.dataset.block===selected);
        el.tabIndex=0;el.setAttribute('role','button');el.setAttribute('aria-label',`移动${{recipient:'收件地址',sender:'寄件地址',postal:'邮编',qr:'二维码'}[el.dataset.block]}`);
        el.onkeydown=e=>{if(!['ArrowLeft','ArrowRight','ArrowUp','ArrowDown'].includes(e.key))return;e.preventDefault();selected=el.dataset.block;const b=layout.blocks[selected], step=e.shiftKey?1:.1;b.x=Math.round((b.x+(e.key==='ArrowRight'?step:e.key==='ArrowLeft'?-step:0))*10)/10;b.y=Math.round((b.y+(e.key==='ArrowDown'?step:e.key==='ArrowUp'?-step:0))*10)/10;syncEditor();changed();document.querySelector(`#labelPreview [data-block="${selected}"]`)?.focus({preventScroll:true});};
        el.onpointerdown=e=>{
          if(e.button!==0||!e.isPrimary)return;e.preventDefault();selected=el.dataset.block;syncEditor();
          page.querySelectorAll('.envelope-block').forEach(n=>n.classList.toggle('envelope-selected',n===el));
          const scale=page.getBoundingClientRect().width/layout.width, sx=e.clientX,sy=e.clientY;
          const char=selected==='postal'&&layout.postalMode==='manual'?e.target.closest('[data-char]'):null;
          const i=char?Number(char.dataset.char):-1;
          const position=i<0?layout.blocks[selected]:(layout.chars[i]||{x:i*layout.pitch,y:0});
          const start={x:position.x,y:position.y};const target=char||el;let next={...start};
          el.setPointerCapture(e.pointerId);
          el.onpointermove=ev=>{if(ev.pointerId!==e.pointerId)return;next={x:Math.round((start.x+(ev.clientX-sx)/scale)*10)/10,y:Math.round((start.y+(ev.clientY-sy)/scale)*10)/10};target.style.transform=`translate(${next.x-start.x}mm,${next.y-start.y}mm)`;};
          const finish=ev=>{
            if(ev.pointerId!==e.pointerId)return;
            el.onpointermove=null;el.onpointerup=null;el.onpointercancel=null;el.onlostpointercapture=null;
            if(el.hasPointerCapture(ev.pointerId))el.releasePointerCapture(ev.pointerId);
            if(ev.type==='pointerup'){if(i<0)Object.assign(layout.blocks[selected],next);else layout.chars[i]=next;}
            syncEditor();changed();
          };
          el.onpointerup=finish;el.onpointercancel=finish;el.onlostpointercapture=finish;
        };
      }
    }
    sync();
    return {settings,create,bindPreview,show(item,defaultAddress){card=item;owner=defaultAddress;syncEditor(true);},
      hasQr(){return content!=='address';},
      needsOwner(items){return content!=='qr'&&layout.sender&&items.some(item=>!String(item.return_address||'').trim()&&edits.get(item.id)?.sender===undefined);},
      save(){localStorage.setItem('qsl_envelope_layout',JSON.stringify(layoutData(layout)));},
      clear(){edits.clear();card=null;owner='';content='both';selected='recipient';controls.Text.value='';controls.Copies.value='1';syncEditor();}};
  }
  function validate(l) {
    const num=(v,min,max)=>typeof v==='number'&&Number.isFinite(v)&&v>=min&&v<=max;
    if(!num(l.width,90,500)||!num(l.height,60,400)||![l.width,l.height].every(v=>Math.abs(v*10-Math.round(v*10))<.00001))throw Error('信封尺寸须为 90–500 × 60–400 mm，精确到 0.1 mm。');
    if(!num(l.offsetX,-20,20)||!num(l.offsetY,-20,20))throw Error('打印偏移须在 -20 到 20 mm 之间。');
    if(typeof l.sender!=='boolean'||typeof l.postal!=='boolean')throw Error('信封打印开关无效。');
    if(!['text','fixed','manual'].includes(l.postalMode)||!num(l.pitch,2,20))throw Error('邮编间距须为 2–20 mm。');
    for(const k of ['recipient','sender','postal','qr']){const b=l.blocks?.[k];if(!b||!num(b.x,-500,500)||!num(b.y,-400,400)||!num(b.width,5,500)||!num(b.font,6,48)||!num(b.line,1,3))throw Error('请填写有效的位置、文本宽度、字号（6–48 pt）及行距（1–3）。');}
    if(!Array.isArray(l.chars)||l.chars.length>20||l.chars.some(p=>p!==null&&(!num(p.x,-500,500)||!num(p.y,-400,400))))throw Error('邮编手工布局无效。');
  }
  function layoutData(layout) {
    const {width,height,offsetX,offsetY,postalMode,pitch,sender,postal}=layout;
    const blocks=Object.fromEntries(['recipient','sender','postal','qr'].map(key=>{
      const {x,y,width,font,line}=layout.blocks[key];return [key,{x,y,width,font,line}];
    }));
    const chars=Array.from(layout.chars,p=>p?{x:p.x,y:p.y}:null);
    return {width,height,offsetX,offsetY,postalMode,pitch,sender,postal,blocks,chars};
  }
  return {mount};
})();
