const fs=require('node:fs'),path=require('node:path');
const root=path.join(__dirname,'..');
for(const name of fs.readdirSync(path.join(root,'frontend')).filter(name=>name.endsWith('.html'))){
 const file=path.join(root,'frontend',name);let text=fs.readFileSync(file,'utf8');
 if(!text.includes('src="appearance.js"'))text=text.replace('<head>','<head><script src="appearance.js"></script>');
 if(!text.includes('href="modern.css"'))text=text.replace('</head>','<link rel="stylesheet" href="modern.css"></head>');
 fs.writeFileSync(file,text);
}
const file=path.join(root,'install.php');let text=fs.readFileSync(file,'utf8');
if(!text.includes('src="frontend/appearance.js"'))text=text.replace('<head>','<head><script src="frontend/appearance.js"></script>');
if(!text.includes('href="frontend/modern.css"'))text=text.replace('</head>','<link rel="stylesheet" href="frontend/modern.css"></head>');
fs.writeFileSync(file,text);
console.log('Linked theme initializer and shared styles on frontend and installer pages.');
