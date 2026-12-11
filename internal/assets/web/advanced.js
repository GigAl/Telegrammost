'use strict';
const presence=new Map();let presenceBusy=false,presenceSession=0,presenceWanted=false;
const presenceLabels={online:'В сети',offline:'Не в сети',away:'Нет на месте',dnd:'Не беспокоить'};
function clearAdvanced(){$('settings-dialog').close();$('setting-avatar-file').value='';$('setting-avatar-status').textContent='';hideMessageMenu();$('delete-message-dialog').close();deleteTarget=null;presence.clear();presenceSession++;$('server-search-dialog').close();$('account-dialog').close();searchVersion++;}
function presenceText(id){
  const s=presence.get(id);if(!s)return 'Статус неизвестен';
  let text=presenceLabels[s.status]||'Статус неизвестен';
  if(s.status!=='online')text+=s.last_activity_at>0?' · последняя активность '+new Date(s.last_activity_at).toLocaleString('ru-RU'):' · время последней активности недоступно';
  return text;
}
function attachPresence(el,id){
  if(!id)return;el.dataset.presenceUser=id;
  const s=presence.get(id);el.dataset.presence=s?.status||'unknown';el.title=presenceText(id);
}
function renderPresence(){
  for(const el of document.querySelectorAll('[data-presence-user]'))attachPresence(el,el.dataset.presenceUser);
  const uid=current?.type==='D'?current.name.split('__').find(id=>id!==me?.id):null;
  $('presence-detail').hidden=!uid;if(uid)$('presence-detail').textContent=presenceText(uid);
}
async function refreshPresence(force=false){
  if(!me||demo)return;if(presenceBusy){presenceWanted=true;return;}const epoch=presenceSession;
  const ids=[...users.keys()].filter(id=>force||!presence.has(id));if(!ids.length){renderPresence();return;}
  presenceBusy=true;
  try{for(let i=0;i<ids.length;i+=100){const list=await post('users/status/ids',ids.slice(i,i+100));if(epoch!==presenceSession)return;for(const s of list||[])presence.set(s.user_id,s);}renderPresence();}
  catch{if(epoch===presenceSession)renderPresence();}finally{presenceBusy=false;if(presenceWanted){presenceWanted=false;refreshPresence(force);}}
}
function updatePresence(s){
  if(!s?.user_id)return;presence.set(s.user_id,{...presence.get(s.user_id),...s});renderPresence();
  const epoch=presenceSession;if(s.status!=='online')mm('users/'+encodeURIComponent(s.user_id)+'/status').then(status=>{if(me&&epoch===presenceSession){presence.set(s.user_id,status);renderPresence();}}).catch(()=>{});
}
addEventListener('focus',()=>refreshPresence(true));
function renderChecks(meta,p){
  const checks=document.createElement('span');checks.className='delivery-checks';
  const acknowledgements=p.metadata?.acknowledgements||[];const confirmed=acknowledgements.some(a=>a.user_id!==me.id);
  checks.textContent=confirmed?'✓✓':'✓';checks.title=confirmed?'Получатель явно подтвердил сообщение':'Сохранено на сервере Mattermost. Прочтение не подтверждено';checks.setAttribute('aria-label',checks.title);meta.append(checks);
}
const pinBusy=new Set();
async function togglePin(p){
  if(pinBusy.has(p.id))return;pinBusy.add(p.id);const gen=generation;
  try{
    if(!demo)await post('posts/'+encodeURIComponent(p.id)+(p.is_pinned?'/unpin':'/pin'),{});
    p.is_pinned=!p.is_pinned;const local=posts.get(p.id);if(local){local.is_pinned=p.is_pinned;notePostChange(p.id);}
    if(gen===generation){const box=$('messages'),top=box.scrollTop;renderMessages();box.scrollTop=top;await loadPinned(current);}
    toast(p.is_pinned?'Сообщение закреплено':'Сообщение откреплено');
  }catch(e){toast('Не удалось изменить закрепление: '+errorText(e));}finally{pinBusy.delete(p.id);}
}
let searchVersion=0,searchPages=new Map(),searchQuery='',searchTeams=[],searchSeen=new Set();
$('server-search-open').onclick=()=>{$('server-search-dialog').showModal();$('server-search-input').focus();};
$('search-toggle').onclick=$('server-search-open').onclick;
$('server-search-close').onclick=()=>{searchVersion++;$('server-search-dialog').close();};
$('server-search-form').onsubmit=e=>{e.preventDefault();startServerSearch();};
$('server-search-more').onclick=()=>fetchSearchPage(searchVersion);
async function startServerSearch(){
  searchVersion++;searchQuery=$('server-search-input').value.trim();if(!searchQuery)return;
  searchPages.clear();searchSeen.clear();$('server-search-results').replaceChildren();
  searchTeams=$('server-search-scope').value==='team'?teams.filter(t=>t.id===$('team-select').value):[...teams];
  await fetchSearchPage(searchVersion);
}
async function fetchSearchPage(version){
  $('server-search-more').disabled=true;$('server-search-status').textContent='Поиск на сервере…';let failed=0,more=false;
  try{
    const results=await Promise.all(searchTeams.map(async team=>{
      const page=searchPages.get(team.id)||0;if(page<0)return [];
      try{
        const data=demo?{order:[],posts:{},next:false}:await post('teams/'+encodeURIComponent(team.id)+'/posts/search',{terms:searchQuery,is_or_search:false,page,per_page:50,include_deleted_channels:false});
        if(version!==searchVersion)return [];
        const ids=data.order||[];const next=data.next===true||data.has_next===true||ids.length>=50;searchPages.set(team.id,next?page+1:-1);more=more||next;
        return ids.map(id=>data.posts[id]).filter(Boolean).map(p=>({...p,_searchTeam:team}));
      }catch{failed++;return [];}
    }));
    if(version!==searchVersion)return;
    const found=results.flat().sort((a,b)=>b.create_at-a.create_at);await hydrate(found.map(p=>p.user_id));if(version!==searchVersion)return;
    for(const p of found){
      if(searchSeen.has(p.id))continue;searchSeen.add(p.id);
      const row=document.createElement('button');row.className='server-result';row.type='button';
      const title=document.createElement('strong');title.textContent=userName(p.user_id)+' · '+p._searchTeam.display_name+' · '+new Date(p.create_at).toLocaleString('ru-RU');
      const text=document.createElement('span');text.textContent=messagePreview(p.message);row.append(title,text);
      row.onclick=async()=>{
        try{
          if($('team-select').value!==p._searchTeam.id){$('team-select').value=p._searchTeam.id;await loadChannels();}
          $('server-search-dialog').close();await jumpToPost(p.id);
        }catch(e){toast(errorText(e));}
      };$('server-search-results').append(row);
    }
    $('server-search-status').textContent='Найдено: '+searchSeen.size+(failed?' · Ошибка поиска в '+failed+' команде(ах). Повторите запрос.':'');
    $('server-search-more').hidden=!more;
  }finally{if(version===searchVersion)$('server-search-more').disabled=false;}
}
$('account-close').onclick=()=>$('account-dialog').close();
$('me-avatar').onclick=async()=>{
  $('account-error').textContent='';$('account-dialog').showModal();
  try{const user=demo?me:await mm('users/me');if(!me)return;me={...me,...user};
    $('account-identity').textContent='@'+me.username+(me.email?' · '+me.email:'');
    for(const [field,key]of [['first','first_name'],['last','last_name'],['nickname','nickname'],['position','position']])$('account-'+field).value=me[key]||'';
    $('account-web').href=($('server').value||location.origin).replace(/\/$/,'')+'/';$('account-web').hidden=demo;
  }catch(e){$('account-error').textContent=errorText(e);}
};
$('account-form').onsubmit=async e=>{
  e.preventDefault();const b=e.submitter;b.disabled=true;$('account-error').textContent='';
  try{const data={first_name:$('account-first').value,last_name:$('account-last').value,nickname:$('account-nickname').value,position:$('account-position').value};
    const user=demo?{...me,...data}:await mm('users/'+me.id+'/patch',{method:'PUT',body:JSON.stringify(data)});
    me={...me,...user};users.set(me.id,me);refreshUserAvatars(me.id);$('account-dialog').close();toast('Профиль сохранён в Mattermost');
  }catch(e){$('account-error').textContent=errorText(e);}finally{b.disabled=false;}
};

