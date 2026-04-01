const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const context = {window: {}, TextEncoder};
vm.runInNewContext(fs.readFileSync(path.join(__dirname, '../frontend/password-policy.js'), 'utf8'), context);
const cases = JSON.parse(fs.readFileSync(path.join(__dirname, 'password-policy-cases.json'), 'utf8'));
cases.push(['a'.repeat(71)+'1', true], ['a'.repeat(72)+'1', false], ['é'.repeat(35)+'A1', true], ['é'.repeat(36)+'A', false], ['abcdef1\ud800', false]);
cases.forEach(([value, expected], index) => assert.equal(context.window.QslPasswordPolicy.valid(value), expected, 'Case '+index));
for (const file of ['account', 'password-reset', 'register', 'platform']) {
  const html = fs.readFileSync(path.join(__dirname, '../frontend/'+file+'.html'), 'utf8');
  assert(html.indexOf('password-policy.js') < html.indexOf(file+'.js'), 'Policy script order: '+file);
  assert(!/12[–-]72|minlength="12"/.test(html), 'Old password limit: '+file);
}
console.log('PASS: '+cases.length+' frontend policy cases and all four password page dependencies.');
