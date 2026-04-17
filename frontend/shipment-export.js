window.QslShipmentExport = (() => {
  const columns = [
    ['编号',r=>r.letter_no],['类别',r=>r.record_kind==='postcard'?'明信片':'求戳信'],['邮局 / 收件人',r=>r.institution_name],
    ['邮戳 / 主题',r=>r.requested_postmark||r.postcard_subject],['状态',r=>({pending:'待寄出',sent:'寄出在途',delivered:'已签收',returned:'已回收'}[r.status])],
    ['寄出日期',r=>r.sent_date],['签收日期',r=>r.delivered_date],['回收日期',r=>r.returned_date],
    ['邮政编码',r=>r.postal_code],['收件地址',r=>r.address],['回邮地址',r=>r.return_address],
    ['寄出单号',r=>r.tracking_number],['回邮单号',r=>r.return_tracking_number],['通知邮箱',r=>r.notification_email],
    ['留言',r=>r.visitor_message],['备注',r=>r.notes],['生成时间',r=>r.created_at]
  ];
  function cell(value) {
    let text = String(value ?? '');
    // Quoting alone does not prevent spreadsheet formula evaluation.
    if (/^[\s\uFEFF]*[=+\-@]/u.test(text) || /^[\t\r\n]/.test(text)) text = "'" + text;
    return '"' + text.replaceAll('"', '""') + '"';
  }
  function csv(cards) {
    return '\uFEFF' + [columns.map(([title]) => title), ...cards.map(card => columns.map(([, value]) => value(card)))].map(row => row.map(cell).join(',')).join('\r\n') + '\r\n';
  }
  function download(cards) {
    if (!cards.length) throw new Error(QslI18n.t('没有可导出的记录。'));
    downloadBlob(new Blob([csv(cards)], {type: 'text/csv;charset=utf-8'}),cards.length);
  }
  function downloadBlob(blob,count){
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a'), now = new Date(), pad = n => String(n).padStart(2, '0');
    link.href = url; link.download = `Postmark-${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}-${count}.csv`;
    document.body.append(link); link.click(); link.remove(); setTimeout(() => URL.revokeObjectURL(url), 30000);
  }
  return {csv, download, downloadBlob};
})();
