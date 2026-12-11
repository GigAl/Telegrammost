const assert=require('node:assert/strict'),fs=require('node:fs'),vm=require('node:vm');
const elements=new Map();
const $=id=>{if(!elements.has(id))elements.set(id,{textContent:'',disabled:false,hidden:true,href:'',removeAttribute(name){this[name]='';}});return elements.get(id);};
let response,error,calls=0,resolvePending;
const ctx=vm.createContext({$,errorText:e=>e.message,api:async(path,options)=>{
  if(path==='version')return {version:'v1.9.0'};
  assert.equal(path,'updates');assert.equal(options.method,'POST');calls++;
  if(response==='pending')return new Promise(resolve=>{resolvePending=resolve;});
  if(error)throw error;return response;
}});
vm.runInContext(fs.readFileSync('internal/assets/web/updates.js','utf8'),ctx);
(async()=>{
  await vm.runInContext('loadUpdateVersion()',ctx);assert.equal($('update-current-version').textContent,'v1.9.0');
  response={current_version:'v1.9.0',latest_version:'v1.10.0',status:'available',download_url:'https://github.com/GigAl/Telegrammost/releases/download/v1.10.0/app.zip',release_url:'https://github.com/GigAl/Telegrammost/releases/tag/v1.10.0'};
  await $('check-updates').onclick();assert.match($('update-status').textContent,/v1\.10\.0/);assert.equal($('update-download').hidden,false);
  response={current_version:'v1.10.0',status:'up_to_date'};
  await $('check-updates').onclick();assert.match($('update-status').textContent,/Обновлений нет/);assert.equal($('update-download').hidden,true);assert.equal($('update-download').href,'');
  response={current_version:'dev',latest_version:'v1.10.0',status:'development'};
  await $('check-updates').onclick();assert.match($('update-status').textContent,/локальная сборка/);assert.equal($('update-current-version').textContent,'Локальная сборка (dev)');
  response={current_version:'v1.0.0',status:'no_release'};
  await $('check-updates').onclick();assert.match($('update-status').textContent,/пока не опубликованы/);
  error=Error('GitHub временно недоступен');await $('check-updates').onclick();assert.equal($('update-status').textContent,error.message);assert.equal($('check-updates').disabled,false);assert.equal($('update-download').hidden,true);error=null;
  response='pending';const pending=$('check-updates').onclick(),before=calls;
  assert.equal($('check-updates').disabled,true);await $('check-updates').onclick();assert.equal(calls,before,'double click must not send another request');
  resolvePending({current_version:'v1.0.0',status:'no_release'});await pending;assert.equal($('check-updates').disabled,false);
  console.log('Update check: available, current, development, empty releases, errors, stale links and duplicate clicks passed');
})().catch(e=>{console.error(e);process.exitCode=1;});
