'use strict';

const emojiNames = Object.fromEntries((typeof mattermostEmojiData==='undefined'?[]:mattermostEmojiData).flatMap(e=>e[1].map(name=>[name,e[2]])));
function updateChatView(){
  document.querySelectorAll('[data-chat-view]').forEach(b=>{const active=b.dataset.chatView===chatView;b.classList.toggle('active',active);b.setAttribute('aria-pressed',String(active));});
  for(const button of $('chat-navigation').querySelectorAll('button')){
    const selected=activeFolder?button.dataset.folder===activeFolder:button.id===filter+'-filter';
    button.classList.toggle('selected',selected);
    button.setAttribute('aria-pressed',String(selected));
  }
  const label=$('list-label');
  label.textContent=activeFolder||(chatView==='unread'?'НОВЫЕ СООБЩЕНИЯ':chatView==='favorites'?'ИЗБРАННЫЕ':
    filter==='direct'?'ЛИЧНЫЕ СООБЩЕНИЯ':'ВСЕ ЧАТЫ');
  label.title=activeFolder;
}
document.querySelectorAll('[data-chat-view]').forEach(b=>b.onclick=()=>{chatView=b.dataset.chatView;updateChatView();renderChannels();saveViewState();});
async function toggleFavorite(c){
  if(favoriteSaving)return;const was=favorites.has(c.id);favoriteSaving=true;if(was)favorites.delete(c.id);else favorites.add(c.id);renderChannels();
  try{if(!demo){const saved=await api('favorites',{method:'POST',body:JSON.stringify({channel_id:c.id,favorite:!was})});favorites=new Set(saved.favorites||[]);}}
  catch(e){if(was)favorites.add(c.id);else favorites.delete(c.id);toast('Не удалось сохранить избранное: '+errorText(e));}
  finally{favoriteSaving=false;renderChannels();}
}
const markingRead=new Set();
async function markChannelRead(c){
  if(nativeAppVisible===false||document.hidden||!document.hasFocus()||markingRead.has(c.id))return;markingRead.add(c.id);const gen=generation;
  try{
    if(!demo){const result=await post('channels/members/me/view',{channel_id:c.id});if(result?.marked===false)return;}
    // The window may have been hidden while the server handled the request.
    if(gen!==generation||nativeAppVisible===false||document.hidden||!document.hasFocus())return;
    readCounts.set(c.id,Math.max(readCounts.get(c.id)||0,c.total_msg_count||0));c._unread=0;const live=channels.find(x=>x.id===c.id);if(live)live._unread=0;renderChannels();
  }finally{markingRead.delete(c.id);}
}
function emojify(text) {
  const smileys={':)':'🙂',':-)':'🙂',';)':'😉',';-)':'😉',':D':'😄',':-D':'😄',':(':'🙁',':-(':'🙁',':P':'😛',':-P':'😛','<3':'❤️'};
  return String(text).replace(/:([\w+\-]+):/g,(all,name)=>emojiNames[name]||all)
    .replace(/(^|[\s(])(:-\)|:\)|;-\)|;\)|:-D|:D|:-\(|:\(|:-P|:P|<3)(?=$|[\s.,!?])/g,(_,before,face)=>before+smileys[face]);
}

let emojiTarget=null,emojiSelection=[0,0],forwardPost=null,forwardBusy=false;
function openEmoji(post=null) {
  emojiTarget=post;emojiSelection=[$('message').selectionStart,$('message').selectionEnd];
  $('emoji-title').textContent=post?'Добавить реакцию':'Смайлики Mattermost';
  $('emoji-search').value='';emojiPageSize=200;renderEmojiPicker();
  $('emoji-dialog').showModal();fitEmojiDialog();$('emoji-search').focus();
  loadCustomEmoji();
}
function emojiLayout(count,width,height){
  const gap=3;let best={cell:0,columns:1};
  for(let columns=1;columns<=count;columns++){
    const rows=Math.ceil(count/columns),cell=Math.floor(Math.min(42,(width-gap*(columns-1))/columns,(height-gap*(rows-1))/rows));
    if(cell>best.cell||cell===best.cell&&Math.abs(columns-8)<Math.abs(best.columns-8))best={cell,columns};
  }
  return best;
}
function fitEmojiDialog(){
  const dialog=$('emoji-dialog');if(!dialog.open)return;
  dialog.style.width=Math.min(520,innerWidth-24)+'px';
}
addEventListener('resize',fitEmojiDialog);
function appendQuickActions(row,p){
  const bar=document.createElement('div');bar.className='quick-actions';
  for(const [name,symbol,action]of [['Быстрый ответ','↩',()=>beginReply(p)],['Быстрая реакция','☺',()=>openEmoji(p)]]){
    const button=document.createElement('button');button.type='button';button.title=name;button.setAttribute('aria-label',name);button.textContent=symbol;button.onclick=action;bar.append(button);
  }
  row.append(bar);
}
$('emoji-open').onclick=()=>openEmoji();$('emoji-close').onclick=()=>$('emoji-dialog').close();