let avatarUploading=false;
$('setting-avatar-upload').onclick=async()=>{
  const status=$('setting-avatar-status'),input=$('setting-avatar-file'),button=$('setting-avatar-upload');
  if(avatarUploading)return;
  if(demo){status.textContent='Загрузка доступна после входа в Mattermost';return;}
  const file=input.files?.[0];
  if(!file){status.textContent='Сначала выберите изображение';return;}
  if(file.size>10*1024*1024){status.textContent='Аватарка должна быть не больше 10 МБ';return;}
  if(!/^image\/(png|jpeg|gif)$/i.test(file.type)){status.textContent='Выберите PNG, JPEG или GIF';return;}
  const epoch=streamEpoch,userID=me?.id;
  avatarUploading=true;button.disabled=true;input.disabled=true;status.textContent='Загрузка на сервер…';
  try{
    const body=new FormData();body.append('image',file);
    await api('avatar',{method:'POST',body});
    if(epoch!==streamEpoch||me?.id!==userID)return;
    me={...me,last_picture_update:Date.now()};users.set(me.id,me);refreshUserAvatars(me.id);
    input.value='';status.textContent='Аватарка сохранена на сервере Mattermost';
  }catch(e){if(epoch===streamEpoch&&me?.id===userID)status.textContent='Не удалось загрузить аватарку: '+errorText(e);}
  finally{avatarUploading=false;button.disabled=false;input.disabled=false;}
};
