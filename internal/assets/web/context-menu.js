'use strict';
let messageMenuTrigger=null,deleteTarget=null;
const deletingMessages=new Set();
const contextMenuPaths={
  copy:'M9 8h11v13H9z M15 8V3H4v13h5',
  edit:'m15 4 5 5 M4 20l5-1L21 7a2 2 0 0 0-5-5L4 14z',
  trash:'M3 6h18 M9 6V3h6v3 M5 6l1 15h12l1-15 M10 10v7 M14 10v7',
  forward:'m14 4 7 7-7 7v-4H9c-3 0-5 2-6 6 0-8 3-12 11-12z',
  reply:'m10 4-7 7 7 7v-4h5c3 0 5 2 6 6 0-8-3-12-11-12z',
  discussion:'M3 3h6v6H3z M15 15h6v6h-6z M3 15h6v6H3z M6 9v6 M9 6h9v9',
  reaction:'M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0 M8 14a4 4 0 0 0 8 0 M8 9h.01 M16 9h.01',
  bookmark:'M6 3h12v18l-6-4-6 4z',
  bookmarkRemove:'M6 3h12v18l-6-4-6 4z M9 9h6',
  pin:'M8 3h8l-1 6 3 3v2H6v-2l3-3-1-6 M12 14v7',
  unpin:'M16 3l-1 6 3 3v2h-4 M9 9l-3 3v2h4 M12 14v7 M3 3l18 18',
  star:'m12 3 2.8 5.7 6.2.9-4.5 4.4 1.1 6.2-5.6-3-5.6 3 1.1-6.2L3 9.6l6.2-.9z',
  starRemove:'m10 7 2-4 2.8 5.7 6.2.9-4 3.9 M7 9l-4 .6 4.5 4.4-1.1 6.2 5.6-3 5.6 3-.8-4.4 M3 3l18 18',
  bell:'M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9 M10 21h4',
  bellOff:'M18 8a6 6 0 0 0-9-5 M6 6v2c0 7-3 7-3 9h14 M18 12c.5 2 2 3 3 5 M10 21h4 M3 3l18 18',
  folder:'M3 5h7l2 2h9v12H3z',
  archive:'M3 3h18v5H3z M5 8v13h14V8 M9 12h6',
  leave:'M9 4H4v16h5 M10 12h11 m-4-4 4 4-4 4'
};
function fillContextMenuItem(button,item){
  const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');svg.classList.add('context-item-icon');svg.setAttribute('viewBox','0 0 24 24');svg.setAttribute('aria-hidden','true');svg.setAttribute('focusable','false');svg.dataset.icon=item.icon;
  const path=document.createElementNS(svg.namespaceURI,'path');path.setAttribute('d',contextMenuPaths[item.icon]);svg.append(path);
  const label=document.createElement('span');label.textContent=item.label;button.append(svg,label);
}
function messageMenuItems(p,selectedText=''){
  return [
    {label:'Копировать',icon:'copy',action:()=>copyMessage(p,selectedText),disabled:!selectedText&&!p.message},
    {label:'Редактировать',icon:'edit',action:()=>openEditMessage(p),disabled:p.user_id!==me.id||!!p.type},
    {label:'Удалить',icon:'trash',action:()=>askDeleteMessage(p),disabled:p.user_id!==me.id||!!p.type,danger:true},
    {label:'Переслать',icon:'forward',action:()=>openForward(p)},
    {label:'Ответить',icon:'reply',action:()=>beginReply(p)},
    {label:'Дерево обсуждения',icon:'discussion',action:()=>openDiscussion(p)},
    {separator:true},
    {label:'Реакция',icon:'reaction',action:()=>openEmoji(p)},
    {label:savedMessageIDs.has(p.id)?'Убрать из избранных сообщений':'Сохранить в избранное',icon:savedMessageIDs.has(p.id)?'bookmarkRemove':'bookmark',action:()=>toggleSavedMessage(p),disabled:savingMessages.has(p.id)},
    {label:p.is_pinned?'Открепить':'Закрепить',icon:p.is_pinned?'unpin':'pin',action:()=>togglePin(p)}
  ];
}
function hideMessageMenu(restoreFocus=false){
  const menu=$('message-context-menu');if(!menu)return;menu.hidden=true;
  if(restoreFocus&&messageMenuTrigger?.isConnected)messageMenuTrigger.focus({preventScroll:true});messageMenuTrigger=null;
}
function showMessageMenu(p,x,y,trigger){
  const selectedText=selectedMessageText(trigger);
  hideMessageMenu();if(!me||p.delete_at)return;
  const menu=$('message-context-menu');menu.replaceChildren();messageMenuTrigger=trigger;
  for(const item of messageMenuItems(p,selectedText)){
    if(item.separator){const hr=document.createElement('div');hr.className='context-separator';hr.setAttribute('role','separator');menu.append(hr);continue;}
    const button=document.createElement('button');button.type='button';button.setAttribute('role','menuitem');button.className='context-item'+(item.danger?' danger':'');fillContextMenuItem(button,item);button.disabled=!!item.disabled;
    if(button.disabled&&item.danger)button.title='Удалять можно только свои сообщения';
    button.onclick=()=>{hideMessageMenu();item.action();};menu.append(button);
  }
  menu.hidden=false;const bounds=menu.getBoundingClientRect();
  menu.style.left=Math.max(6,Math.min(x,innerWidth-bounds.width-6))+'px';
  menu.style.top=Math.max(6,Math.min(y,innerHeight-bounds.height-6))+'px';
  menu.querySelector('button:not(:disabled)')?.focus({preventScroll:true});
}
function selectedMessageText(row){
  const selection=window.getSelection();
  if(!selection||selection.isCollapsed||!selection.rangeCount)return '';
  const body=row?.querySelector('.message-body');
  if(!body)return '';
  const range=selection.getRangeAt(0);
  if(!body.contains(range.startContainer)||!body.contains(range.endContainer))return '';
  return selection.toString();
}
function attachMessageMenu(row,p){
  row.tabIndex=0;row.setAttribute('aria-haspopup','menu');
  row.oncontextmenu=e=>{e.preventDefault();e.stopPropagation();showMessageMenu(p,e.clientX,e.clientY,row);};
  row.addEventListener('keydown',e=>{
    if(e.key==='ContextMenu'||e.shiftKey&&e.key==='F10'){e.preventDefault();const r=row.getBoundingClientRect();showMessageMenu(p,r.left+Math.min(r.width/2,180),r.top+Math.min(r.height,50),row);}
  });
}
$('message-context-menu').addEventListener('keydown',e=>{
  const menu=$('message-context-menu'),buttons=[...menu.querySelectorAll('button:not(:disabled)')];const index=buttons.indexOf(document.activeElement);
  if(e.key==='Escape'){e.preventDefault();hideMessageMenu(true);}
  else if(['ArrowDown','ArrowUp','Home','End'].includes(e.key)){
    e.preventDefault();const next=e.key==='Home'?0:e.key==='End'?buttons.length-1:(index+(e.key==='ArrowDown'?1:-1)+buttons.length)%buttons.length;buttons[next]?.focus();
  }
});
document.addEventListener('pointerdown',e=>{if(!$('message-context-menu').contains(e.target))hideMessageMenu();});
document.addEventListener('scroll',e=>{if(!$('message-context-menu').contains(e.target))hideMessageMenu();},true);
addEventListener('resize',()=>hideMessageMenu());addEventListener('blur',()=>hideMessageMenu());
async function copyMessage(p,selectedText=''){
  const text=selectedText||p.message||'';
  try{
    try{await navigator.clipboard.writeText(text);}
    catch{
      const input=document.createElement('textarea');input.className='clipboard-helper';input.value=text;input.readOnly=true;document.body.append(input);input.select();
      try{if(!document.execCommand('copy'))throw Error('Не удалось записать в буфер обмена');}finally{input.remove();}
    }
    toast('Сообщение скопировано');
  }catch(e){toast('Не удалось скопировать: '+errorText(e));}
}
function askDeleteMessage(p){
  if(p.user_id!==me?.id||p.type)return;deleteTarget=p;
  $('delete-message-preview').textContent=messagePreview(p.message||'Вложение');$('delete-message-error').textContent='';$('delete-message-dialog').showModal();$('delete-message-cancel').focus();
}
$('delete-message-cancel').onclick=()=>{$('delete-message-dialog').close();deleteTarget=null;};
$('delete-message-dialog').addEventListener('close',()=>{deleteTarget=null;});
$('delete-message-confirm').onclick=async()=>{
  const p=deleteTarget;if(!p||deletingMessages.has(p.id)||p.user_id!==me?.id)return;
  deletingMessages.add(p.id);const button=$('delete-message-confirm');button.disabled=true;const gen=generation;
  try{
    if(!demo)await mm('posts/'+encodeURIComponent(p.id),{method:'DELETE'});
    else demoStore.set(p.channel_id,(demoStore.get(p.channel_id)||[]).filter(item=>item.id!==p.id));
    if(gen===generation){
      syncDiscussionPost({...p,delete_at:Date.now()});
      notePostChange(p.id);posts.delete(p.id);order=order.filter(id=>id!==p.id);
      if(reply?.id===p.id){reply=null;$('reply-bar').hidden=true;}
      const box=$('messages'),top=box.scrollTop;renderMessages();box.scrollTop=top;
      if(current){const last=posts.get(order.at(-1));current._preview=last?.message||'Нет сообщений';renderChannels();await loadPinned(current);}
    }
    $('delete-message-dialog').close();toast('Сообщение удалено');
  }catch(e){$('delete-message-error').textContent='Не удалось удалить сообщение: '+errorText(e);}
  finally{button.disabled=false;deletingMessages.delete(p.id);}
};

