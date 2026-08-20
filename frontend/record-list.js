window.PostmarkRecordList = {
  mount(kind, edit) {
    const {ref, shallowRef, computed, onUnmounted} = Vue;
    return Vue.createApp({
      mixins:[PostmarkLocale],
      setup() {
        const rows = shallowRef([]), search = ref(''), filter = ref('');
        const page = ref(1), pages = ref(1), total = ref(0);
        const loading = ref(false), failed = ref(false), message = ref('');
        let controller, timer;
        const postcard = kind === 'postcard';
        const empty = computed(() => loading.value ? '正在读取…' : failed.value ? '读取失败，请点击刷新重试。'
          : search.value.trim() || filter.value ? '没有符合条件的记录，请调整搜索或状态筛选。' : '暂无记录，可以点击新增开始登记。');
        function cancel() { clearTimeout(timer); controller?.abort(); }
        function start(text) {
          cancel();
          rows.value = [];
          loading.value = true;
          failed.value = false;
          message.value = text;
        }
        async function reload(nextPage = page.value) {
          start('正在读取…');
          page.value = nextPage;
          controller = new AbortController();
          const {signal} = controller;
          const query = new URLSearchParams({view:'list', kind, page:String(nextPage), page_size:'25',
            q:search.value.trim(), status:filter.value});
          try {
            const result = await PostmarkUI.api('letters?'+query, {signal});
            if (signal.aborted) return;
            rows.value = result.rows;
            page.value = result.page;
            pages.value = result.pages;
            total.value = result.total;
            message.value = '';
          } catch (err) {
            if (signal.aborted) return;
            failed.value = true;
            message.value = err.message;
          } finally { if (!signal.aborted) loading.value = false; }
        }
        function searchChanged(event) {
          if (event.isComposing) return;
          search.value = event.target.value;
          page.value = 1;
          start('正在搜索…');
          timer = setTimeout(() => reload(1), 250);
        }
        onUnmounted(cancel);
        return {rows, page, pages, total, search, filter, loading, failed, message, empty, postcard,
          edit, reload, searchChanged, status:PostmarkUI.status};
      },
      template: `<page-cover>
        <p :aria-busy="loading">{{loading ? t('正在读取…') : failed ? t('读取失败') : t(search.trim() || filter ? '符合条件 {0} 封' : '共 {0} 封记录',[total])}}</p>
        <button id="newLetter" class="primary-button" @click="edit()"><span aria-hidden="true">＋</span> {{t(postcard ? '新增明信片' : '新增求戳信')}}</button>
      </page-cover>
      <div data-i18n-skip class="pm-toolbar record-tools">
        <label class="pm-search">{{t('搜索')}}<input id="search" type="search" maxlength="200" :placeholder="t('编号、名称、邮戳或单号')" :value="search" @input="searchChanged" @compositionend="searchChanged"></label>
        <label>{{t('状态')}}<select id="statusFilter" v-model="filter" @change="reload(1)">
          <option value="">{{t('全部')}}</option><option value="pending">{{t('待寄出')}}</option><option value="sent">{{t('寄出在途')}}</option>
          <option v-if="postcard" value="delivered">{{t('已签收')}}</option>
          <template v-else><option value="returned">{{t('已回收')}}</option><option value="missing">{{t('有缺失件')}}</option></template>
        </select></label>
        <button id="refresh" class="icon-button" :title="t('刷新')" :aria-label="t('刷新')" :disabled="loading" @click="reload()"><img src="/assets/vendor/lucide/refresh-cw.svg" alt="" width="18" height="18"></button>

        <p v-show="message" id="pageStatus" role="status" aria-live="polite">{{t(message)}}</p>
      </div>
      <div data-i18n-skip class="pm-table-scroll"><table class="pm-table"><thead><tr>
        <th>{{t(postcard ? '编号 / 收件人' : '编号 / 邮局或机构')}}</th><th>{{t(postcard ? '明信片主题' : '所求邮戳')}}</th><th>{{t('状态')}}</th><th>{{t('寄出日期')}}</th><th>{{t(postcard ? '签收日期' : '回收日期')}}</th><th>{{t('操作')}}</th>
      </tr></thead><tbody id="records" :aria-busy="loading">
        <tr class="record-entry" v-for="row in rows" :key="row.id"><td><strong>{{row.institution_name}}</strong><small>{{row.letter_no}}</small>
          <strong v-if="row.missing_count" class="pm-missing">{{t('缺失 {0} 件',[row.missing_count])}}</strong>
          <small v-else-if="row.unit_count">{{t('共 {0} 件 / 待核收 {1} 件',[row.unit_count,row.unreceived_count])}}</small></td>
          <td>{{row.requested_postmark || row.postcard_subject || '—'}}</td><td><span class="record-status" :data-state="row.status">{{t(status(row))}}</span></td><td><small class="mobile-field">{{t('寄出日期')}}</small>{{row.sent_date || '—'}}</td><td><small class="mobile-field">{{t(postcard ? '签收日期' : '回收日期')}}</small>{{(postcard ? row.delivered_date : row.returned_date) || '—'}}</td>
          <td class="pm-row-actions"><button type="button" :data-edit-record="row.id" @click="edit(row)">{{t('编辑')}}</button><a :href="'shipments?card='+row.id">{{t('打印')}}</a></td></tr>
        <tr v-if="!rows.length"><td colspan="6" class="record-empty"><img src="/assets/vendor/lucide/navigation/Mail.svg" width="26" height="26" alt=""><span>{{t(empty)}}</span></td></tr>
      </tbody></table></div>
      <div data-i18n-skip v-show="!loading && !failed && total > 0" id="pagination" class="pm-toolbar"><button :disabled="loading || failed || page <= 1" @click="reload(page-1)">{{t('上一页')}}</button>
        <span>{{page}} / {{pages}} · {{t('{0} 封',[total])}}</span><button :disabled="loading || failed || page >= pages" @click="reload(page+1)">{{t('下一页')}}</button></div>`
    }).component('page-cover', window.PostmarkPageCover).mount('#recordList');
  }
};
