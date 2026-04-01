window.PostmarkDateTime = (() => {
  function parse(value, allowDateOnly = false) {
    const raw = String(value || '').trim();
    const match = raw.match(/^(\d{4})(\d{2})(\d{2})(?:(\d{2})(\d{2}))?$/) || raw.match(/^(\d{4})-(\d{2})-(\d{2})(?:[ T](\d{2}):(\d{2}))?$/);
    if (!match || (!allowDateOnly && match[4] === undefined)) return null;
    const year = Number(match[1]), month = Number(match[2]), day = Number(match[3]);
    const hour = Number(match[4] || 0), minute = Number(match[5] || 0);
    if (year < 1000 || month < 1 || month > 12 || day < 1 || hour > 23 || minute > 59) return null;
    const check = new Date(0); check.setUTCFullYear(year, month - 1, day); check.setUTCHours(hour, minute, 0, 0);
    if (check.getUTCFullYear() !== year || check.getUTCMonth() !== month - 1 || check.getUTCDate() !== day) return null;
    const date = match.slice(1, 4).join('-'), time = match[4] === undefined ? '' : match[4] + ':' + match[5];
    return {date, time, value: date + (time ? ' ' + time : '')};
  }
  function bind(id, {dateOutput, timeOutput, allowDateOnly = false} = {}) {
    const input = document.getElementById(id);
    function sync() {
      const result = parse(input.value, allowDateOnly);
      input.setCustomValidity(input.value.trim() && !result ? QslI18n.t('请填写有效的日期和时间。') : '');
      if (dateOutput) document.getElementById(dateOutput).value = result?.date || '';
      if (timeOutput) document.getElementById(timeOutput).value = result?.time || '';
      return result;
    }
    input.addEventListener('input', sync);
    input.addEventListener('change', sync);
    input.addEventListener('blur', () => { const result = sync(); if (result) input.value = result.value; });
    sync();
    return {value() { return sync()?.value || ''; }, set(value = '') { input.value = value; const result = sync(); if (result) input.value = result.value; }};
  }
  return {parse, bind};
})();
