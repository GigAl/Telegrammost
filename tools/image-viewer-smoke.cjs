const assert=require('node:assert/strict');
const fs=require('node:fs');const path=require('node:path');const http=require('node:http');const {spawn}=require('node:child_process');
let playwright;try{playwright=require('playwright');}catch{playwright=require(require.resolve('playwright',{paths:[process.env.PLAYWRIGHT_MODULE_DIR||path.join(process.cwd(),'node_modules')]}));}const {chromium}=playwright;
const root=process.cwd(),profile=fs.mkdtempSync(path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'test','image-viewer-'));
const user={id:'me',username:'tester',first_name:'Тест'},other={id:'alice',username:'alice',first_name:'Анна',last_name:'Иванова'};
const rooms=[{id:'room1',name:'me__alice',display_name:'Анна Иванова',type:'D',team_id:'team1',last_post_at:Date.now(),total_msg_count:0},{id:'room2',name:'general',display_name:'Общий канал',type:'O',team_id:'team1',last_post_at:Date.now()-10000,total_msg_count:0}];
let uploaded=null,sent=null,uploads=0;const picture=fs.readFileSync(path.join(root,'internal','assets','web','chat-background.png'));
const fixture=http.createServer(async(req,res)=>{
 const url=new URL(req.url,'http://localhost');const p=url.pathname.replace('/api/v4/','');let data;
 if(p==='files'&&req.method==='POST'){
 const chunks=[];for await(const chunk of req)chunks.push(chunk);uploaded=Buffer.concat(chunks);uploads++;
 data={file_infos:[{id:'image1',name:'clipboard.png',mime_type:'image/png'}]};
 }else if(p==='posts'&&req.method==='POST'){
 const chunks=[];for await(const chunk of req)chunks.push(chunk);const body=JSON.parse(Buffer.concat(chunks));sent=body;
 data={...body,id:'sent1',user_id:'me',create_at:Date.now(),metadata:{files:[{id:'image1',name:'clipboard.png',mime_type:'image/png'}]}};
 }else if(p==='files/image1/info')data={id:'image1',name:'test-image.png',mime_type:'image/png',size:picture.length,width:1536,height:1024};
 else if(p==='files/image1'){res.setHeader('Content-Type','image/png');res.end(picture);return;}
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
 await new Promise(resolve=>fixture.listen(0,'127.0.0.1',resolve));browser=await chromium.launch({channel:'msedge',headless:true});const page=await browser.newPage({viewport:{width:1200,height:900}});page.on('pageerror',e=>failures.push(e.message));
 await page.goto(await boot());await page.locator('#server').fill('http://127.0.0.1:'+fixture.address().port);await page.locator('[data-mode="token"]').click();await page.locator('#token').fill('fixture-token');await page.locator('#login-submit').click();await page.locator('.channel').first().click();
 const preview=page.locator('#post-post1 img.inline-media');await preview.waitFor();await page.waitForFunction(()=>document.querySelector('img.inline-media')?.naturalWidth===1536);
 await preview.click();await page.locator('#image-viewer').waitFor({state:'visible'});await page.waitForFunction(()=>imageView.ready);
 const fit=await page.evaluate(()=>imageView.scale);assert.ok(fit<1&&fit>0);await page.locator('#image-viewer-plus').click();assert.ok(await page.evaluate(()=>imageView.scale)>fit);
 const stage=page.locator('#image-viewer-stage'),rect=await stage.boundingBox();await page.mouse.move(rect.x+rect.width/2,rect.y+rect.height/2);await page.mouse.wheel(0,-700);const zoom=await page.evaluate(()=>imageView.scale);assert.ok(zoom>1);
 await page.mouse.down();await page.mouse.move(rect.x+rect.width/2+100,rect.y+rect.height/2+60,{steps:10});await page.mouse.up();assert.ok(Math.abs(await page.evaluate(()=>imageView.x))>50);assert.ok(Math.abs(await page.evaluate(()=>imageView.y))>30);
 await page.screenshot({path:path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'image-viewer-zoom.png')});
 await page.locator('#image-viewer-fit').click();assert.ok(Math.abs(await page.evaluate(()=>imageView.scale)-fit)<0.001);assert.equal(await page.evaluate(()=>imageView.x),0);
 await page.locator('#image-viewer-actual').click();assert.equal(await page.evaluate(()=>imageView.scale),1);await stage.dblclick();assert.ok(Math.abs(await page.evaluate(()=>imageView.scale)-fit)<0.001);
 await page.keyboard.press('Escape');await page.locator('#image-viewer').waitFor({state:'hidden'});assert.equal(await page.locator('#image-viewer-image').getAttribute('src'),null);
 await preview.focus();await page.keyboard.press('Enter');await page.waitForFunction(()=>imageView.ready);await page.keyboard.press('+');assert.ok(await page.evaluate(()=>imageView.scale)>fit);
 await page.setViewportSize({width:540,height:720});await page.waitForTimeout(100);assert.ok(await page.locator('#image-viewer').evaluate(el=>el.scrollWidth<=el.clientWidth+1));
 await page.screenshot({path:path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'image-viewer-mobile.png')});
 await page.evaluate(()=>clearMediaCache());await page.locator('#image-viewer').waitFor({state:'hidden'});assert.equal(await page.evaluate(()=>mediaCache.size),0);assert.equal(await page.locator('#image-viewer-image').getAttribute('src'),null);
 assert.deepEqual(failures,[]);console.log('PASS: attachment click opens fitted image; toolbar and cursor-centered wheel zoom; drag pan; fit/100%/double-click; Esc and keyboard opening; narrow layout; cache cleanup closes viewer and releases image source.');
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(async()=>{if(browser)await browser.close();await stop();fixture.closeAllConnections();fixture.close();});
