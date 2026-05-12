window.QslLabel = (() => {
  const mm = 96 / 25.4;
  function settings(width, height, dpi, offsetX = 0, offsetY = 0) {
    const values = [width, height, dpi].map(Number);
    if (values.some(value => !Number.isFinite(value)) || values[0] < 20 || values[0] > 150 || values[1] < 20 || values[1] > 200 || ![203, 300].includes(values[2])) throw new Error(QslI18n.t('标签宽度须为 20–150 mm，高度须为 20–200 mm。'));
    if (values.slice(0, 2).some(value => Math.abs(value * 10 - Math.round(value * 10)) > .001)) throw new Error(QslI18n.t('标签尺寸最多保留一位小数。'));
    const offsets = [offsetX, offsetY].map(Number);
    if (offsets.some(value => !Number.isFinite(value) || Math.abs(value) > 20 || Math.abs(value * 10 - Math.round(value * 10)) > .001)) throw new Error(QslI18n.t('打印偏移须为 -20 至 20 mm，最多保留一位小数。'));
    return {width: values[0], height: values[1], dpi: values[2], offsetX: offsets[0], offsetY: offsets[1]};
  }
  function text(tag, value, className) {
    const node = document.createElement(tag); node.textContent = value; node.className = className; return node;
  }
  function contentSettings(options) {
    const paper = settings(options.width, options.height, options.dpi, options.offsetX, options.offsetY);
    if (!options.rotation) return paper;
    // Work in the turned content's axes, keeping offsets relative to the physical sheet.
    const direction = options.rotation === 90 ? 1 : -1;
    return {...paper, width:paper.height, height:paper.width,
      offsetX:direction * paper.offsetY, offsetY:-direction * paper.offsetX};
  }
  function orientContent(label, options) {
    if (!options.rotation) return label;
    const layer = document.createElement('div');
    layer.className = 'label-rotation-layer';
    layer.style.width = label.style.width;
    layer.style.height = label.style.height;
    layer.append(...Array.from(label.childNodes));
    const origin = options.rotation === 90 ? `translateX(${options.width}mm)` : `translateY(${options.height}mm)`;
    layer.style.transform = `${origin} rotate(${options.rotation}deg)`;
    label.append(layer);
    label.style.width = `${options.width}mm`;
    label.style.height = `${options.height}mm`;
    label.dataset.offsetX = options.offsetX;
    label.dataset.offsetY = options.offsetY;
    return label;
  }
  function create(card, options, host) {
    const {width, height, dpi, offsetX, offsetY} = contentSettings(options);
    const link = options.test ? QslQr.calibrationValue : QslQr.url(card), {svg, modules} = QslQr.create(link);
    const label = document.createElement('section'); label.className = 'qsl-print-label';
    label.style.width = `${width}mm`; label.style.height = `${height}mm`;
    label.dataset.cardId = String(card.id); label.dataset.url = link;
    const qr = document.createElement('div'); qr.className = 'label-qr'; qr.append(svg);
    const info = document.createElement('div'); info.className = 'label-info';
    const caption=card.return_batch?'寄回总包编号':card.record_kind==='postcard'?'明信片编号':'求戳信编号';
    info.append(text('div', card.call_sign || '', 'label-call'), text('div', caption, 'label-caption'), text('div', card.record_no, 'label-id'));
    const generated = String(card.created_at || '');
    if (!/^\d{4}-\d{2}-\d{2}[ T]\d{2}:\d{2}:\d{2}$/.test(generated)) throw new Error(QslI18n.t('信件生成时间缺失或格式不正确，无法打印。'));
    const time = text('div', QslI18n.t('生成时间'), 'label-caption');
    time.append(text('div', generated.slice(0, 10), 'label-date'), text('div', generated.slice(11), 'label-time'));
    const reminder=card.return_batch?'参与人收件后\n登录扫码签收':card.record_kind==='postcard'?'收到请扫码签收\n谢谢！':'本人回收后扫码\n登录登记收妥';
    info.append(time, text('div', options.test ? QslI18n.t('仅供打印校准\n非签收凭据') : reminder, 'label-reminder'));
    label.append(qr, info); host.append(label);
    const iw = width - 4, ih = height - 4, gap = 1.2;
    let fitted = false;
    // Try both arrangements, keeping QR modules aligned to whole printer dots.
    // Keep the chosen paper's preferred reading order when compensating for a turned feed.
    for (const horizontal of options.width >= options.height ? [true, false] : [false, true]) {
      for (const fraction of [.60, .55, .50, .45]) {
        const available = Math.min(horizontal ? ih : iw, (horizontal ? iw : ih) * fraction);
        const dots = Math.floor(available * dpi / 25.4 / modules);
        if (dots < 3) continue;
        const side = dots * modules * 25.4 / dpi;
        const infoWidth = horizontal ? iw - side - gap : iw;
        const infoHeight = horizontal ? ih : ih - side - gap;
        qr.style.cssText = `left:${horizontal ? 2 : (width - side) / 2}mm;top:${horizontal ? (height - side) / 2 : 2}mm;width:${side}mm;height:${side}mm`;
        info.style.left = `${horizontal ? 2 + side + gap : 2}mm`;
        info.style.top = `${horizontal ? 2 : 2 + side + gap}mm`;
        info.style.width = `${infoWidth}mm`; info.style.height = `${infoHeight}mm`;
        for (let font = Math.min(10, Math.max(7, Math.min(width, height) / 4)); font >= 6; font -= .25) {
          info.style.fontSize = `${font}pt`;
          const bounds = info.getBoundingClientRect();
          const range = document.createRange(); range.selectNodeContents(info);
          const textFits = [...range.getClientRects()].every(rect => rect.left >= bounds.left - .25 && rect.right <= bounds.right + .25 && rect.top >= bounds.top - .25 && rect.bottom <= bounds.bottom + .25);
          if (textFits && info.scrollHeight <= info.clientHeight && info.scrollWidth <= info.clientWidth && bounds.height <= infoHeight * mm + 1) {
            fitted = true; label.dataset.moduleDots = dots; label.dataset.layout = horizontal ? 'horizontal' : 'vertical'; break;
          }
        }
        if (fitted) break;
      }
      if (fitted) break;
    }
    if (!fitted) { label.remove(); throw new Error(QslI18n.t("{0}：当前尺寸无法同时容纳可读文字和清晰二维码，请增大标签尺寸或缩短签收页地址。", [card.record_no])); }
    qr.style.transform = info.style.transform = `translate(${offsetX}mm, ${offsetY}mm)`;
    const bounds = label.getBoundingClientRect();
    const range = document.createRange(); range.selectNodeContents(info);
    const content = [qr.getBoundingClientRect(), ...[...range.getClientRects()].filter(rect => rect.width && rect.height)];
    if (content.some(rect => rect.left < bounds.left - .25 || rect.top < bounds.top - .25 || rect.right > bounds.right + .25 || rect.bottom > bounds.bottom + .25)) {
      label.remove(); throw new Error(QslI18n.t("{0}：偏移后内容超出标签边界，请减小偏移或增大标签尺寸。", [card.record_no]));
    }
    label.dataset.offsetX = offsetX; label.dataset.offsetY = offsetY;
    return orientContent(label, options);
  }
  // Flatten a calibrated turn at printer DPI. Some thermal drivers drop rotated text runs.
  async function rasterize(label, {width, height, dpi}) {
    const canvas = document.createElement('canvas');
    canvas.width = Math.round(width * dpi / 25.4);
    canvas.height = Math.round(height * dpi / 25.4);
    const ns = 'http://www.w3.org/2000/svg';
    const svg = document.createElementNS(ns, 'svg');
    svg.setAttribute('width', canvas.width);
    svg.setAttribute('height', canvas.height);
    svg.setAttribute('viewBox', `0 0 ${width * mm} ${height * mm}`);
    svg.setAttribute('preserveAspectRatio', 'none');
    const style = document.createElementNS(ns, 'style');
    style.textContent = Array.from(document.getElementById('labelArtworkStyles').sheet.cssRules, rule => rule.cssText).join('\n');
    const content = document.createElementNS(ns, 'foreignObject');
    content.setAttribute('width', '100%');
    content.setAttribute('height', '100%');
    content.append(label.cloneNode(true));
    svg.append(style, content);
    const drawing = new Image();
    drawing.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(new XMLSerializer().serializeToString(svg));
    await drawing.decode();
    const ctx = canvas.getContext('2d');
    ctx.fillStyle = '#fff';
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    ctx.drawImage(drawing, 0, 0);
    const image = new Image();
    image.alt = label.textContent;
    image.className = 'label-print-bitmap';
    image.src = canvas.toDataURL('image/png');
    await image.decode();
    label.replaceChildren(image);
  }
  return {settings, contentSettings, orientContent, create, rasterize};
})();
