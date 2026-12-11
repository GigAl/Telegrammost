const assert=require('node:assert/strict');
const fs=require('node:fs');const path=require('node:path');const http=require('node:http');const {spawn}=require('node:child_process');
let playwright;try{playwright=require('playwright');}catch{playwright=require(require.resolve('playwright',{paths:[process.env.PLAYWRIGHT_MODULE_DIR||path.join(process.cwd(),'node_modules')]}));}const {chromium}=playwright;
const root=process.cwd(),profile=fs.mkdtempSync(path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'test','emoji-'));
const user={id:'me',username:'tester',first_name:'Тест'},other={id:'alice',username:'alice',first_name:'Анна',last_name:'Иванова'};
const rooms=[{id:'room1',name:'me__alice',display_name:'Анна Иванова',type:'D',team_id:'team1',last_post_at:Date.now(),total_msg_count:0},{id:'room2',name:'general',display_name:'Общий канал',type:'O',team_id:'team1',last_post_at:Date.now()-10000,total_msg_count:0}];
let uploaded=null,sent=null,uploads=0,downloads=0,avatarUploads=0,avatarDenied=false,reactions=[],imageCalls=0,denyEmoji=false; const gif=fs.readFileSync(path.join(root,'..','Telegrammost-build','test','emoji-fixture.gif')); const custom=Array.from({length:201},(_,i)=>({id:'emoji'+i,name:i?'server_'+i:'party_parrot'}));const picture=fs.readFileSync(path.join(root,'internal','assets','web','chat-background.png'));
const fixture=http.createServer(async(req,res)=>{
 const url=new URL(req.url,'http://localhost');const p=url.pathname.replace('/api/v4/','');let data;
 if(p==='emoji'){
 if(denyEmoji){res.writeHead(403,{'Content-Type':'application/json'});res.end(JSON.stringify({message:'Emoji disabled'}));return;}
 const start=Number(url.searchParams.get('page'))*200;data=custom.slice(start,start+200);
 }else if(p==='emoji/emoji0/image'){imageCalls++;res.setHeader('Content-Type','image/gif');res.end(gif);return;}
 else if(p==='reactions'&&req.method==='POST') {const chunks=[];for await(const chunk of req)chunks.push(chunk);reactions=[JSON.parse(Buffer.concat(chunks))];data={status:'OK'};}
 else if(p==='posts/post1/reactions')data=reactions;
 else if(p.startsWith('users/me/posts/post1/reactions/')&&req.method==='DELETE'){reactions=[];data={status:'OK'};}
 else if(p==='users/me/image'&&req.method==='POST'){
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
 else if(p.endsWith('/posts')){const post={id:'post1',channel_id:'room1',user_id:'alice',message:':smile: :thumbsup: :party_parrot: `:smile: :party_parrot:` <script>alert(1)</script>',create_at:Date.now()-1000,update_at:1,file_ids:['image1'],metadata:{files:[{id:'image1',name:'test-image.png',mime_type:'image/png',width:1536,height:1024}],reactions}};data={order:['post1'],posts:{post1:post}};}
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
 await page.goto(await boot());await page.locator('#server').fill('http://127.0.0.1:'+fixture.address().port);await page.locator('[data-mode="token"]').click();await page.locator('#token').fill('fixture-token');await page.locator('#login-submit').click();await page.locator('.channel').filter({hasText:'Анна Иванова'}).first().click();
 await page.waitForFunction(()=>customEmoji.size===201);
 const customImage=page.locator('#post-post1 .markdown img.custom-emoji');await customImage.waitFor();await page.waitForFunction(()=>document.querySelector('.markdown .custom-emoji')?.naturalWidth===2);
 const text=await page.locator('#post-post1 .markdown').textContent();assert.ok(text.includes('😄 👍'));assert.ok(text.includes('<script>alert(1)</script>'));assert.equal(await page.locator('#post-post1 code').textContent(),':smile: :party_parrot:');assert.equal(await page.locator('#post-post1 script').count(),0);assert.equal(imageCalls,1);
 await page.locator('#emoji-open').click();assert.ok(await page.locator('#emoji-grid button').count()<=200);await page.locator('#emoji-search').fill('party_parrot');await page.locator('#emoji-grid button[aria-label="party_parrot"]').click();assert.equal(await page.locator('#message').inputValue(),':party_parrot:');
 await page.locator('#message').fill(':sm');await page.locator('#emoji-suggestions').waitFor({state:'visible'});await page.locator('#message').press('Enter');assert.ok((await page.locator('#message').inputValue()).startsWith(':'));assert.equal(sent,null,'completion must not send');
 await page.locator('#message').fill('');await page.locator('#emoji-open').click();await page.locator('#emoji-search').fill('+1');await page.locator('#emoji-tone').selectOption('4');await page.locator('#emoji-grid button[aria-label="+1_medium_skin_tone"]').click();assert.equal(await page.locator('#message').inputValue(),'👍🏽');
 await page.evaluate(()=>openEmoji(posts.get('post1')));await page.locator('#emoji-search').fill('party_parrot');await page.locator('#emoji-grid button[aria-label="party_parrot"]').click();await page.waitForFunction(()=>posts.get('post1').metadata.reactions.some(r=>r.emoji_name==='party_parrot'));assert.equal(reactions[0].emoji_name,'party_parrot');await page.locator('#post-post1 .reaction img.custom-emoji').waitFor();await page.locator('#post-post1 .reaction').click();await page.waitForFunction(()=>posts.get('post1').metadata.reactions.length===0);
 await page.evaluate(()=>openEmoji(posts.get('post1')));await page.locator('#emoji-search').fill('+1');await page.locator('#emoji-grid button[aria-label="+1_medium_skin_tone"]').click();await page.waitForFunction(()=>posts.get('post1').metadata.reactions.some(r=>r.emoji_name==='+1_medium_skin_tone'));assert.equal(reactions[0].emoji_name,'+1_medium_skin_tone');assert.ok((await page.locator('#post-post1 .reaction').textContent()).includes('👍🏽'));await page.locator('#post-post1 .reaction').click();await page.waitForFunction(()=>posts.get('post1').metadata.reactions.length===0);
 await page.locator('#emoji-open').click();await page.locator('#emoji-search').fill('party_parrot');await page.waitForFunction(()=>document.querySelector('#emoji-grid img')?.naturalWidth===2);await page.screenshot({path:path.join(root,'..','Telegrammost-build','emoji-picker.png')});
 await page.setViewportSize({width:360,height:640});assert.ok(await page.locator('#emoji-dialog').evaluate(el=>el.scrollWidth<=el.clientWidth+1));await page.screenshot({path:path.join(root,'..','Telegrammost-build','emoji-picker-mobile.png')});
 denyEmoji=true;await page.evaluate(async()=>{customEmojiLoadedAt=0;await loadCustomEmoji();});await page.waitForFunction(()=>document.querySelector('#emoji-status').textContent.includes('Emoji disabled'));await page.locator('#emoji-search').fill('rocket');assert.ok(await page.locator('#emoji-grid button').count()>0);
 await page.evaluate(()=>clearCustomEmoji());assert.equal(await page.evaluate(()=>customEmojiImages.size),0);assert.deepEqual(failures,[]);
 console.log('PASS: 201 paginated custom emoji; Unicode aliases; exact code text and HTML escaping; GIF blob images; picker search and insertion; colon completion without sending; toned Unicode; custom reactions add/remove; narrow layout; server denial preserves standard emoji; reset cleanup.');
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(async()=>{if(browser)await browser.close();await stop();fixture.closeAllConnections();fixture.close();});
