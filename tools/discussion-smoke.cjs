const assert=require('node:assert/strict');
const fs=require('node:fs'),path=require('node:path'),http=require('node:http');
const {chromium}=require(require.resolve('playwright',{paths:[process.env.PLAYWRIGHT_MODULE_DIR||path.join(process.env.USERPROFILE,'.cache','codex-runtimes','codex-primary-runtime','dependencies','node','node_modules')]}));
const root=path.resolve('internal/assets/web'),output=path.resolve('../Telegrammost-build/discussion-check');
fs.mkdirSync(output,{recursive:true});
const me={id:'me',username:'tester',first_name:'Александр'},anna={id:'anna',username:'anna',first_name:'Анна'},ivan={id:'ivan',username:'ivan',first_name:'Иван'};
const now=Date.now(),makePost=(id,text,rootID='',parent='',user='anna',time=now)=>({id,channel_id:'room',user_id:user,message:text,create_at:time,root_id:rootID,props:parent?{telegrammost_parent_id:parent}:{}});
const rows=new Map([
 ['origin',makePost('origin','Как должен работать быстрый ответ?','','','anna',now-600000)],
 ['first',makePost('first','Стрелочка рядом с сообщением открывает ответ.','origin','origin','me',now-500000)],
 ['second',makePost('second','А через меню «Ответить» — то же самое?','origin','first','ivan',now-400000)],
 ['legacy',makePost('legacy','Ещё панель форматирования уехала влево.','origin','','anna',now-300000)],
]);
let failThread=false,readRequests=0,sent=[],threadRequests=0;const streams=new Set();
const channels=[{id:'room',name:'general',display_name:'Разработка клиента',type:'O',team_id:'team',total_msg_count:4,last_post_at:now},{id:'other',name:'other',display_name:'Другой чат',type:'O',team_id:'team',total_msg_count:0}];
const server=http.createServer(async(req,res)=>{
 try{
  const url=new URL(req.url,'http://localhost');let body='';for await(const chunk of req)body+=chunk;
  if(url.pathname==='/api/events'){
   res.writeHead(200,{'Content-Type':'text/event-stream; charset=utf-8','Cache-Control':'no-cache','X-Content-Type-Options':'nosniff'});res.flushHeaders();res.write(': '+'.'.repeat(2048)+'\n\n');streams.add(res);res.on('close',()=>streams.delete(res));return;
  }
  if(url.pathname.startsWith('/api/')){
   const p=url.pathname.slice(5);let data={};
   if(p==='settings')data={font_size:14,theme:'light'};
   else if(p==='login')data=me;
   else if(p==='logo')data={variant:'default'};
   else if(p==='favorites')data={favorites:[]};
   else if(p==='saved-messages')data=[];
   else if(p==='mm/users/me/teams')data=[{id:'team',display_name:'Тестовая команда'}];
   else if(p==='mm/users/me/teams/team/channels')data=channels;
   else if(p==='mm/users/me/teams/team/channels/members')data=channels.map(c=>({channel_id:c.id,msg_count:0}));
   else if(p==='mm/users/ids')data=[me,anna,ivan];
   else if(p==='mm/users/status/ids')data=[me,anna,ivan].map(u=>({user_id:u.id,status:'online'}));
   else if(p==='mm/emoji')data=[];
   else if(p==='mm/channels/room/posts')data={order:['second'],posts:{second:rows.get('second')}};
   else if(p==='mm/channels/other/posts'||p.endsWith('/pinned'))data={order:[],posts:{}};
   else if(/^mm\/posts\/[a-zA-Z0-9]+\/thread$/.test(p)){
    threadRequests++;if(failThread){res.writeHead(403,{'Content-Type':'application/json'});res.end(JSON.stringify({message:'Нет доступа к обсуждению'}));return;}
    data={order:[...rows.keys()].reverse(),posts:Object.fromEntries(rows)};
   }
   else if(p==='mm/channels/members/me/view'){readRequests++;data={status:'OK'};}
   else if(p==='mm/posts'&&req.method==='POST'){
    const payload=JSON.parse(body);sent.push(payload);const item={...makePost('sent'+sent.length,payload.message,payload.root_id,'','me'),props:payload.props};rows.set(item.id,item);data=item;
   }
   else if(p.startsWith('mm/posts/'))data=rows.get(p.slice(9))||{};
   else if(p.startsWith('mm/users/')&&p.endsWith('/image')){res.writeHead(404);res.end();return;}
   res.setHeader('Content-Type','application/json');res.end(JSON.stringify(data));return;
  }
  const filename=path.resolve(root,'.'+(url.pathname==='/'?'/index.html':decodeURIComponent(url.pathname)));
  if(!filename.startsWith(root+path.sep)){res.writeHead(403);res.end();return;}
  if(!fs.existsSync(filename)){res.writeHead(404);res.end();return;}
  const type={'.html':'text/html','.js':'text/javascript','.css':'text/css','.png':'image/png','.ico':'image/x-icon'}[path.extname(filename)]||'application/octet-stream';
  res.setHeader('Content-Type',type);res.end(fs.readFileSync(filename));
 }catch(error){res.writeHead(500);res.end(String(error));}
});
let browser;const errors=[];
(async()=>{
 await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));browser=await chromium.launch({channel:'msedge',headless:true});
 const page=await browser.newPage({viewport:{width:1700,height:1000}});page.on('pageerror',error=>errors.push(error.message));
 await page.goto('http://127.0.0.1:'+server.address().port);
 await page.locator('#server').fill('http://127.0.0.1:'+server.address().port);await page.locator('[data-mode="token"]').click();await page.locator('#token').fill('local-fixture');await page.locator('#login-submit').click();
 await page.locator('.channel').filter({hasText:'Разработка клиента'}).click();await page.locator('#post-second').waitFor();
 await page.evaluate(()=>stopRealtime());
 await page.locator('#message').fill('Черновик остаётся в поле ввода');
 const readsBefore=readRequests;
 await page.locator('#post-second').click({button:'right'});await page.screenshot({path:path.join(output,'message-menu-icons.png')});await page.getByRole('menuitem',{name:'Дерево обсуждения',exact:true}).click();
 await page.locator('#discussion-status').filter({hasText:'Сообщений: 4'}).waitFor();
 const edge=page.locator('#discussion-resize');
 async function dragEdge(dx,dy){const r=await edge.boundingBox(),x=r.x+r.width/2,y=r.y+r.height/2;await page.mouse.move(x,y);await page.mouse.down();await page.mouse.move(x+dx,y+dy,{steps:8});await page.mouse.up();}
 assert.ok((await page.locator('#discussion-panel').boundingBox()).width<=340,'default tree panel must be compact');
 assert.equal(await page.getByText('От начала темы до каждого ответа',{exact:true}).count(),0);
 assert.equal(await page.locator('.discussion-footer,#discussion-note').count(),0,'removed explanations must not take up space');
 assert.equal(await edge.getAttribute('aria-orientation'),'vertical');
 const initialWidth=(await page.locator('#discussion-panel').boundingBox()).width;
 await dragEdge(-80,0);assert.ok(Math.abs((await page.locator('#discussion-panel').boundingBox()).width-initialWidth-80)<2,'dragging the side edge must change panel width');
 assert.equal(await page.locator('body').evaluate(el=>el.classList.contains('discussion-resizing')),false,'release must restore normal selection');
 await edge.press('ArrowRight');const savedWidth=(await page.locator('#discussion-panel').boundingBox()).width;
 assert.ok(Math.abs(savedWidth-initialWidth-64)<2,'separator must also work from the keyboard');
 assert.ok(Math.abs(await page.evaluate(()=>JSON.parse(localStorage.getItem('telegrammost-discussion-size')).width)-savedWidth)<2);
 assert.equal(threadRequests,1);assert.equal(readRequests,readsBefore,'opening the tree must not mark the channel as read');
 assert.equal(await page.locator('#discussion-list .discussion-node').count(),4,'tree must load replies outside visible channel history');
 assert.equal(await page.locator('#discussion-list [data-post-id="second"]').evaluate(el=>el.style.getPropertyValue('--discussion-depth')),'2');
 assert.equal(await page.locator('#discussion-list [data-post-id="legacy"]').evaluate(el=>el.style.getPropertyValue('--discussion-depth')),'1');
 assert.equal(await page.locator('#discussion-list .selected').getAttribute('data-post-id'),'second');
 assert.equal(await page.locator('#message').inputValue(),'Черновик остаётся в поле ввода');
 assert.equal(await page.locator('#discussion-list .discussion-avatar').count(),4,'each author needs an avatar');
 assert.equal(await page.locator('#discussion-list .discussion-own').count(),1,'only my messages use the own-message shade');
 const colors=()=>page.locator('#discussion-list').evaluate(el=>({own:getComputedStyle(el.querySelector('.discussion-own')).backgroundColor,other:getComputedStyle(el.querySelector('[data-post-id="origin"] .discussion-card')).backgroundColor}));
 let shades=await colors();assert.notEqual(shades.own,shades.other,'own messages need a distinct light-theme shade');
 await page.locator('#discussion-list [data-post-id="first"] .message-body').click();
 await page.locator('#post-first.highlight').waitFor();assert.equal(await page.locator('#discussion-panel').isVisible(),true);
 await page.locator('#discussion-list [data-post-id="second"] .discussion-card').press('Enter');
 await page.locator('#post-second.highlight').waitFor();assert.equal(await page.locator('#discussion-list .selected').getAttribute('data-post-id'),'second');
 const toggle=page.locator('[data-thread-toggle="first"]');await toggle.click();assert.equal(await page.locator('#discussion-list [data-post-id="second"]').count(),0);await page.locator('[data-thread-toggle="first"]').click();
 assert.equal(await page.locator('#discussion-list .selected').getAttribute('data-post-id'),'second','collapse controls must not trigger card navigation');
 await page.locator('#discussion-list [data-post-id="second"]').getByRole('button',{name:'Ответить',exact:true}).click();
 await page.locator('#message').fill('Да, результат должен быть одинаковым.');await page.locator('#send').click();
 await page.locator('#discussion-list [data-post-id="sent1"]').waitFor();assert.equal(sent[0].root_id,'origin');assert.equal(sent[0].props.telegrammost_parent_id,'second');
 await page.locator('#post-sent1 .bubble').screenshot({path:path.join(output,'reply-discussion-icon.png')});
 assert.equal(await page.locator('#discussion-list [data-post-id="sent1"]').evaluate(el=>el.style.getPropertyValue('--discussion-depth')),'3');
 await page.locator('#discussion-close').click();await page.locator('#post-sent1 .discussion-open-button').click();
 assert.ok(Math.abs((await page.locator('#discussion-panel').boundingBox()).width-savedWidth)<2,'reopening must preserve the chosen size');
 await dragEdge(2000,0);assert.ok(Math.abs((await page.locator('#discussion-panel').boundingBox()).width-260)<2,'side edge must stop at a usable minimum');
 await edge.dblclick();assert.ok(Math.abs((await page.locator('#discussion-panel').boundingBox()).width-initialWidth)<2,'double click must reset the side width');
 await page.locator('#discussion-status').filter({hasText:'Сообщений: 5'}).waitFor();assert.equal(await page.locator('#discussion-list [data-post-id="sent1"]').evaluate(el=>el.style.getPropertyValue('--discussion-depth')),'3','saved nesting must survive reopening');
 await page.screenshot({path:path.join(output,'discussion-desktop.png')});
 await page.locator('#discussion-list [data-post-id="first"]').getByRole('button',{name:'К сообщению',exact:true}).click();
 await page.locator('#post-first.highlight').waitFor();
 assert.equal(await page.locator('#discussion-panel').isVisible(),true,'wide-screen navigation must keep the tree open');
 assert.equal(await page.locator('#discussion-list .selected').getAttribute('data-post-id'),'first');

 // The same handlers used by the authenticated live stream update the open tree.
 const live=makePost('live','Новый ответ без перезагрузки.','origin','legacy','ivan',now+1000);rows.set(live.id,live);
 await page.evaluate(p=>applyLiveEvent({type:'posted',data:{post:p}},streamEpoch),live);
 await page.locator('#discussion-list [data-post-id="live"]').waitFor();
 const edited={...live,message:'Сообщение изменено в открытой ветке.'};rows.set(edited.id,edited);
 await page.evaluate(p=>applyLiveEvent({type:'post_edited',data:{post:p}},streamEpoch),edited);
 await page.locator('#discussion-list [data-post-id="live"]').getByText(edited.message,{exact:true}).waitFor();
 rows.set(live.id,{...edited,delete_at:now+2000});await page.evaluate(p=>applyLiveEvent({type:'post_deleted',data:{post:p}},streamEpoch),rows.get(live.id));
 await page.locator('#discussion-list [data-post-id="live"]').getByText('Сообщение удалено',{exact:true}).waitFor();

 failThread=true;await page.locator('#discussion-refresh').click();await page.locator('#discussion-status').filter({hasText:'Нет доступа'}).waitFor();
 assert.ok(await page.locator('#discussion-list .discussion-node').count()>0,'a refresh error must keep the existing tree');
 failThread=false;await page.locator('#discussion-refresh').click();await page.locator('#discussion-status').filter({hasText:'Сообщений:'}).waitFor();
 await page.locator('#discussion-close').click();
 for(const width of [540,900,1200,1700,2400]){
  await page.setViewportSize({width,height:1000});
  const geometry=await page.evaluate(()=>{const a=$('format-toolbar').getBoundingClientRect(),b=$('composer').getBoundingClientRect();return {bar:a.left,input:b.left,width:a.width,inputWidth:b.width,overflow:document.documentElement.scrollWidth>innerWidth};});
  assert.ok(Math.abs(geometry.bar-geometry.input)<1&&Math.abs(geometry.width-geometry.inputWidth)<1,JSON.stringify({width,geometry}));assert.equal(geometry.overflow,false);
 }
 await page.setViewportSize({width:540,height:900});await page.locator('#post-sent1 .discussion-open-button').click();await page.locator('#discussion-status').filter({hasText:'Сообщений:'}).waitFor();
 assert.equal(await edge.getAttribute('aria-orientation'),'horizontal');
 const initialHeight=(await page.locator('#discussion-panel').boundingBox()).height;
 await dragEdge(0,-80);assert.ok(Math.abs((await page.locator('#discussion-panel').boundingBox()).height-initialHeight-80)<2,'top edge must resize the stacked tree');
 await dragEdge(0,-2000);assert.ok((await page.locator('#chat').boundingBox()).height>=239,'resizing must leave room for the chat');
 await edge.dblclick();assert.ok(Math.abs((await page.locator('#discussion-panel').boundingBox()).height-initialHeight)<2,'double click must reset the tree height');
 await page.locator('#discussion-list [data-post-id="origin"] .message-body').click();await page.locator('#post-origin.highlight').waitFor();
 assert.equal(await page.locator('#discussion-panel').isVisible(),true,'narrow-screen card navigation must keep the tree open');
 const split=await page.evaluate(()=>{const a=$('chat').getBoundingClientRect(),b=$('discussion-panel').getBoundingClientRect();return {chatBottom:a.bottom,treeTop:b.top,treeBottom:b.bottom,chatHeight:a.height,treeHeight:b.height,viewport:innerHeight,overflow:document.documentElement.scrollWidth>innerWidth};});
 assert.ok(split.chatBottom<=split.treeTop+1&&split.treeBottom<=split.viewport+1&&split.chatHeight>200&&split.treeHeight>160,JSON.stringify(split));assert.equal(split.overflow,false);
 assert.ok((await page.locator('#discussion-panel').boundingBox()).width<=540);await page.screenshot({path:path.join(output,'discussion-narrow.png')});
 await page.locator('#discussion-list [data-post-id="first"]').getByRole('button',{name:'Ответить',exact:true}).click();assert.equal(await page.locator('#discussion-panel').isVisible(),true);assert.match(await page.locator('#reply-text').textContent(),/Стрелочка/);
 await page.setViewportSize({width:1700,height:1000});await page.locator('#post-sent1 .discussion-open-button').click();await page.locator('#discussion-status').filter({hasText:'Сообщений:'}).waitFor();
 await page.evaluate(()=>applyAppearance({theme:'dark',font_size:20}));
 shades=await colors();assert.notEqual(shades.own,shades.other,'own messages need a distinct dark-theme shade');
 assert.equal(await page.locator('#discussion-list').evaluate(el=>el.scrollWidth>el.clientWidth),false);await page.screenshot({path:path.join(output,'discussion-dark.png')});
 await page.locator('#discussion-close').click();await page.locator('#post-sent1 .discussion-open-button').click();await page.locator('#discussion-close').press('Escape');assert.equal(await page.locator('#discussion-panel').isVisible(),false);
 await page.locator('#post-sent1 .discussion-open-button').click();await page.locator('.channel').filter({hasText:'Другой чат'}).click();assert.equal(await page.locator('#discussion-panel').isVisible(),false);
 await page.locator('.channel').filter({hasText:'Другой чат'}).click({button:'right'});await page.screenshot({path:path.join(output,'chat-menu-icons-dark.png')});await page.locator('#chat-context-menu').press('Escape');
 assert.deepEqual(errors,[],'browser errors');console.log('PASS: compact panel, removed explanations, drag/keyboard resizing in both orientations, size limits/persistence/reset; navigation, avatars, own shades, history, replies, live changes and toolbar alignment');
})().catch(error=>{console.error(error);process.exitCode=1;}).finally(async()=>{if(browser)await browser.close();for(const stream of streams)stream.end();server.closeAllConnections();server.close();});
