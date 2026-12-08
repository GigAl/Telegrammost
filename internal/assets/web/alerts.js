'use strict';
let silentChannels=new Set(),alertsVersion=0,alertSaving=false;
function clearAlerts(){alertsVersion++;silentChannels.clear();alertSaving=false;}
function channelNotificationsDisabled(id){return silentChannels.has(id);}
async function loadAlertSettings(){
  clearAlerts();if(demo)return;const version=alertsVersion;
  try{const settings=await api('channel-notifications');if(version===alertsVersion)silentChannels=new Set(settings.disabled_channels||[]);}
  catch(e){toast('Не удалось загрузить настройки уведомлений: '+errorText(e));}
}
function bellIcon(disabled=false){
  const ns='http://www.w3.org/2000/svg',svg=document.createElementNS(ns,'svg');svg.setAttribute('viewBox','0 0 24 24');svg.setAttribute('aria-hidden','true');
  const outline=document.createElementNS(ns,'path');outline.setAttribute('d','M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9M10 21h4');svg.append(outline);
  if(disabled){const line=document.createElementNS(ns,'path');line.setAttribute('d','M3 3l18 18');svg.append(line);}
  return svg;
}
function updateAlertButton(){
  const disabled=current&&channelNotificationsDisabled(current.id),button=$('chat-notifications');
  button.replaceChildren(bellIcon(disabled));const label=disabled?'Включить уведомления в этом чате':'Отключить уведомления в этом чате';
  button.title=label;button.setAttribute('aria-label',label);button.setAttribute('aria-pressed',String(!disabled));button.disabled=!current||alertSaving;
}
async function toggleChatNotifications(channel){
  if(!channel||alertSaving)return;const id=channel.id,enabled=channelNotificationsDisabled(id),version=alertsVersion;alertSaving=true;updateAlertButton();
  try{
    if(demo){if(enabled)silentChannels.delete(id);else silentChannels.add(id);}
    else{const result=await api('channel-notifications',{method:'POST',body:JSON.stringify({channel_id:id,enabled})});if(version!==alertsVersion)return;silentChannels=new Set(result.disabled_channels||[]);}
    renderChannels();toast(enabled?'Уведомления в чате включены':'Уведомления в чате отключены');
  }catch(e){if(version===alertsVersion)toast('Настройка не сохранена: '+errorText(e));}
  finally{if(version===alertsVersion){alertSaving=false;updateAlertButton();}}
}
$('chat-notifications').onclick=()=>toggleChatNotifications(current);
function quietDescription(enabled,until,now=Date.now()){
  if(!enabled||until===-1)return 'отключены бессрочно';
  if(until>now)return 'отключены до '+new Date(until).toLocaleString('ru-RU');
  return 'включены';
}
function renderQuietStatus(p){
  $('quiet-status').textContent='Уведомления: '+quietDescription(p.notifications,p.notifications_muted_until)+'. Звуковые уведомления: '+quietDescription(p.sound,p.sound_muted_until)+'.';
  $('resume-notifications').hidden=!!p.notifications&&!(p.notifications_muted_until===-1||p.notifications_muted_until>Date.now());
  $('resume-sound').hidden=!!p.sound&&!(p.sound_muted_until===-1||p.sound_muted_until>Date.now());
}
async function resumeAlerts(kind){
  try{const p=await api('quiet',{method:'POST',body:JSON.stringify({kind,minutes:0})});$('setting-notifications').checked=p.notifications;$('setting-sound').checked=p.sound;renderQuietStatus(p);}
  catch(e){toast('Не удалось включить уведомления: '+errorText(e));}
}
$('resume-notifications').onclick=()=>resumeAlerts('notifications');$('resume-sound').onclick=()=>resumeAlerts('sound');
