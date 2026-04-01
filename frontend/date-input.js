window.QslDates = (() => {
function create(prefix, outputId, defaultToday) {
  const parts = ['Year', 'Month', 'Day'].map(suffix => document.getElementById(prefix + suffix));
  const output = document.getElementById(outputId);
  const limits = [4, 2, 2];
  function today() {
    const now = new Date();
    return [now.getFullYear(), String(now.getMonth() + 1).padStart(2, '0'), String(now.getDate()).padStart(2, '0')].join('-');
  }
  function sync() {
    parts.forEach(input => input.setCustomValidity(''));
    const [year, month, day] = parts.map(input => Number(input.value));
    const complete = parts.every((input, i) => input.value.length === limits[i]);
    const date = new Date(0); date.setFullYear(year, month - 1, day); date.setHours(0, 0, 0, 0);
    const valid = complete && year >= 1000 && date.getFullYear() === year && date.getMonth() === month - 1 && date.getDate() === day;
    output.value = valid ? parts.map(input => input.value).join('-') : '';
    if (parts.some(input => input.value !== '') && !valid) parts[2].setCustomValidity(QslI18n.t('请填写完整、有效的四位年和两位月日。'));
  }
  function set(value, useDefault = defaultToday) {
    const values = (value || (useDefault ? today() : '')).slice(0, 10).split('-');
    parts.forEach((input, i) => { input.value = values[i] || ''; });
    sync();
  }
  function focus(index) { parts[index].focus(); parts[index].select(); }
  parts.forEach((input, index) => {
    input.addEventListener('focus', () => input.select());
    input.addEventListener('beforeinput', event => {
      if (event.data && /[^0-9]/.test(event.data)) event.preventDefault();
    });
    input.addEventListener('input', event => {
      input.value = input.value.replace(/\D/g, '').slice(0, limits[index]);
      sync();
      if (event.inputType?.startsWith('insert') && input.value.length === limits[index] && index < 2) focus(index + 1);
    });
    input.addEventListener('blur', () => {
      if (index > 0 && input.value.length === 1) input.value = input.value.padStart(2, '0');
      sync();
    });
    input.addEventListener('keydown', event => {
      if (event.key === 'Backspace' && input.selectionStart === 0 && input.selectionEnd === 0 && index > 0) {
        event.preventDefault(); focus(index - 1);
      }
    });
    input.addEventListener('paste', event => {
      event.preventDefault();
      const raw = event.clipboardData.getData('text').trim();
      const digits = /^\d{4}-\d{2}-\d{2}$/.test(raw) ? raw.replace(/-/g, '') : raw;
      if (!/^\d+$/.test(digits)) return;
      let remaining = digits;
      const start = digits.length === 8 ? 0 : index;
      let end = start;
      for (let i = start; i < parts.length && remaining; i++) {
        parts[i].value = remaining.slice(0, limits[i]); remaining = remaining.slice(limits[i]); end = i;
      }
      sync(); focus(end < 2 && parts[end].value.length === limits[end] ? end + 1 : end);
    });
  });
  document.getElementById(prefix + 'Today')?.addEventListener('click', () => {
    set(today()); output.dispatchEvent(new Event('change', {bubbles: true}));
  });
  return {set};
}
return {
  create,
  incoming: document.getElementById('incomingYear') ? create('incoming', 'incomingReceivedAt', true) : null,
  sent: document.getElementById('sentYear') ? create('sent', 'sentDate', true) : null
};
})();
