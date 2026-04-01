const { randomBytes } = require('node:crypto');

const passwords = new Map();
module.exports = function fixturePassword(name) {
  if (!passwords.has(name)) passwords.set(name, 'A1' + randomBytes(18).toString('hex'));
  return passwords.get(name);
};