function beginReply(p) {
  reply=p;$('reply-text').textContent=userName(p.user_id)+': '+emojify(messagePreview(p.message));
  $('reply-bar').hidden=false;$('message').focus();
}
function messageActions(bubble,p) {
  const actions=document.createElement('div');actions.className='message-actions';
  const more=document.createElement('button');more.type='button';more.title='Меню сообщения';more.setAttribute('aria-label','Меню сообщения');more.setAttribute('aria-haspopup','menu');more.textContent='⋯';more.onclick=e=>{const r=e.currentTarget.getBoundingClientRect();showMessageMenu(p,r.left,r.bottom,more);};actions.append(more);
  bubble.append(actions);
  const list=p.metadata?.reactions||[];if(!list.length)return;
  const groups=new Map();for(const r of list){const g=groups.get(r.emoji_name)||[];g.push(r);groups.set(r.emoji_name,g);}
  const bar=document.createElement('div');bar.className='reactions';
  for(const [name,reactions] of groups) {
    const mine=reactions.some(r=>r.user_id===me.id);const b=document.createElement('button');
    b.type='button';b.className='reaction'+(mine?' mine':'');appendEmoji(b,name);b.append(document.createTextNode(' '+reactions.length));
    bindReactionTooltip(b,name,reactions);
    b.onclick=()=>toggleReaction(p,name);bar.append(b);
  }
  bubble.append(bar);
}
const reactionBusy=new Set();
async function toggleReaction(p,name) {
  const key=p.id+':'+name;if(reactionBusy.has(key))return;reactionBusy.add(key);const gen=generation;
  try {
    const reactions=p.metadata?.reactions||[];const mine=reactions.some(r=>r.user_id===me.id&&r.emoji_name===name);
    let next;
    if(demo){next=mine?reactions.filter(r=>r.user_id!==me.id||r.emoji_name!==name):[...reactions,{user_id:me.id,post_id:p.id,emoji_name:name}];}
    else {
      if(mine)await mm('users/'+me.id+'/posts/'+p.id+'/reactions/'+encodeURIComponent(name),{method:'DELETE'});
      else await post('reactions',{user_id:me.id,post_id:p.id,emoji_name:name});
      next=await mm('posts/'+p.id+'/reactions');
    }
    if(gen!==generation)return;
    notePostChange(p.id);p.metadata={...p.metadata,reactions:next||[]};p.has_reactions=!!next?.length;
    const live=posts.get(p.id);if(live){live.metadata=p.metadata;live.has_reactions=p.has_reactions;}
    renderMessages();
  } catch(e){toast('Реакция не сохранена: '+errorText(e));}finally{reactionBusy.delete(key);}
}

