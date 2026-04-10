window.QslMedia = (() => {
  const cache = new Map();
  const base = () => (window.QSL_CONFIG?.apiBase || '/api').replace(/\/$/, '');
  async function photo(id, size, token) {
    const key = `${id}:${size}`;
    if (!cache.has(key)) {
      const task = fetch(`${base()}/letter-images?id=${encodeURIComponent(id)}&size=${size}`, {headers: {'X-Admin-Token': token}})
        .then(async response => {
          if (!response.ok) throw new Error(QslI18n.t('图片读取失败，请重新登录或刷新。'));
          return URL.createObjectURL(await response.blob());
        }).catch(error => { cache.delete(key); throw error; });
      cache.set(key, task);
    }
    return cache.get(key);
  }
  async function prepare(file) {
    if (!['image/jpeg', 'image/png', 'image/webp'].includes(file.type) || file.size > 8 * 1024 * 1024) {
      throw new Error(QslI18n.t('请选择不超过 8MB 的 JPEG、PNG 或 WebP 图片。'));
    }
    const bitmap = await createImageBitmap(file);
    try {
      const ratio = Math.min(1, 2400 / Math.max(bitmap.width, bitmap.height));
      const canvas = document.createElement('canvas');
      canvas.width = Math.max(1, Math.round(bitmap.width * ratio)); canvas.height = Math.max(1, Math.round(bitmap.height * ratio));
      const ctx = canvas.getContext('2d');
      ctx.fillStyle = '#fff'; ctx.fillRect(0, 0, canvas.width, canvas.height); ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
      let quality = .9;
      let blob;
      do { blob = await new Promise(resolve => canvas.toBlob(resolve, 'image/jpeg', quality)); quality -= .1; }
      while (blob && blob.size > 1800000 && quality > .35);
      if (!blob || blob.size > 1800000) throw new Error(QslI18n.t('图片过大，请降低分辨率后重试。'));
      return blob;
    } finally { bitmap.close(); }
  }
  let dialog;
  let sequence = 0;
  async function open(images, index, token) {
    if (!dialog) {
      dialog = document.createElement('dialog'); dialog.className = 'photo-dialog';
      dialog.innerHTML = QslI18n.html('<div class="photo-controls"><button type="button" data-prev title="上一张" aria-label="上一张"><img src="/assets/vendor/lucide/arrow-left.svg" width="22" height="22" alt=""></button><span role="status"></span><button type="button" data-next title="下一张" aria-label="下一张"><img src="/assets/vendor/lucide/arrow-right.svg" width="22" height="22" alt=""></button><button type="button" data-close title="关闭" aria-label="关闭"><img src="/assets/vendor/lucide/x.svg" width="22" height="22" alt=""></button></div><img class="photo-full" alt="信件图片">');
      document.body.append(dialog);
      dialog.querySelector('[data-close]').onclick = () => dialog.close();
      dialog.addEventListener('click', event => { if (event.target === dialog) dialog.close(); });
    }
    const turn = ++sequence;
    const img = dialog.querySelector('.photo-full'); img.removeAttribute('src');
    dialog.querySelector('span').textContent = `${index + 1} / ${images.length}`;
    const prev = dialog.querySelector('[data-prev]'); const next = dialog.querySelector('[data-next]');
    prev.disabled = index === 0; next.disabled = index === images.length - 1;
    prev.onclick = () => open(images, index - 1, token); next.onclick = () => open(images, index + 1, token);
    if (!dialog.open) dialog.showModal();
    try { const url = await photo(images[index].id, 'full', token); if (turn === sequence) img.src = url; }
    catch (error) { if (turn === sequence) dialog.querySelector('span').textContent = QslI18n.t(error.message); }
  }
  window.addEventListener('pagehide', () => { for (const task of cache.values()) task.then(URL.revokeObjectURL).catch(() => {}); cache.clear(); });
  return {photo, prepare, open};
})();
