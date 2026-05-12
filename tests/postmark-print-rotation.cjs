const assert = require('node:assert/strict');
const path = require('node:path');
const {execFileSync} = require('node:child_process');
const {chromium} = require(path.join(process.env.QSL_NODE_MODULES, 'playwright'));

async function check(channel, dpi) {
  const browser = await chromium.launch({channel, headless:true});
  try {
    const page = await browser.newPage();
    await page.clock.setFixedTime(new Date(2026,10,20,14,5,13));
    await page.route('**/api/**', route => {
      assert.equal(route.request().method(), 'GET');
      return route.fulfill({json:{data:{cards:[],counts:{},page:1,pages:1,total:0,mail_enabled:false}}});
    });
    await page.goto('http://127.0.0.1:8090/shipments');
    await page.locator('#shipmentTestLabel').click();
    await page.locator('#labelPreset').selectOption('60x40');
    await page.locator('#labelDpi').selectOption(String(dpi));
    await page.addScriptTag({path:path.join(__dirname, 'vendor/jsQR.js')});
    const rotation = page.locator('#labelRotation');
    assert.equal(await rotation.inputValue(), '0');
    for (const angle of [0, -90, 90]) {
      await rotation.selectOption(String(angle));
      await page.waitForFunction(()=>!document.querySelector('#labelPrint').disabled);
      assert.equal(await page.locator('#labelPrintRoot .label-print-bitmap').count(), angle ? 1 : 0);
      const lines = await page.evaluate(rotation => {
        // Measure each expected line independently of the bitmap sent to the driver.
        const reference = QslLabel.create({id:'test',call_sign:'打印测试',record_no:'TEST-PRINT-0001',
          created_at:'2026-11-20 14:05:13'}, {width:60,height:40,dpi:Number(document.querySelector('#labelDpi').value),
          offsetX:0,offsetY:0,rotation,test:true}, document.querySelector('#labelMeasure'));
        try {
          const box=reference.getBoundingClientRect(), walker=document.createTreeWalker(reference.querySelector('.label-info'),NodeFilter.SHOW_TEXT);
          const result=[];
          while(walker.nextNode()){
            const range=document.createRange();
            range.selectNodeContents(walker.currentNode);
            for(const rect of range.getClientRects()){
              if(rect.width<1 || rect.height<1)continue;
              result.push({text:walker.currentNode.data,x:(rect.left-box.left)/box.width,y:(rect.top-box.top)/box.height,
                w:rect.width/box.width,h:rect.height/box.height});
            }
          }
          return result;
        } finally {reference.remove();}
      },angle);
      for(const text of ['打印测试','求戳信编号','TEST-PRINT-0001','生成时间','2026-11-20','14:05:13','仅供打印校准','非签收凭据']){
        assert(lines.some(line=>line.text.includes(text)), 'missing field '+text);
      }
      const pdf = await page.pdf({preferCSSPageSize:true, printBackground:true});
      const boxes = [...pdf.toString('latin1').matchAll(/\/MediaBox\s*\[0 0 ([\d.]+) ([\d.]+)\]/g)];
      assert.equal(boxes.length, 1);
      assert(Math.abs(boxes[0][1]*25.4/72-60)<0.4 && Math.abs(boxes[0][2]*25.4/72-40)<0.4);
      const png = execFileSync('pdftoppm', ['-singlefile','-r','300','-png','-'], {input:pdf});
      const result = await page.evaluate(async ({data,lines}) => {
        const image = new Image();
        image.src = 'data:image/png;base64,'+data;
        await image.decode();
        const canvas = document.createElement('canvas');
        canvas.width=image.width; canvas.height=image.height;
        const ctx=canvas.getContext('2d');
        ctx.drawImage(image,0,0);
        const pixels=ctx.getImageData(0,0,canvas.width,canvas.height).data;
        const missing=lines.filter(line=>{
          const left=Math.ceil(line.x*canvas.width), right=Math.floor((line.x+line.w)*canvas.width);
          const top=Math.ceil(line.y*canvas.height), bottom=Math.floor((line.y+line.h)*canvas.height);
          if(left<0 || top<0 || right>canvas.width || bottom>canvas.height)return true;
          let ink=0;
          for(let y=top;y<bottom;y++)for(let x=left;x<right;x++)if(pixels[(y*canvas.width+x)*4]<128)ink++;
          return ink<(right-left)*(bottom-top)*0.03;
        });
        const {data:value,location} = jsQR(pixels,canvas.width,canvas.height);
        const {topLeftCorner:a,topRightCorner:b} = location;
        return {missing, calibration:value===QslQr.calibrationValue, angle:Math.atan2(b.y-a.y,b.x-a.x)*180/Math.PI};
      },{data:png.toString('base64'),lines});
      assert.deepEqual(result.missing,[],channel+' missing printed text at '+angle+'°');
      assert(result.calibration && Math.abs(result.angle-angle)<2, channel+' QR orientation '+JSON.stringify(result));
    }
    await page.reload();
    await page.locator('#shipmentTestLabel').click();
    assert.equal(await rotation.inputValue(),'90');
    await rotation.evaluate(select => {
      for(const value of ['-90','0']){
        select.value=value;
        select.dispatchEvent(new Event('change',{bubbles:true}));
      }
    });
    await page.waitForFunction(()=>!document.querySelector('#labelPrint').disabled);
    await page.locator('#labelPrintRoot .label-id').waitFor({state:'attached'});
    assert.equal(await page.locator('#labelPrintRoot .label-print-bitmap').count(),0);
    console.log(channel+' '+dpi+' dpi: verified 60 × 40 mm, visible text lines and readable QR at 0°, −90°, +90°');
  } finally { await browser.close(); }
}
(async () => { for (const channel of ['msedge','chrome']) for(const dpi of [203,300]) await check(channel,dpi); })()
  .catch(error => {console.error(error);process.exitCode=1;});
