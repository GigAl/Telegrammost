const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path');
const {spawn}=require('node:child_process');
const {chromium}=require(require.resolve('playwright',{paths:[process.env.PLAYWRIGHT_MODULE_DIR||path.join(process.cwd(),'node_modules')]}));
const output=path.resolve(process.env.TELEGRAMMOST_TEST_WORKSPACE||'../Telegrammost-build');
fs.mkdirSync(path.join(output,'test'),{recursive:true});
const profile=fs.mkdtempSync(path.join(output,'test','updates-'));
let child,browser;const errors=[];
async function boot(){
  child=spawn(process.env.TELEGRAMMOST_TEST_EXE||path.resolve('../Telegrammost-build/Telegrammost.exe'),['-no-browser','-data-dir',profile],{windowsHide:true,stdio:['ignore','pipe','pipe']});
  return new Promise((resolve,reject)=>{
    let text='';const timer=setTimeout(()=>reject(Error('Application startup timed out')),15000);
    child.stdout.on('data',data=>{text+=data;const match=text.match(/http:\/\/127\.0\.0\.1:\d+\/#key=[a-f0-9]+/);if(match){clearTimeout(timer);resolve(match[0]);}});
    child.on('exit',code=>{clearTimeout(timer);reject(Error('Application exited: '+code));});
  });
}
(async()=>{
  const address=await boot();
  browser=await chromium.launch({channel:'msedge',headless:true});
  const page=await browser.newPage({viewport:{width:1000,height:900}});
  page.on('pageerror',e=>errors.push(e.message));
  await page.goto(address);await page.locator('#demo').click();
  await page.locator('#settings-open').click();
  await page.locator('#settings-dialog').waitFor({state:'visible'});
  await page.waitForFunction(()=>!['…','Не удалось определить'].includes(document.querySelector('#update-current-version').textContent));
  const key=new URLSearchParams(new URL(address).hash.slice(1)).get('key');
  const denied=await page.request.post(new URL('/api/updates',address).href);assert.equal(denied.status(),403);
  const version=await page.request.get(new URL('/api/version',address).href,{headers:{'X-App-Key':key}});assert.equal(version.status(),200);
  assert.equal((await version.json()).version,process.env.TELEGRAMMOST_EXPECTED_VERSION||'dev');
  let result={current_version:'v1.9.0',latest_version:'v1.10.0',status:'available',download_url:'https://github.com/GigAl/Telegrammost/releases/download/v1.10.0/Telegrammost-v1.10.0-windows-x64.zip',release_url:'https://github.com/GigAl/Telegrammost/releases/tag/v1.10.0'};
  let error=false,requests=0;
  await page.route('**/api/updates',async route=>{
    requests++;assert.equal(route.request().method(),'POST');
    assert.equal(route.request().headers()['x-app-key'],key);
    await new Promise(resolve=>setTimeout(resolve,150));
    await route.fulfill({status:error?502:200,contentType:'application/json',body:JSON.stringify(error?{message:'GitHub временно недоступен'}:result)});
  });
  await page.locator('#check-updates').click();
  await page.waitForFunction(()=>document.querySelector('#check-updates').disabled);
  await page.waitForFunction(()=>!document.querySelector('#check-updates').disabled);
  assert.equal(requests,1);await page.locator('#update-download').waitFor({state:'visible'});
  assert.equal(await page.locator('#update-download').getAttribute('href'),result.download_url);
  assert.match(await page.locator('#update-status').textContent(),/v1\.10\.0/);
  await page.locator('#update-download').scrollIntoViewIfNeeded();
  await page.screenshot({path:path.join(output,'updates-settings.png')});
  await page.setViewportSize({width:540,height:720});
  await page.locator('#update-download').scrollIntoViewIfNeeded();
  assert.equal(await page.locator('#settings-dialog').evaluate(el=>el.scrollWidth>el.clientWidth+1),false);
  await page.screenshot({path:path.join(output,'updates-settings-narrow.png')});
  for(const status of ['up_to_date','development','no_release','no_binary']){
    result={current_version:status==='development'?'dev':'v1.10.0',latest_version:'v1.10.0',status};
    await page.locator('#check-updates').click();await page.waitForFunction(()=>!document.querySelector('#check-updates').disabled);
    assert.equal(await page.locator('#update-download').isVisible(),false);
    assert.ok((await page.locator('#update-status').textContent()).length>0);
  }
  error=true;await page.locator('#check-updates').click();await page.waitForFunction(()=>!document.querySelector('#check-updates').disabled);
  assert.equal(await page.locator('#update-status').textContent(),'GitHub временно недоступен');
  assert.deepEqual(errors,[]);
  console.log('PASS: settings version, protected endpoints, release download, status handling, network error and narrow layout. '+output);
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(async()=>{
  if(browser)await browser.close();
  if(child&&!child.killed){const done=new Promise(resolve=>child.once('exit',resolve));child.kill();await done;}
});
