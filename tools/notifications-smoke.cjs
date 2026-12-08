const assert=require('node:assert/strict'),fs=require('node:fs'),path=require('node:path'),http=require('node:http'),crypto=require('node:crypto'),{spawn}=require('node:child_process');
let playwright;try{playwright=require('playwright');}catch{playwright=require(require.resolve('playwright',{paths:[process.env.PLAYWRIGHT_MODULE_DIR||path.join(process.cwd(),'node_modules')]}));}
const root=process.cwd(),profile=fs.mkdtempSync(path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'test','notifications-ui-'));
const user={id:'me',username:'tester',first_name:'Тест'},other={id:'alice',username:'alice',first_name:'Анна',last_name:'Иванова'};
const rooms=[{id:'room1',name:'me__alice',type:'D',team_id:'team1',last_post_at:Date.now(),total_msg_count:0},{id:'room2',name:'general',display_name:'Общий канал',type:'O',team_id:'team1',last_post_at:Date.now()-1000,total_msg_count:0},{id:'room3',name:'otherteam',display_name:'Канал другой команды',type:'O',team_id:'team2',last_post_at:Date.now(),total_msg_count:0}];
function makePost(id,room,text,stamp=Date.now()){return {id,channel_id:room,user_id:'alice',message:text,create_at:stamp,update_at:stamp};}
const postMap=new Map([['post1',makePost('post1','room1','Начальная история')],['oldnotice',makePost('oldnotice','room3','Точное сообщение из уведомления',Date.now()-8640000000)]]);
const latest={room1:['post1'],room2:[],room3:[]};let websocket;const sockets=new Set();
function frame(value){const body=Buffer.from(JSON.stringify(value));const header=Buffer.alloc(body.length<126?2:4);header[0]=0x81;if(body.length<126)header[1]=body.length;else {header[1]=126;header.writeUInt16BE(body.length,2);}return Buffer.concat([header,body]);}
function addPost(id,room,text,publish){const p=makePost(id,room,text);postMap.set(id,p);latest[room].unshift(id);const c=rooms.find(c=>c.id===room);c.total_msg_count++;c.last_post_at=p.create_at;if(publish)websocket.write(frame({event:'posted',data:{post:JSON.stringify(p),sender_name:'Анна',channel_display_name:c.display_name||'Личный чат'},broadcast:{channel_id:room}}));}
const fixture=http.createServer(async(req,res)=>{
 const p=new URL(req.url,'http://localhost').pathname.replace('/api/v4/','');let data;
 if(p==='users/me')data=user;
 else if(p==='users/me/teams')data=[{id:'team1',display_name:'Команда 1'},{id:'team2',display_name:'Команда 2'}];
 else if(p.endsWith('/channels/members'))data=rooms.filter(c=>p.includes('/'+c.team_id+'/')).map(c=>({channel_id:c.id,msg_count:0}));
 else if(p.endsWith('/channels'))data=rooms.filter(c=>p.includes('/'+c.team_id+'/'));
 else if(p==='users/ids')data=[user,other];
 else if(p==='users/status/ids')data=[{user_id:'alice',status:'online',last_activity_at:Date.now()}];
 else if(/^channels\/\w+\/posts$/.test(p)){const room=p.split('/')[1],ids=latest[room]||[];data={order:ids,posts:Object.fromEntries(ids.map(id=>[id,postMap.get(id)]))};}
 else if(/^posts\/\w+$/.test(p))data=postMap.get(p.split('/')[1]);
 else if(/^channels\/\w+$/.test(p))data=rooms.find(c=>c.id===p.split('/')[1]);
 else if(p.endsWith('/pinned'))data={order:[],posts:{}};
 else if(p.endsWith('/view'))data={status:'OK'};
 if(data===undefined){res.writeHead(404);res.end('not found');return;}
 res.setHeader('Content-Type','application/json');res.end(JSON.stringify(data));
});
fixture.on('upgrade',(req,socket)=>{const key=req.headers['sec-websocket-key'];if(!key){socket.destroy();return;}socket.write('HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: '+crypto.createHash('sha1').update(key+'258EAFA5-E914-47DA-95CA-C5AB0DC85B11').digest('base64')+'\r\n\r\n');websocket=socket;sockets.add(socket);socket.on('close',()=>sockets.delete(socket));socket.on('error',()=>{});socket.write(frame({event:'hello',data:{server_version:'fixture'}}));});
let child,browser;
async function boot(){child=spawn(process.env.TELEGRAMMOST_TEST_EXE||path.join(root,'..','Telegrammost-build','Telegrammost.exe'),['-no-browser','-data-dir',profile],{windowsHide:true,stdio:['ignore','pipe','pipe']});return new Promise((resolve,reject)=>{let output='';const timer=setTimeout(()=>reject(Error('startup timeout')),10000);child.stdout.on('data',b=>{output+=b;const match=output.match(/http:\/\/127\.0\.0\.1:\d+\/#key=[a-f0-9]+/);if(match){clearTimeout(timer);resolve(match[0]);}});child.on('exit',code=>{clearTimeout(timer);reject(Error('app exited '+code));});});}
(async()=>{
 await new Promise(resolve=>fixture.listen(0,'127.0.0.1',resolve));browser=await playwright.chromium.launch({channel:'msedge',headless:true});const page=await browser.newPage({viewport:{width:1200,height:900}});const errors=[];page.on('pageerror',e=>errors.push(e.message));
 let pending=null,reads=0,acks=0,blurDuringRead=false;
 await page.route('**/api/desktop/notice',async route=>{reads++;if(blurDuringRead){blurDuringRead=false;await page.evaluate(()=>window.testHidden=true);}await route.fulfill({json:pending||{}});});
 await page.route('**/api/desktop/notice-ack',async route=>{const {id}=route.request().postDataJSON();if(id===pending?.id){assert.ok(await page.locator('#post-'+pending.post_id).count()||pending.post_id==='missing','ack before message rendered');pending=null;acks++;}await route.fulfill({json:{ok:true}});});
 await page.goto(await boot());await page.locator('#server').fill('http://127.0.0.1:'+fixture.address().port);await page.locator('[data-mode="token"]').click();await page.locator('#token').fill('fixture-token');await page.locator('#login-submit').click();await page.locator('.channel').first().waitFor();await page.locator('.channel').filter({hasText:'Анна Иванова'}).click();await page.locator('#post-post1').waitFor();
 await page.waitForFunction(()=>document.getElementById('connection').textContent.includes('подключено'));
 await page.evaluate(()=>{window.testHidden=true;Object.defineProperty(document,'hidden',{get:()=>window.testHidden,configurable:true});document.hasFocus=()=>!window.testHidden;});
 addPost('background1','room1','Пришло в открытый чат, пока скрыто',true);await page.locator('#post-background1').waitFor();
 await page.waitForFunction(()=>document.getElementById('channels').textContent.includes('Пришло в открытый чат'));
 await page.evaluate(()=>{window.testHidden=false;return applyLiveEvent({type:'desktop_visibility',data:{visible:false}},streamEpoch);});
 addPost('nativehidden','room1','Невидимый WebView ошибочно считает фокус активным',true);await page.locator('#post-nativehidden').waitFor();
 await page.waitForFunction(()=>channels.find(c=>c.id==='room1')._unread>0);assert.equal(await page.evaluate(()=>nativeAppVisible),false);
 await page.evaluate(()=>window.testHidden=true);
 addPost('background2','room2','Пришло в другой чат, пока скрыто',true);await page.waitForFunction(()=>document.getElementById('channels').textContent.includes('Пришло в другой чат'));
 assert.ok(await page.locator('.channel-row').filter({hasText:'Общий канал'}).locator('.unread-badge').count());
 addPost('missed','room1','Досинхронизировано при возврате',false);await page.evaluate(()=>{window.testHidden=false;resumeChatUpdates();});await page.locator('#post-missed').waitFor();
 await page.locator('#direct-filter').click();await page.locator('[data-chat-view="favorites"]').click();await page.locator('#chat-search').fill('ничего не найдено');
 pending={id:41,channel:'room3',post_id:'oldnotice'};
 await page.evaluate(()=>window.testHidden=true);const beforeReads=reads;await page.evaluate(()=>checkClickedNotification());assert.equal(reads,beforeReads,'hidden UI must not read/consume target');
 blurDuringRead=true;await page.evaluate(()=>{window.testHidden=false;return checkClickedNotification();});assert.equal(acks,0,'lost focus must not consume click');assert.ok(pending);
 await page.evaluate(()=>{window.testHidden=false;resumeChatUpdates();});await page.locator('#post-oldnotice.highlight').waitFor();
 assert.equal(await page.locator('#team-select').inputValue(),'team2');assert.equal(await page.locator('#chat-search').inputValue(),'');assert.equal(await page.locator('[data-chat-view="all"]').getAttribute('aria-pressed'),'true');
 await page.waitForFunction(()=>checkingNotice===false);assert.equal(acks,1);assert.equal(pending,null);
 pending={id:42,channel:'room3',post_id:'missing'};await page.evaluate(()=>checkClickedNotification());assert.equal(acks,2,'deleted/unavailable post should report once and acknowledge');
 assert.deepEqual(errors,[]);await page.screenshot({path:path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'notifications-jump.png')});
 console.log('PASS: real WS/SSE updates hidden chat and list; missed history resyncs on focus; hidden/blurred click retained; exact old message in another team opens and clears hiding filters; ack after render; deleted target handled.');
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(async()=>{if(browser)await browser.close();if(child&&!child.killed)child.kill();for(const s of sockets)s.destroy();fixture.closeAllConnections();fixture.close();});
