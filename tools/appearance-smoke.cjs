const assert=require('node:assert/strict');
const fs=require('node:fs');const path=require('node:path');const http=require('node:http');const {spawn}=require('node:child_process');
let playwright;try{playwright=require('playwright');}catch{playwright=require(require.resolve('playwright',{paths:[process.env.PLAYWRIGHT_MODULE_DIR||path.join(process.cwd(),'node_modules')]}));}const {chromium}=playwright;
const root=process.cwd(),profile=fs.mkdtempSync(path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'test','appearance-ui-'));
const user={id:'me',username:'tester',first_name:'Тест'},other={id:'alice',username:'alice',first_name:'Анна',last_name:'Иванова'};
const rooms=[{id:'room1',name:'me__alice',display_name:'Анна Иванова',type:'D',team_id:'team1',last_post_at:Date.now(),total_msg_count:0},{id:'room2',name:'general',display_name:'Общий канал',type:'O',team_id:'team1',last_post_at:Date.now()-10000,total_msg_count:0}];
const fixture=http.createServer(async(req,res)=>{
 const url=new URL(req.url,'http://localhost');const p=url.pathname.replace('/api/v4/','');let data;
 if(p==='users/me')data=user;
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
 browser=await chromium.launch({channel:'msedge',headless:true});
 let context=await browser.newContext({viewport:{width:1200,height:900}}),page=await context.newPage();
 page.on('pageerror',e=>failures.push(e.message));await page.goto(await boot());
 await page.locator('#server').fill('http://127.0.0.1:'+fixture.address().port);
 await page.locator('[data-mode="token"]').click();await page.locator('#token').fill('test-fixture-token');await page.locator('#login-submit').click();
 await page.locator('.channel').first().waitFor();
 assert.equal(await page.locator('.channel').first().evaluate(el=>el.getBoundingClientRect().height),56);
 await page.screenshot({path:path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'appearance-default.png')});
 await page.locator('#settings-open').click();await page.locator('#team-select').selectOption('team2');await page.waitForFunction(()=>api('ui-state').then(s=>s.team_id==='team2'));await page.locator('#settings-close').click();
 await page.locator('.channel-row').filter({hasText:'Анна Иванова'}).locator('.favorite-toggle').click();
 await page.waitForFunction(()=>document.querySelector('.favorite-toggle.starred'));
 await page.locator('#direct-filter').click();await page.locator('[data-chat-view="favorites"]').click();await page.locator('.channel').first().click();
 await page.locator('#message-list .message-row').waitFor();
 await page.locator('.message-bubble-group>.reactions').first().waitFor();
 const geometry=await page.locator('.message-bubble-group').first().evaluate(el=>{const b=el.querySelector('.bubble').getBoundingClientRect(),r=el.querySelector('.reactions').getBoundingClientRect();return {overlap:b.bottom-r.top,outside:r.bottom-b.bottom};});
 assert.ok(geometry.overlap>0&&geometry.outside>0,'Reaction must cross bubble boundary');
 await page.locator('#theme').click();await page.locator('#settings-open').click();
 await page.locator('#setting-row-height').fill('68');await page.locator('#setting-row-height').dispatchEvent('input');
 await page.locator('#setting-font-size').fill('18');await page.locator('#setting-font-size').dispatchEvent('input');
 await page.locator('#settings-form button[type="submit"]').click();
 await page.waitForFunction(()=>getComputedStyle(document.documentElement).getPropertyValue('--chat-row-height').trim()==='68px');
 const centered=await page.locator('.icon-button:visible,.rail-button:visible,.send:visible,.favorite-toggle:visible,.format-toolbar button:visible').evaluateAll(elements=>elements.flatMap(el=>{const svg=el.querySelector('svg');if(!svg||el.querySelector('small'))return [];const a=el.getBoundingClientRect(),b=svg.getBoundingClientRect();return Math.abs(a.x+a.width/2-b.x-b.width/2)>1||Math.abs(a.y+a.height/2-b.y-b.height/2)>1?[el.id||el.className]:[];}));
 assert.deepEqual(centered,[],'Icons not centered');
 await page.screenshot({path:path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'appearance-large.png')});
 await page.waitForFunction(()=>api('ui-state').then(s=>s.channel_id==='room1'&&s.filter==='direct'&&s.view==='favorites'));
 await context.close();await stop();
 context=await browser.newContext({viewport:{width:1200,height:900}});page=await context.newPage();page.on('pageerror',e=>failures.push(e.message));
 await page.goto(await boot());await page.locator('#message-list .message-row').waitFor();
 assert.equal(await page.locator('#chat-name').textContent(),'Анна Иванова');assert.equal(await page.locator('#team-select').inputValue(),'team2');
 assert.equal(await page.locator('#direct-filter').getAttribute('class'),'rail-button selected');
 assert.equal(await page.locator('[data-chat-view="favorites"]').getAttribute('aria-pressed'),'true');
 assert.equal(await page.locator('body').evaluate(el=>el.classList.contains('dark')),true);
 assert.equal(await page.locator('html').evaluate(el=>el.style.getPropertyValue('--chat-row-height')),'68px');
 assert.equal(await page.locator('.message-body').first().evaluate(el=>Math.round(parseFloat(getComputedStyle(el).fontSize))),18);
 await page.locator('#settings-open').click();await page.locator('#settings-dialog').waitFor({state:'visible'});assert.equal(await page.locator('#setting-font-size').inputValue(),'18');assert.equal(await page.locator('#setting-row-height').inputValue(),'68');
 await page.screenshot({path:path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'appearance-settings.png')});
 await page.locator('#settings-close').click();await page.setViewportSize({width:540,height:720});await page.screenshot({path:path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'appearance-mobile.png')});
 assert.deepEqual(failures,[],'Frontend errors');
 console.log('PASS: compact rows; size settings; centered SVG icons; fresh-port restart restores account, channel, filters, theme and font. Profile: '+profile);
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(async()=>{if(browser)await browser.close();await stop();fixture.closeAllConnections();fixture.close();});
