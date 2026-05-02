window.QslQr = (() => {
  const ns = 'http://www.w3.org/2000/svg';
  function url(card) {
    const value = new URL(card.return_batch?'return-parcel':card.record_kind==='postmark'?'parcel':(window.QSL_CONFIG?.publicPage || 'confirm'), location.href);
    if (!['http:', 'https:'].includes(value.protocol) || value.username || value.password) throw new Error(QslI18n.t('签收地址必须是有效的 HTTP(S) 地址。'));
    if (!/^[a-f0-9]{32}$/i.test(card.public_token || '')) throw new Error(QslI18n.t('信件缺少有效的签收凭据。'));
    value.hash = ''; value.searchParams.set('token', card.public_token);
    if(card.unit)value.searchParams.set('unit','1');
    if (card.tenant_id) value.searchParams.set('tenant', card.tenant_id);
    return value.href;
  }
  function create(value) {
    const code = qrcode(0, 'M');
    try { code.addData(value, 'Byte'); code.make(); }
    catch { throw new Error(QslI18n.t('签收地址过长，无法生成二维码。')); }
    const count = code.getModuleCount(), modules = count + 8;
    const svg = document.createElementNS(ns, 'svg');
    svg.setAttribute('viewBox', `0 0 ${modules} ${modules}`);
    svg.setAttribute('role', 'img'); svg.setAttribute('aria-label', QslI18n.t('扫码签收二维码'));
    svg.setAttribute('shape-rendering', 'crispEdges'); svg.dataset.modules = modules;
    const background = document.createElementNS(ns, 'rect');
    background.setAttribute('width', modules); background.setAttribute('height', modules); background.setAttribute('fill', '#fff'); svg.append(background);
    const paths = [];
    for (let y = 0; y < count; y++) for (let x = 0; x < count; x++) if (code.isDark(y, x)) paths.push(`M${x + 4} ${y + 4}h1v1h-1z`);
    const path = document.createElementNS(ns, 'path'); path.setAttribute('d', paths.join('')); path.setAttribute('fill', '#000'); svg.append(path);
    return {svg, modules};
  }
  function imageUrl(card) { return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(new XMLSerializer().serializeToString(create(url(card)).svg)); }
  return {url, create, imageUrl, calibrationValue:'https://example.com/qsl-print-test?token=' + '0'.repeat(32)};
})();
