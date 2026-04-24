(() => {
  const {ref, computed, onMounted} = Vue;
  Vue.createApp({
    setup() {
      const params = new URLSearchParams(location.search);
      const query = new URLSearchParams({token:params.get('token') || ''});
      if (params.get('unit') === '1') query.set('unit', '1');
      if (params.get('tenant')) query.set('tenant', params.get('tenant'));
      const path = 'postmark-public?' + query;
      const parcel = ref(null), error = ref(''), message = ref(''), feedback = ref(''), sending = ref(false);
      const info = computed(() => {
        if (!parcel.value) return [];
        const letter = parcel.value.letter;
        return [['求戳信', letter.letter_no], ['寄出日期', letter.sent_date || '尚未寄出'],
          ['所求邮戳', letter.requested_postmark], ['求戳机构', letter.institution_name],
          ...(letter.participant_mode ? [['回收时间',letter.returned_date], ['发起人 ID',letter.sender_id]] : [['求戳地址',letter.address]])];
      });
      const items = computed(() => (parcel.value?.items || []).map(item => {
        const letter = parcel.value.letter;
        const name = (item.stamp_name || letter.requested_postmark) + (item.stamp_number ? '（'+item.stamp_number+'）' : '') + ' / ' + item.carrier;
        const mode = item.mailing_mode === 'direct' ? ' · 实寄' : ' · 套寄';
        const dates = letter.participant_mode ? ' · 回收 '+(item.received_date || letter.returned_date || '—')+' · 分发 '+(item.dispatch_date || '—') : '';
        return {code:item.code, display_code:item.display_code, name, description:name+mode+dates};
      }));
      const count = computed(() => {
        if (!parcel.value) return '';
        const groups = new Map();
        for (const item of items.value) groups.set(item.name, (groups.get(item.name) || 0) + 1);
        return '共 '+items.value.length+' 件。'+Array.from(groups, ([name,n]) => name+'：'+n+' 件').join('；');
      });
      const contacts = computed(() => [['wechat','微信号'],['phone','手机号'],['address','联系地址']]
        .filter(([key]) => parcel.value?.contact?.[key]));
      onMounted(async () => {
        try { parcel.value = await PostmarkUI.api(path, {publicRequest:true}); }
        catch (err) { error.value = err.message; }
      });
      async function send() {
        if (sending.value || !parcel.value) return;
        sending.value = true;
        try {
          const result = await PostmarkUI.api(path, {publicRequest:true, method:'POST', body:JSON.stringify({message:message.value})});
          message.value = '';
          feedback.value = result.message;
        } catch (err) { feedback.value = err.message; }
        finally { sending.value = false; }
      }
      return {parcel, info, items, count, contacts, error, message, feedback, sending, send};
    }
  }).mount('.pm-public');
})();
