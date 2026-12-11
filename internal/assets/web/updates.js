'use strict';

async function loadUpdateVersion(){
  try{
    const info=await api('version');
    $('update-current-version').textContent=info.version==='dev'?'Локальная сборка (dev)':info.version;
  }catch{
    $('update-current-version').textContent='Не удалось определить';
  }
}

function hideUpdateLinks(){
  for(const id of ['update-download','update-release']){
    $(id).hidden=true;$(id).removeAttribute('href');
  }
}

$('check-updates').onclick=async()=>{
  const button=$('check-updates'),status=$('update-status');
  if(button.disabled)return;
  button.disabled=true;button.textContent='Проверяем…';
  hideUpdateLinks();status.textContent='Проверяем последний стабильный релиз GitHub…';
  try{
    const result=await api('updates',{method:'POST'});
    $('update-current-version').textContent=result.current_version==='dev'?'Локальная сборка (dev)':result.current_version;
    switch(result.status){
      case 'available':status.textContent='Доступна новая версия '+result.latest_version+'.';break;
      case 'up_to_date':status.textContent='Обновлений нет. Установленная версия не старее последнего стабильного релиза.';break;
      case 'no_release':status.textContent='Стабильные релизы пока не опубликованы или недоступны.';break;
      case 'no_binary':status.textContent='Опубликована версия '+result.latest_version+', но ZIP для Windows x64 пока недоступен.';break;
      case 'development':status.textContent='Это локальная сборка: сравнить её с релизом нельзя. Последняя стабильная версия: '+result.latest_version+'.';break;
      default:throw Error('Не удалось определить наличие обновления.');
    }
    if(result.download_url){$('update-download').href=result.download_url;$('update-download').hidden=false;}
    if(result.release_url){$('update-release').href=result.release_url;$('update-release').hidden=false;}
  }catch(e){status.textContent=errorText(e);}
  finally{button.disabled=false;button.textContent='Проверить обновления';}
};
