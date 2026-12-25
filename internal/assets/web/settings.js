'use strict';

const settingsTabs=Array.from($('pref-tabs').querySelectorAll('[role=tab]'));
const compactSettings=matchMedia('(max-width:680px)');
function showSettingsTab(id,focus=false){
  for(const tab of settingsTabs){
    const active=tab.id===id;
    tab.setAttribute('aria-selected',String(active));
    tab.tabIndex=active?0:-1;
    $(tab.getAttribute('aria-controls')).hidden=!active;
  }
  $('pref-select').value=id;
  document.querySelector('.pref-content').scrollTop=0;
  if(focus)(compactSettings.matches?$('pref-select'):$(id)).focus();
}
for(const tab of settingsTabs){
  $('pref-select').add(new Option(tab.textContent,tab.id));
  tab.onclick=()=>showSettingsTab(tab.id);
}
$('pref-select').onchange=e=>showSettingsTab(e.target.value);
$('pref-tabs').onkeydown=e=>{
  const index=settingsTabs.indexOf(e.target),count=settingsTabs.length;
  const next={ArrowDown:(index+1)%count,ArrowUp:(index+count-1)%count,Home:0,End:count-1}[e.key];
  if(next===undefined)return;
  e.preventDefault();
  showSettingsTab(settingsTabs[next].id,true);
};

function updateSettingsSample(){
  const sample=$('pref-sample');
  sample.style.fontSize=$('setting-font-size').value+'px';
  sample.style.minHeight=$('setting-row-height').value+'px';
  sample.classList.toggle('sample-dark',$('setting-dark').checked);
}
$('panel-look').addEventListener('input',updateSettingsSample);

function settingsError(message){
  if($('settings-dialog').open)$('settings-error').textContent=message;
  else toast(message);
}

$('settings-open').onclick=async()=>{
  try{
    const s=await api('settings');
    $('setting-minimize').checked=!!s.minimize_to_taskbar;
    $('setting-dark').checked=s.theme==='dark';
    for(const key of ['notifications','sound','autostart','auto-login']){
      $('setting-'+key).checked=s[key.replace('-','_')];
    }
    fillAppearanceSettings(s);
    updateSettingsSample();
    fillSoundSettings(s);
    renderQuietStatus(s);
    if(!avatarUploading){
      $('setting-avatar-file').value='';
      $('setting-avatar-status').textContent='';
    }
    $('settings-error').textContent='';
    $('settings-dialog').showModal();
    showSettingsTab('tab-general',true);
    loadUpdateVersion();
  }catch(e){toast(errorText(e));}
};
$('settings-close').onclick=$('settings-cancel').onclick=()=>$('settings-dialog').close();
$('app-quit').onclick=async()=>{
  try{await api('desktop/quit',{method:'POST'});}catch(e){settingsError(errorText(e));}
};
$('settings-form').onsubmit=async e=>{
  e.preventDefault();
  const button=e.submitter;
  button.disabled=true;
  $('settings-error').textContent='';
  try{
    let soundFields;
    try{soundFields=await saveSoundFile();}
    catch(error){showSettingsTab('tab-alerts',true);throw error;}
    const settings={
      ...soundFields,
      theme:$('setting-dark').checked?'dark':'light',
      chat_row_height:Number($('setting-row-height').value),
      font_size:Number($('setting-font-size').value),
      notifications:$('setting-notifications').checked,
      sound:$('setting-sound').checked,
      minimize_to_taskbar:$('setting-minimize').checked,
      autostart:$('setting-autostart').checked,
      auto_login:$('setting-auto-login').checked
    };
    const saved=await api('settings',{method:'POST',body:JSON.stringify(settings)});
    applyAppearance(saved);
    localStorage.setItem('theme',saved.theme);
    $('remember').checked=saved.auto_login;
    $('settings-dialog').close();
    toast('Настройки сохранены');
  }catch(e){settingsError(errorText(e));}
  finally{button.disabled=false;}
};
$('test-notification').onclick=async()=>{
  try{await api('desktop/test-notification',{method:'POST'});}catch(e){settingsError(errorText(e));}
};

let savedSoundName='';
function fillSoundSettings(settings){
  savedSoundName=settings.custom_sound_name||'';
  $('setting-sound-source').value=settings.sound_source||'builtin';
  $('setting-sound-file').value='';updateSoundFields();
}
function updateSoundFields(){
  $('custom-sound-fields').hidden=$('setting-sound-source').value!=='file';
  $('custom-sound-name').textContent=savedSoundName?'Сохранён: '+savedSoundName:'Файл пока не выбран';
}
$('setting-sound-source').onchange=updateSoundFields;
async function saveSoundFile(){
  const source=$('setting-sound-source').value;
  const file=$('setting-sound-file').files?.[0];
  if(source==='file'&&!file&&!savedSoundName)throw Error('Выберите WAV-файл для уведомлений');
  if(source==='file'&&file){
    if(file.size>2*1024*1024)throw Error('Размер звука — не более 2 МБ');
    await api('sound-file',{method:'POST',body:await file.arrayBuffer(),headers:{'Content-Type':'audio/wav'}});
    savedSoundName=file.name;
  }
  return {sound_source:source,custom_sound_name:savedSoundName};
}
