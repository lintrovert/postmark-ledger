(() => {
  const {ref, computed, onMounted} = Vue;
  Vue.createApp({
    setup() {
      const params = new URLSearchParams(location.search), token = params.get('token') || '';
      const query = new URLSearchParams({token});
      if (params.get('tenant')) query.set('tenant', params.get('tenant'));
      const path = 'letter-public?' + query;
      const row = ref(null), message = ref(''), saving = ref(false), error = ref('');
      const valid = /^[a-f0-9]{32}$/.test(token);
      const heading = computed(() => row.value ? row.value.postcard_subject || '明信片'
        : !valid ? '二维码无效' : error.value ? '无法读取明信片' : '正在读取明信片…');
      const canConfirm = computed(() => !!row.value?.sent_date && !row.value.delivered_date);
      const status = computed(() => !row.value ? '' : row.value.delivered_date ? '已于 '+row.value.delivered_date+' 签收，谢谢！'
        : canConfirm.value ? '请确认已收到这张明信片。' : '这张明信片尚未登记寄出。');
      onMounted(async () => {
        if (!valid) return;
        try { row.value = await PostmarkUI.api(path, {publicRequest:true}); }
        catch (err) { error.value = err.message; }
      });
      async function confirmReceipt() {
        if (!canConfirm.value || saving.value) return;
        saving.value = true;
        error.value = '';
        try { row.value = await PostmarkUI.api(path, {publicRequest:true, method:'POST', body:JSON.stringify({message:message.value})}); }
        catch (err) { error.value = err.message; }
        finally { saving.value = false; }
      }
      return {row, heading, canConfirm, status, message, saving, error, confirmReceipt};
    }
  }).mount('.pm-public');
})();
