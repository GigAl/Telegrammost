const assert=require('node:assert/strict');
const fs=require('node:fs');const path=require('node:path');const http=require('node:http');const {spawn}=require('node:child_process');
let playwright;try{playwright=require('playwright');}catch{playwright=require(require.resolve('playwright',{paths:[process.env.PLAYWRIGHT_MODULE_DIR||path.join(process.cwd(),'node_modules')]}));}const {chromium}=playwright;
const root=process.cwd(),profile=fs.mkdtempSync(path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'test','appearance-ui-'));
const user={id:'me',username:'tester',first_name:'Тест'},other={id:'alice',username:'alice',first_name:'Анна',last_name:'Иванова'};
const rooms=[{id:'room1',name:'me__alice',display_name:'Анна Иванова',type:'D',team_id:'team1',last_post_at:Date.now(),total_msg_count:0},{id:'room2',name:'general',display_name:'Общий канал',type:'O',team_id:'team1',last_post_at:Date.now()-10000,total_msg_count:0}];
let uploaded=null,sent=null,uploads=0;const picture=fs.readFileSync(path.join(root,'internal','assets','web','logo.png'));
const fixture=http.createServer(async(req,res)=>{
 const url=new URL(req.url,'http://localhost');const p=url.pathname.replace('/api/v4/','');let data;
 if(p==='files'&&req.method==='POST'){
 const chunks=[];for await(const chunk of req)chunks.push(chunk);uploaded=Buffer.concat(chunks);uploads++;
 data={file_infos:[{id:'image1',name:'clipboard.png',mime_type:'image/png'}]};
 }else if(p==='posts'&&req.method==='POST'){
 const chunks=[];for await(const chunk of req)chunks.push(chunk);const body=JSON.parse(Buffer.concat(chunks));sent=body;
 data={...body,id:'sent1',user_id:'me',create_at:Date.now(),metadata:{files:[{id:'image1',name:'clipboard.png',mime_type:'image/png'}]}};
 }else if(p==='files/image1/info')data={id:'image1',name:'clipboard.png',mime_type:'image/png',size:picture.length};
 else if(p==='files/image1'){res.setHeader('Content-Type','image/png');res.end(picture);return;}
 else if(p==='users/me')data=user;
 else if(p==='users/me/teams')data=[{id:'team1',display_name:'Тестовая команда'},{id:'team2',display_name:'Вторая команда'}];
 else if(p.endsWith('/channels/members'))data=rooms.map(c=>({channel_id:c.id,msg_count:0}));
 else if(p.endsWith('/channels'))data=rooms;
 else if(p==='users/ids')data=[user,other];
 else if(p==='users/status/ids')data=[{user_id:'alice',status:'online',last_activity_at:Date.now()}];
 else if(p.endsWith('/posts')){const post={id:'post1',channel_id:'room1',user_id:'alice',message:'Тестовое сообщение с **форматированием** и ссылкой https://example.org/path',create_at:Date.now()-1000,update_at:1,metadata:{reactions:[{emoji_name:'smile',user_id:'alice'}]}};data={order:['post1'],posts:{post1:post}};}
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
 await new Promise(resolve=>fixture.listen(0,'127.0.0.1',resolve));
 browser=await chromium.launch({channel:'msedge',headless:true});const page=await browser.newPage({viewport:{width:1200,height:900}});page.on('pageerror',e=>failures.push(e.message));
 await page.goto(await boot());await page.locator('#server').fill('http://127.0.0.1:'+fixture.address().port);await page.locator('[data-mode="token"]').click();await page.locator('#token').fill('fixture-token');await page.locator('#login-submit').click();await page.locator('.channel').first().waitFor();await page.locator('.channel').first().click();await page.locator('#post-post1').waitFor();
 await page.locator('#message').fill('Текст перед вставкой');
 const paste=await page.evaluate(base64=>{
  const bytes=Uint8Array.from(atob(base64),c=>c.charCodeAt(0)),data=new DataTransfer();data.items.add(new File([bytes],'image.png',{type:'image/png'}));
  const event=new ClipboardEvent('paste',{clipboardData:data,bubbles:true,cancelable:true});document.getElementById('message').dispatchEvent(event);
  return {prevented:event.defaultPrevented,count:files.length,size:files[0]?.size,name:files[0]?.name,text:document.getElementById('message').value};
 },picture.toString('base64'));
 assert.equal(paste.prevented,true);assert.equal(paste.count,1);assert.equal(paste.size,picture.length);assert.ok(paste.name.endsWith('.png'));assert.equal(paste.text,'Текст перед вставкой');assert.equal(uploads,0,'paste must not upload/send automatically');
 await page.locator('.attachment-chip').waitFor();await page.locator('#send').click();await page.locator('#post-sent1').waitFor();
 assert.equal(uploads,1);assert.ok(uploaded.includes(picture),'clipboard image bytes changed');assert.equal(sent.message,'Текст перед вставкой');assert.deepEqual(sent.file_ids,['image1']);assert.equal(await page.locator('.attachment-chip').count(),0);
 const textEvent=await page.evaluate(()=>{const data=new DataTransfer();data.setData('text/plain','Обычная вставка');const e=new ClipboardEvent('paste',{clipboardData:data,bubbles:true,cancelable:true});document.getElementById('message').dispatchEvent(e);return e.defaultPrevented;});assert.equal(textEvent,false);
 assert.deepEqual(failures,[]);await page.screenshot({path:path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'clipboard-sent.png')});console.log('PASS: image paste queues one attachment and preserves text; no automatic upload; multipart bytes and post file_ids match; text paste remains native. No system clipboard content was accessed.');
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(async()=>{if(browser)await browser.close();await stop();fixture.closeAllConnections();fixture.close();});
