'use strict';

// The Mattermost token stays in Go. The local, authenticated stream carries
// sanitized WebSocket events into the embedded UI.
let streamController=null,streamEpoch=0,eventChain=Promise.resolve();
let refreshTimer=null,refreshBusy=false,wantChannels=false,wantPosts=false;
const avatarCache=new Map();

function clearAvatarCache(userID=null){
  if(!userID&&typeof clearMediaCache==='function')clearMediaCache();
  for(const [key,entry]of avatarCache){if(!userID||entry.userID===userID){entry.invalidated=true;if(entry.url)URL.revokeObjectURL(entry.url);avatarCache.delete(key);}}
}
function attachUserAvatar(el,userID,name){
  if(demo||!me||!userID)return;
  const user=users.get(userID);const key=me.id+':'+userID+':'+(user?.last_picture_update||0);el.dataset.avatarKey=key;
  let entry=avatarCache.get(key);
  if(!entry){
    entry={userID,url:null,invalidated:false,promise:null};avatarCache.set(key,entry);
    entry.promise=(async()=>{
      try{
        const res=await mm('users/'+encodeURIComponent(userID)+'/image?_='+(user?.last_picture_update||0),{binary:true});
        const blob=await res.blob();if(entry.invalidated||blob.size>5*1024*1024||!/^image\/(png|jpeg|webp|gif)$/i.test(blob.type))return null;
        entry.url=URL.createObjectURL(blob);return entry.url;
      }catch{return null;}
    })();
  }
  entry.promise.then(src=>{
    if(!src||entry.invalidated||el.dataset.avatarKey!==key)return;
    const img=document.createElement('img');img.alt=name;img.className='user-avatar-image';img.src=src;img.decoding='async';
    img.onload=()=>{if(el.dataset.avatarKey===key&&!entry.invalidated)el.replaceChildren(img);};
    img.onerror=()=>img.remove();el.append(img);
  });
}
function channelAvatar(el,c){
  const uid=c.type==='D'?c.name.split('__').find(id=>id!==me.id):null;
  avatar(el,channelName(c),uid);
  if(c.type==='O'||c.type==='P')el.textContent=c.type==='P'?'⌑':'#';
}
function refreshUserAvatars(id){
  clearAvatarCache(id);renderChannels();if(current){channelAvatar($('chat-avatar'),current);renderMessages();}
  avatar($('me-avatar'),me.first_name||me.username,me.id);
}
function stopRealtime(){
  streamEpoch++;streamController?.abort();streamController=null;clearTimeout(refreshTimer);refreshTimer=null;
  wantChannels=false;wantPosts=false;eventChain=Promise.resolve();
}
function startRealtime(){
  stopRealtime();if(demo||!me)return;const epoch=streamEpoch;streamController=new AbortController();
  readEventStream(epoch,streamController.signal);
}
function transportStatus(state){
  const labels={connecting:'WebSocket · подключение…',connected:'WebSocket · подключено',reconnecting:'WebSocket · переподключение…',offline:'WebSocket недоступен',signed_out:'Выполните вход'};
  $('connection').textContent=labels[state]||'WebSocket';
}
async function readEventStream(epoch,signal){
  while(!signal.aborted&&epoch===streamEpoch&&me&&!demo){
    try{
      const res=await fetch('/api/events',{headers:{'X-App-Key':appKey},signal,cache:'no-store'});
      if(res.status===401){toast('Сессия истекла. Войдите снова.');reset();return;}
      if(!res.ok||!res.body)throw Error('Event stream unavailable');
      const reader=res.body.getReader(),decoder=new TextDecoder();let pending='';
      try{for(;;){const chunk=await reader.read();if(chunk.done)break;pending+=decoder.decode(chunk.value,{stream:true});
        let boundary;while((boundary=pending.indexOf('\n\n'))!==-1){const frame=pending.slice(0,boundary);pending=pending.slice(boundary+2);const data=frame.split('\n').filter(line=>line.startsWith('data: ')).map(line=>line.slice(6)).join('\n');if(!data)continue;
          const event=JSON.parse(data);eventChain=eventChain.then(()=>applyLiveEvent(event,epoch)).catch(e=>{if(epoch===streamEpoch)toast('Не удалось обновить переписку: '+errorText(e));});
        }
      }}finally{reader.releaseLock();}
      if(!signal.aborted)throw Error('Event stream closed');
    }catch(e){if(signal.aborted||epoch!==streamEpoch)return;$('connection').textContent='Восстанавливаем связь с приложением…';await new Promise(resolve=>setTimeout(resolve,1000));}
  }
}
function requestLiveRefresh(includePosts=false){
  wantChannels=true;wantPosts=wantPosts||includePosts;
  if(!refreshTimer&&!refreshBusy)refreshTimer=setTimeout(flushLiveRefresh,100);
}
async function flushLiveRefresh(){
  refreshTimer=null;if(refreshBusy||!me||demo)return;
  if(loading){refreshTimer=setTimeout(flushLiveRefresh,100);return;}
  refreshBusy=true;const epoch=streamEpoch,channelsWanted=wantChannels,postsWanted=wantPosts;wantChannels=false;wantPosts=false;
  try{
    if(channelsWanted)await loadChannels();
    if(epoch!==streamEpoch)return;
    if(postsWanted&&current)await loadPosts();
    if(current&&current._unread>0&&document.hasFocus()&&!document.hidden)await markChannelRead(current);
  }catch(e){if(epoch===streamEpoch)toast('Не удалось синхронизировать чаты: '+errorText(e));}
  finally{refreshBusy=false;if(wantChannels||wantPosts)requestLiveRefresh(wantPosts);}
}
function renderLiveMessages(wasBottom,oldScroll){
  const box=$('messages');renderMessages();lastSignature='';
  box.scrollTop=wasBottom?box.scrollHeight:oldScroll;
}
async function applyLiveEvent(event,epoch){
  if(epoch!==streamEpoch||!me||demo)return;
  if(event.type==='desktop_visibility'){nativeAppVisible=!!event.data?.visible;if(nativeAppVisible){requestLiveRefresh(true);refreshPresence(true);checkClickedNotification();}return;}
  if(event.type==='external_link_result'){if(event.data?.ok===false)toast(event.data.message||'Не удалось открыть ссылку');return;}
  if(event.type==='notification_click'){checkClickedNotification();return;}
  if(event.type==='emoji_changed'){customEmojiLoadedAt=0;await loadCustomEmoji();return;}
  if(event.type==='status_change'){updatePresence(event.data);return;}
  if(event.type==='transport'){transportStatus(event.data?.state);return;}
  if(event.type==='auth_expired'){toast('Сессия истекла. Войдите снова.');reset();return;}
  if(event.type==='saved_messages_changed'){await refreshSavedMessageIDs();if($('saved-messages-dialog').open)await loadSavedMessages(true);return;}
  if(event.type==='resync'){requestLiveRefresh(true);refreshPresence(true);refreshSavedMessageIDs();return;}
  if(event.type==='user_updated'){
    const u=event.data?.user;if(u?.id){users.set(u.id,{...users.get(u.id),...u});if(u.id===me.id)me={...me,...u};refreshUserAvatars(u.id);}return;
  }
  if(['posted','post_edited','post_deleted'].includes(event.type)){
    const p=event.data?.post;if(!p?.id)return;
    syncDiscussionPost(event.type==='post_deleted'?{...p,delete_at:p.delete_at||Date.now()}:p);
    if(!users.has(p.user_id))hydrate([p.user_id]).then(()=>{if(epoch===streamEpoch){renderChannels();if(current?.id===(p.channel_id||event.channel_id)){const box=$('messages');renderLiveMessages(box.scrollHeight-box.scrollTop-box.clientHeight<100,box.scrollTop);}}}).catch(()=>{});
    if(event.type==='posted'&&hiddenChats.has(p.channel_id||event.channel_id))revealChat(p.channel_id||event.channel_id);
    const c=channels.find(c=>c.id===(p.channel_id||event.channel_id));
    if(c&&event.type==='posted'){c._preview=p.message||'Вложение';c.last_post_at=Math.max(c.last_post_at||0,p.create_at||0);if(p.user_id!==me.id&&!(current?.id===c.id&&nativeAppVisible&&document.hasFocus()&&!document.hidden))c._unread=(c._unread||0)+1;}
    if(current?.id===(p.channel_id||event.channel_id)){
      const box=$('messages'),bottom=box.scrollHeight-box.scrollTop-box.clientHeight<100,scroll=box.scrollTop,old=posts.get(p.id);
      notePostChange(p.id);
      if(event.type==='post_deleted'||p.delete_at)posts.delete(p.id);
      else if(event.type==='posted'||old){if(old?.metadata&&!p.metadata)p.metadata=old.metadata;posts.set(p.id,p);}
      order=[...posts.values()].sort((a,b)=>a.create_at-b.create_at).map(p=>p.id);
      renderLiveMessages(bottom,scroll);
      if(old?.is_pinned!==p.is_pinned)loadPinned(current);
      if(document.hasFocus()&&!document.hidden)markChannelRead(current).catch(e=>toast(errorText(e)));
    }
    renderChannels();requestLiveRefresh();return;
  }
  if(event.type==='reaction_added'||event.type==='reaction_removed'){
    const r=event.data?.reaction,p=posts.get(r?.post_id);if(!p)return;
    notePostChange(p.id);let list=(p.metadata?.reactions||[]).filter(x=>x.user_id!==r.user_id||x.emoji_name!==r.emoji_name);
    if(event.type==='reaction_added')list.push(r);p.metadata={...p.metadata,reactions:list};p.has_reactions=!!list.length;
    const box=$('messages');renderLiveMessages(box.scrollHeight-box.scrollTop-box.clientHeight<100,box.scrollTop);return;
  }
  if(event.type==='channel_updated'){
    const c=event.data?.channel;if(c?.id){const old=channels.find(x=>x.id===c.id);if(old)Object.assign(old,c);if(current?.id===c.id){Object.assign(current,c);$('chat-name').textContent=channelName(current);$('chat-description').textContent=current.header||'Канал Mattermost';renderTopic(current);}}
  }
  if(['post_pinned','post_unpinned'].includes(event.type)&&current&&(!event.channel_id||event.channel_id===current.id))loadPinned(current);
  requestLiveRefresh();
}

// Start only after all feature handlers and the live transport are defined.
restoreSession();
