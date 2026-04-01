const fs = require('node:fs');
const path = require('node:path');
const modules = process.env.QSL_NODE_MODULES;
const {babelParse, traverse} = require(path.join(modules, 'playwright/lib/transform/babelBundle.js'));
const {chromium} = require(path.join(modules, 'playwright'));
const root = path.join(__dirname, '..');
const chinese = /[\u3400-\u9fff]/;
(async () => {
  const entries = new Set(), templates = [];
  for (const name of fs.readdirSync(path.join(root, 'frontend')).filter(n => n.endsWith('.js') && !n.startsWith('i18n'))) {
    const source = fs.readFileSync(path.join(root, 'frontend', name), 'utf8');
    const ast = babelParse(source, name);
    traverse(ast, {
      StringLiteral(p) {if (chinese.test(p.node.value)) entries.add(p.node.value);},
      TemplateLiteral(p) {if (p.node.quasis.some(q => chinese.test(q.value.cooked))) templates.push({file: name, source: source.slice(p.node.start, p.node.end)});}
    });
  }
  const browser = await chromium.launch({headless: true, channel: 'chrome'});
  try {
    const page = await browser.newPage();
    for (const name of fs.readdirSync(path.join(root, 'frontend')).filter(n => n.endsWith('.html'))) {
      const items = await page.evaluate(html => {
        const doc = new DOMParser().parseFromString(html, 'text/html'), result = [];
        const walk = doc.createTreeWalker(doc, NodeFilter.SHOW_TEXT);
        while (walk.nextNode()) if (!walk.currentNode.parentElement?.closest('script,style,textarea,[data-site-name]')) result.push(walk.currentNode.textContent.trim());
        for (const el of doc.querySelectorAll('*')) for (const attr of ['title','placeholder','aria-label','alt']) if (el.hasAttribute(attr)) result.push(el.getAttribute(attr));
        return result;
      }, fs.readFileSync(path.join(root, 'frontend', name), 'utf8'));
      items.filter(s => chinese.test(s)).forEach(s => entries.add(s));
    }
  } finally {await browser.close();}
  console.log(JSON.stringify({strings: [...entries], templates}, null, 2));
})().catch(error => {console.error(error); process.exitCode = 1;});
