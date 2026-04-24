(() => {
  const {ref, computed, onMounted} = Vue;
  Vue.createApp({
    setup() {
      const token = new URLSearchParams(location.search).get('token') || '';
      const path = 'letter-receive?token=' + encodeURIComponent(token);
      const valid = /^[a-f0-9]{32}$/.test(token);
      const row = ref(null), error = ref(''), saving = ref(false), date = ref(null), form = ref(null);
      const heading = computed(() => row.value ? row.value.institution_name
        : !valid ? '回收二维码无效' : error.value ? '无法读取求戳信' : '正在读取…');
      const canConfirm = computed(() => !!row.value?.sent_date && !row.value.returned_date);
      const status = computed(() => !row.value ? '' : row.value.returned_date ? '已于 '+row.value.returned_date+' 登记回收。'
        : canConfirm.value ? '' : '请先登记寄出日期。');
      onMounted(async () => {
        PostmarkUI.dates(form.value);
        date.value.value = PostmarkUI.today();
        if (!valid) return;
        try { row.value = await PostmarkUI.api(path); }
        catch (err) { error.value = err.message; }
      });
      async function confirmReceipt() {
        if (!canConfirm.value || saving.value) return;
        saving.value = true;
        error.value = '';
        try {
          const returned_date = PostmarkDateTime.parse(date.value.value, true)?.date;
          row.value = await PostmarkUI.api(path, {method:'POST', body:JSON.stringify({revision:row.value.revision, returned_date})});
        } catch (err) { error.value = err.message; }
        finally { saving.value = false; }
      }
      return {row, date, form, error, saving, heading, canConfirm, status, confirmReceipt};
    }
  }).mount('.pm-public');
})();