function renderTopic(c) {
  const content=$('topic-content');content.replaceChildren();
  for(const [label,text] of [['Тема',c.header],['Описание',c.purpose]]) {
    if(!text)continue;const line=document.createElement('div');line.className='topic-line';
    const title=document.createElement('strong');title.textContent=label+': ';line.append(title);bodyContent(line,text);content.append(line);
  }
  $('channel-topic').hidden=!content.children.length&&!$('pinned-topics').children.length;
}
let pinnedRequest=0;
async function loadPinned(c,gen=generation) {
  const request=++pinnedRequest;renderTopic(c);
  if(demo){$('pinned-topics').replaceChildren();renderTopic(c);return;}
  try {
    const list=await mm('channels/'+c.id+'/pinned');if(gen!==generation||request!==pinnedRequest)return;$('pinned-topics').replaceChildren();
    const pinned=(list.order||[]).map(id=>list.posts[id]).filter(Boolean);for(const p of pinned){const local=posts.get(p.id);if(local)local.is_pinned=true;}
    for(const p of pinned){const b=document.createElement('button');b.type='button';b.className='pinned-topic';b.textContent='📌 '+emojify(messagePreview(p.message));b.title='Перейти к закреплённому сообщению';b.onclick=()=>jumpToPost(p.id);const unpin=document.createElement('button');unpin.className='text-button';unpin.textContent='×';unpin.title='Открепить сообщение';unpin.setAttribute('aria-label','Открепить сообщение');unpin.onclick=()=>togglePin({...p,is_pinned:true});const item=document.createElement('span');item.append(b,unpin);$('pinned-topics').append(item);}
    const box=$('messages'),atBottom=box.scrollHeight-box.scrollTop-box.clientHeight<100;
    renderTopic(c);if(atBottom)box.scrollTop=box.scrollHeight;
  } catch(e){if(gen===generation)toast('Не удалось загрузить закреплённые сообщения: '+errorText(e));}
}

function openForward(p) {
  if(forwardBusy)return;forwardPost={...p,_sourceChannel:current,_demo:demo};
  $('forward-preview').textContent=emojify(messagePreview(p.message));$('forward-search').value='';$('forward-status').textContent='';
  renderForwardChannels();$('forward-dialog').showModal();$('forward-search').focus();
}
function renderForwardChannels() {
  $('forward-channels').replaceChildren();const term=$('forward-search').value.toLowerCase();
  for(const c of channels.filter(c=>channelName(c).toLowerCase().includes(term))) {
    const b=document.createElement('button');b.type='button';b.className='channel';b.disabled=forwardBusy;
    const av=document.createElement('div');av.className='avatar small';channelAvatar(av,c);const label=document.createElement('span');label.textContent=channelName(c);
    b.append(av,label);b.onclick=()=>sendForward(c);$('forward-channels').append(b);
  }
}
async function sendForward(channel) {
  if(!forwardPost||forwardBusy)return;forwardBusy=true;renderForwardChannels();$('forward-status').textContent='Пересылка…';
  const source=forwardPost;
  try {
    const author=userName(source.user_id);const base=demo?location.origin:$('server').value.replace(/\/$/,'');
    const team=teams.find(t=>t.id===source._sourceChannel?.team_id)||teams.find(t=>t.id===$('team-select').value);
    const original=base+'/'+(team?.name||'_redirect')+'/pl/'+encodeURIComponent(source.id);
    const quote=(source.message||'Вложение').split('\n').map(line=>'> '+line).join('\n');
    const message='Переслано от '+author+'\n'+quote+'\n\n[Исходное сообщение]('+original+')';
    let fileIDs=[];
    if(!demo&&source.file_ids?.length) {
      await loadUploadLimits();
      for(const [index,id] of source.file_ids.entries()){
        const position=(index+1)+' из '+source.file_ids.length;
        $('forward-status').textContent='Скачивание файла '+position+'…';
        const hint=source.metadata?.files?.find(file=>file.id===id);
        const file=await readAttachment(id,hint,true);
        const uploaded=await uploadAttachments(channel.id,[file],(_,total,fraction)=>{
          $('forward-status').textContent='Пересылка файла '+position+' · '+Math.floor(fraction*100)+'%';
        });
        fileIDs.push(...uploaded);
      }
      $('forward-status').textContent='Публикация сообщения…';
    }
    if(demo){const p={id:'forward'+Date.now(),channel_id:channel.id,user_id:me.id,message,create_at:Date.now(),file_ids:[]};demoStore.get(channel.id).push(p);}
    else await post('posts',{channel_id:channel.id,message,file_ids:fileIDs});
    $('forward-dialog').close();toast('Сообщение переслано в «'+channelName(channel)+'»');
    if(current?.id===channel.id)await loadPosts();
  }catch(e){$('forward-status').textContent='Не удалось переслать: '+errorText(e);}finally{forwardBusy=false;renderForwardChannels();}
}
$('forward-search').oninput=renderForwardChannels;$('forward-close').onclick=()=>{if(!forwardBusy)$('forward-dialog').close();};
$('forward-dialog').addEventListener('cancel',e=>{if(forwardBusy)e.preventDefault();});

