'use strict';

let discussion=null;
function discussionParentID(p){
  const id=p.props?.telegrammost_parent_id;
  return typeof id==='string'&&/^[a-zA-Z0-9]{1,128}$/.test(id)?id:(p.root_id||'');
}
function discussionReplyProps(p){return p?{telegrammost_parent_id:p.id}:{};}

// Old Mattermost replies only name the root. Never infer a parent from text or time.
function buildDiscussionTree(values,rootID,channelID){
  const nodes=new Map();
  for(const p of values){
    if(!p?.id||p.channel_id!==channelID||p.id!==rootID&&p.root_id!==rootID)continue;
    nodes.set(p.id,{id:p.id,post:p,parentID:'',children:[],uncertain:false});
  }
  if(!nodes.has(rootID))nodes.set(rootID,{id:rootID,post:null,parentID:'',children:[],uncertain:false});
  for(const node of nodes.values()){
    if(node.id===rootID)continue;
    const parentID=discussionParentID(node.post);
    node.parentID=parentID&&parentID!==node.id&&nodes.has(parentID)?parentID:rootID;
    node.uncertain=!!parentID&&parentID!==rootID&&node.parentID===rootID;
  }
  // Malformed/custom properties must not create cycles or hide part of a thread.
  const resolved=new Set([rootID]);
  for(const node of nodes.values()){
    const visited=new Set(),trail=[];let cursor=node;
    while(cursor&&!resolved.has(cursor.id)){
      if(visited.has(cursor.id)){cursor.parentID=rootID;cursor.uncertain=true;break;}
      visited.add(cursor.id);trail.push(cursor.id);cursor=nodes.get(cursor.parentID);
    }
    for(const id of trail)resolved.add(id);
  }
  for(const node of nodes.values())if(node.parentID)nodes.get(node.parentID).children.push(node);
  for(const node of nodes.values())node.children.sort((a,b)=>(a.post?.create_at||0)-(b.post?.create_at||0)||a.id.localeCompare(b.id));
  return {root:nodes.get(rootID),nodes};
}

