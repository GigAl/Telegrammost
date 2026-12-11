const assert=require('node:assert/strict');
const fs=require('node:fs');const path=require('node:path');const http=require('node:http');const {spawn}=require('node:child_process');
let playwright;try{playwright=require('playwright');}catch{playwright=require(require.resolve('playwright',{paths:[process.env.PLAYWRIGHT_MODULE_DIR||path.join(process.cwd(),'node_modules')]}));}const {chromium}=playwright;
const root=process.cwd(),profile=fs.mkdtempSync(path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'test','reply-navigation-'));
const user={id:'me',username:'tester',first_name:'Тест'},other={id:'alice',username:'alice',first_name:'Анна',last_name:'Иванова'};
const rooms=[{id:'room1',name:'me__alice',display_name:'Анна Иванова',type:'D',team_id:'team1',last_post_at:Date.now(),total_msg_count:0},{id:'room2',name:'general',display_name:'Общий канал',type:'O',team_id:'team1',last_post_at:Date.now()-10000,total_msg_count:0}];
let uploaded=null,sent=null,uploads=0;const picture=fs.readFileSync(path.join(root,'internal','assets','web','chat-background.png'));

const pending=new Map(),released=new Set();
const timeline=Array.from({length:60},(_,i)=>({id:'p'+i,channel_id:'room1',user_id:'alice',message:'Сообщение '+i+'\nТекст сообщения для проверки прокрутки.',create_at:Date.now()-60000+i*1000}));
for(const [i,id]of [[5,'above'],[10,'after'],[30,'below'],[54,'edge']]){timeline[i].file_ids=[id];timeline[i].metadata={files:[{id,name:id+'.png',mime_type:'image/png'}]};}
timeline[59].root_id='p20';timeline[59].message='Ответ к родителю в середине истории';
timeline[58].root_id='p56';timeline[58].message='Ответ к родителю у нижнего края';
timeline[57].root_id='oldroot';timeline[57].message='Ответ к старому родителю вне загруженной страницы';
function release(id){released.add(id);const res=pending.get(id);if(res){res.setHeader('Content-Type','image/png');res.end(picture);pending.delete(id);}}

