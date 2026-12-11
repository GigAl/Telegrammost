const assert=require('node:assert/strict');
const fs=require('node:fs');const path=require('node:path');const http=require('node:http');const {spawn}=require('node:child_process');
let playwright;try{playwright=require('playwright');}catch{playwright=require(require.resolve('playwright',{paths:[process.env.PLAYWRIGHT_MODULE_DIR||path.join(process.cwd(),'node_modules')]}));}const {chromium}=playwright;
const root=process.cwd(),profile=fs.mkdtempSync(path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'test','media-avatar-'));
const user={id:'me',username:'tester',first_name:'Тест'},other={id:'alice',username:'alice',first_name:'Анна',last_name:'Иванова'};
const rooms=[{id:'room1',name:'me__alice',display_name:'Анна Иванова',type:'D',team_id:'team1',last_post_at:Date.now(),total_msg_count:0},{id:'room2',name:'general',display_name:'Общий канал',type:'O',team_id:'team1',last_post_at:Date.now()-10000,total_msg_count:0}];
let uploaded=null,sent=null,uploads=0,downloads=0,avatarUploads=0,avatarDenied=false;const picture=fs.readFileSync(path.join(root,'internal','assets','web','chat-background.png'));
const fixture=http.createServer(async(req,res)=>{
 const url=new URL(req.url,'http://localhost');const p=url.pathname.replace('/api/v4/','');let data;
 if(p==='users/me/image'&&req.method==='POST'){
 const chunks=[];for await(const chunk of req)chunks.push(chunk);const body=Buffer.concat(chunks);
 assert.equal(req.headers.authorization,'Bearer fixture-token');assert.ok(body.includes(picture));
 avatarUploads++;if(avatarDenied){res.writeHead(403,{'Content-Type':'application/json'});res.end(JSON.stringify({message:'Upload disabled by server'}));return;}
 data={status:'OK'};
 }else if(p==='users/me/image'){res.setHeader('Content-Type','image/png');res.end(picture);return;}
 else if(p==='files'&&req.method==='POST'){
 const chunks=[];for await(const chunk of req)chunks.push(chunk);uploaded=Buffer.concat(chunks);uploads++;
 data={file_infos:[{id:'image1',name:'clipboard.png',mime_type:'image/png'}]};
 }else if(p==='posts'&&req.method==='POST'){
 const chunks=[];for await(const chunk of req)chunks.push(chunk);const body=JSON.parse(Buffer.concat(chunks));sent=body;
 data={...body,id:'sent1',user_id:'me',create_at:Date.now(),metadata:{files:[{id:'image1',name:'clipboard.png',mime_type:'image/png'}]}};
 }else if(p==='files/image1/info')data={id:'image1',name:'test-image.png',mime_type:'image/png',size:picture.length,width:1536,height:1024};
 else if(p==='files/image1'){downloads++;res.setHeader('Content-Type','image/png');res.end(picture);return;}
 else if(p==='users/me')data=user;
 else if(p==='users/me/teams')data=[{id:'team1',display_name:'Тестовая команда'},{id:'team2',display_name:'Вторая команда'}];
 else if(p.endsWith('/channels/members'))data=rooms.map(c=>({channel_id:c.id,msg_count:0}));
 else if(p.endsWith('/channels'))data=rooms;
 else if(p==='users/ids')data=[user,other];
 else if(p==='users/status/ids')data=[{user_id:'alice',status:'online',last_activity_at:Date.now()}];
 else if(p.endsWith('/posts')){const post={id:'post1',channel_id:'room1',user_id:'alice',message:'Тестовое сообщение с **форматированием** и ссылкой https://example.org/path',create_at:Date.now()-1000,update_at:1,file_ids:['image1'],metadata:{files:[{id:'image1',name:'test-image.png',mime_type:'image/png',width:1536,height:1024}],reactions:[{emoji_name:'smile',user_id:'alice'}]}};data={order:['post1'],posts:{post1:post}};}
 else if(p.endsWith('/pinned'))data={order:[],posts:{}};
 else if(p.endsWith('/view'))data={status:'OK'};
 else {res.writeHead(404);res.end();return;}
 res.setHeader('Content-Type','application/json');res.end(JSON.stringify(data));
});
let child,browser;const failures=[];
async function boot(){
 child=spawn(process.env.TELEGRAMMOST_TEST_EXE||path.join(root,'..','Telegrammost-build','Telegrammost.exe'),['-no-browser','-data-dir',profile],{windowsHide:true,stdio:['ignore','pipe','pipe']});
 return new Promise((resolve,reject)=>{let output='';const timer=setTimeout(()=>reject(Error('App startup timed out')),10000);child.stdout.on('data',chunk=>{output+=chunk;const m=output.match(/http:\/\/127\.0\.0\.1:\d+\/#key=[a-f0-9]+/);if(m){clearTimeout(timer);resolve(m[0]);}});child.on('exit',code=>{clearTimeout(timer);reject(Error('App exited '+code));});});
}
async function stop(){if(child&&!child.killed){const done=new Promise(resolve=>child.once('exit',resolve));child.kill();await done;}}
(async()=>{
 await new Promise(resolve=>fixture.listen(0,'127.0.0.1',resolve));browser=await chromium.launch({channel:'msedge',headless:true});let page=await browser.newPage({viewport:{width:1200,height:900}});page.on('pageerror',e=>failures.push(e.message));
 async function login(restored=false){await page.goto(await boot());if(!restored){await page.locator('#server').fill('http://127.0.0.1:'+fixture.address().port);await page.locator('[data-mode="token"]').click();await page.locator('#token').fill('fixture-token');await page.locator('#login-submit').click();}await page.locator('#app').waitFor({state:'visible'});await page.locator('.channel').filter({hasText:'Анна Иванова'}).first().click();await page.waitForFunction(()=>document.querySelector('img.inline-media')?.naturalWidth===1536);}
 await login();assert.equal(downloads,1);
 await page.evaluate(()=>{clearMediaCache();renderMessages();});await page.waitForFunction(()=>document.querySelector('img.inline-media')?.naturalWidth===1536);assert.equal(downloads,1,'memory reset must use disk cache');
 await page.locator('#settings-open').click();await page.locator('#setting-avatar-upload').click();await page.waitForFunction(()=>document.querySelector('#setting-avatar-status').textContent.includes('Сначала выберите'));
 await page.locator('#setting-avatar-file').setInputFiles({name:'avatar.png',mimeType:'image/png',buffer:picture});await page.locator('#setting-avatar-upload').click();await page.waitForFunction(()=>document.querySelector('#setting-avatar-status').textContent.includes('сохранена на сервере'));assert.equal(avatarUploads,1);await page.waitForFunction(()=>document.querySelector('#me-avatar img')?.naturalWidth>0);
 avatarDenied=true;await page.locator('#setting-avatar-file').setInputFiles({name:'avatar.png',mimeType:'image/png',buffer:picture});await page.locator('#setting-avatar-upload').click();await page.waitForFunction(()=>document.querySelector('#setting-avatar-status').textContent.includes('Upload disabled by server'));assert.equal(avatarUploads,2);assert.equal(await page.locator('#setting-avatar-upload').isEnabled(),true);
 await page.screenshot({path:path.join(root,'..','Telegrammost-build','media-avatar-settings.png')});
 await page.close();await stop();page=await browser.newPage();page.on('pageerror',e=>failures.push(e.message));await login(true);assert.equal(downloads,1,'process restart must use disk cache');
 assert.ok(fs.readdirSync(path.join(profile,'media-cache')).some(f=>f.endsWith('.media')));assert.deepEqual(failures,[]);
 console.log('PASS: image reused after memory reset and process restart; settings avatar selection, exact multipart bytes, own profile endpoint, UI refresh, server refusal, retry enabled, no browser errors.');
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(async()=>{if(browser)await browser.close();await stop();fixture.closeAllConnections();fixture.close();});