function closeDiscussion(restoreFocus=false){
  finishDiscussionResize();
  const trigger=discussion?.trigger;discussion=null;
  $('discussion-panel').hidden=true;$('discussion-list').replaceChildren();
  document.querySelector('.conversation').classList.remove('discussion-open');
  if(restoreFocus&&trigger?.isConnected)trigger.focus({preventScroll:true});
  queuePostNavigation();
}
async function openDiscussion(p){
  if(!current||p.channel_id&&p.channel_id!==current.id)return;
  closeDiscussion();
  const rootID=p.root_id||p.id;
  discussion={rootID,sourceID:p.id,channelID:current.id,selectedID:p.id,rows:new Map(),changes:new Map(),revision:0,request:0,collapsed:new Set(),loading:false,error:'',trigger:document.activeElement};
  for(const item of posts.values())if(item.id===rootID||item.root_id===rootID)discussion.rows.set(item.id,{...item,channel_id:current.id});
  discussion.rows.set(p.id,{...p,channel_id:current.id});
  $('discussion-panel').hidden=false;document.querySelector('.conversation').classList.add('discussion-open');
  syncDiscussionSize();
  queuePostNavigation();
  $('discussion-close').focus({preventScroll:true});renderDiscussion();
  await loadDiscussion();
}
async function loadDiscussion(){
  const state=discussion;if(!state||state.loading)return;
  const request=++state.request,revision=state.revision;state.loading=true;state.error='';renderDiscussion();
  try{
    // With no page limit, this API returns the entire thread, including posts
    // outside the latest page of channel history. It does not mark it as read.
    const data=demo?demoPosts(state.channelID):await mm('posts/'+encodeURIComponent(state.sourceID)+'/thread');
    if(discussion!==state||request!==state.request)return;
    const rows=new Map(Object.values(data.posts||{}).filter(p=>p.channel_id===state.channelID&&(p.id===state.rootID||p.root_id===state.rootID)).map(p=>[p.id,p]));
    for(const [id,p]of state.rows)if((state.changes.get(id)||0)>revision)rows.set(id,p);
    await hydrate([...rows.values()].map(p=>p.user_id).filter(Boolean));
    if(discussion!==state||request!==state.request)return;
    // Events can also arrive while author profiles are being hydrated.
    for(const [id,p]of state.rows)if((state.changes.get(id)||0)>revision)rows.set(id,p);
    state.rows=rows;
  }catch(e){if(discussion===state)state.error='Не удалось загрузить обсуждение: '+errorText(e);}
  finally{if(discussion===state&&request===state.request){state.loading=false;renderDiscussion();}}
}
function syncDiscussionPost(p){
  const state=discussion;if(!state||!p?.id)return;
  const old=state.rows.get(p.id);
  if(!old&&(p.channel_id!==state.channelID||p.id!==state.rootID&&p.root_id!==state.rootID))return;
  state.rows.set(p.id,{...old,...p});state.changes.set(p.id,++state.revision);renderDiscussion();
}
function discussionPath(nodes,id){
  const path=new Set();let node=nodes.get(id);
  while(node&&!path.has(node.id)){path.add(node.id);node=nodes.get(node.parentID);}
  return path;
}
function renderDiscussion(){
  const state=discussion;if(!state)return;
  const list=$('discussion-list'),scroll=$('discussion-scroll'),top=scroll.scrollTop;
  const tree=buildDiscussionTree(state.rows.values(),state.rootID,state.channelID),path=discussionPath(tree.nodes,state.selectedID);
  list.replaceChildren();
  $('discussion-status').textContent=state.error||(state.loading?'Загрузка обсуждения…':'Сообщений: '+[...tree.nodes.values()].filter(n=>n.post&&!n.post.delete_at).length);
  $('discussion-status').classList.toggle('error',!!state.error);$('discussion-refresh').disabled=state.loading;
  const stack=[{node:tree.root,depth:0}];
  while(stack.length){
    const {node,depth}=stack.pop(),p=node.post,deleted=!!p?.delete_at;
    const item=document.createElement('li');item.className='discussion-node'+(node.id===state.selectedID?' selected':path.has(node.id)?' on-path':'');
    item.dataset.postId=node.id;item.style.setProperty('--discussion-depth',Math.min(depth,3));
    const card=document.createElement('article');card.className='discussion-card'+(p?.user_id===me?.id?' discussion-own':'');
    if(p&&!deleted){
      card.tabIndex=0;card.title='Нажмите, чтобы перейти к сообщению в чате';
      card.setAttribute('aria-label','Сообщение '+userName(p.user_id)+'. Enter — перейти в чат');
      card.classList.add('discussion-navigable');
      card.onclick=e=>{
        if(e.target.closest('button,a,input,textarea,select,summary')||window.getSelection()?.isCollapsed===false)return;
        goToDiscussionPost(p);
      };
      card.onkeydown=e=>{if(e.target===card&&(e.key==='Enter'||e.key===' ')){e.preventDefault();goToDiscussionPost(p);}};
    }
    const heading=document.createElement('div');heading.className='discussion-heading';
    const author=document.createElement('strong');author.textContent=p?userName(p.user_id):'Начало обсуждения';
    if(p?.user_id){const portrait=document.createElement('span');portrait.className='avatar discussion-avatar';portrait.setAttribute('aria-hidden','true');avatar(portrait,userName(p.user_id),p.user_id);heading.append(portrait);}
    const time=document.createElement('button');time.type='button';time.className='discussion-time';time.textContent=p?new Date(p.create_at).toLocaleString('ru-RU',{day:'numeric',month:'short',hour:'2-digit',minute:'2-digit'}):'';
    time.title='Перейти к сообщению в чате';time.disabled=!p||deleted;time.onclick=()=>goToDiscussionPost(p);
    heading.append(author,time);card.append(heading);
    if(depth===0){const label=document.createElement('small');label.className='discussion-origin';label.textContent='Начало темы';card.append(label);}
    const body=document.createElement('div');body.className='message-body';
    if(!p||deleted)body.textContent=deleted?'Сообщение удалено':'Исходное сообщение недоступно';else renderMarkdown(body,p.message||'Вложение');
    card.append(body);
    if(node.uncertain){const note=document.createElement('small');note.className='muted';note.textContent='Сообщение, на которое ответили, недоступно';card.append(note);}
    const actions=document.createElement('div');actions.className='discussion-actions';
    if(node.children.length){
      const toggle=document.createElement('button');toggle.type='button';toggle.dataset.threadToggle=node.id;
      const collapsed=state.collapsed.has(node.id);toggle.textContent=(collapsed?'▸':'▾')+' Ответы: '+node.children.length;
      toggle.setAttribute('aria-expanded',String(!collapsed));toggle.setAttribute('aria-label',(collapsed?'Развернуть':'Свернуть')+' ответы на сообщение '+author.textContent);
      toggle.onclick=()=>{if(collapsed)state.collapsed.delete(node.id);else state.collapsed.add(node.id);renderDiscussion();[...list.querySelectorAll('[data-thread-toggle]')].find(el=>el.dataset.threadToggle===node.id)?.focus({preventScroll:true});};
      actions.append(toggle);
    }
    if(p&&!deleted){
      const answer=document.createElement('button');answer.type='button';answer.textContent='Ответить';answer.onclick=()=>{if(current?.id!==state.channelID)return;beginReply(p);};
      const go=document.createElement('button');go.type='button';go.textContent=p.file_ids?.length?'К сообщению · вложения: '+p.file_ids.length:'К сообщению';go.onclick=()=>goToDiscussionPost(p);actions.append(answer,go);
    }
    card.append(actions);item.append(card);list.append(item);
    if(!state.collapsed.has(node.id))for(let i=node.children.length-1;i>=0;i--)stack.push({node:node.children[i],depth:depth+1});
  }
  scroll.scrollTop=top;
}
async function goToDiscussionPost(p){
  const state=discussion;if(!state||!p)return;
  state.selectedID=p.id;renderDiscussion();
  await jumpToPost(p.id);
}
function appendDiscussionButton(container,p,replyCounts,meta){
  const count=replyCounts.get(p.id)||p.reply_count||0;if(!p.root_id&&!count)return;
  const button=document.createElement('button');button.type='button';button.className='discussion-open-button';
  button.title=count?'Дерево обсуждения · ответов: '+count:'Дерево обсуждения';button.setAttribute('aria-label',button.title);
  const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');svg.setAttribute('viewBox','0 0 24 24');svg.setAttribute('aria-hidden','true');svg.setAttribute('focusable','false');
  const path=document.createElementNS(svg.namespaceURI,'path');path.setAttribute('d',contextMenuPaths.discussion);svg.append(path);button.append(svg);
  button.onclick=()=>openDiscussion(p);
  const quote=container.querySelector('.reply-context');
  if(quote){const row=document.createElement('div');row.className='reply-context-row';quote.replaceWith(row);row.append(quote,button);}
  else meta.prepend(button);
}
$('discussion-close').onclick=()=>closeDiscussion(true);
$('discussion-refresh').onclick=()=>loadDiscussion();
$('discussion-panel').addEventListener('keydown',e=>{if(e.key==='Escape'){e.preventDefault();e.stopPropagation();closeDiscussion(true);}});

