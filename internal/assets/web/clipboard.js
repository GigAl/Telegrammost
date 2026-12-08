'use strict';

function clipboardImageFiles(data,stamp=Date.now()){
  if(!data)return [];
  let images=Array.from(data.items||[]).filter(item=>item.kind==='file'&&/^image\//i.test(item.type)).map(item=>item.getAsFile()).filter(Boolean);
  if(!images.length)images=Array.from(data.files||[]).filter(file=>/^image\//i.test(file.type));
  return images.map((file,i)=>{
    const ext=({ 'image/png':'png','image/jpeg':'jpg','image/webp':'webp','image/gif':'gif','image/bmp':'bmp' })[file.type.toLowerCase()]||'png';
    const name=file.name&&!/^image\.(png|jpe?g|bmp)$/i.test(file.name)?file.name:`clipboard-${stamp}-${i+1}.${ext}`;
    return new File([file],name,{type:file.type,lastModified:stamp});
  });
}
function queueAttachments(selected){
  if(!selected.length)return false;
  if(busy){toast('Дождитесь отправки текущего сообщения');return false;}
  const error=attachmentLimitError(selected);if(error){toast(error);return false;}
  files.push(...selected);renderFiles();return true;
}
$('message').addEventListener('paste',event=>{
  const selected=clipboardImageFiles(event.clipboardData);
  if(!selected.length)return; // Keep normal text paste and keyboard behavior.
  event.preventDefault();
  if(current)queueAttachments(selected);
});
