'use strict';
let mentionTimer=null,mentionVersion=0,mentionItems=[],mentionSelected=0,mentionContext=null;
function mentionAt(text,caret){
  const match=text.slice(0,caret).match(/(?:^|[\s(])@([\p{L}\p{N}._-]*)$/u);
  return match?{start:caret-match[1].length-1,end:caret,term:match[1]}:null;
}
function hideMentions(){
  clearTimeout(mentionTimer);mentionVersion++;mentionItems=[];mentionContext=null;
  $('mention-list').hidden=true;$('message').setAttribute('aria-expanded','false');$('message').removeAttribute('aria-activedescendant');
}
function selectMention(user){
  const input=$('message'),ctx=mentionContext;if(!ctx||!user?.username)return;
  input.setRangeText('@'+user.username+' ',ctx.start,ctx.end,'end');hideMentions();input.focus();input.dispatchEvent(new Event('input'));
}
function highlightMention(){
  [...$('mention-list').children].forEach((row,i)=>{row.classList.toggle('selected',i===mentionSelected);row.setAttribute('aria-selected',String(i===mentionSelected));});
  const selected=$('mention-list').children[mentionSelected];if(selected){$('message').setAttribute('aria-activedescendant',selected.id);selected.scrollIntoView({block:'nearest'});}
}
function renderMentions(list,ctx){
  mentionItems=list.filter(u=>u.username&&!u.delete_at).slice(0,10);mentionSelected=0;mentionContext=ctx;
  const box=$('mention-list');box.replaceChildren();
  for(const [i,user]of mentionItems.entries()){
    users.set(user.id,{...users.get(user.id),...user});
    const row=document.createElement('button');row.type='button';row.className='mention-option';row.id='mention-option-'+i;row.setAttribute('role','option');row.tabIndex=-1;
    const av=document.createElement('div');av.className='avatar small';avatar(av,userName(user.id),user.id);
    const label=document.createElement('span'),name=document.createElement('strong'),username=document.createElement('small');name.textContent=userName(user.id);username.textContent='@'+user.username;label.append(name,username);row.append(av,label);
    row.onmousedown=e=>e.preventDefault();row.onclick=()=>selectMention(user);box.append(row);
  }
  box.hidden=!mentionItems.length;$('message').setAttribute('aria-expanded',String(!!mentionItems.length));highlightMention();
}
function updateMentions(){
  const input=$('message');if(!current||!me||input.selectionStart!==input.selectionEnd){hideMentions();return;}
  const ctx=mentionAt(input.value,input.selectionStart);if(!ctx){hideMentions();return;}
  clearTimeout(mentionTimer);const version=++mentionVersion,gen=generation;
  const term=ctx.term.toLowerCase();
  renderMentions([...users.values()].filter(u=>[u.username,u.first_name,u.last_name,u.nickname].some(s=>s?.toLowerCase().includes(term))),ctx);
  if(demo)return;
  mentionTimer=setTimeout(async()=>{
    try{
      const query=new URLSearchParams({name:ctx.term,channel_id:current.id,team_id:current.team_id||$('team-select').value,limit:'10'});
      const result=await mm('users/autocomplete?'+query);
      if(version!==mentionVersion||gen!==generation)return;
      const list=[...(result.users||[]),...(result.out_of_channel||[])];const unique=new Map(list.map(u=>[u.id,u]));renderMentions([...unique.values()],ctx);
    }catch(e){if(version===mentionVersion&&!mentionItems.length){hideMentions();toast('Не удалось загрузить список пользователей: '+errorText(e));}}
  },180);
}
function mentionKey(e){
  if(e.isComposing||$('mention-list').hidden)return false;
  if(e.key==='Escape'){e.preventDefault();hideMentions();return true;}
  if(e.key==='ArrowDown'||e.key==='ArrowUp'){e.preventDefault();mentionSelected=(mentionSelected+(e.key==='ArrowDown'?1:-1)+mentionItems.length)%mentionItems.length;highlightMention();return true;}
  if((e.key==='Enter'||e.key==='Tab')&&!e.shiftKey){e.preventDefault();selectMention(mentionItems[mentionSelected]);return true;}
  return false;
}
$('message').addEventListener('input',updateMentions);
$('message').addEventListener('click',updateMentions);
$('message').addEventListener('keyup',e=>{if(['ArrowLeft','ArrowRight','Home','End'].includes(e.key))updateMentions();});
document.addEventListener('pointerdown',e=>{if(e.target!==$('message')&&!$('mention-list').contains(e.target))hideMentions();});
