'use strict';
let chatFolders=new Map(),activeFolder='';
function updateFolders(folders){
  chatFolders=folders;
  const names=[...new Set(folders.values())].sort((a,b)=>a.localeCompare(b,'ru'));
  const rail=$('folder-rail');
  rail.replaceChildren(...names.map(name=>{
    const button=$('folder-button').content.firstElementChild.cloneNode(true);
    button.dataset.folder=name;
    button.title=name;
    button.querySelector('small').textContent=name;
    button.onclick=()=>{
      chatView='all';
      $('chat-search').value='';
      $('clear-chat-search').hidden=true;
      setFilter('all',true,name);
    };
    return button;
  }));
  $('folder-options').replaceChildren(...names.map(name=>new Option(name,name)));
  if(!names.includes(activeFolder))activeFolder='';
  updateChatView();
}
function chooseFolder(chat){
  const dialog=$('folder-dialog'),input=$('folder-name');
  input.value=chatFolders.get(chat.id)||'';
  $('folder-clear').hidden=!input.value;
  $('folder-cancel').onclick=()=>dialog.close();
  async function save(name){
    dialog.close();
    await changeChatList(chat.id,'folder',name);
  }
  $('folder-clear').onclick=()=>save('');
  $('folder-form').onsubmit=e=>{
    e.preventDefault();
    if(input.value.trim())save(input.value.trim());
    else input.focus();
  };
  dialog.showModal();
  input.select();
}
const revealingChats=new Set();
let pinnedChats=new Set(),hiddenChats=new Set(),chatListVersion=0,chatListPending=0,chatListQueue=Promise.resolve(),chatMenuTrigger=null,removeChatTarget=null,leavingChat=false;
function clearChatListSettings(){chatListVersion++;activeFolder="";updateFolders(new Map());$("folder-dialog").close();revealingChats.clear();pinnedChats.clear();hiddenChats.clear();hideChatMenu();$('remove-chat-dialog').close();removeChatTarget=null;}
async function loadChatListSettings(){
  clearChatListSettings();if(demo)return;const version=chatListVersion;
  try{const state=await api('chat-list');if(version===chatListVersion){pinnedChats=new Set(state.pinned||[]);hiddenChats=new Set(state.hidden||[]);updateFolders(new Map(Object.entries(state.folders||{})));}}
  catch(e){toast('Не удалось загрузить закреплённые чаты: '+errorText(e));}
}
function changeChatList(id,action,folder){
  const version=chatListVersion;chatListPending++;
  const work=chatListQueue.then(async()=>{
    if(version!==chatListVersion||!me)return;
    if(demo){
      if(action==='folder'){
        if(folder)chatFolders.set(id,folder);
        else chatFolders.delete(id);
        updateFolders(chatFolders);
      }
      if(action==='pin')pinnedChats.add(id);if(action==='unpin'||action==='hide')pinnedChats.delete(id);if(action==='hide')hiddenChats.add(id);if(action==='show')hiddenChats.delete(id);}
    else{const state=await api('chat-list',{method:'POST',body:JSON.stringify({channel_id:id,action,folder})});if(version!==chatListVersion)return;pinnedChats=new Set(state.pinned||[]);hiddenChats=new Set(state.hidden||[]);updateFolders(new Map(Object.entries(state.folders||{})));}
    renderChannels();return true;
  }).catch(e=>{if(version===chatListVersion)toast('Не удалось сохранить список чатов: '+errorText(e));return false;}).finally(()=>{chatListPending--;});
  chatListQueue=work;return work;
}
function revealChat(id){
 if(!hiddenChats.has(id)||revealingChats.has(id))return;
 const version=chatListVersion;revealingChats.add(id);return changeChatList(id,'show').finally(()=>{if(version===chatListVersion)revealingChats.delete(id);});
}
function chatPinIcon(){const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');svg.setAttribute('viewBox','0 0 24 24');svg.setAttribute('aria-hidden','true');const path=document.createElementNS(svg.namespaceURI,'path');path.setAttribute('d','M8 3h8l-1 6 3 3v2H6v-2l3-3-1-6M12 14v7');svg.append(path);return svg;}
function chatMenuItems(c){
  const pending=chatListPending>0||leavingChat;
  return [
    {label:pinnedChats.has(c.id)?'Открепить из списка':'Закрепить в списке',icon:pinnedChats.has(c.id)?'unpin':'pin',action:()=>changeChatList(c.id,pinnedChats.has(c.id)?'unpin':'pin'),disabled:pending},
    {label:favorites.has(c.id)?'Убрать из избранного':'В избранное',icon:favorites.has(c.id)?'starRemove':'star',action:()=>toggleFavorite(c),disabled:favoriteSaving},
    {label:'Папка чата…',icon:'folder',action:()=>chooseFolder(c),disabled:pending},
    {label:channelNotificationsDisabled(c.id)?'Включить уведомления':'Отключить уведомления',icon:channelNotificationsDisabled(c.id)?'bell':'bellOff',action:()=>toggleChatNotifications(c),disabled:alertSaving},
    {separator:true},
    {label:['D','G'].includes(c.type)?'Убрать из списка':'Покинуть канал',icon:['D','G'].includes(c.type)?'archive':'leave',danger:true,action:()=>askRemoveChat(c),disabled:pending||busy&&current?.id===c.id}
  ];
}
function hideChatMenu(restore=false){const menu=$('chat-context-menu');if(menu)menu.hidden=true;if(restore&&chatMenuTrigger?.isConnected)chatMenuTrigger.focus({preventScroll:true});chatMenuTrigger=null;}
function showChatMenu(c,x,y,trigger){
  hideMessageMenu();hideChatMenu();if(!me)return;const menu=$('chat-context-menu');menu.replaceChildren();chatMenuTrigger=trigger;
  for(const item of chatMenuItems(c)){
    const node=document.createElement(item.separator?'div':'button');
    if(item.separator){node.className='context-separator';node.setAttribute('role','separator');}
    else{node.type='button';node.className='context-item'+(item.danger?' danger':'');node.setAttribute('role','menuitem');fillContextMenuItem(node,item);node.disabled=!!item.disabled;node.onclick=()=>{hideChatMenu();item.action();};}
    menu.append(node);
  }
  menu.hidden=false;const r=menu.getBoundingClientRect();menu.style.left=Math.max(6,Math.min(x,innerWidth-r.width-6))+'px';menu.style.top=Math.max(6,Math.min(y,innerHeight-r.height-6))+'px';menu.querySelector('button:not(:disabled)')?.focus({preventScroll:true});
}
function attachChatMenu(row,c,button){
  row.dataset.channelId=c.id;button.setAttribute('aria-haspopup','menu');
  row.oncontextmenu=e=>{e.preventDefault();e.stopPropagation();showChatMenu(c,e.clientX,e.clientY,button);};
  row.addEventListener('keydown',e=>{if(e.key==='ContextMenu'||e.shiftKey&&e.key==='F10'){e.preventDefault();const r=button.getBoundingClientRect();showChatMenu(c,r.left+30,r.top+20,button);}});
}
$('chat-context-menu').addEventListener('keydown',e=>{const buttons=[...$('chat-context-menu').querySelectorAll('button:not(:disabled)')],index=buttons.indexOf(document.activeElement);if(e.key==='Escape'){e.preventDefault();hideChatMenu(true);}else if(['ArrowDown','ArrowUp','Home','End'].includes(e.key)){e.preventDefault();const next=e.key==='Home'?0:e.key==='End'?buttons.length-1:(index+(e.key==='ArrowDown'?1:-1)+buttons.length)%buttons.length;buttons[next]?.focus();}});
document.addEventListener('pointerdown',e=>{if(!$('chat-context-menu').contains(e.target))hideChatMenu();});document.addEventListener('scroll',e=>{if(!$('chat-context-menu').contains(e.target))hideChatMenu();},true);addEventListener('resize',()=>hideChatMenu());addEventListener('blur',()=>hideChatMenu());
function askRemoveChat(c){
  removeChatTarget=c;const hide=['D','G'].includes(c.type);$('remove-chat-title').textContent=hide?'Убрать переписку из списка?':'Покинуть канал?';
  $('remove-chat-description').textContent=hide?`«${channelName(c)}» будет скрыт только в этом клиенте. История сохранится. Переписка будет доступна через поиск и снова появится при новом сообщении.`:`Вы покинете «${channelName(c)}». Канал и сообщения останутся у остальных участников.`+(c.type==='P'?' Для возвращения в приватный канал может потребоваться приглашение.':'');
  $('remove-chat-confirm').textContent=hide?'Убрать из списка':'Покинуть';$('remove-chat-error').textContent='';$('remove-chat-dialog').showModal();$('remove-chat-cancel').focus();
}
function closeRemovedChat(c){
  if(current?.id!==c.id)return;drafts.set(c.id,$('message').value);if(files.length)attachmentDrafts.set(c.id,[...files]);
  closeDiscussion();
  ++generation;current=null;posts.clear();order=[];files=[];reply=null;resetFormatting();hideMentions();renderFiles();$('chat').hidden=true;$('empty').hidden=false;$('app').classList.remove('chat-open');saveViewState();signalActivity();
}
$('remove-chat-cancel').onclick=()=>$('remove-chat-dialog').close();
$('remove-chat-dialog').addEventListener('cancel',e=>{if(leavingChat)e.preventDefault();});
$('remove-chat-dialog').addEventListener('close',()=>{if(!leavingChat)removeChatTarget=null;});
$('remove-chat-confirm').onclick=async()=>{
  const c=removeChatTarget;if(!c||leavingChat)return;leavingChat=true;const version=chatListVersion;$('remove-chat-confirm').disabled=true;$('remove-chat-cancel').disabled=true;
  try{
    if(['D','G'].includes(c.type)){if(!await changeChatList(c.id,'hide'))throw Error('Не удалось убрать переписку из списка');}
    else{if(!demo)await api('chat-leave',{method:'POST',body:JSON.stringify({channel_id:c.id})});if(version!==chatListVersion)return;channels=channels.filter(item=>item.id!==c.id);await changeChatList(c.id,'unpin');}
    if(version!==chatListVersion)return;closeRemovedChat(c);renderChannels();$('remove-chat-dialog').close();removeChatTarget=null;
  }catch(e){if(version===chatListVersion)$('remove-chat-error').textContent=errorText(e);}
  finally{leavingChat=false;$('remove-chat-confirm').disabled=false;$('remove-chat-cancel').disabled=false;}
};
