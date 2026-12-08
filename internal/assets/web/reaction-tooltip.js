'use strict';
let reactionHoverTimer=null,reactionHideTimer=null,reactionTipVersion=0,reactionTipTrigger=null;
function hideReactionTooltip(){
  clearTimeout(reactionHoverTimer);clearTimeout(reactionHideTimer);reactionTipVersion++;
  reactionTipTrigger?.removeAttribute('aria-describedby');reactionTipTrigger=null;
  const tip=$('reaction-people-tooltip');if(tip){tip.hidden=true;tip.replaceChildren();}
}
function reactionPeopleIDs(reactions){return [...new Set(reactions.map(r=>r.user_id).filter(Boolean))];}
function placeReactionTooltip(trigger){
  const tip=$('reaction-people-tooltip'),anchor=trigger.getBoundingClientRect(),box=tip.getBoundingClientRect();
  tip.style.left=Math.max(6,Math.min(anchor.left,innerWidth-box.width-6))+'px';
  let top=anchor.top-box.height-8;if(top<6)top=anchor.bottom+8;
  tip.style.top=Math.max(6,Math.min(top,innerHeight-box.height-6))+'px';
}
async function showReactionPeople(trigger,name,reactions,version){
  if(version!==reactionTipVersion||!trigger.isConnected)return;
  const tip=$('reaction-people-tooltip');reactionTipTrigger=trigger;trigger.setAttribute('aria-describedby',tip.id);
  tip.textContent='Загрузка участников…';tip.hidden=false;placeReactionTooltip(trigger);
  const ids=reactionPeopleIDs(reactions);
  try{
    await hydrate(ids);if(version!==reactionTipVersion||!trigger.isConnected)return;
    tip.replaceChildren();const heading=document.createElement('strong');heading.textContent=(emojiNames[name]||':'+name+':')+' · '+ids.length;tip.append(heading);
    const list=document.createElement('ul');
    for(const id of ids){const row=document.createElement('li'),user=users.get(id);row.textContent=user?userName(id)+(id===me?.id?' (вы)':''):'Профиль недоступен';if(user?.username){const username=document.createElement('small');username.textContent='@'+user.username;row.append(username);}list.append(row);}
    tip.append(list);placeReactionTooltip(trigger);
  }catch{if(version===reactionTipVersion){tip.textContent='Не удалось загрузить участников';placeReactionTooltip(trigger);}}
}
function bindReactionTooltip(button,name,reactions){
  button.removeAttribute('title');
  button.setAttribute('aria-label',(emojiNames[name]||name)+': '+reactionPeopleIDs(reactions).length+'; показать участников при наведении');
  const start=()=>{hideReactionTooltip();reactionTipTrigger=button;const version=reactionTipVersion;reactionHoverTimer=setTimeout(()=>showReactionPeople(button,name,reactions,version),1000);};
  const leave=e=>{clearTimeout(reactionHoverTimer);if($('reaction-people-tooltip').contains(e.relatedTarget))return;reactionHideTimer=setTimeout(hideReactionTooltip,120);};
  button.addEventListener('mouseenter',start);button.addEventListener('mouseleave',leave);button.addEventListener('focus',start);button.addEventListener('blur',hideReactionTooltip);button.addEventListener('keydown',e=>{if(e.key==='Escape')hideReactionTooltip();});
}
$('reaction-people-tooltip').addEventListener('mouseenter',()=>clearTimeout(reactionHideTimer));$('reaction-people-tooltip').addEventListener('mouseleave',hideReactionTooltip);
addEventListener('blur',hideReactionTooltip);addEventListener('resize',hideReactionTooltip);
document.addEventListener('scroll',e=>{if(!$('reaction-people-tooltip').contains(e.target))hideReactionTooltip();},true);
