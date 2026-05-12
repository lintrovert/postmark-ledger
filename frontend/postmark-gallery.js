Vue.createApp({
  setup() {
    const {ref, nextTick, onMounted, onUnmounted} = Vue;
    const entries = ref([]), kind = ref(''), query = ref(''), message = ref('');
    const loading = ref(false), failed = ref(false), page = ref(1), pages = ref(1), total = ref(0);
    let timer, controller, observer, queue = [], active = 0;
    function clear() {
      clearTimeout(timer);
      controller?.abort();
      observer?.disconnect();
      queue = [];
      for (const entry of entries.value) if (entry.url) URL.revokeObjectURL(entry.url);
      entries.value = [];
    }
    function pump() {
      while (active < 4 && queue.length) {
        const {entry, signal} = queue.shift();
        active++;
        entry.feedback = '正在加载缩略图…';
        PostmarkUI.image(entry.row.image_id, false, {signal}).then(url => {
          if (signal.aborted) URL.revokeObjectURL(url);
          else entry.url = url;
        }).catch(error => {
          if (!signal.aborted) { entry.feedback = error.message; entry.failed = true; }
        }).finally(() => { active--; pump(); });
      }
    }
    function enqueue(entry) {
      entry.failed = false;
      queue.push({entry, signal:controller.signal});
      pump();
    }
    async function load(next = page.value) {
      clear();
      controller = new AbortController();
      const {signal} = controller;
      page.value = next;
      loading.value = true;
      failed.value = false;
      message.value = '正在读取…';
      const params = new URLSearchParams({gallery:'1',page:String(next),page_size:'24',kind:kind.value,q:query.value.trim()});
      try {
        const data = await PostmarkUI.api('letter-images?'+params, {signal});
        if (signal.aborted) return;
        page.value = data.page;
        pages.value = data.pages;
        total.value = data.total;
        entries.value = data.rows.map(row => ({row, url:'', feedback:'等待加载缩略图…', failed:false}));
        message.value = data.total ? '' : query.value.trim() || kind.value ? '没有符合条件的图片，请调整搜索或类别。' : '暂无已上传的图片';
        await nextTick();
        if (signal.aborted) return;
        if ('IntersectionObserver' in window) {
          const byId = new Map(entries.value.map(entry => [String(entry.row.id),entry]));
          observer = new IntersectionObserver(changes => {
            if (signal.aborted) return;
            for (const change of changes) if (change.isIntersecting) {
              observer.unobserve(change.target);
              enqueue(byId.get(change.target.dataset.row));
            }
          }, {rootMargin:'160px'});
          document.querySelectorAll('#gallery article').forEach(el => observer.observe(el));
        } else entries.value.forEach(enqueue);
      } catch (error) {
        if (signal.aborted) return;
        failed.value = true;
        message.value = error.message+' 请点击刷新重试。';
      } finally { if (!signal.aborted) loading.value = false; }
    }
    function searchChanged(event) {
      if (event.isComposing) return;
      clear();
      page.value = 1;
      query.value = event.target.value;
      loading.value = true;
      failed.value = false;
      message.value = '正在搜索…';
      timer = setTimeout(() => load(1), 250);
    }
    function restore(event) { if (event.persisted) load(); }
    onMounted(() => {
      window.addEventListener('pagehide', clear);
      window.addEventListener('pageshow', restore);
      load();
    });
    onUnmounted(() => {
      window.removeEventListener('pagehide', clear);
      window.removeEventListener('pageshow', restore);
      clear();
    });
    return {entries, kind, loading, failed, page, pages, total, message, enqueue, load, searchChanged};
  }
}).component('page-cover', window.PostmarkPageCover).mount('main');