let editMessageTarget=null,editMessageBusy=false,editMessageGeneration=0;
function openEditMessage(p){
  if(p.user_id!==me?.id||p.type||p.delete_at)return;
  editMessageTarget={...p};editMessageGeneration=generation;$('edit-message-text').value=p.message||'';$('edit-message-error').textContent='';
  $('edit-message-dialog').showModal();$('edit-message-text').focus();
}
$('edit-message-cancel').onclick=()=>$('edit-message-dialog').close();
$('edit-message-dialog').addEventListener('cancel',e=>{if(editMessageBusy)e.preventDefault();});
$('edit-message-form').onsubmit=async e=>{
  e.preventDefault();const p=editMessageTarget,text=$('edit-message-text').value;
  if(editMessageBusy||!p||p.user_id!==me?.id||!text.trim())return;
  if(editMessageGeneration!==generation){$('edit-message-dialog').close();return;}
  if(text===p.message){$('edit-message-dialog').close();return;}
  const gen=generation;editMessageBusy=true;$('edit-message-save').disabled=true;$('edit-message-cancel').disabled=true;
  try{
    const updated=demo?{...p,message:text,edit_at:Date.now()}:await mm('posts/'+encodeURIComponent(p.id)+'/patch',{method:'PUT',body:JSON.stringify({message:text})});
    if(gen!==generation){$('edit-message-dialog').close();return;}
    if(demo)demoStore.set(p.channel_id,(demoStore.get(p.channel_id)||[]).map(item=>item.id===p.id?updated:item));
    syncDiscussionPost({...p,...updated});
    if(posts.has(p.id)){notePostChange(p.id);posts.set(p.id,{...posts.get(p.id),...updated});const box=$('messages'),top=box.scrollTop;renderMessages();box.scrollTop=top;}
    const channel=channels.find(c=>c.id===p.channel_id);if(channel&&order.at(-1)===p.id){channel._preview=text;renderChannels();}
    if(current?.id===p.channel_id)loadPinned(current).catch(()=>{});
    $('edit-message-dialog').close();toast('Сообщение изменено');
  }catch(err){$('edit-message-error').textContent='Не удалось сохранить: '+errorText(err);}
  finally{editMessageBusy=false;$('edit-message-save').disabled=false;$('edit-message-cancel').disabled=false;}
};
