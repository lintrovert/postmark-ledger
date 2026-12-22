window.PostmarkLetterAi = (() => {
  const example='帮我寄两张明信片去南昌滕王阁附近的邮局，一张盖风景戳，一张盖普通日戳，收到后和之前的东西一起寄回来';
  const positive=n=>Number.isInteger(n) && n>0 && n<=1000;
  const validSegment=s=>!!s && !/[\s\-\/\\?#&<>]/u.test(s);
  const unique=values=>[...new Set(values.filter(Boolean))];
  const label=row=>[row.participant || '未署名',row.name,row.stamp_name].join(' / ');
  function newId() {
    const bytes=crypto.getRandomValues(new Uint8Array(10));
    return PostmarkUI.today().replaceAll('-','')+Array.from(bytes,b=>b.toString(16).padStart(2,'0')).join('');
  }
  function changesBetween(before,after) {
    if (!before) return [];
    const lines=[];
    function compare(name,a,b) {
      if (a!==b) lines.push(name+'　'+(a || '未填')+' → '+(b || '未填'));
    }
    for (const [key,title] of Object.entries({region:'地区',keyword:'关键词',return_request:'寄回要求',total_quantity:'留言总件数'})) {
      compare(title,before[key],after[key]);
    }
    if (before.nearby!==after.nearby) lines.push(after.nearby?'需要附近的网点':'取消附近限制');
    const remaining=before.items.slice();
    for (const row of after.items) {
      const i=remaining.findIndex(old=>label(old)===label(row));
      if (i<0) lines.push('新增 '+label(row)+' × '+(row.quantity ?? '待核对'));
      else compare(label(row),remaining.splice(i,1)[0].quantity,row.quantity);
    }
    for (const row of remaining) lines.push('移除 '+label(row)+' × '+(row.quantity ?? '待核对'));
    return lines.length ? lines : ['物品、目的地与寄回要求未变化，请核对补充指令。'];
  }

  // 通讯资料、候选、历史、用户修改的收件表单均留在模型输入之外。
  function forModel(draft) {
    return {
      region:draft.region, keyword:draft.keyword, nearby:draft.nearby, return_request:draft.return_request,
      total_quantity:draft.total_quantity==='' ? null : draft.total_quantity, warnings:[],
      items:draft.items.map(({participant,name,stamp_name,quantity})=>({
        participant,name,stamp_name,quantity:quantity==='' ? null : quantity
      }))
    };
  }

  function mount(fields,edited,editorMessage) {
    const {ref,computed,reactive,watch,nextTick}=Vue;
    return Vue.createApp({
      setup() {
        const visible=ref(false), expanded=ref(false), config=ref(null), busy=ref(''), saving=ref(false);
        const message=ref(''), messages=ref([]), draft=ref(null), changes=ref([]), error=ref('');
        const candidates=ref([]), matched=ref(''), notices=ref([]), stampType=ref(''), appliedText=ref('');
        const landmarks=ref([]), center=ref('');
        const contacts=reactive(Object.create(null)), numbers=reactive(Object.create(null));
        const officeKey=ref(''), manualType=ref(false);
        const items=computed(()=>draft.value?.items || []);
        const stamps=computed(()=>unique(items.value.map(row=>row.stamp_name)));
        const multiStamps=computed(()=>stamps.value.length>1 ? stamps.value : []);
        const aliases=computed(()=>unique(items.value.map(row=>row.participant)).filter(name=>name!=='本人'));
        const total=computed(()=>items.value.reduce((sum,row)=>sum+(positive(row.quantity)?row.quantity:0),0));
        const countFor=alias=>items.value.reduce((sum,row)=>sum+(row.participant===alias && positive(row.quantity)?row.quantity:0),0);
        const destination=computed(()=>[fields.draft.institution_name,fields.draft.address].filter(Boolean).join(' · '));
        const lookupKey=computed(()=>JSON.stringify([draft.value?.region,draft.value?.keyword,draft.value?.nearby]));
        const locationChanged=computed(()=>!!destination.value && officeKey.value!==lookupKey.value);
        const stale=computed(()=>matched.value!==lookupKey.value);
        const summaryKey=computed(()=>JSON.stringify([stamps.value,draft.value?.return_request]));
        const applied=computed(()=>appliedText.value===summaryKey.value);
        let id, request, lastReturn, lastStamps;
        watch(stamps,names=>{
          if (!manualType.value) stampType.value=names.length>1?'混合':(names[0]?.match(/风景|日戳|纪念/)?.[0] || '求戳');
        });
        watch(aliases,names=>{
          for (const name of names) contacts['@'+name] ??= {display_name:name,email:'',return_address:''};
        });
        watch(multiStamps,names=>{
          const used=new Set(names.map(name=>numbers['@'+name]));
          let next=1;
          for (const name of names) {
            if (numbers['@'+name]!=null) continue;
            while (used.has(String(next).padStart(2,'0'))) next++;
            numbers['@'+name]=String(next++).padStart(2,'0');
          }
        });
        const warnings=computed(()=>{
          if (!draft.value) return [];
          const d=draft.value, names=aliases.value.map(alias=>contacts['@'+alias]?.display_name).filter(Boolean);
          const repeated=messages.value.some(text=>{
            const lines=text.split(/\r?\n/).map(line=>line.trim()).filter(Boolean);
            return new Set(lines).size!==lines.length;
          });
          return unique([
            ...(stale.value?['检索条件已修改，请重查并核实收件资料。']:notices.value),
            repeated && '同一段留言中有重复行，请确认是否重复计算。',
            new Set(names).size!==names.length && '有多位参与人显示姓名相同，请核实各自的邮箱和分配。',
            aliases.value.some(name=>items.value.filter(row=>row.participant===name).length>1)
              && '相同代称会分给同一人。若群里有人重名，请使用不同代称。',
            !d.region && '未说明地区，请核对邮局所在地区。',
            !d.return_request && '未说明寄回要求，请核对是否需要单独寄回。',
            ...d.warnings.map(text=>'模型提示 · '+text)
          ]);
        });
        const issues=computed(()=>{
          if (!draft.value) return [];
          const d=draft.value, list=[], rows=new Set(), emails=new Set(), codes=new Set();
          if (!items.value.length) list.push('请补充物品明细。');
          for (const [i,row] of items.value.entries()) {
            const key=JSON.stringify([row.participant,row.name,row.stamp_name]);
            if (!row.participant) list.push('请确认每行参与人，自己保留的填“本人”。');
            if (!validSegment(row.name) || !row.stamp_name || !positive(row.quantity)) list.push('第 '+(i+1)+' 行请核对载体、戳名及数量（1 至 1000）。');
            if (rows.has(key)) list.push('第 '+(i+1)+' 行需求重复，请合并数量或区分同名参与人。');
            rows.add(key);
          }
          if (total.value>1000) list.push('每封信最多 1000 件，请拆单。');
          if (d.total_quantity!=null && d.total_quantity!=='' && (!positive(d.total_quantity) || total.value!==d.total_quantity)) {
            list.push('留言总数 '+d.total_quantity+' 件与明细合计 '+total.value+' 件不符，请核对。');
          }
          if (!validSegment(stampType.value)) list.push('请填写有效的邮戳类型，不能含空白、连字符或网址分隔符。');
          for (const name of multiStamps.value) {
            const code=numbers['@'+name];
            if (!validSegment(code) || codes.has(code)) list.push('每种戳名需要不同的有效戳号。');
            codes.add(code);
          }
          for (const alias of aliases.value) {
            const person=contacts['@'+alias];
            if (!person?.display_name || !person.return_address || !/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(person.email)) {
              list.push('请补齐“'+alias+'”的姓名、邮箱和回信地址。');
            } else {
              const email=person.email.toLowerCase();
              if (emails.has(email)) list.push('参与人邮箱重复，请核对是否为同一人。');
              emails.add(email);
            }
          }
          if (!fields.draft.institution_name?.trim() || !fields.draft.address?.trim()) list.push('请选择或补齐邮局名称和地址。');
          if (locationChanged.value) list.push('收件资料与本次检索条件尚未核对，请重新选择网点或确认沿用。');
          return unique(list);
        });
        function reset(show) {
          request?.abort();
          visible.value=show; expanded.value=false; config.value=null; busy.value=''; error.value='';
          draft.value=null; message.value=''; messages.value=[]; changes.value=[]; candidates.value=[]; notices.value=[];
          landmarks.value=[]; center.value='';
          appliedText.value=''; stampType.value=''; manualType.value=false; officeKey.value=''; matched.value=''; lastReturn=''; lastStamps=''; id=null;
          for (const collection of [contacts,numbers]) for (const key of Object.keys(collection)) delete collection[key];
          document.getElementById('saveLetter').textContent='保存资料';
        }
        function discard() {
          if (confirm('放弃助手草稿和分配？已经填入下方的信件资料会保留。')) {
            reset(true); editorMessage('');
          }
        }
        async function run(status,body,done) {
          if (busy.value || saving.value) return;
          const controller=request=new AbortController();
          busy.value=status; error.value='';
          try {
            const data=await PostmarkUI.api('letter-ai',{
              signal:controller.signal,...(body?{method:'POST',body:JSON.stringify(body)}:{})
            });
            if (!controller.signal.aborted) done(data);
          } catch (e) {
            if (!controller.signal.aborted) error.value=e.message;
          } finally {
            if (!controller.signal.aborted) busy.value='';
          }
        }
        function toggle() {
          expanded.value=!expanded.value;
          if (expanded.value && !draft.value) run('正在读取配置…',null,data=>{config.value=data;});
        }
        function matchedOffices(data) {
          matched.value=lookupKey.value;
          landmarks.value=data.landmarks || [];
          center.value=data.center || '';
          candidates.value=data.candidates;
          notices.value=data.warnings;
        }
        function extract() {
          const text=message.value.trim();
          if (!text) return;
          if (messages.value.includes(text) && !confirm('这条留言已经解析过，重复追加可能多算件数。仍要继续？')) return;
          const previous=draft.value ? forModel(draft.value) : null;
          run('正在整理留言并查询邮局…',{action:'extract',message:text,previous},data=>{
            changes.value=changesBetween(previous,data.draft);
            draft.value=data.draft;
            // 只改件数时保留用户已经确认查询的周边结果，不再次请求地图。
            if (!center.value || stale.value || previous?.return_request!==draft.value.return_request) matchedOffices(data);
            if (!previous) {
              id=newId();
              if (!destination.value) officeKey.value=lookupKey.value;
            }
            message.value=''; messages.value.push(text);
            document.getElementById('saveLetter').textContent='核对并建单';
            editorMessage('已生成草稿，核对后再建单。','pending');
            edited();
          });
        }
        function search(map,choice='') {
          const d=draft.value;
          if (map && d.nearby && !d.region) {error.value='请先填写地标所在城市。';return;}
          if (map && !choice) {
            const hint=d.nearby?'定位地标，并以高德返回的坐标查询周边 3 公里内的邮局':'查询邮局';
            if (!confirm('将地区“'+d.region+'”和关键词“'+d.keyword+'”发送给高德'+hint+'？')) return;
          }
          const body={action:map?'map':'search',draft:forModel(d)};
          if (choice) body.landmark_id=choice;
          run(map && d.nearby?'正在定位地标并查询附近邮局…':'正在查询网点…',body,matchedOffices);
        }
        function selected(row) {
          return !locationChanged.value && fields.draft.institution_name===row.institution_name && fields.draft.address===row.address;
        }
        function keepOffice() { officeKey.value=lookupKey.value; }
        function choose(row) {
          if (fields.scope!=='domestic') {editorMessage('请先将寄递范围切换到中国大陆。');return;}
          if (destination.value && !selected(row) && !confirm('用所选网点替换当前邮局、地址和邮编？')) return;
          fields.chooseSavedOffice({name:row.institution_name,address:row.address,postal_code:row.postal_code});
          keepOffice();
        }
        function retain() {
          items.value.forEach(row=>{if (!row.participant) row.participant='本人';});
          edited();
        }
        function add() {
          items.value.push({participant:'',name:'明信片',stamp_name:'',quantity:1});
          edited();
        }
        function apply() {
          const form=fields.draft, stamp=stamps.value.join('、'), note=draft.value.return_request.trim();
          if (!stamp || stamp.length>255) {editorMessage('所求邮戳需填写 1 至 255 字，请调整戳名。');return;}
          if (form.requested_postmark && form.requested_postmark!==lastStamps && form.requested_postmark!==stamp && !confirm('用草稿戳名替换所求邮戳？')) return;
          let existing=form.notes;
          if (lastReturn && (existing===lastReturn || existing.endsWith('\n'+lastReturn))) {
            existing=existing.slice(0,-lastReturn.length).trimEnd();
          }
          const notes=existing.endsWith(note) ? existing : [existing,note].filter(Boolean).join('\n');
          if (notes.length>4000) {editorMessage('合并后的备注超过 4000 字，请精简后再填入。');return;}
          form.requested_postmark=lastStamps=stamp;
          form.notes=notes; lastReturn=note;
          appliedText.value=summaryKey.value;
          edited(); editorMessage('已填入，请核对下方信件资料。','pending');
          document.getElementById('letterForm').scrollIntoView({block:'start'});
        }
        function buildPool() {
          const groups=[], shares=new Map(aliases.value.map(name=>[name,[]]));
          for (const row of items.value) {
            let index=groups.findIndex(item=>item.name===row.name && item.stamp_name===row.stamp_name);
            if (index===-1) {
              index=groups.length;
              groups.push({name:row.name,stamp_name:row.stamp_name,stamp_number:multiStamps.value.length?numbers['@'+row.stamp_name]:'',
                mailing_mode:'enclosed',quantity:0});
            }
            groups[index].quantity+=row.quantity;
            if (row.participant!=='本人') shares.get(row.participant)[index]=row.quantity;
          }
          const members=aliases.value.map(alias=>({
            ...contacts['@'+alias],
            quantities:groups.map((_,i)=>shares.get(alias)[i] || 0)
          }));
          return {id,confirmed:true,items:groups,members,total_quantity:total.value,plan:{stamp_type:stampType.value}};
        }
        async function prepare(data) {
          if (busy.value) {editorMessage('请等待助手完成。');return false;}
          if (!draft.value) {
            return !message.value.trim() || confirm('留言尚未解析，仍只保存手填的信件资料？');
          }
          const reason=message.value.trim() ? '还有未处理的补充要求，请先更新草稿或清空输入。'
            : issues.value[0] || (!applied.value ? '草稿尚未填入或已更改，请重新填入戳名和备注。' : '');
          if (reason) {
            expanded.value=true; editorMessage(reason);
            nextTick(()=>document.querySelector('#letterAi .ai-review, #aiApply')?.scrollIntoView({block:'center'}));
            return false;
          }
          if (!data.requested_postmark.trim() || data.sent_date || data.returned_date) {
            editorMessage('请填写所求邮戳，寄出和回收日期留到建单后登记。');return false;
          }
          const office={institution_name:data.institution_name.trim(),address:data.address.trim()};
          const check=await PostmarkUI.api('letter-ai',{method:'POST',
            body:JSON.stringify({action:'review',office,draft:forModel(draft.value)})});
          const question=['确认创建待寄求戳信？',
            check.similar && '可能重复！请先核对未回收信件 '+check.similar+'。',
            destination.value,data.requested_postmark+' · 套寄 '+total.value+' 件',
            data.requested_postmark.trim()!==stamps.value.join('、') && '手填的所求邮戳与明细戳名不同，请核实。',
            '编码类型 · '+stampType.value,...multiStamps.value.map(name=>name+' · 戳号 '+numbers['@'+name]),
            ...items.value.map(row=>label(row)+' × '+row.quantity),
            ...aliases.value.map(alias=>alias+' → '+contacts['@'+alias].display_name+' · '+contacts['@'+alias].email),data.notes,
            ...warnings.value,'确认后将生成逐件编码，合寄参与人可按邮箱查看分配。'].filter(Boolean).join('\n');
          if (!confirm(question)) return false;
          data.ai_draft=buildPool();
          return true;
        }
        return {visible,expanded,busy,saving,error,config,example,messages,message,draft,changes,candidates,total,stale,destination,
          manualType,locationChanged,keepOffice,landmarks,center,
          stampType,multiStamps,numbers,aliases,contacts,countFor,issues,warnings,applied,
          reset,toggle,extract,search,selected,choose,add,retain,apply,prepare,discard,edited};
      }
    }).mount('#letterAi');
  }
  return {mount};
})();
