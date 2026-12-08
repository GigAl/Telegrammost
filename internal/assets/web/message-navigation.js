'use strict';
let postScrollAnchor=null,postScrollFrame=0,postHighlightTimer=null;
function cancelPostNavigation(){
  if(postScrollAnchor)document.getElementById('post-'+postScrollAnchor.id)?.classList.remove('highlight');
  postScrollAnchor=null;clearTimeout(postHighlightTimer);postHighlightTimer=null;
  if(postScrollFrame)cancelAnimationFrame(postScrollFrame);postScrollFrame=0;
  $('messages').classList.remove('post-navigation');
}
function resetMessageScroll(){cancelPostNavigation();mediaFollowBottom=true;}
function maintainPostNavigation(){
  if(!postScrollAnchor)return false;
  if(current?.id!==postScrollAnchor.channel){cancelPostNavigation();return false;}
  const row=document.getElementById('post-'+postScrollAnchor.id);if(!row){cancelPostNavigation();return false;}
  const box=$('messages'),bounds=box.getBoundingClientRect(),target=row.getBoundingClientRect();
  const inset=target.height>box.clientHeight-32?16:Math.max(16,(box.clientHeight-target.height)/2);
  // Use current DOM geometry, not an index or a coordinate captured before images loaded.
  const top=box.scrollTop+target.top-bounds.top-box.clientTop-inset;
  const next=Math.max(0,Math.min(box.scrollHeight-box.clientHeight,top));
  if(Math.abs(box.scrollTop-next)>0.5)box.scrollTop=next;
  mediaFollowBottom=false;
  if(Date.now()<postScrollAnchor.highlightUntil)row.classList.add('highlight');
  return true;
}
function queuePostNavigation(){
  if(!postScrollAnchor||postScrollFrame)return;
  postScrollFrame=requestAnimationFrame(()=>{postScrollFrame=0;maintainPostNavigation();});
}
function focusPostMessage(id){
  const row=document.getElementById('post-'+id);if(!row)return false;
  cancelPostNavigation();
  postScrollAnchor={id,channel:current?.id,highlightUntil:Date.now()+2500};
  const box=$('messages');box.classList.add('post-navigation');mediaFollowBottom=false;
  // Cancel an older smooth scroll before anchoring to the newly requested post.
  box.scrollTo({top:box.scrollTop,behavior:'instant'});
  maintainPostNavigation();row.tabIndex=-1;row.focus({preventScroll:true});queuePostNavigation();
  postHighlightTimer=setTimeout(()=>{if(postScrollAnchor?.id===id)document.getElementById('post-'+id)?.classList.remove('highlight');},2500);
  return true;
}
function releasePostNavigation(){cancelPostNavigation();mediaFollowBottom=false;}
$('messages').addEventListener('wheel',releasePostNavigation,{passive:true});
$('messages').addEventListener('touchstart',releasePostNavigation,{passive:true});
$('messages').addEventListener('pointerdown',e=>{if(e.target===$('messages')||e.pointerType==='touch')releasePostNavigation();},{passive:true});
$('messages').addEventListener('keydown',e=>{if(['ArrowUp','ArrowDown','PageUp','PageDown','Home','End',' '].includes(e.key))releasePostNavigation();});