let discussionSize={width:330,ratio:.36},discussionDrag=null;
try{
  const saved=JSON.parse(localStorage.getItem('telegrammost-discussion-size'));
  if(Number.isFinite(saved?.width)&&saved.width>=260&&saved.width<=3000)discussionSize.width=saved.width;
  if(Number.isFinite(saved?.ratio)&&saved.ratio>=.1&&saved.ratio<=.9)discussionSize.ratio=saved.ratio;
}catch{}
function discussionSizeBounds(){
  const box=document.querySelector('.conversation').getBoundingClientRect(),side=matchMedia('(min-width:1450px)').matches;
  const min=side?260:140,max=Math.max(min,side?box.width-360:box.height-240);
  return {side,box,min,max};
}
function saveDiscussionSize(){try{localStorage.setItem('telegrammost-discussion-size',JSON.stringify(discussionSize));}catch{}}
function syncDiscussionSize(){
  if(!discussion)return;
  const panel=$('discussion-panel'),handle=$('discussion-resize'),bounds=discussionSizeBounds();
  panel.style.setProperty('--discussion-width',discussionSize.width+'px');
  panel.style.setProperty('--discussion-height',(discussionSize.ratio*100)+'%');
  handle.setAttribute('aria-orientation',bounds.side?'vertical':'horizontal');
  handle.setAttribute('aria-valuemin',String(Math.round(bounds.min)));handle.setAttribute('aria-valuemax',String(Math.round(bounds.max)));
  const rect=panel.getBoundingClientRect(),size=Math.round(bounds.side?rect.width:rect.height);
  handle.setAttribute('aria-valuenow',String(size));handle.setAttribute('aria-valuetext',(bounds.side?'Ширина: ':'Высота: ')+size+' пикселей');
}
function resizeDiscussionTo(size,bounds=discussionSizeBounds()){
  size=Math.max(bounds.min,Math.min(bounds.max,size));
  if(bounds.side)discussionSize.width=size;else discussionSize.ratio=size/Math.max(1,bounds.box.height);
  syncDiscussionSize();queuePostNavigation();
}
function finishDiscussionResize(){
  if(!discussionDrag)return;
  const id=discussionDrag.id;discussionDrag=null;document.body.classList.remove('discussion-resizing','discussion-resizing-side');
  const handle=$('discussion-resize');if(handle.hasPointerCapture(id))handle.releasePointerCapture(id);
  saveDiscussionSize();
}
$('discussion-resize').addEventListener('pointerdown',e=>{
  if(e.button!==0||!discussion)return;
  const bounds=discussionSizeBounds(),rect=$('discussion-panel').getBoundingClientRect();
  discussionDrag={id:e.pointerId,side:bounds.side,start:bounds.side?e.clientX:e.clientY,size:bounds.side?rect.width:rect.height};
  e.preventDefault();e.currentTarget.focus({preventScroll:true});e.currentTarget.setPointerCapture(e.pointerId);document.body.classList.add('discussion-resizing');document.body.classList.toggle('discussion-resizing-side',bounds.side);
});
$('discussion-resize').addEventListener('pointermove',e=>{
  const drag=discussionDrag;if(!drag||drag.id!==e.pointerId)return;
  const bounds=discussionSizeBounds();if(bounds.side!==drag.side){finishDiscussionResize();return;}
  resizeDiscussionTo(drag.size+drag.start-(drag.side?e.clientX:e.clientY),bounds);
});
for(const name of ['pointerup','pointercancel','lostpointercapture'])$('discussion-resize').addEventListener(name,finishDiscussionResize);
$('discussion-resize').addEventListener('dblclick',()=>{
  const bounds=discussionSizeBounds();resizeDiscussionTo(bounds.side?330:bounds.box.height*.36,bounds);saveDiscussionSize();
});
$('discussion-resize').addEventListener('keydown',e=>{
  const bounds=discussionSizeBounds(),increase=bounds.side?'ArrowLeft':'ArrowUp',decrease=bounds.side?'ArrowRight':'ArrowDown';
  if(![increase,decrease,'Home','End'].includes(e.key))return;e.preventDefault();
  const rect=$('discussion-panel').getBoundingClientRect(),currentSize=bounds.side?rect.width:rect.height,step=e.shiftKey?40:16;
  resizeDiscussionTo(e.key==='Home'?bounds.min:e.key==='End'?bounds.max:currentSize+(e.key===increase?step:-step),bounds);saveDiscussionSize();
});
addEventListener('resize',()=>{finishDiscussionResize();syncDiscussionSize();});
addEventListener('blur',finishDiscussionResize);
