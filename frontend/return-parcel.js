(() => {
  const {ref, computed, onMounted} = Vue;
  Vue.createApp({
    setup() {
      const parcel = ref(null), error = ref('');
      const params = new URLSearchParams(location.search);
      const query = new URLSearchParams({token:params.get('token') || ''});
      if (params.get('tenant')) query.set('tenant', params.get('tenant'));
      const receiptLink=computed(()=>parcel.value?.batch.sent_date && !parcel.value.batch.delivered_date ? 'my-pool?'+query : '');
      const info = computed(() => {
        if (!parcel.value) return [];
        const {batch, count, sender_id} = parcel.value;
        return [['总包',batch.batch_no], ['装入件数',count], ['分发寄出',batch.sent_date || '尚未寄出'],
          ['参与人签收',batch.delivered_date || '尚未全部签收'], ['发起人 ID',sender_id]];
      });
      onMounted(async () => {
        try { parcel.value = await PostmarkUI.api('return-public?'+query, {publicRequest:true}); }
        catch (err) { error.value = err.message; }
      });
      return {parcel, error, info, receiptLink};
    }
  }).mount('.pm-public');
})();
