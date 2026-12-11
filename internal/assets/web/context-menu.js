'use strict';
let messageMenuTrigger=null,deleteTarget=null;
const deletingMessages=new Set();
function messageMenuItems(p,selectedText=''){
  return [
    {label:'Копировать',action:()=>copyMessage(p,selectedText),disabled:!selectedText&&!p.message},
    {label:'Удалить',action:()=>askDeleteMessage(p),disabled:p.user_id!==me.id||!!p.type,danger:true},
    {label:'Переслать',action:()=>openForward(p)},
    {label:'Ответить',action:()=>beginReply(p)},
    {separator:true},
    {label:'Реакция',action:()=>openEmoji(p)},
    {label:savedMessageIDs.has(p.id)?'Убрать из избранных сообщений':'Сохранить в избранное',action:()=>toggleSavedMessage(p),disabled:savingMessages.has(p.id)},
    {label:p.is_pinned?'Открепить':'Закрепить',action:()=>togglePin(p)}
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
    const button=document.createElement('button');button.type='button';button.setAttribute('role','menuitem');button.className='context-item'+(item.danger?' danger':'');button.textContent=item.label;button.disabled=!!item.disabled;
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
      notePostChange(p.id);posts.delete(p.id);order=order.filter(id=>id!==p.id);
      if(reply?.id===p.id){reply=null;$('reply-bar').hidden=true;}
      const box=$('messages'),top=box.scrollTop;renderMessages();box.scrollTop=top;
      if(current){const last=posts.get(order.at(-1));current._preview=last?.message||'Нет сообщений';renderChannels();await loadPinned(current);}
    }
    $('delete-message-dialog').close();toast('Сообщение удалено');
  }catch(e){$('delete-message-error').textContent='Не удалось удалить сообщение: '+errorText(e);}
  finally{button.disabled=false;deletingMessages.delete(p.id);}
};
