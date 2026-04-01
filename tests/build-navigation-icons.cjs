const fs=require('node:fs'),path=require('node:path');
const root=path.join(process.env.QSL_NODE_MODULES,'lucide');
const {icons}=require(root);
const escape=value=>String(value).replaceAll('&','&amp;').replaceAll('"','&quot;').replaceAll('<','&lt;');
const output=path.join(__dirname,'../frontend/vendor/lucide/navigation');
fs.mkdirSync(output,{recursive:true});
for(const name of ['LayoutList','Send','Image','Radio','Inbox','Mail','Settings','Plug','Users','Menu','X','LogOut','Search']){
 const nodes=icons[name].map(([tag,attrs])=>`<${tag} ${Object.entries(attrs).map(([key,value])=>`${key}="${escape(value)}"`).join(' ')}/>`).join('');
 fs.writeFileSync(path.join(output,name+'.svg'),`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">${nodes}</svg>\n`);
}
fs.copyFileSync(path.join(root,'LICENSE'),path.join(output,'LICENSE'));
console.log('Generated 13 local Lucide navigation icons.');