$('tray-hide').onclick=async()=>{try{await api('desktop/hide',{method:'POST'});}catch(e){toast(errorText(e));}};
async function signalActivity() {
  if(!me||demo)return;
  try{await api('desktop/active',{method:'POST',body:JSON.stringify({channel:current?.id||'',focused:document.hasFocus()&&!document.hidden})});}catch{}
}
let checkingNotice=false,nativeAppVisible=true;
async function checkClickedNotification(){
  if(checkingNotice||!me||demo||document.hidden||!document.hasFocus())return;
  checkingNotice=true;
  try{
    const target=await api('desktop/notice',{method:'POST'});
    if(!target.id||document.hidden||!document.hasFocus())return;
    const opened=await openNotificationTarget(target);
    if(opened)await api('desktop/notice-ack',{method:'POST',body:JSON.stringify({id:target.id})});
  }catch(e){toast('Не удалось открыть уведомление: '+errorText(e));}
  finally{checkingNotice=false;}
}
async function openNotificationTarget(target){
  if(!target.post_id)return false;
  let gen=generation;
  let p;try{p=await mm('posts/'+encodeURIComponent(target.post_id));}catch(e){if(e.status===403||e.status===404){toast('Сообщение из уведомления удалено или недоступно');return true;}throw e;}
  if(gen!==generation)return false;
  if(!p||p.delete_at){toast('Сообщение из уведомления удалено или недоступно');return true;}
  if(p.channel_id!==target.channel)throw Error('Канал уведомления не совпадает с сообщением');
  let c=channels.find(c=>c.id===p.channel_id);
  if(!c){c=await mm('channels/'+encodeURIComponent(p.channel_id));if(gen!==generation)return false;}
  if(c.team_id&&c.team_id!==$('team-select').value&&teams.some(t=>t.id===c.team_id)){
    $('team-select').value=c.team_id;++generation;current=null;gen=generation;await loadChannels();if(gen!==generation)return false;
  }
  if(!channels.some(item=>item.id===c.id))channels.push(c);
  if(c.type==='D')await hydrate(c.name.split('__'));
  if(gen!==generation)return false;
  // Make the destination visible even if Favorites/Unread/search hid the chat.
  filter='all';chatView='all';$('chat-search').value='';$('clear-chat-search').hidden=true;setFilter('all',false);
  await selectChannel(c);
  if(current?.id!==c.id)return false;
  gen=generation;await hydrate([p.user_id]);if(gen!==generation)return false;
  posts.set(p.id,p);notePostChange(p.id);order=[...posts.values()].sort((a,b)=>a.create_at-b.create_at).map(p=>p.id);
  $('message-search').value='';renderMessages();lastSignature='';
  const row=document.getElementById('post-'+p.id);
  if(!row)return false;
	if(!focusPostMessage(p.id))return false;
  return true;
}
function resumeChatUpdates(){
  signalActivity();
  if(!me||demo||document.hidden||!document.hasFocus())return;
  if(nativeAppVisible===false)return;
  requestLiveRefresh(true);refreshPresence(true);checkClickedNotification();
}
addEventListener('focus',resumeChatUpdates);addEventListener('blur',signalActivity);
document.addEventListener('visibilitychange',()=>{if(document.hidden)signalActivity();else resumeChatUpdates();});
setInterval(()=>{if(!me||demo)return;signalActivity();checkClickedNotification();},1500);
async function restoreSession() {
  try {
    const prefs=await api('settings');applyAppearance(prefs);$('remember').checked=prefs.auto_login;
    const saved=await api('session');
    if(saved.authenticated&&!me){demo=false;me=saved.user;users.set(me.id,me);$('server').value=saved.server;await start();}
  }catch(e){$('login-error').textContent='Автовход недоступен: '+errorText(e);}
}