const fixture=http.createServer(async(req,res)=>{
 const url=new URL(req.url,'http://localhost');const p=url.pathname.replace('/api/v4/','');let data;
 if(p==='posts'&&req.method==='POST'){
 const chunks=[];for await(const chunk of req)chunks.push(chunk);const body=JSON.parse(Buffer.concat(chunks));
 data={...body,id:'sent'+timeline.length,user_id:'me',create_at:Date.now()};timeline.push(data);
 }else if(/^files\/(above|below|after|edge)$/.test(p)){const id=p.split('/')[1];if(released.has(id)){res.setHeader('Content-Type','image/png');res.end(picture);}else pending.set(id,res);return;}
 else if(p==='users/me')data=user;
 else if(p==='users/me/teams')data=[{id:'team1',display_name:'Тестовая команда'},{id:'team2',display_name:'Вторая команда'}];
 else if(p.endsWith('/channels/members'))data=rooms.map(c=>({channel_id:c.id,msg_count:0}));
 else if(p.endsWith('/channels'))data=rooms;
 else if(p==='users/ids')data=[user,other];
 else if(p==='users/status/ids')data=[{user_id:'alice',status:'online',last_activity_at:Date.now()}];
 else if(p.endsWith('/posts'))data={order:timeline.map(p=>p.id).reverse(),posts:Object.fromEntries(timeline.map(p=>[p.id,p]))};
 else if(p==='posts/oldroot')data={id:'oldroot',channel_id:'room1',user_id:'alice',message:'Родитель за пределами последней страницы',create_at:Date.now()-86400000};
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
 await page.goto(await boot());await page.locator('#server').fill('http://127.0.0.1:'+fixture.address().port);await page.locator('[data-mode="token"]').click();await page.locator('#token').fill('fixture-token');await page.locator('#login-submit').click();await page.locator('.channel').first().click();await page.locator('#post-p59').waitFor();
 await page.waitForFunction(()=>{const b=document.getElementById('messages');return b.scrollHeight-b.scrollTop-b.clientHeight<5;});
 const centered=()=>page.evaluate(()=>{const b=document.getElementById('messages').getBoundingClientRect(),r=document.getElementById('post-p20').getBoundingClientRect();return (r.top+r.bottom-b.top-b.bottom)/2;});
 await page.locator('#post-p59 .reply-context').click();await page.waitForFunction(()=>postScrollAnchor?.id==='p20');assert.ok(Math.abs(await centered())<3);
 const top=await page.locator('#messages').evaluate(el=>el.scrollTop);release('above');await page.evaluate(()=>document.querySelectorAll('img.inline-media').forEach(img=>img.loading='eager'));await page.waitForFunction(()=>document.querySelector('#post-p5 img')?.naturalWidth>0);await page.waitForTimeout(100);
 assert.ok(await page.locator('#messages').evaluate(el=>el.scrollTop)>top+50,'image above did not change layout');assert.ok(Math.abs(await centered())<3,'parent moved away when image above loaded');
 release('below');await page.waitForFunction(()=>document.querySelector('#post-p30 img')?.naturalWidth>0);await page.waitForTimeout(100);assert.ok(Math.abs(await centered())<3,'image below stole parent scroll');
 await page.evaluate(()=>renderLiveMessages(false,0));await page.waitForTimeout(100);assert.ok(Math.abs(await centered())<3,'live re-render lost parent anchor');
 await page.screenshot({path:path.join(process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build'),'reply-parent-stable.png')});
 await page.locator('#message').fill('Отправка после перехода к старому сообщению');await page.locator('#send').click();
 await page.locator('#post-sent60').waitFor();await page.waitForFunction(()=>postScrollAnchor===null&&mediaFollowBottom);
 await page.waitForFunction(()=>{const b=document.getElementById('messages');return b.scrollHeight-b.scrollTop-b.clientHeight<5;});
 release('after');await page.evaluate(()=>document.querySelectorAll('img.inline-media').forEach(img=>img.loading='eager'));await page.waitForFunction(()=>document.querySelector('#post-p10 img')?.naturalWidth>0);await page.waitForTimeout(100);
 assert.ok(await page.locator('#messages').evaluate(b=>b.scrollHeight-b.scrollTop-b.clientHeight<5),'delayed image moved chat away from bottom after sending');
 await page.evaluate(()=>focusPostMessage('p20'));
 const box=await page.locator('#messages').boundingBox();await page.mouse.move(box.x+box.width/2,box.y+box.height/2);await page.mouse.wheel(0,350);await page.waitForFunction(()=>postScrollAnchor===null);assert.equal(await page.evaluate(()=>mediaFollowBottom),false);
 await page.locator('#message').fill('Отправка из прокрученной истории');await page.locator('#message').press('Enter');await page.locator('#post-sent61').waitFor();
 await page.waitForFunction(()=>{const b=document.getElementById('messages');return mediaFollowBottom&&b.scrollHeight-b.scrollTop-b.clientHeight<5;});
 await page.locator('#post-p58 .reply-context').click();await page.waitForFunction(()=>postScrollAnchor?.id==='p56');release('edge');await page.waitForFunction(()=>document.querySelector('#post-p54 img')?.naturalWidth>0);await page.waitForTimeout(100);assert.equal(await page.locator('#post-p56.highlight').count(),1);assert.ok(await page.locator('#post-p56').evaluate(el=>{const r=el.getBoundingClientRect(),b=document.getElementById('messages').getBoundingClientRect();return r.top>=b.top-1&&r.bottom<=b.bottom+1;}),'near-bottom parent not visible');
 await page.locator('#post-p57 .reply-context').click();await page.waitForFunction(()=>postScrollAnchor?.id==='oldroot');await page.locator('#post-oldroot.highlight').waitFor();assert.ok(await page.locator('#post-oldroot').evaluate(el=>{const r=el.getBoundingClientRect(),b=document.getElementById('messages').getBoundingClientRect();return r.bottom>b.top&&r.top<b.bottom;}));
 await page.locator('.channel-row[data-channel-id="room2"] .channel').click();await page.waitForFunction(()=>current?.id==='room2');assert.equal(await page.evaluate(()=>postScrollAnchor),null);await page.waitForFunction(()=>{const b=document.getElementById('messages');return b.scrollHeight-b.scrollTop-b.clientHeight<5;});
 assert.deepEqual(failures,[]);console.log('PASS: reply navigates to exact parent; delayed images above/below do not move target; live re-render stays anchored; wheel releases anchor; near-bottom parent and fetched older parent work; normal bottom-open restored after channel change.');
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(async()=>{for(const id of pending.keys())release(id);if(browser)await browser.close();await stop();fixture.closeAllConnections();fixture.close();});
