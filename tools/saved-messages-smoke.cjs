const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path'),http=require('node:http'),crypto=require('node:crypto');
const {spawn}=require('node:child_process');
let playwright;
try{playwright=require('playwright');}catch{playwright=require(require.resolve('playwright',{paths:[process.env.PLAYWRIGHT_MODULE_DIR||path.join(process.cwd(),'node_modules')]}));}
const root=process.cwd(),output=process.env.TELEGRAMMOST_TEST_WORKSPACE||path.join(root,'..','Telegrammost-build');
fs.mkdirSync(path.join(output,'test'),{recursive:true});
const profile=fs.mkdtempSync(path.join(output,'test','saved-messages-'));
const user={id:'me',username:'tester',first_name:'Тест'},other={id:'alice',username:'alice',first_name:'Анна',last_name:'Иванова'};
const rooms=[{id:'room1',name:'me__alice',type:'D',team_id:'team1',last_post_at:Date.now(),total_msg_count:0},{id:'room2',name:'general',display_name:'Канал другой команды',type:'O',team_id:'team2',last_post_at:Date.now(),total_msg_count:0}];
const makePost=(id,room,text,stamp=Date.now())=>({id,channel_id:room,user_id:'alice',message:text,create_at:stamp,update_at:stamp});
const postMap=new Map([
  ['post1',makePost('post1','room1','Важное сообщение для избранного')],
  ['old1',makePost('old1','room2','Старинное сообщение другой команды',Date.now()-8640000000)],
]);
const flagged=new Set();let failSave=false,flaggedReads=0,emptyCategoryReads=0;const writes=[],sockets=new Set();let websocket;
function frame(value){const body=Buffer.from(JSON.stringify(value)),header=Buffer.alloc(body.length<126?2:4);header[0]=0x81;if(body.length<126)header[1]=body.length;else{header[1]=126;header.writeUInt16BE(body.length,2);}return Buffer.concat([header,body]);}
function publishPreferences(deleted=false){websocket?.write(frame({event:deleted?'preferences_deleted':'preferences_changed',data:{preferences:'[]'},broadcast:{user_id:'me'}}));}
const fixture=http.createServer(async(req,res)=>{
  const url=new URL(req.url,'http://localhost'),p=url.pathname.replace('/api/v4/','');let data;
  if(p==='users/me')data=user;
  else if(p==='users/me/teams')data=[{id:'team1',display_name:'Команда 1'},{id:'team2',display_name:'Команда 2'}];
  else if(p==='users/me/preferences/flagged_post'){
    if(!flagged.size){emptyCategoryReads++;res.writeHead(404,{'Content-Type':'application/json'});res.end(JSON.stringify({id:'api.preference.preferences_category.get.app_error',message:'Невозможно получить настройки пользователя.',status_code:404}));return;}
    data=[...flagged].map(id=>({user_id:'me',category:'flagged_post',name:id,value:'true'}));
  }
  else if(p==='users/me/preferences'||p==='users/me/preferences/delete'){
    let body='';for await(const chunk of req)body+=chunk;
    const prefs=JSON.parse(body);assert.equal(prefs.length,1);const pref=prefs[0];assert.equal(pref.user_id,'me');assert.equal(pref.category,'flagged_post');assert.equal(pref.value,'true');
    assert.equal(req.method,p.endsWith('/delete')?'POST':'PUT');writes.push({method:req.method,...pref});
    if(failSave){res.writeHead(403,{'Content-Type':'application/json'});res.end(JSON.stringify({message:'Нет разрешения'}));return;}
    if(p.endsWith('/delete'))flagged.delete(pref.name);else flagged.add(pref.name);data={status:'OK'};
  }
  else if(p==='users/me/posts/flagged'){
    flaggedReads++;assert.equal(url.searchParams.get('per_page'),'50');
    const page=Number(url.searchParams.get('page')),items=[...flagged].map(id=>postMap.get(id)).filter(Boolean).sort((a,b)=>b.create_at-a.create_at).slice(page*50,(page+1)*50);
    data={order:items.map(p=>p.id),posts:Object.fromEntries(items.map(p=>[p.id,p]))};
  }
  else if(p.endsWith('/channels/members'))data=rooms.filter(c=>p.includes('/'+c.team_id+'/')).map(c=>({channel_id:c.id,msg_count:0}));
  else if(p.endsWith('/channels'))data=rooms.filter(c=>p.includes('/'+c.team_id+'/'));
  else if(p==='users/ids')data=[user,other];
  else if(p==='users/status/ids')data=[{user_id:'alice',status:'online',last_activity_at:Date.now()}];
  else if(/^channels\/\w+\/posts$/.test(p)){const items=p.includes('room1')?[postMap.get('post1')]:[];data={order:items.map(p=>p.id),posts:Object.fromEntries(items.map(p=>[p.id,p]))};}
  else if(/^posts\/\w+$/.test(p))data=postMap.get(p.split('/')[1]);
  else if(/^channels\/\w+$/.test(p))data=rooms.find(c=>c.id===p.split('/')[1]);
  else if(p.endsWith('/pinned'))data={order:[],posts:{}};
  else if(p.endsWith('/view'))data={status:'OK'};
  if(data===undefined){res.writeHead(404);res.end('not found');return;}
  res.setHeader('Content-Type','application/json');res.end(JSON.stringify(data));
});
fixture.on('upgrade',(req,socket)=>{
  const key=req.headers['sec-websocket-key'];if(!key){socket.destroy();return;}
  socket.write('HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: '+crypto.createHash('sha1').update(key+'258EAFA5-E914-47DA-95CA-C5AB0DC85B11').digest('base64')+'\r\n\r\n');
  websocket=socket;sockets.add(socket);socket.on('close',()=>sockets.delete(socket));socket.on('error',()=>{});socket.write(frame({event:'hello',data:{server_version:'fixture'}}));
});
let child,browser;const errors=[];
async function boot(){
  child=spawn(process.env.TELEGRAMMOST_TEST_EXE||path.join(output,'Telegrammost.exe'),['-no-browser','-data-dir',profile],{windowsHide:true,stdio:['ignore','pipe','pipe']});
  return new Promise((resolve,reject)=>{
    let output='';const timer=setTimeout(()=>reject(Error('App startup timed out')),10000);
    child.stdout.on('data',chunk=>{output+=chunk;const match=output.match(/http:\/\/127\.0\.0\.1:\d+\/#key=[a-f0-9]+/);if(match){clearTimeout(timer);resolve(match[0]);}});
    child.on('exit',code=>{clearTimeout(timer);reject(Error('App exited '+code));});
  });
}
async function stop(){if(child&&!child.killed){const done=new Promise(resolve=>child.once('exit',resolve));child.kill();await done;}}
(async()=>{
  await new Promise(resolve=>fixture.listen(0,'127.0.0.1',resolve));browser=await playwright.chromium.launch({channel:'msedge',headless:true});
  let context=await browser.newContext({viewport:{width:1200,height:900}}),page=await context.newPage();page.on('pageerror',e=>errors.push(e.message));
  await page.goto(await boot());await page.locator('#server').fill('http://127.0.0.1:'+fixture.address().port);await page.locator('[data-mode="token"]').click();await page.locator('#token').fill('fixture-token');await page.locator('#login-submit').click();
  await page.locator('#saved-messages-open').waitFor();assert.equal(await page.locator('#channels > :first-child').getAttribute('id'),'saved-messages-open');
  const shortcut=page.locator('#saved-messages-open');
  assert.ok((await shortcut.boundingBox()).height<=36,'saved shortcut is too tall');
  assert.equal(await shortcut.locator('.avatar,.channel-preview').count(),0,'saved shortcut must be a quiet single line');
  await page.screenshot({path:path.join(output,'saved-shortcut-compact.png')});
  await shortcut.click();await page.locator('#saved-messages-status').filter({hasText:'Пока нет'}).waitFor();await page.locator('#saved-messages-close').click();
  await page.locator('.channel').first().click();await page.locator('#post-post1').waitFor();await page.locator('#message').fill('Незавершённый текст');
  async function messageMenu(label){await page.locator('#post-post1').click({button:'right'});await page.locator('#message-context-menu').getByRole('menuitem',{name:label,exact:true}).click();}
  await messageMenu('Сохранить в избранное');await page.waitForFunction(()=>savedMessageIDs.has('post1'));assert.ok(flagged.has('post1'));
  await page.locator('#saved-messages-open').click();await page.locator('.saved-message-card[data-post-id="post1"]').waitFor();assert.equal(await page.locator('#message').inputValue(),'Незавершённый текст');
  failSave=true;await page.locator('.saved-remove').click();await page.locator('#saved-messages-status').filter({hasText:'Не удалось изменить избранное'}).waitFor();assert.ok(flagged.has('post1'));assert.equal(await page.locator('.saved-message-card').count(),1);failSave=false;
  await page.locator('.saved-remove').click();await page.waitForFunction(()=>!savedMessageIDs.has('post1'));assert.equal(flagged.size,0);await page.locator('#saved-messages-status').filter({hasText:'Пока нет'}).waitFor();
  await page.locator('#saved-messages-close').click();await page.locator('#post-post1').waitFor();
  failSave=true;await messageMenu('Сохранить в избранное');await page.locator('#toast').filter({hasText:'Не удалось изменить избранное'}).waitFor();assert.equal(flagged.size,0);assert.equal(await page.evaluate(()=>savedMessageIDs.size),0);failSave=false;
  await messageMenu('Сохранить в избранное');await page.waitForFunction(()=>savedMessageIDs.has('post1'));
  await context.close();await stop();context=await browser.newContext({viewport:{width:1200,height:900}});page=await context.newPage();page.on('pageerror',e=>errors.push(e.message));await page.goto(await boot());
  await page.waitForFunction(()=>savedMessageIDs.has('post1'));await page.locator('#saved-messages-open').click();await page.locator('.saved-message-card[data-post-id="post1"]').waitFor();
  flagged.add('old1');publishPreferences();await page.locator('.saved-message-card[data-post-id="old1"]').waitFor();
  await page.screenshot({path:path.join(output,'saved-messages.png')});
  await page.locator('.saved-message-card[data-post-id="old1"] .saved-message-content').click();await page.locator('#post-old1.highlight').waitFor();assert.equal(await page.locator('#team-select').inputValue(),'team2');
  await page.locator('#direct-filter').click();await page.locator('[data-chat-view="favorites"]').click();await page.locator('#chat-search').fill('несуществующий');assert.equal(await page.locator('#channels > :first-child').getAttribute('id'),'saved-messages-open');
  for(let i=0;i<53;i++){const id='extra'+i;postMap.set(id,makePost(id,'room2','Сохранённая запись '+i,Date.now()+i));flagged.add(id);}
  await page.locator('#saved-messages-open').click();await page.waitForFunction(()=>document.querySelectorAll('.saved-message-card').length===50);await page.locator('#saved-messages-more').click();await page.waitForFunction(()=>document.querySelectorAll('.saved-message-card').length===55);assert.equal(await page.locator('#saved-messages-more').isVisible(),false);
  flagged.delete('old1');publishPreferences(true);await page.waitForFunction(()=>!savedMessageIDs.has('old1'));await page.waitForFunction(()=>document.querySelectorAll('.saved-message-card').length===50);
  assert.ok(flaggedReads>=5);assert.ok(emptyCategoryReads>=2,'real Mattermost empty-category 404 was not tested');assert.deepEqual(errors,[]);assert.ok(writes.some(p=>p.method==='PUT')&&writes.some(p=>p.method==='POST'));
  console.log('PASS: first-row shortcut under all filters; save/unsave via account preferences; draft preserved; failure leaves state intact; server favorites survive process/browser restart; real WS preference changes refresh list; cross-team original jump; paginated 55 posts; external removal syncs.');
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(async()=>{if(browser)await browser.close();await stop();for(const socket of sockets)socket.destroy();fixture.closeAllConnections();fixture.close();});
