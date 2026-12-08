const assert=require('node:assert/strict');
const fs=require('node:fs');const path=require('node:path');const http=require('node:http');const {spawn}=require('node:child_process');
let playwright;try{playwright=require('playwright');}catch{playwright=require(require.resolve('playwright',{paths:[process.env.PLAYWRIGHT_MODULE_DIR||path.join(process.cwd(),'node_modules')]}));}const {chromium}=playwright;
const root=process.cwd(),profile=fs.mkdtempSync(path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'test','appearance-ui-'));
const user={id:'me',username:'tester',first_name:'Тест'},other={id:'alice',username:'alice',first_name:'Анна',last_name:'Иванова'};
const rooms=[{id:'room1',name:'me__alice',display_name:'Анна Иванова',type:'D',team_id:'team1',last_post_at:Date.now(),total_msg_count:0},{id:'room2',name:'general',display_name:'Общий канал',type:'O',team_id:'team1',last_post_at:Date.now()-10000,total_msg_count:0}];
rooms[0].total_msg_count=2;rooms[1].total_msg_count=3;let deletes=0;let reactions=[{emoji_name:'smile',user_id:'alice'},{emoji_name:'smile',user_id:'me'}];
const fixture=http.createServer(async(req,res)=>{
 const url=new URL(req.url,'http://localhost');const p=url.pathname.replace('/api/v4/','');let data;
 if(p==='channels/room2'&&req.method==='GET')data=rooms.find(c=>c.id==='room2');
 else if(p==='channels/room2/members/me'&&req.method==='DELETE'){deletes++;rooms.splice(rooms.findIndex(c=>c.id==='room2'),1);data={status:'OK'};}
 else if(p==='posts/post1/reactions')data=reactions;
 else if(p==='users/me/posts/post1/reactions/smile'&&req.method==='DELETE'){reactions=reactions.filter(r=>r.user_id!=='me');data={status:'OK'};}
 else if(p==='users/me')data=user;
 else if(p==='users/me/teams')data=[{id:'team1',display_name:'Тестовая команда'},{id:'team2',display_name:'Вторая команда'}];
 else if(p.endsWith('/channels/members'))data=rooms.map(c=>({channel_id:c.id,msg_count:0}));
 else if(p.endsWith('/channels'))data=rooms;
 else if(p==='users/ids')data=[user,other];
 else if(p==='users/status/ids')data=[{user_id:'alice',status:'online',last_activity_at:Date.now()}];
 else if(p.endsWith('/posts')){const post={id:'post1',channel_id:'room1',user_id:'alice',message:'Тестовое сообщение с **форматированием** и ссылкой https://example.org/path',create_at:Date.now()-1000,update_at:1,metadata:{reactions}};data={order:['post1'],posts:{post1:post}};}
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
 await new Promise(resolve=>fixture.listen(0,'127.0.0.1',resolve));browser=await chromium.launch({channel:'msedge',headless:true});let context=await browser.newContext({viewport:{width:1200,height:900}}),page=await context.newPage();page.on('pageerror',e=>failures.push(e.message));
 await page.goto(await boot());await page.locator('#server').fill('http://127.0.0.1:'+fixture.address().port);await page.locator('[data-mode="token"]').click();await page.locator('#token').fill('fixture-token');await page.locator('#login-submit').click();await page.locator('.channel').first().waitFor();
 const row=id=>page.locator('.channel-row[data-channel-id="'+id+'"]');
 async function menu(id,label){await row(id).locator('.channel').click({button:'right'});await page.locator('#chat-context-menu').getByRole('menuitem',{name:label,exact:true}).click();}
 await menu('room2','Отключить уведомления');await row('room2').locator('.unread-badge.muted').waitFor();assert.equal(await row('room1').locator('.unread-badge.muted').count(),0);
 const mutedColor=await row('room2').locator('.unread-badge').evaluate(el=>getComputedStyle(el).backgroundColor),blueColor=await row('room1').locator('.unread-badge').evaluate(el=>getComputedStyle(el).backgroundColor);assert.notEqual(mutedColor,blueColor);
 await menu('room2','Закрепить в списке');await page.waitForFunction(()=>document.querySelector('.channel-row').dataset.channelId==='room2');await row('room2').locator('.channel-pin').waitFor();
 await menu('room2','В избранное');await row('room2').locator('.favorite-toggle.starred').waitFor();
 await row('room2').locator('.channel').click({button:'right'});await page.screenshot({path:path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'chat-context-menu.png')});await page.keyboard.press('Escape');
 await context.close();await stop();context=await browser.newContext({viewport:{width:1200,height:900}});page=await context.newPage();page.on('pageerror',e=>failures.push(e.message));await page.goto(await boot());await row('room2').locator('.channel-pin').waitFor();await row('room2').locator('.unread-badge.muted').waitFor();assert.equal(await page.locator('.channel-row').first().getAttribute('data-channel-id'),'room2');await row('room2').locator('.favorite-toggle.starred').waitFor();
 await menu('room2','Покинуть канал');await page.locator('#remove-chat-cancel').click();assert.equal(deletes,0);await menu('room2','Покинуть канал');await page.locator('#remove-chat-confirm').click();await row('room2').waitFor({state:'detached'});assert.equal(deletes,1);
 await row('room1').locator('.channel').click();await page.locator('#post-post1').waitFor();await page.locator('#message').fill('Сохранить этот черновик');await page.locator('#file-input').setInputFiles(path.join(root,'internal','assets','web','logo.png'));await page.locator('.attachment-chip').waitFor();
 await menu('room1','Убрать из списка');await page.locator('#remove-chat-confirm').click();await row('room1').waitFor({state:'detached'});assert.equal(deletes,1,'DM hiding must not remove membership');
 await page.locator('#chat-search').fill('Анна');await row('room1').locator('.channel').click();await page.locator('#post-post1').waitFor();assert.equal(await page.locator('#message').inputValue(),'Сохранить этот черновик');await page.locator('.attachment-chip').waitFor();
 const reaction=page.locator('#post-post1 .reaction').first();assert.equal(await reaction.getAttribute('title'),null);await reaction.hover();await page.waitForTimeout(200);await page.mouse.move(0,0);await page.waitForTimeout(1000);assert.equal(await page.locator('#reaction-people-tooltip').isVisible(),false,'cancelled hover still showed tooltip');await reaction.hover();await page.waitForTimeout(650);assert.equal(await page.locator('#reaction-people-tooltip').isVisible(),false,'tooltip appeared before one second');await page.locator('#reaction-people-tooltip').waitFor({state:'visible',timeout:2000});await page.waitForFunction(()=>document.getElementById('reaction-people-tooltip').textContent.includes('Анна Иванова'));const names=await page.locator('#reaction-people-tooltip').textContent();assert.ok(names.includes('Тест (вы)'));await page.screenshot({path:path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'reaction-people-tooltip.png')});
 await page.mouse.move(0,0);await page.locator('#reaction-people-tooltip').waitFor({state:'hidden'});await reaction.click();await page.waitForFunction(()=>document.querySelector('#post-post1 .reaction').textContent.includes('1')&&!document.querySelector('#post-post1 .reaction').classList.contains('mine'));
 assert.deepEqual(failures,[]);console.log('PASS: muted gray vs normal blue; channel context menu; pinned order/favorite/mute persist after restart; confirmed own membership leave; DM hide/search reopen preserves text+file draft; reaction tooltip delayed one second lists users; click reaction still toggles.');
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(async()=>{if(browser)await browser.close();await stop();fixture.closeAllConnections();fixture.close();});
