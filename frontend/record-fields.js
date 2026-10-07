window.PostmarkRecordFields = {
  mount(kind, onEdit) {
    const postcard = kind === 'postcard';
    const date = (name, label) => ({name, label, date:true, max:10});
    const groups = [
      {title:'收件资料', fields:[
        {name:'institution_name', label:postcard ? '收件人 / 收件机构' : '邮局 / 集邮机构', max:160, required:true},
        {name:postcard ? 'postcard_subject' : 'requested_postmark', label:postcard ? '明信片主题' : '所求邮戳', max:255},
        {name:'recipient_name', label:'收件姓名', max:128},
        {name:'postal_code', label:'邮政编码', max:20},
        {name:'address', label:'收件地址', max:2000, lines:3}
      ]},
      {title:'寄送进度', fields:[
        ...(!postcard ? [date('postmark_date','所求邮戳日期')] : []),
        date('sent_date','寄出日期'),
        postcard ? date('delivered_date','签收日期') : date('returned_date','回收日期'),
        ...(!postcard ? [{name:'outbound_carrier',label:'寄出物流公司',choices:window.PostmarkCarriers}] : []),
        {name:'tracking_number', label:'寄出邮件单号', max:128},
        ...(!postcard ? [{name:'return_carrier',label:'回邮物流公司',choices:window.PostmarkCarriers},{name:'return_tracking_number', label:'回邮单号', max:128}] : [])
      ]},
      {title:'回邮与备注', fields:[
        ...(postcard ? [{name:'mail_language',label:'收件人邮件语言',choices:{zh:'中文',en:'English',ja:'日本語',fr:'Français',ru:'Русский'}},{name:'notification_email', label:'通知邮箱（选填）', type:'email', max:254}] : []),
        {name:'return_address', label:'单独回邮地址（留空使用账号默认地址）', max:2000, lines:3},
        {name:'notes', label:'备注', max:4000, lines:3}
      ]}
    ];
    return Vue.createApp({
      mixins:[window.PostmarkLocale],
      setup() {
        const draft = Vue.reactive({}), returnLocked = Vue.ref(false);
        const saved = Vue.shallowRef(null);
        const touched = Vue.reactive({}), submitted = Vue.ref(false);
        const receiptDate = postcard ? 'delivered_date' : 'returned_date';
        const errors = Vue.computed(() => {
          const issues = {};
          if (!draft.institution_name?.trim()) issues.institution_name = postcard ? '请填写收件人或收件机构。' : '请填写邮局或集邮机构。';
          if (draft.sent_date && !draft.address?.trim()) issues.address = '登记寄出日期前，请填写收件地址。';
          if (!postcard && draft.sent_date && draft.outbound_carrier!=='china-post' && !draft.tracking_number?.trim()) issues.tracking_number='请填写寄出单号。';
          const dates = {};
          for (const name of ['postmark_date', 'sent_date', receiptDate]) {
            if (!draft[name]) continue;
            dates[name] = PostmarkDateTime.parse(draft[name], true)?.date;
            if (!dates[name] || dates[name] < '1900-01-01') issues[name] = '请填写有效日期，例如 20261117。';
          }
          if (dates[receiptDate] && !draft.sent_date) issues.sent_date = '请先填写寄出日期。';
          if (dates[receiptDate] && dates.sent_date && dates[receiptDate] < dates.sent_date) {
            if (returnLocked.value) issues.sent_date = '寄出日期不能晚于回收日期。';
            else issues[receiptDate] = postcard ? '签收日期不能早于寄出日期。' : '回收日期不能早于寄出日期。';
          }
          if (postcard && draft.notification_email && document.getElementById('letterForm').elements.notification_email?.validity.typeMismatch) {
            issues.notification_email = '请填写有效的通知邮箱。';
          }
          return issues;
        });
        function errorFor(name) {
          return (submitted.value || touched[name]) ? errors.value[name] : '';
        }
        function firstInvalid() {
          submitted.value = true;
          for (const {fields} of groups) for (const {name} of fields) if (errors.value[name]) return name;
          return null;
        }
        const lookupVersion = Vue.ref(0), fromLookup = new Set();
        const scope = Vue.ref('domestic'), editing = Vue.ref(false), postalNote = Vue.ref('');
        let nameEdited = false, postalRequest = 0;
        function reset(row) {
          saved.value = row;
          postalRequest++;
          editing.value = !!row;
          scope.value = row ? (row.destination_scope || 'existing') : 'domestic';
          draft.destination_country=row?.destination_country||'';
          nameEdited = !!row;
          postalNote.value = '';
          lookupVersion.value++;
          fromLookup.clear();
          submitted.value = false;
          for (const group of groups) for (const field of group.fields) {
            draft[field.name] = row?.[field.name] || (field.name.endsWith('_carrier')?'china-post':field.name==='mail_language'?'zh':'');
            touched[field.name] = false;
          }
          if (!row && !postcard) draft.recipient_name = '工作人员';
          returnLocked.value = !postcard && !!row;
        }
        function finishField(field) {
          touched[field.name] = true;
          if (field.date) {
            const parsed = PostmarkDateTime.parse(draft[field.name], true);
            if (parsed) draft[field.name] = parsed.date;
          }
          if (field.name === 'address') void lookupAddress();
        }
        function applyPreset(row){chooseSavedOffice(row);draft.recipient_name=row.recipient;nameEdited=!!row.recipient;draft.notes=row.notes;onEdit();}
        function changeScope(value) {
          scope.value = value;
          if(value==='international' && draft.destination_country==='中国大陆')draft.destination_country='';
          postalRequest++;
          if (!nameEdited) draft.recipient_name = value === 'domestic' ? '工作人员' : '';
          if (value === 'international' && fromLookup.delete('postal_code')) {
            draft.postal_code = '';
            postalNote.value = '';
          }
          if (value === 'domestic') void lookupAddress();
          onEdit();
        }
        function fieldEdited(name) {
          fromLookup.delete(name);
          if (name === 'recipient_name') nameEdited = true;
          if (name === 'postal_code' || name === 'address') postalRequest++;
          if (name === 'postal_code') postalNote.value = '';
          if (name === 'address' && fromLookup.delete('postal_code')) {
            draft.postal_code = '';
            postalNote.value = '';
          }
        }
        function describePostal(row) {
          return row.postal_source === 'office' ? '网点邮编' : row.postal_area ? row.postal_area+'通用邮编' : '';
        }
        async function lookupAddress() {
          const address = draft.address.trim();
          if (postcard || scope.value === 'international' || !address || draft.postal_code) return;
          const request = ++postalRequest;
          try {
            const row = await PostmarkUI.api('post-offices',{method:'POST', body:JSON.stringify({action:'regional-postcode', address})});
            if (request !== postalRequest || !row?.postal_code || draft.postal_code || address !== draft.address.trim()) return;
            draft.postal_code = row.postal_code;
            fromLookup.add('postal_code');
            postalNote.value = describePostal(row);
            onEdit();
          } catch { if (request === postalRequest) postalNote.value = '地区邮编暂时无法查询，可手动填写。'; }
        }
        function chooseOffice(row) {
          if (row.postal_source === 'spb') {
            chooseSavedOffice(row);
            postalNote.value = row.postal_code ? (row.edited ? '地址簿修订邮编' : '国家邮政局网点邮编') : '';
            return;
          }
          postalRequest++;
          postalNote.value = describePostal(row);
          draft.institution_name = row.name;
          for (const name of ['address','postal_code']) {
            if (row[name]) { draft[name] = row[name]; fromLookup.add(name); }
            else if (fromLookup.delete(name)) draft[name] = '';
          }
          onEdit();
        }
        const mapVersion = Vue.ref(0);
        function chooseSavedOffice(row) {
          postalRequest++;
          mapVersion.value++;
          draft.institution_name = row.name;
          draft.address = row.address;
          draft.postal_code = row.postal_code;
          fromLookup.clear();
          postalNote.value = row.postal_code ? '地址簿邮编' : '';
          if (!row.postal_code) void lookupAddress();
          onEdit();
        }
        return {groups, saved, tracking:window.PostmarkTracking, draft, postcard, editing, scope, postalNote, changeScope, fieldEdited, returnLocked, errorFor, firstInvalid, reset, finishField, chooseOffice, chooseSavedOffice, applyPreset, lookupVersion, mapVersion, officeLookup:window.PostmarkOfficeLookup, officeBook:window.PostmarkOfficeBook};
      },
      template: `<fieldset v-for="group in groups" :key="group.title" class="editor-group">
        <legend>{{group.title}}</legend><div class="pm-fields">
          <component v-if="officeBook && !postcard && group === groups[0]" :is="officeBook" :international="scope==='international'" :key="'book'+lookupVersion" @choose="chooseSavedOffice"></component>
          <label v-if="!postcard && group === groups[0]"><span>寄递范围</span>
            <select name="destination_scope" :value="scope" @change="changeScope($event.target.value)">
              <option v-if="editing && !saved?.destination_scope" value="existing">沿用原资料</option><option value="domestic">{{t('中国大陆')}}</option><option value="international">{{t('中国大陆以外（含港澳台）')}}</option>
            </select></label><label v-if="!postcard && group===groups[0] && scope==='international'">{{t('国家／地区（选填）')}}<input name="destination_country" v-model.trim="draft.destination_country" maxlength="100" autocomplete="country-name"></label><label v-for="field in group.fields" :key="field.name" :class="{'pm-wide':field.lines}">
            <span :id="field.name+'-label'">{{t(field.label)}}<span v-if="field.required" class="field-required" aria-hidden="true"> *</span></span>
            <textarea @input="fieldEdited(field.name)" @blur="finishField(field)" v-if="field.lines" v-model="draft[field.name]" :name="field.name" :rows="field.lines" :maxlength="field.max"
              :aria-labelledby="field.name+'-label'" :aria-invalid="errorFor(field.name) ? 'true' : null" :aria-describedby="errorFor(field.name) ? field.name+'-error' : null"></textarea>
            <select v-else-if="field.choices" :name="field.name" v-model="draft[field.name]" @change="fieldEdited(field.name)"><option v-for="(label,value) in field.choices" :value="value">{{t(label)}}</option></select>
            <input v-else v-model="draft[field.name]" :name="field.name" :type="field.type || 'text'" :maxlength="field.max"
              :required="field.required" :readonly="field.name === 'returned_date' && returnLocked"
              :inputmode="field.date ? 'numeric' : null" :data-date="field.date ? '' : null" :placeholder="field.date ? 'YYYYMMDD' : null"
              :aria-labelledby="field.name+'-label'" :aria-invalid="errorFor(field.name) ? 'true' : null" :aria-describedby="errorFor(field.name) ? field.name+'-error' : null"
              @input="fieldEdited(field.name)" @blur="finishField(field)">
            <small v-if="field.name === 'postal_code' && postalNote" role="status">{{postalNote}}</small>
            <small v-if="errorFor(field.name)" :id="field.name+'-error'" class="field-error">{{errorFor(field.name)}}</small>
          </label><component v-if="officeLookup && scope !== 'international' && group === groups[0]" :is="officeLookup" :key="lookupVersion+'-'+mapVersion" :name="draft.institution_name" @choose="chooseOffice"></component><component v-if="!postcard && group===groups[1] && saved?.sent_date && saved.tracking_number===draft.tracking_number && saved.outbound_carrier===draft.outbound_carrier" :is="tracking" :key="saved.id+'-'+saved.revision" :letter-id="saved.id"></component><component v-if="!postcard && group===groups[1] && saved?.sent_date && saved.return_tracking_number===draft.return_tracking_number && saved.return_carrier===draft.return_carrier" :is="tracking" leg="return" :key="'ret'+saved.id+'-'+saved.revision" :letter-id="saved.id"></component></div></fieldset>`
    }).mount('#editorFields');
  }
};
