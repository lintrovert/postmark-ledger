window.QslAddressLabel = (() => {
  function create(card, options, host) {
    const {width, height, offsetX, offsetY} = QslLabel.settings(options.width, options.height, options.dpi, options.offsetX, options.offsetY);
    const returning = options.kind === 'return';
    const raw = returning ? options.returnAddress : card.address;
    const identity = String(card.record_no || card.call_sign || '');
    if (typeof raw !== 'string' || !raw.trim()) throw new Error(`${identity}：${returning ? '缺少回邮地址，请先设置户主默认地址或该记录的单独回邮地址。' : '缺少收件地址，请先补齐寄送记录。'}`);
    if (raw.length > 10000) throw new Error(`${identity}：地址过长，请先核对完整地址。`);
    const label = document.createElement('section'); label.className = 'qsl-print-label qsl-address-label';
    label.dataset.i18nSkip = '';
    label.style.width = `${width}mm`; label.style.height = `${height}mm`;
    label.dataset.cardId = String(card.id); label.dataset.labelKind = returning ? 'return' : 'recipient';
    const content = document.createElement('div'); content.className = 'address-label-content';
    content.style.cssText = `left:2mm;top:2mm;width:${width - 4}mm;height:${height - 4}mm`;
    const heading = document.createElement('div'); heading.className = 'address-label-heading';
    heading.textContent = returning ? 'FROM / 回邮地址' : `TO / ${card.call_sign || ''}`;
    const body = document.createElement('div'); body.className = 'address-label-body';
    body.textContent = raw.trim().replace(/\r\n?/g, '\n').replace(/\t/g, ' ');
    const reference = document.createElement('div'); reference.className = 'address-label-reference'; reference.textContent = identity;
    content.append(heading, body, reference); label.append(content); host.append(label);
    const fits = () => {
      const bounds = content.getBoundingClientRect(), range = document.createRange(); range.selectNodeContents(content);
      return content.scrollHeight <= content.clientHeight && content.scrollWidth <= content.clientWidth
        && [...range.getClientRects()].every(rect => rect.left >= bounds.left - .25 && rect.right <= bounds.right + .25 && rect.top >= bounds.top - .25 && rect.bottom <= bounds.bottom + .25);
    };
    let fitted = false;
    for (let font = 12; font >= 8; font -= .25) {
      content.style.fontSize = `${font}pt`;
      if (fits()) { fitted = true; label.dataset.fontPt = String(font); break; }
    }
    if (!fitted) { label.remove(); throw new Error(`${identity}：当前尺寸放不下完整${returning ? '回邮' : '收件'}地址，请增大标签尺寸。`); }
    content.style.transform = `translate(${offsetX}mm, ${offsetY}mm)`;
    const bounds = label.getBoundingClientRect(), range = document.createRange(); range.selectNodeContents(content);
    if ([...range.getClientRects()].filter(rect => rect.width && rect.height).some(rect => rect.left < bounds.left - .25 || rect.top < bounds.top - .25 || rect.right > bounds.right + .25 || rect.bottom > bounds.bottom + .25)) {
      label.remove(); throw new Error(`${identity}：偏移后地址超出标签边界，请减小偏移或增大标签尺寸。`);
    }
    label.dataset.offsetX = offsetX; label.dataset.offsetY = offsetY;
    return label;
  }
  return {create};
})();
