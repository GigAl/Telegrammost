const assert=require('node:assert/strict');
const fs=require('node:fs');const path=require('node:path');const http=require('node:http');const {spawn}=require('node:child_process');
let playwright;try{playwright=require('playwright');}catch{playwright=require(require.resolve('playwright',{paths:[process.env.PLAYWRIGHT_MODULE_DIR||path.join(process.cwd(),'node_modules')]}));}const {chromium}=playwright;
const root=process.cwd(),profile=fs.mkdtempSync(path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'test','drop-upload-'));
const user={id:'me',username:'tester',first_name:'Тест'},other={id:'alice',username:'alice',first_name:'Анна',last_name:'Иванова'};
const rooms=[{id:'room1',name:'me__alice',display_name:'Анна Иванова',type:'D',team_id:'team1',last_post_at:Date.now(),total_msg_count:0},{id:'room2',name:'general',display_name:'Общий канал',type:'O',team_id:'team1',last_post_at:Date.now()-10000,total_msg_count:0}];
let uploaded=null,sent=null,uploads=0,failUpload=false,serverLimit=250*1024*1024;const picture=fs.readFileSync(path.join(root,'internal','assets','web','logo.png'));
const fixture=http.createServer(async(req,res)=>{
 const url=new URL(req.url,'http://localhost');const p=url.pathname.replace('/api/v4/','');let data;
 if(p==='files'&&req.method==='POST'){
 const chunks=[];for await(const chunk of req)chunks.push(chunk);uploaded=Buffer.concat(chunks);uploads++;
 if(failUpload){res.writeHead(413);res.end('Request Entity Too Large');return;}data={file_infos:[{id:'image'+uploads,name:'attachment',mime_type:'application/octet-stream'}]};
 }else if(p==='posts'&&req.method==='POST'){
 const chunks=[];for await(const chunk of req)chunks.push(chunk);const body=JSON.parse(Buffer.concat(chunks));sent=body;
 data={...body,id:'sent1',user_id:'me',create_at:Date.now(),metadata:{files:[{id:'image1',name:'clipboard.png',mime_type:'image/png'}]}};
 }else if(p==='files/image1/info')data={id:'image1',name:'clipboard.png',mime_type:'image/png',size:picture.length};
 else if(p==='files/image1'){res.setHeader('Content-Type','image/png');res.end(picture);return;}
 else if(p==='config/client')data={MaxFileSize:String(serverLimit),EnableFileAttachments:'true'};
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
 await new Promise(resolve=>fixture.listen(0,'127.0.0.1',resolve));browser=await chromium.launch({channel:'msedge',headless:true});const page=await browser.newPage({viewport:{width:1200,height:900}});page.on('pageerror',e=>failures.push(e.message));
 await page.goto(await boot());await page.locator('#server').fill('http://127.0.0.1:'+fixture.address().port);await page.locator('[data-mode="token"]').click();await page.locator('#token').fill('fixture-token');await page.locator('#login-submit').click();await page.locator('.channel').first().click();await page.locator('#post-post1').waitFor();await page.locator('#message').fill('Текст с картинкой и видео');

 // Chromium's native drag input reads real disk paths (not a synthetic JS File).
 const diskPNG=path.join(profile,'explorer-image.png'),diskVideo=path.join(profile,'explorer-video.mp4');
 fs.writeFileSync(diskPNG,picture);fs.writeFileSync(diskVideo,Buffer.from('native-video-fixture'));
 const cdp=await page.context().newCDPSession(page),dropBox=await page.locator('#message').boundingBox();
 const nativeData={items:[],files:[diskPNG,diskVideo],dragOperationsMask:1};
 for(const type of ['dragEnter','dragOver','drop'])await cdp.send('Input.dispatchDragEvent',{type,x:dropBox.x+dropBox.width/2,y:dropBox.y+dropBox.height/2,data:nativeData});
 await page.waitForFunction(()=>files.length===2);assert.equal(await page.locator('.attachment-chip').count(),2);assert.ok(await page.locator('#attachments').textContent().then(t=>t.includes('explorer-video.mp4')));assert.equal(uploads,0);
 await page.evaluate(()=>{files=[];renderFiles();});
 // A target-phase handler that consumes drop must not swallow our capture handler.
 await page.evaluate(()=>document.getElementById('message').addEventListener('drop',e=>e.stopImmediatePropagation()));
 const transfer=await page.evaluateHandle(()=>{const data=new DataTransfer();data.items.add(new File([new Uint8Array([137,80,78,71])],'drop-picture.png',{type:'image/png'}));data.items.add(new File(['video-content'],'drop-video.mp4',{type:'video/mp4'}));return data;});
 await page.locator('#messages').dispatchEvent('dragenter',{dataTransfer:transfer});await page.locator('#file-drop-overlay').waitFor({state:'visible'});await page.screenshot({path:path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'drop-attachments.png')});
 await page.locator('#messages').dispatchEvent('dragover',{dataTransfer:transfer});await page.locator('#message').dispatchEvent('drop',{dataTransfer:transfer});await page.locator('#file-drop-overlay').waitFor({state:'hidden'});
 assert.equal(await page.locator('.attachment-chip').count(),2);assert.equal(await page.locator('#message').inputValue(),'Текст с картинкой и видео');assert.equal(uploads,0,'drop must not auto-upload or send');
 await page.locator('#send').click();await page.waitForFunction(()=>!busy&&files.length===0);assert.equal(uploads,2,'files must upload separately');assert.deepEqual(sent.file_ids,['image1','image2']);assert.equal(sent.message,'Текст с картинкой и видео');
 await page.locator('.sidebar').dispatchEvent('drop',{dataTransfer:transfer});assert.equal(await page.locator('.attachment-chip').count(),0,'drop outside the chat attached files');
 serverLimit=100*1024*1024;await page.evaluate(async()=>{resetUploadLimits();await loadUploadLimits();});

 // DataTransfer may clone File properties; exercise the same queue with a size-only fixture, without allocating 200 MiB in the browser.
 await page.evaluate(()=>queueAttachments([{name:'movie-200.mp4',size:200*1024*1024}]));await page.locator('#toast').filter({hasText:'Лимит сервера Mattermost: 100 МиБ'}).waitFor();assert.equal(await page.locator('.attachment-chip').count(),0);assert.equal(uploads,2);
 serverLimit=250*1024*1024;await page.evaluate(async()=>{resetUploadLimits();await loadUploadLimits();});await page.locator('#messages').dispatchEvent('drop',{dataTransfer:transfer});await page.locator('#message').fill('Не потерять при ошибке');failUpload=true;
 await page.locator('#send').click();await page.waitForFunction(()=>!busy);await page.locator('#toast').filter({hasText:'HTTP 413'}).waitFor();assert.equal(await page.locator('.attachment-chip').count(),2);assert.equal(await page.locator('#message').inputValue(),'Не потерять при ошибке');
 assert.deepEqual(failures,[]);console.log('PASS: native Chromium drag input from real disk paths; capture before consuming editor handlers; image/video drag/drop shows overlay, queues without auto-send and preserves text; separate multipart uploads and post file_ids; outside drop prevented; server limit explained; HTTP 413 explains server/proxy and preserves draft.');
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(async()=>{if(browser)await browser.close();await stop();fixture.closeAllConnections();fixture.close();});
