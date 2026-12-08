'use strict';

function applyAppearance(settings){
  const size=Math.max(12,Math.min(20,Number(settings.font_size)||14));
  const height=Math.max(48,Math.min(88,Number(settings.chat_row_height)||56));
  document.documentElement.style.setProperty('--font-scale',String(size/14));
  document.documentElement.style.setProperty('--app-font-size',size+'px');
  document.documentElement.style.setProperty('--chat-row-height',height+'px');
  document.body.classList.toggle('dark',settings.theme==='dark');
  loadConfiguredBackgrounds(settings);
}
function fillAppearanceSettings(settings){
  $('setting-row-height').value=settings.chat_row_height||56;
  $('setting-font-size').value=settings.font_size||14;
  updateAppearanceLabels();
}
function updateAppearanceLabels(){
  $('row-height-value').textContent=$('setting-row-height').value+' px';
  $('font-size-value').textContent=$('setting-font-size').value+' px';
}
$('setting-row-height').oninput=updateAppearanceLabels;
$('setting-font-size').oninput=updateAppearanceLabels;
async function saveTheme(){
  try{await api('settings',{method:'POST',body:JSON.stringify({theme:document.body.classList.contains('dark')?'dark':'light'})});}
  catch(e){toast('Не удалось сохранить тему: '+errorText(e));}
}

let viewEpoch=0,viewSaveQueue=Promise.resolve();
function resetViewSession(){viewEpoch++;}
async function restoreViewState(){
  resetViewSession();
  const empty={filter:'all',view:'all',channel_id:'',team_id:''};
  if(demo)return empty;
  try{
    const saved=await api('ui-state');
    return {...saved,filter:saved.filter==='direct'?'direct':'all',view:['all','unread','favorites'].includes(saved.view)?saved.view:'all'};
  }catch(e){toast('Не удалось восстановить выбранный чат: '+errorText(e));return empty;}
}
function saveViewState(){
  if(!me||demo)return;
  const epoch=viewEpoch;
  const snapshot={team_id:$('team-select').value||'',channel_id:current?.id||'',filter,view:chatView};
  // Serialize writes so a slow older request cannot overwrite the latest choice.
  viewSaveQueue=viewSaveQueue.then(async()=>{
    if(epoch!==viewEpoch||!me||demo)return;
    await api('ui-state',{method:'POST',body:JSON.stringify(snapshot)});
  }).catch(e=>{if(epoch===viewEpoch)toast('Не удалось сохранить выбранный чат: '+errorText(e));});
}

let backgroundEpoch=0;const backgroundURLs=new Map();
async function loadConfiguredBackgrounds(settings){
  const epoch=++backgroundEpoch;
  for(const url of backgroundURLs.values())URL.revokeObjectURL(url);
  backgroundURLs.clear();
  const root=document.documentElement.style;
  root.removeProperty('--day-background');root.removeProperty('--night-background');root.removeProperty('--night-background-size');
  await Promise.all([['day','light',settings.day_background],['night','dark',settings.night_background]].map(async([key,theme,path])=>{
    if(!path)return;
    try{
      const response=await api('background?theme='+theme,{binary:true});const blob=await response.blob();
      if(epoch!==backgroundEpoch)return;
      const url=URL.createObjectURL(blob);backgroundURLs.set(key,url);root.setProperty('--'+key+'-background','url("'+url+'")');
      if(key==='night')root.setProperty('--night-background-size','960px auto');
    }catch(e){if(epoch===backgroundEpoch)toast('Не удалось загрузить фон: '+errorText(e));}
  }));
}
