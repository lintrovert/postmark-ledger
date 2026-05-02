window.PostmarkRecordFields = {
  mount(kind) {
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
        {name:'tracking_number', label:'寄出邮件单号', max:128},
        ...(!postcard ? [{name:'return_tracking_number', label:'回邮单号', max:128}] : [])
      ]},
      {title:'回邮与备注', fields:[
        ...(postcard ? [{name:'notification_email', label:'通知邮箱（选填）', type:'email', max:254}] : []),
        {name:'return_address', label:'单独回邮地址（留空使用账号默认地址）', max:2000, lines:3},
        {name:'notes', label:'备注', max:4000, lines:3}
      ]}
    ];
    return Vue.createApp({
      setup() {
        const draft = Vue.reactive({}), returnLocked = Vue.ref(false), invalid = Vue.reactive({});
        const scope = Vue.ref('domestic'), editing = Vue.ref(false), postalNote = Vue.ref('');
        let nameEdited = false, postalRequest = 0;
        function reset(row) {
          postalRequest++;
          editing.value = !!row;
          scope.value = row ? 'existing' : 'domestic';
          nameEdited = !!row;
          postalNote.value = '';
          for (const group of groups) for (const field of group.fields) {
            draft[field.name] = row?.[field.name] || '';
            invalid[field.name] = false;
          }
          if (!row && !postcard) draft.recipient_name = '工作人员';
          returnLocked.value = !postcard && !!row;
          document.querySelectorAll('#editorFields [data-date]').forEach(el => el.setCustomValidity(''));
        }
        function checkDate(event, field, blur = false) {
          if (!field.date) return;
          const el = event.target;
          const parsed = PostmarkDateTime.parse(el.value, true);
          const bad = !!el.value && !parsed;
          el.setCustomValidity(bad ? '请填写有效日期，例如 20261117。' : '');
          invalid[field.name] = bad && (blur || invalid[field.name]);
          if (blur && parsed) draft[field.name] = parsed.date;
        }
        return {groups, draft, postcard, editing, scope, postalNote, changeScope, fieldEdited, lookupAddress, returnLocked, invalid, reset, checkDate};
      },
      template: `<fieldset v-for="group in groups" :key="group.title" class="editor-group">
        <legend>{{group.title}}</legend><div class="pm-fields">
          <label v-if="!postcard && group === groups[0]"><span>寄递范围</span>
            <select name="destination_scope" :value="scope" @change="changeScope($event.target.value)">
              <option v-if="editing" value="existing">沿用原资料</option><option value="domestic">国内</option><option value="international">国际</option>
            </select></label><label v-for="field in group.fields" :key="field.name" :class="{'pm-wide':field.lines}">
            <span>{{field.label}}<span v-if="field.required" class="field-required" aria-hidden="true"> *</span></span>
            <textarea @input="fieldEdited(field.name)" @blur="field.name === 'address' && lookupAddress()" v-if="field.lines" v-model="draft[field.name]" :name="field.name" :rows="field.lines" :maxlength="field.max"></textarea>
            <input v-else v-model="draft[field.name]" :name="field.name" :type="field.type || 'text'" :maxlength="field.max"
              :required="field.required" :readonly="field.name === 'returned_date' && returnLocked"
              :inputmode="field.date ? 'numeric' : null" :data-date="field.date ? '' : null" :placeholder="field.date ? 'YYYYMMDD' : null"
              :aria-invalid="invalid[field.name] || null" :aria-describedby="invalid[field.name] ? field.name+'-error' : null"
              @input="fieldEdited(field.name); checkDate($event, field)" @blur="checkDate($event, field, true)">
            <small v-if="field.name === 'postal_code' && postalNote" role="status">{{postalNote}}</small>
            <small v-if="invalid[field.name]" :id="field.name+'-error'" class="field-error">请填写有效日期，例如 20261117。</small>
          </label></div></fieldset>`
    }).mount('#editorFields');
  }
};
