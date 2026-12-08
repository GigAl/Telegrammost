'use strict';
let savedMessageIDs=new Set(),savedMessageRows=new Map();
const savingMessages=new Set();
let savedEpoch=0,savedRevision=0,savedRequest=0,savedListVersion=0,savedLoaded=false,savedPage=-1,savedHasMore=false,savedListBusy=false;
function clearSavedMessages(){
  savedEpoch++;savedRequest++;savedListVersion++;savedRevision++;
  savedMessageIDs.clear();savedMessageRows.clear();savingMessages.clear();savedLoaded=false;savedPage=-1;savedHasMore=false;savedListBusy=false;
  $('saved-messages-dialog').close();$('saved-messages-list').replaceChildren();
}
function savedBookmarkIcon(){
  const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');svg.setAttribute('viewBox','0 0 24 24');svg.setAttribute('aria-hidden','true');
  const path=document.createElementNS(svg.namespaceURI,'path');path.setAttribute('d','M6 4a1 1 0 0 1 1-1h10a1 1 0 0 1 1 1v17l-6-4-6 4Z');svg.append(path);return svg;
}
function appendSavedMessagesShortcut(){
  const button=document.createElement('button');button.type='button';button.id='saved-messages-open';button.className='saved-messages-shortcut';
  const icon=document.createElement('span');icon.className='saved-shortcut-icon';icon.append(savedBookmarkIcon());
  const text=document.createElement('span');text.className='channel-text';const title=document.createElement('strong');title.textContent='Избранные сообщения';
  text.append(title);button.append(icon,text);
  if(savedMessageIDs.size){const count=document.createElement('span');count.className='saved-count';count.textContent=savedMessageIDs.size;button.append(count);}
  button.onclick=openSavedMessages;button.setAttribute('aria-label','Избранные сообщения');$('channels').append(button);
}
async function refreshSavedMessageIDs(throwOnError=false){
  if(!me)return false;if(demo){savedLoaded=true;return true;}
  const epoch=savedEpoch,revision=savedRevision,request=++savedRequest;
  try{
    const preferences=await api('saved-messages?ids=1');
    if(epoch!==savedEpoch||revision!==savedRevision||request!==savedRequest)return false;
    savedMessageIDs=new Set((preferences||[]).filter(p=>p.category==='flagged_post'&&p.value==='true'&&p.user_id===me.id).map(p=>p.name));savedLoaded=true;renderChannels();return true;
  }catch(e){if(epoch!==savedEpoch)return false;if(throwOnError)throw e;return false;}
}
async function toggleSavedMessage(p,remove=false){
  if(!me||savingMessages.has(p.id))return;
  const epoch=savedEpoch;savingMessages.add(p.id);
  try{
    if(!savedLoaded&&!demo){await refreshSavedMessageIDs(true);if(!savedLoaded)throw Error('Повторите сохранение сообщения');}
    if(epoch!==savedEpoch)return;
    const unsave=remove||savedMessageIDs.has(p.id);savedRevision++;
    if(!demo)await api('saved-messages',{method:unsave?'DELETE':'PUT',body:JSON.stringify({post_id:p.id})});
    if(epoch!==savedEpoch)return;
    savedRevision++;if(unsave){savedMessageIDs.delete(p.id);savedMessageRows.delete(p.id);}else{savedMessageIDs.add(p.id);savedMessageRows.set(p.id,p);}
    savedLoaded=true;renderChannels();toast(unsave?'Сообщение убрано из избранного':'Сообщение сохранено в избранное');
    if($('saved-messages-dialog').open)await loadSavedMessages(true);
  }catch(e){if(epoch===savedEpoch){const message='Не удалось изменить избранное: '+errorText(e);toast(message);if($('saved-messages-dialog').open)$('saved-messages-status').textContent=message;}}
  finally{if(epoch===savedEpoch){savingMessages.delete(p.id);renderSavedMessages();}}
}
async function openSavedMessages(){
  hideMessageMenu();$('saved-messages-dialog').showModal();await loadSavedMessages(true);
}
function savedPostList(data){
  const lists=Array.isArray(data)?data:[data],result=[];
  for(const list of lists||[])for(const id of list?.order||[]){const p=list.posts?.[id];if(p&&!p.delete_at)result.push(p);}
  return result;
}
async function loadSavedMessages(reset=false){
  if(!me||!$('saved-messages-dialog').open||savedListBusy&&!reset)return;
  const epoch=savedEpoch,version=++savedListVersion,next=reset?0:savedPage+1;savedListBusy=true;
  if(reset){savedMessageRows.clear();savedPage=-1;savedHasMore=false;}
  renderSavedMessages();$('saved-messages-status').textContent='Загрузка…';
  try{
    let found;
    if(demo)found=[...demoStore.values()].flat().filter(p=>savedMessageIDs.has(p.id));
    else{await refreshSavedMessageIDs(true);found=savedPostList(await api('saved-messages?page='+next));}
    if(epoch!==savedEpoch||version!==savedListVersion)return;
    await hydrate(found.map(p=>p.user_id));if(epoch!==savedEpoch||version!==savedListVersion)return;
    for(const p of found)savedMessageRows.set(p.id,p);
    savedPage=next;savedHasMore=!demo&&found.length>=50;
    $('saved-messages-status').textContent=savedMessageRows.size?'Показано: '+savedMessageRows.size:'Пока нет сохранённых сообщений';
  }catch(e){if(epoch===savedEpoch&&version===savedListVersion)$('saved-messages-status').textContent='Не удалось загрузить: '+errorText(e);}
  finally{if(epoch===savedEpoch&&version===savedListVersion){savedListBusy=false;renderSavedMessages();}}
}
function renderSavedMessages(){
  if(!$('saved-messages-dialog').open)return;
  const list=$('saved-messages-list');list.replaceChildren();
  for(const p of [...savedMessageRows.values()].sort((a,b)=>b.create_at-a.create_at)){
    const card=document.createElement('article');card.className='saved-message-card';card.dataset.postId=p.id;
    const open=document.createElement('button');open.type='button';open.className='saved-message-content';open.title='Перейти к исходному сообщению';
    const heading=document.createElement('strong');heading.textContent=userName(p.user_id);
    const details=document.createElement('small');const channel=channels.find(c=>c.id===p.channel_id);details.textContent=(channel?channelName(channel)+' · ':'')+new Date(p.create_at).toLocaleString('ru-RU');
    const text=document.createElement('span');text.className='saved-message-text';text.textContent=p.message||'Вложение';
    open.append(heading,details,text);
    if(p.file_ids?.length){const files=document.createElement('small');files.textContent='Вложения: '+p.file_ids.length;open.append(files);}
    const go=document.createElement('span');go.className='saved-message-go';go.textContent='Перейти к сообщению →';open.append(go);
    open.onclick=async()=>{$('saved-messages-dialog').close();await openSavedOriginal(p);};
    const remove=document.createElement('button');remove.type='button';remove.className='icon-button saved-remove';remove.setAttribute('aria-label','Убрать из избранных сообщений');remove.title='Убрать из избранных сообщений';remove.append(savedBookmarkIcon());remove.disabled=savingMessages.has(p.id);remove.onclick=()=>toggleSavedMessage(p,true);
    card.append(open,remove);list.append(card);
  }
  $('saved-messages-more').hidden=!savedHasMore;$('saved-messages-more').disabled=savedListBusy;$('saved-messages-refresh').disabled=savedListBusy;
}
async function openSavedOriginal(p){
  const epoch=savedEpoch;
  try{
    if(!demo){const channel=channels.find(c=>c.id===p.channel_id)||await mm('channels/'+encodeURIComponent(p.channel_id));if(epoch!==savedEpoch)return;
      if(channel.team_id&&channel.team_id!==$('team-select').value&&teams.some(t=>t.id===channel.team_id)){$('team-select').value=channel.team_id;await loadChannels();}
    }
    if(epoch!==savedEpoch)return;
    $('chat-search').value='';chatView='all';setFilter('all',false);await jumpToPost(p.id);if(epoch===savedEpoch)saveViewState();
  }catch(e){if(epoch===savedEpoch)toast('Не удалось открыть сообщение: '+errorText(e));}
}
$('saved-messages-close').onclick=()=>$('saved-messages-dialog').close();
$('saved-messages-dialog').addEventListener('close',()=>{savedListVersion++;savedListBusy=false;});
$('saved-messages-refresh').onclick=()=>loadSavedMessages(true);
$('saved-messages-more').onclick=()=>loadSavedMessages();
addEventListener('focus',()=>{if(me&&!demo&&!document.hidden)refreshSavedMessageIDs();});
