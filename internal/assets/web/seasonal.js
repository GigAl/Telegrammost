'use strict';
let logoVariant='',logoChecking=false;
async function refreshSeasonalLogo(){
  if(logoChecking)return;logoChecking=true;
  try{
    const status=await api('logo');
    if(status.variant===logoVariant)return;
    logoVariant=status.variant;
    for(const image of document.querySelectorAll('.rail-logo img,.brand-logo img,.empty-logo img'))image.src='/logo.png?variant='+encodeURIComponent(logoVariant);
    const icon=document.querySelector('link[rel="icon"]');if(icon)icon.href='/app.ico?variant='+encodeURIComponent(logoVariant);
  }catch{}finally{logoChecking=false;}
}
setInterval(refreshSeasonalLogo,60000);
document.addEventListener('visibilitychange',()=>{if(!document.hidden)refreshSeasonalLogo();});
addEventListener('focus',refreshSeasonalLogo);
refreshSeasonalLogo();
