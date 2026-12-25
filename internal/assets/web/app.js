'use strict';
const $ = id => document.getElementById(id);
const appKey = new URLSearchParams(location.hash.slice(1)).get('key') || sessionStorage.getItem('appKey') || '';
sessionStorage.setItem('appKey', appKey); history.replaceState(null, '', location.pathname);
let mode='password', demo=false, me=null, channels=[], teams=[], users=new Map(), current=null, posts=new Map(), order=[], page=0, reply=null, files=[], filter='all', busy=false, loading=false, generation=0, lastSignature='', toastTimer, searchTimer;
const drafts=new Map(),attachmentDrafts=new Map();
let chatView='all',favorites=new Set(),favoriteSaving=false,channelRequest=0;
const readCounts=new Map();
let postRevision=0;const postVersions=new Map();
function notePostChange(id){postVersions.set(id,++postRevision);}
const palette=['#68a9cd','#8f8ac9','#66b7a4','#d49b6c','#cb879b','#7e9cca'];
const initials=name=>(name||'?').replace(/[@#]/g,'').split(/[\s._-]+/).map(x=>x[0]).slice(0,2).join('').toUpperCase();
const color=name=>palette[[...(name||'')].reduce((n,c)=>n+c.charCodeAt(0),0)%palette.length];
function avatar(el,name,userID=null){el.replaceChildren(document.createTextNode(initials(name)));delete el.dataset.avatarKey;delete el.dataset.presenceUser;delete el.dataset.presence;el.style.background=color(name);if(typeof attachUserAvatar==='function')attachUserAvatar(el,userID,name);if(typeof attachPresence==='function')attachPresence(el,userID);}
function toast(message){$('toast').textContent=message;$('toast').hidden=false;clearTimeout(toastTimer);toastTimer=setTimeout(()=>$('toast').hidden=true,5500);}
// Fetch не сообщает, сколько байтов тела запроса передано локальному прокси.
function uploadRequest(path,options,headers){
  return new Promise((resolve,reject)=>{
    const xhr=new XMLHttpRequest();
    xhr.open('POST','/api/'+path);
    headers.forEach((value,key)=>xhr.setRequestHeader(key,value));
    xhr.upload.onprogress=e=>{if(e.lengthComputable&&e.total)options.onUpload(e.loaded/e.total);};
    xhr.onerror=()=>reject(Error('Соединение прервано при загрузке файла'));
    xhr.onabort=()=>reject(Error('Загрузка отменена'));
    xhr.onload=()=>resolve(new Response(xhr.status===204?null:xhr.responseText,{status:xhr.status}));
    const abort=()=>xhr.abort();
    options.signal?.throwIfAborted();
    options.signal?.addEventListener('abort',abort,{once:true});
    xhr.onloadend=()=>options.signal?.removeEventListener('abort',abort);
    xhr.send(options.body);
  });
}
async function api(path,options={}) {
  const headers=new Headers(options.headers||{}); headers.set('X-App-Key',appKey);
  if(options.body && !(options.body instanceof FormData)&&!headers.has('Content-Type'))headers.set('Content-Type','application/json');
  const res=options.onUpload?await uploadRequest(path,options,headers):await fetch('/api/'+path,{...options,headers});
  if(!res.ok){let message=await res.text();try{message=JSON.parse(message).message||message;}catch{} if(res.status===413&&path==='mm/files')message='Сервер Mattermost или его прокси отклонил размер файла (HTTP 413). Увеличьте лимит вложений на сервере и лимит тела запроса прокси.'; if(res.status===401 && me && !demo){toast('Сессия истекла. Войдите снова.');reset();}const error=Error(message||'Ошибка '+res.status);error.status=res.status;throw error;}
  if(options.binary)return res;
  return res.status===204?null:res.json();
}
const mm=(path,options)=>api('mm/'+path,options);
const post=(path,data)=>mm(path,{method:'POST',body:JSON.stringify(data)});
const userName=id=>{const u=users.get(id);return u?(u.first_name?[u.first_name,u.last_name].filter(Boolean).join(' '):u.username):'Пользователь';};
function channelName(c){if(c.type==='D'){const other=c.name.split('__').find(id=>id!==me.id);return userName(other);}return c.display_name||c.name;}
function formatTime(t){return t?new Date(t).toLocaleTimeString('ru-RU',{hour:'2-digit',minute:'2-digit'}):'';}
function errorText(e){return e.message.length>300?'Сервер вернул ошибку. Проверьте адрес сервера и доступ к сети.':e.message;}
document.querySelectorAll('[data-mode]').forEach(btn=>btn.onclick=()=>{mode=btn.dataset.mode;document.querySelectorAll('[data-mode]').forEach(b=>b.classList.toggle('active',b===btn));$('password-fields').hidden=mode!=='password';$('token-field').hidden=mode!=='token';});
$('server').value=localStorage.getItem('server')||'';
if(localStorage.getItem('theme')==='dark')document.body.classList.add('dark');
$('login-form').onsubmit=async e=>{e.preventDefault();$('login-error').textContent='';$('login-submit').disabled=true;try{
  demo=false;me=await api('login',{method:'POST',body:JSON.stringify({server:$('server').value,login:$('login').value,password:mode==='password'?$('password').value:'',mfa:$('mfa').value,remember:$('remember').checked,token:mode==='token'?$('token').value:''})});
  localStorage.setItem('server',$('server').value);$('password').value='';$('token').value='';$('mfa').value='';users.set(me.id,me);await start();
}catch(e){$('login-error').textContent=errorText(e);}finally{$('password').value='';$('token').value='';$('mfa').value='';$('login-submit').disabled=false;}};
async function start(){
	stopRealtime();clearAvatarCache();clearCustomEmoji();clearSavedMessages();resetUploadLimits();
	if(demo)for(const c of channels)if(c._unread===undefined)c._unread=c.id==='design'?2:c.type==='D'?1:0;
  if(!demo){teams=await mm('users/me/teams');await loadUploadLimits();}
  $('team-select').replaceChildren();
  for(const team of teams){const o=document.createElement('option');o.value=team.id;o.textContent=team.display_name;$('team-select').append(o);}
  if(!teams.length){const o=document.createElement('option');o.textContent='Нет доступных команд';$('team-select').append(o);}
  avatar($('me-avatar'),me.first_name||me.username,me.id);$('me-avatar').title=me.username;
  const savedView=await restoreViewState();
  chatView=savedView.view;filter=savedView.filter;if(teams.some(t=>t.id===savedView.team_id))$('team-select').value=savedView.team_id;setFilter(filter,false);favorites=demo?new Set(['design']):new Set((await api('favorites')).favorites||[]);readCounts.clear();await loadAlertSettings();await loadChatListSettings();
  await refreshSavedMessageIDs();await loadChannels();$('login-screen').hidden=true;$('app').hidden=false;
  loadCustomEmoji();
  $('connection').textContent=demo?'Демоверсия · без подключения':'WebSocket · подключение…';startRealtime();
  const restored=channels.find(c=>c.id===savedView.channel_id);if(restored)await selectChannel(restored);else saveViewState();
}
async function hydrate(ids){const missing=[...new Set(ids)].filter(id=>id&&!users.has(id));if(missing.length&&!demo){for(let i=0;i<missing.length;i+=100){const list=await post('users/ids',missing.slice(i,i+100));for(const u of list)users.set(u.id,u);}}}
async function loadChannels(){
  if(!demo){
    const team=$('team-select').value,request=++channelRequest;if(!team){channels=[];renderChannels();return;}
    const [list,members]=await Promise.all([mm('users/me/teams/'+encodeURIComponent(team)+'/channels'),mm('users/me/teams/'+encodeURIComponent(team)+'/channels/members')]);
    if(request!==channelRequest||team!==$('team-select').value)return;
    const previous=new Map(channels.map(c=>[c.id,c]));const membership=new Map(members.map(m=>[m.channel_id,m]));
    channels=list.filter(c=>!c.delete_at).map(c=>{const member=membership.get(c.id);return {...c,_preview:previous.get(c.id)?._preview,_unread:member?Math.max(0,(c.total_msg_count||0)-Math.max(member.msg_count||0,readCounts.get(c.id)||0)):0};});
    await hydrate(channels.filter(c=>c.type==='D').flatMap(c=>c.name.split('__')));if(request!==channelRequest)return;
    if(current){const updated=channels.find(c=>c.id===current.id);if(updated)current=updated;}
  }
  renderChannels();if(typeof refreshPresence==='function')refreshPresence();
}
function renderChannels(){
  const query=$('chat-search').value.toLowerCase();let list=channels.filter(c=>(!activeFolder||chatFolders.get(c.id)===activeFolder)&&(!hiddenChats.has(c.id)||query||current?.id===c.id)&&(filter!=='direct'||c.type==='D'||c.type==='G')&&(chatView!=='unread'||c._unread>0)&&(chatView!=='favorites'||favorites.has(c.id))&&channelName(c).toLowerCase().includes(query));
  list.sort((a,b)=>Number(pinnedChats.has(b.id))-Number(pinnedChats.has(a.id))||(b.last_post_at||0)-(a.last_post_at||0));$('channels').replaceChildren();$('channel-count').textContent=list.length;appendSavedMessagesShortcut();
  for(const c of list){const button=document.createElement('button');button.className='channel'+(current?.id===c.id?' active':'');
    const av=document.createElement('div');av.className='avatar';channelAvatar(av,c);
    const text=document.createElement('div');text.className='channel-text';const top=document.createElement('div');top.className='channel-top';const name=document.createElement('span');name.className='channel-name';name.textContent=channelName(c);const time=document.createElement('span');time.className='channel-time';time.textContent=formatTime(c.last_post_at);top.append(name,time);if(pinnedChats.has(c.id)){const pin=document.createElement('span');pin.className='channel-pin';pin.title='Закреплён вверху списка';pin.append(chatPinIcon());top.insertBefore(pin,time);}if(channelNotificationsDisabled(c.id)){const muted=document.createElement('span');muted.className='channel-muted';muted.append(bellIcon(true));muted.title='Уведомления отключены';muted.setAttribute('aria-label','Уведомления отключены');top.insertBefore(muted,time);}const preview=document.createElement('div');preview.className='channel-preview';preview.textContent=emojify(messagePreview(c._preview||c.header||(c.type==='D'?'Личный разговор':c.type==='G'?'Групповой чат':'Канал команды')));text.append(top,preview);button.append(av,text);if(c._unread>0){const badge=document.createElement('span');badge.className='unread-badge'+(channelNotificationsDisabled(c.id)?' muted':'');badge.textContent=c._unread>99?'99+':c._unread;badge.setAttribute('aria-label','Непрочитанных: '+c._unread);text.append(badge);}button.onclick=()=>selectChannel(c);
    const row=document.createElement('div');row.className='channel-row';const star=document.createElement('button');star.type='button';star.className='favorite-toggle'+(favorites.has(c.id)?' starred':'');star.textContent=favorites.has(c.id)?'★':'☆';star.title=favorites.has(c.id)?'Убрать из избранного':'Добавить в избранное';star.setAttribute('aria-label',star.title+' · '+channelName(c));star.setAttribute('aria-pressed',String(favorites.has(c.id)));star.disabled=favoriteSaving;star.onclick=()=>toggleFavorite(c);row.append(button,star);attachChatMenu(row,c,button);$('channels').append(row);}
  if(!list.length){const p=document.createElement('p');p.className='empty-channel-list';p.textContent=query?'Чаты не найдены':chatView==='unread'?'Нет непрочитанных сообщений':chatView==='favorites'?'Отметьте нужные чаты звёздочкой ☆':'Чаты не найдены';$('channels').append(p);}
}
async function selectChannel(c){
  closeDiscussion();
	resetMessageScroll();
  if(current?.id!==c.id)clearMediaCache();
  if(hiddenChats.has(c.id))revealChat(c.id);
  if(current){drafts.set(current.id,$('message').value);if(files.length)attachmentDrafts.set(current.id,[...files]);else attachmentDrafts.delete(current.id);}
  resetFormatting();hideMentions();const gen=++generation;current=c;saveViewState();posts.clear();postVersions.clear();order=[];page=0;reply=null;files=[...(attachmentDrafts.get(c.id)||[])];lastSignature='';loading=false;
  $('message').value=drafts.get(c.id)||'';$('message').style.height='auto';$('message-list').replaceChildren();$('message-search').value='';$('message-search-bar').hidden=true;$('reply-bar').hidden=true;renderFiles();
  $('empty').hidden=true;$('chat').hidden=false;$('app').classList.add('chat-open');$('chat-name').textContent=channelName(c);$('chat-description').textContent=c.header||(c.type==='D'?'Личные сообщения':c.type==='G'?'Групповой чат':'Канал · '+(teams.find(t=>t.id===c.team_id)?.display_name||'Mattermost'));channelAvatar($('chat-avatar'),c);renderChannels();updateAlertButton();$('older').hidden=demo;$('pinned-topics').replaceChildren();renderPresence();refreshPresence();renderTopic(c);$('chat-status').textContent='Загрузка…';
  try{await loadPosts(false,gen,true);if(gen===generation)await markChannelRead(c);}catch(e){if(gen===generation)toast(errorText(e));}finally{if(gen===generation){$('chat-status').textContent='';loadPinned(c,gen);signalActivity();}}
}
async function loadPosts(older=false,gen=generation,openAtBottom=false){
  if(!current||loading)return;loading=true;const id=current.id;const nextPage=older?page+1:0;const snapshotVersion=postRevision;
  try{
    const data=demo?demoPosts(id):await mm('channels/'+id+'/posts?per_page=60&page='+nextPage);
    if(gen!==generation)return;
    await hydrate(Object.values(data.posts||{}).map(p=>p.user_id));if(gen!==generation)return;refreshPresence();
    const box=$('messages'),nearBottom=box.scrollHeight-box.scrollTop-box.clientHeight<100,oldHeight=box.scrollHeight;
    if(older)page=nextPage;
    // Replace the latest page on refresh so deleted messages disappear too.
    if(!older){const latest=new Set(data.order||[]);const oldest=Math.min(...Object.values(data.posts||{}).map(p=>p.create_at));for(const [pid,p]of posts)if(p.create_at>=oldest&&!latest.has(pid)&&(postVersions.get(pid)||0)<=snapshotVersion)posts.delete(pid);}
    for(const p of Object.values(data.posts||{})){if((postVersions.get(p.id)||0)>snapshotVersion)continue;if(p.delete_at)posts.delete(p.id);else posts.set(p.id,p);}
    order=[...posts.values()].sort((a,b)=>a.create_at-b.create_at).map(p=>p.id);
    if(older||page===0)$('older').hidden=demo||(data.order||[]).length<60;
    const signature=JSON.stringify([...posts.values()].map(p=>[p.id,p.update_at,p.message,p.file_ids,p.metadata?.reactions]));
    if(signature!==lastSignature){lastSignature=signature;renderMessages();if(older)box.scrollTop+=box.scrollHeight-oldHeight;else if(openAtBottom||nearBottom||page===0&&oldHeight<box.clientHeight)box.scrollTop=box.scrollHeight;}
    if(data.order?.length){const p=data.posts[data.order[0]];if(p){const c=channels.find(c=>c.id===id);if(c){c._preview=p.message||'Вложение';c.last_post_at=p.create_at;renderChannels();}}}
    if(demo)$('connection').textContent='Демоверсия · без подключения';
  }finally{if(gen===generation)loading=false;}
}
function bodyContent(container,text){
  // Build text nodes instead of injecting HTML from messages.
  const re=/\[([^\]\n]+)\]\(((?:https?:\/\/|\/|#)[^\s]+)\)|https?:\/\/[^\s<>]+/g;
  let offset=0;
  for(const m of text.matchAll(re)){
    container.append(document.createTextNode(emojify(text.slice(offset,m.index))));
    let href=m[2]||m[0],suffix='';
    if(!m[2]){const clean=href.replace(/[.,!?;:]+$/,'');suffix=href.slice(clean.length);href=clean;}
    try{
      const url=new URL(href,($('server').value||location.origin).replace(/\/$/,'')+'/');
      if(!['http:','https:'].includes(url.protocol))throw Error('Unsupported link');
      const a=document.createElement('a');a.href=url.href;a.title=url.href;
      const postID=linkedPost(url);
      a.textContent=m[1]?emojify(m[1]):url.href;
      if(postID){a.onclick=e=>{e.preventDefault();jumpToPost(postID);};}
      else{a.target='_blank';a.rel='noopener noreferrer';}
      container.append(a,document.createTextNode(suffix));
    }catch{container.append(document.createTextNode(m[0]));}
    offset=m.index+m[0].length;
  }
  container.append(document.createTextNode(emojify(text.slice(offset))));
}
function linkedPost(url){
  const match=url.pathname.match(/\/pl\/([a-z0-9]+)\/?$/i);
  if(!match)return null;
  if(demo&&url.origin===location.origin)return match[1];
  try{const server=new URL($('server').value);return url.origin===server.origin?match[1]:null;}catch{return null;}
}
function messagePreview(text){return (text||'Вложение').replace(/\[([^\]\n]+)\]\(((?:https?:\/\/|\/|#)[^\s]+)\)/g,'$1').replace(/https?:\/\/[^\s<>]+/g,'Ссылка').replace(/\s+/g,' ').trim();}
async function jumpToPost(id){
  const gen=generation;
  try{
    let p=posts.get(id);
    if(!p){p=demo?[...demoStore.values()].flat().find(p=>p.id===id):await mm('posts/'+encodeURIComponent(id));}
    if(gen!==generation)return;
    if(!p||p.delete_at){toast('Исходное сообщение удалено или недоступно');return;}
    if(p.channel_id&&p.channel_id!==current?.id){
      const c=channels.find(c=>c.id===p.channel_id)||await mm('channels/'+encodeURIComponent(p.channel_id));
      if(gen!==generation)return;
      if(!channels.some(item=>item.id===c.id))channels.push(c);
      await selectChannel(c);
      if(current?.id!==c.id)return;
    }
    const targetGen=generation;
    await hydrate([p.user_id]);if(targetGen!==generation)return;
    posts.set(p.id,p);order=[...posts.values()].sort((a,b)=>a.create_at-b.create_at).map(p=>p.id);
    $('message-search').value='';renderMessages();
		focusPostMessage(id);
  }catch(e){toast('Не удалось открыть сообщение: '+errorText(e));}
}
function renderMessages(){
	queuePostNavigation();
  if(typeof hideReactionTooltip==='function')hideReactionTooltip();
  if(typeof hideMessageMenu==='function')hideMessageMenu();
  const list=$('message-list');list.replaceChildren();let lastDay='';const query=$('message-search').value.toLowerCase();
  const replyCounts=new Map();for(const p of posts.values())if(p.root_id&&!p.delete_at)replyCounts.set(p.root_id,(replyCounts.get(p.root_id)||0)+1);
  for(const id of order){const p=posts.get(id);if(!p||p.delete_at||(query&&!p.message.toLowerCase().includes(query)))continue;
    const day=new Date(p.create_at).toLocaleDateString('ru-RU',{day:'numeric',month:'long',year:'numeric'});if(day!==lastDay){const d=document.createElement('div');d.className='day';d.textContent=day;list.append(d);lastDay=day;}
    const own=p.user_id===me.id;const row=document.createElement('div');row.id='post-'+p.id;row.className='message-row'+(own?' own':'');attachMessageMenu(row,p);if(!own){const av=document.createElement('div');av.className='avatar';avatar(av,userName(p.user_id),p.user_id);row.append(av);}
    const bubble=document.createElement('div');bubble.className='bubble';if(!own){const name=document.createElement('div');name.className='author';name.textContent=userName(p.user_id);bubble.append(name);}
    if(p.root_id){const parentID=discussionParentID(p);const context=document.createElement('button');context.type='button';context.className='reply-context';context.textContent=messagePreview(posts.get(parentID)?.message||discussion?.rows.get(parentID)?.message||'Исходное сообщение');context.title='Перейти к исходному сообщению';context.onclick=()=>jumpToPost(parentID);bubble.append(context);}
    const body=document.createElement('div');body.className='message-body';renderMarkdown(body,p.message||'');bubble.append(body);
    for(const fid of p.file_ids||[])renderAttachment(bubble,fid,p.metadata?.files?.find(f=>f.id===fid));
    messageActions(bubble,p);const meta=document.createElement('div');meta.className='meta';const rb=document.createElement('button');rb.className='reply-button';rb.textContent='Ответить';rb.onclick=()=>{reply=p;$('reply-text').textContent=userName(p.user_id)+': '+messagePreview(p.message);$('reply-bar').hidden=false;$('message').focus();};const time=document.createElement('span');time.textContent=(p.edit_at?'изм. · ':'')+formatTime(p.create_at);meta.append(time);if(own)renderChecks(meta,p);appendDiscussionButton(bubble,p,replyCounts,meta);bubble.append(meta);const group=document.createElement('div');group.className='message-bubble-group';group.append(bubble);const reactions=bubble.querySelector('.reactions');if(reactions)group.append(reactions);row.append(group);if(!own)appendQuickActions(row,p);list.append(row);
  }
  if(!list.children.length){const p=document.createElement('div');p.className='day';p.textContent=query?'Ничего не найдено':'Здесь пока нет сообщений';list.append(p);}
}
function attachmentName(disposition){
  const encoded=/filename\*\s*=\s*UTF-8''([^;]+)/i.exec(disposition);
  if(encoded)try{return decodeURIComponent(encoded[1]);}catch{}
  const match=/filename\s*=\s*(?:"([^"]+)"|([^;]+))/i.exec(disposition);
  return match?.[1]||match?.[2]?.trim();
}
async function readAttachment(id,hint,forward=false){
  const path='files/'+encodeURIComponent(id);
  let info=hint||{};
  if(!info.name||info.size==null){
    try{info={...info,...await mm(path+'/info')};}
    catch(e){
      // На некоторых серверах доступен сам файл, но нет отдельного описания.
      if(![403,404,405].includes(e.status))throw e;
    }
  }
  if(forward){
    const error=attachmentLimitError([info]);
    if(error)throw Error(error);
  }
  let response;
  try{response=await mm(path,{binary:true});}
  catch(e){
    if(e.status===403)throw Error('Сервер запретил скачивание файла (HTTP 403).');
    if(e.status===404)throw Error('Файл недоступен на сервере (HTTP 404).');
    throw e;
  }
  const name=info.name||attachmentName(response.headers.get('Content-Disposition'))||'Вложение';
  let blob;
  try{blob=await response.blob();}
  catch{throw Error('Соединение прервано при получении файла «'+name+'»');}
  if(Number.isSafeInteger(info.size)&&info.size!==blob.size){
    throw Error('Размер файла «'+name+'» не совпадает с указанным на сервере. Повторите скачивание.');
  }
  return new File([blob],name,{type:info.mime_type||blob.type||'application/octet-stream'});
}
async function downloadFile(id,button,hint){
  if(demo){toast('Демонстрационное вложение');return;}
  const label=button.textContent;
  button.disabled=true;
  button.textContent='Скачивание…';
  try{
    const file=await readAttachment(id,hint);
    const url=URL.createObjectURL(file);
    const link=document.createElement('a');
    link.href=url;
    link.download=file.name;
    document.body.append(link);
    link.click();
    link.remove();
    setTimeout(()=>URL.revokeObjectURL(url),60000);
  }catch(e){toast('Не удалось скачать: '+errorText(e));}
  finally{button.disabled=false;button.textContent=label;}
}
$('composer').onsubmit=async e=>{e.preventDefault();if(busy||!current)return;const text=$('message').value.trim();if(!text&&!files.length)return;const target=current,gen=generation,root=reply?(reply.root_id||reply.id):'',selected=[...files],replyProps=discussionReplyProps(reply);busy=true;$('send').disabled=true;
  const progress=$('send-progress'),bar=$('send-bar'),percent=$('send-percent');
  const cancel=$('cancel-upload');
  const controller=new AbortController();
  function hideUpload(){
    progress.hidden=true;
    cancel.hidden=true;
    cancel.onclick=null;
  }
  try{
    let ids=[];
    if(!demo&&selected.length){
      progress.hidden=false;
      cancel.hidden=false;
      cancel.onclick=()=>{
        controller.abort();
        attachmentDrafts.delete(target.id);
        if(current?.id===target.id){
          files=[];
          renderFiles();
        }
      };
      percent.textContent='0%';
      bar.value=0;
      $('chat-status').textContent='Подготовка файлов…';
      ids=await uploadAttachments(target.id,selected,(index,total,fraction)=>{
        bar.value=Math.floor(fraction*100);
        percent.textContent=bar.value+'%';
        progress.hidden=fraction===1;
        $('chat-status').textContent=fraction===1
          ?'Ожидаем подтверждение загрузки'
          :'Загрузка файла '+index+' из '+total+'…';
      },controller.signal);
      controller.signal.throwIfAborted();
      hideUpload();
    }
    $('chat-status').textContent='Отправка сообщения…';
    let p;if(demo){p={id:'local'+Date.now(),channel_id:target.id,user_id:me.id,message:text,create_at:Date.now(),root_id:root,props:replyProps,file_ids:selected.map((_,i)=>'demo'+i)};demoStore.get(target.id).push(p);}else p=await post('posts',{channel_id:target.id,message:text,root_id:root,props:replyProps,file_ids:ids});
    syncDiscussionPost(p);drafts.delete(target.id);attachmentDrafts.delete(target.id);if(gen===generation){resetMessageScroll();$('message').value='';$('message').style.height='auto';updateComposerPreview();reply=null;files=[];$('reply-bar').hidden=true;renderFiles();notePostChange(p.id);posts.set(p.id,p);order=[...posts.values()].sort((a,b)=>a.create_at-b.create_at).map(p=>p.id);renderMessages();$('messages').scrollTop=$('messages').scrollHeight;target._preview=text||'Вложение';target.last_post_at=p.create_at;renderChannels();}
  }catch(e){
    toast(controller.signal.aborted?'Загрузка остановлена. Сообщение не отправлено.':'Не удалось отправить: '+errorText(e));
  }finally{
    hideUpload();
    busy=false;
    $('send').disabled=false;
    $('chat-status').textContent='';
  }
};
$('message').onkeydown=e=>{if(formatShortcut(e)||emojiSuggestionKey(e)||mentionKey(e))return;if(e.key==='Enter'&&!e.shiftKey&&!e.isComposing){e.preventDefault();$('composer').requestSubmit();}};
$('message').oninput=()=>{const el=$('message');el.style.height='auto';el.style.height=Math.min(el.scrollHeight,160)+'px';};
$('attach').onclick=()=>$('file-input').click();
$('file-input').onchange=()=>{queueAttachments([...$('file-input').files]);$('file-input').value='';};
function renderFiles(){$('attachments').replaceChildren();files.forEach((f,i)=>{const span=document.createElement('span');span.className='attachment-chip';span.append(document.createTextNode(f.name));const b=document.createElement('button');b.textContent='×';b.title='Убрать файл';b.onclick=()=>{files.splice(i,1);renderFiles();};span.append(b);$('attachments').append(span);});}
$('cancel-reply').onclick=()=>{reply=null;$('reply-bar').hidden=true;};
$('older').onclick=async()=>{try{await loadPosts(true);}catch(e){toast(errorText(e));}};
function updateChatSearch(){ $('clear-chat-search').hidden=!$('chat-search').value;renderChannels(); }
$('chat-search').oninput=updateChatSearch;
$('clear-chat-search').onclick=()=>{$('chat-search').value='';updateChatSearch();$('chat-search').focus();};
$('team-select').onchange=async()=>{closeDiscussion();++generation;current=null;$('chat').hidden=true;$('empty').hidden=false;$('app').classList.remove('chat-open');saveViewState();try{await loadChannels();}catch(e){toast(errorText(e));}};
$('all-filter').onclick=()=>setFilter('all');$('direct-filter').onclick=()=>setFilter('direct');
function setFilter(f,persist=true,folder=''){
  filter=f;
  activeFolder=folder;
  updateChatView();
  renderChannels();
  if(persist)saveViewState();
}
$('refresh').onclick=async()=>{try{await loadChannels();await loadPosts();}catch(e){toast(errorText(e));}};
$('back').onclick=()=>$('app').classList.remove('chat-open');
$('theme').onclick=()=>{document.body.classList.toggle('dark');localStorage.setItem('theme',document.body.classList.contains('dark')?'dark':'light');saveTheme();};
$('search-toggle').onclick=()=>{$('message-search-bar').hidden=!$('message-search-bar').hidden;if(!$('message-search-bar').hidden)$('message-search').focus();};
$('message-search').oninput=renderMessages;
$('clear-search').onclick=()=>{$('message-search').value='';$('message-search-bar').hidden=true;renderMessages();};
function reset(){closeDiscussion();clearCustomEmoji();resetUploadLimits();resetMessageScroll();clearSavedMessages();hideReactionTooltip();clearChatListSettings();resetViewSession();resetFormatting();clearAlerts();clearAdvanced();hideMentions();stopRealtime();clearAvatarCache();++generation;me=null;current=null;posts.clear();channels=[];teams=[];users.clear();drafts.clear();attachmentDrafts.clear();files=[];reply=null;demo=false;$('app').hidden=true;$('login-screen').hidden=false;$('people-dialog').close();$('chat').hidden=true;$('empty').hidden=false;$('app').classList.remove('chat-open');}
$('logout').onclick=async()=>{try{await api('logout',{method:'POST'});reset();}catch(e){toast(errorText(e));}};
$('new-chat').onclick=()=>{$('people-dialog').showModal();$('people-search').focus();};
$('close-people').onclick=()=>$('people-dialog').close();
$('people-search').oninput=()=>{clearTimeout(searchTimer);const term=$('people-search').value.trim();if(term.length<2){$('people-results').textContent='Введите хотя бы 2 символа';return;}searchTimer=setTimeout(async()=>{try{const result=demo?[...users.values()].filter(u=>u.id!==me.id&&userName(u.id).toLowerCase().includes(term.toLowerCase())):await post('users/search',{term,limit:30,allow_inactive:false});if($('people-search').value.trim()!==term)return;$('people-results').replaceChildren();for(const u of result.filter(u=>u.id!==me.id)){users.set(u.id,u);const b=document.createElement('button');b.className='channel';const av=document.createElement('div');av.className='avatar';avatar(av,userName(u.id),u.id);const label=document.createElement('span');label.textContent=userName(u.id)+' · @'+u.username;b.append(av,label);b.onclick=async()=>{try{let c=channels.find(c=>c.type==='D'&&c.name.split('__').includes(u.id));if(!c){c=demo?{id:'dm'+u.id,name:me.id+'__'+u.id,type:'D'}:await post('channels/direct',[me.id,u.id]);channels.push(c);if(demo)demoStore.set(c.id,[]);}$('people-dialog').close();await selectChannel(c);}catch(e){toast(errorText(e));}};$('people-results').append(b);}if(!$('people-results').children.length)$('people-results').textContent='Пользователи не найдены';}catch(e){toast(errorText(e));}},350);};
setInterval(()=>{api('ping').catch(()=>{});},20000);api('ping').catch(()=>{});
const demoStore=new Map();
function demoPosts(id){const values=demoStore.get(id)||[];values.forEach(p=>p.channel_id=id);return{order:values.map(p=>p.id).reverse(),posts:Object.fromEntries(values.map(p=>[p.id,p]))};}
$('demo').onclick=async()=>{demo=true;me={id:'me',username:'alex',first_name:'Александр'};users.set('me',me);users.set('anna',{id:'anna',username:'anna',first_name:'Анна',last_name:'Морозова'});users.set('ivan',{id:'ivan',username:'ivan',first_name:'Иван',last_name:'Петров'});teams=[{id:'team',display_name:'Команда Telegrammost'}];const now=Date.now();channels=[{id:'general',name:'town-square',display_name:'Общий чат',type:'O',team_id:'team',header:'Место для идей, новостей и хороших разговоров',last_post_at:now,_preview:'Анна: Отлично, давайте обсудим здесь 👋'},{id:'design',name:'design',display_name:'Дизайн и идеи',type:'O',team_id:'team',header:'Делаем сложное простым',last_post_at:now-600000,_preview:'Новый интерфейс уже готов к знакомству'},{id:'anna-dm',name:'anna__me',type:'D',last_post_at:now-3600000,_preview:'Привет! Как продвигается проект?'},{id:'dev',name:'development',display_name:'Разработка',type:'P',team_id:'team',last_post_at:now-7200000,_preview:'Go + Mattermost API v4'}];demoStore.clear();
  demoStore.set('general',[{id:'p1',user_id:'anna',message:'Всем привет! 👋\nДобро пожаловать в наш новый чат. Здесь всё знакомо: каналы, личные сообщения и команда рядом.',create_at:now-600000},{id:'p2',user_id:'ivan',message:'Очень нравится, как получилось. Чистый интерфейс, ничего лишнего.',create_at:now-480000},{id:'p3',user_id:'me',message:'И при этом работаем с нашим сервером Mattermost 🚀',create_at:now-360000},{id:'p4',user_id:'anna',message:'Отлично, давайте обсудим здесь 👋\nМожно отправлять файлы, отвечать на сообщения и переключать тему.',create_at:now-180000}]);demoStore.set('design',[{id:'d1',user_id:'ivan',message:'Новый интерфейс уже готов к знакомству ✨',create_at:now-600000}]);demoStore.set('anna-dm',[{id:'a1',user_id:'anna',message:'Привет! Как продвигается проект?',create_at:now-3600000}]);demoStore.set('dev',[{id:'v1',user_id:'ivan',message:'Клиент получает события Mattermost через WebSocket. Новые сообщения появляются сразу.',create_at:now-7200000}]);await start();await selectChannel(channels[0]);};
