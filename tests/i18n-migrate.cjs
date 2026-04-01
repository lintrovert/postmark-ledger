// One-time, AST-based migration of the existing translation batch.
const fs = require('node:fs'), path = require('node:path');
const {babelParse, traverse} = require(path.join(process.env.QSL_NODE_MODULES, 'playwright/lib/transform/babelBundle.js'));
const root = path.join(__dirname, '../frontend'), chinese = /[\u3400-\u9fff]/;
for (const name of fs.readdirSync(root).filter(n => n.endsWith('.js') && !n.startsWith('i18n') && !n.startsWith('config'))) {
  let source = fs.readFileSync(path.join(root, name), 'utf8');
  const replacements = [];
  traverse(babelParse(source, name), {
    StringLiteral(p) {
      if (!chinese.test(p.node.value) || p.findParent(q => q.isCallExpression() && q.node.callee.type === 'MemberExpression' && q.node.callee.object.name === 'QslI18n')) return;
      if ((p.parent.type === 'ObjectProperty' && p.key === 'key') || p.parent.type === 'BinaryExpression') return;
      const raw = source.slice(p.node.start, p.node.end);
      replacements.push({start: p.node.start, end: p.node.end, text: `QslI18n.${p.node.value.includes('<') ? 'html' : 't'}(${raw})`});
    },
    TemplateLiteral(p) {
      if (!p.node.quasis.some(q => chinese.test(q.value.cooked)) || p.node.quasis.some(q => q.value.cooked.includes('<'))) return;
      if (p.findParent(q => q.isCallExpression() && q.node.callee.type === 'MemberExpression' && q.node.callee.object.name === 'QslI18n')) return;
      const key = p.node.quasis.map((q, i) => q.value.cooked + (i < p.node.expressions.length ? `{${i}}` : '')).join('');
      const args = p.node.expressions.map(e => source.slice(e.start, e.end));
      replacements.push({start: p.node.start, end: p.node.end, text: `QslI18n.t(${JSON.stringify(key)}, [${args.join(', ')}])`});
      p.skip();
    },
    MemberExpression(p) {
      if (p.node.object.name !== 'error' || p.node.property.name !== 'message' || p.parent.type === 'AssignmentExpression' && p.key === 'left') return;
      if (p.findParent(q => q.isCallExpression() && q.node.callee.type === 'MemberExpression' && q.node.callee.object.name === 'QslI18n')) return;
      replacements.push({start: p.node.start, end: p.node.end, text: 'QslI18n.t(error.message)'});
    }
  });
  for (const change of replacements.sort((a,b) => b.start-a.start)) source = source.slice(0,change.start)+change.text+source.slice(change.end);
  fs.writeFileSync(path.join(root, name), source);
}
for (const name of fs.readdirSync(root).filter(n => n.endsWith('.html'))) {
  const file = path.join(root, name); let source = fs.readFileSync(file, 'utf8');
  if (!source.includes('src="i18n.js"')) source = source.replace('</head>', '  <script src="i18n-catalog.js"></script><script src="i18n.js"></script>\n</head>');
  fs.writeFileSync(file, source);
}
