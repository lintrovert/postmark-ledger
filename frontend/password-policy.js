window.QslPasswordPolicy = Object.freeze({
  message: '密码至少 8 位，且包含大写字母、小写字母、数字、符号中的任意两类，最多 72 字节。',
  valid(password) {
    if (typeof password !== 'string' || [...password].length < 8 || new TextEncoder().encode(password).length > 72 || /\p{C}/u.test(password)) return false;
    return [/\p{Lu}/u, /\p{Ll}/u, /\p{Nd}/u, /[\p{P}\p{S}]/u].filter(pattern => pattern.test(password)).length >= 2;
  }
});
