'use strict';
const mediaCache=new Map();
const inlineImage=/^image\/(png|jpeg|gif|webp|bmp)$/i;
const inlineVideo=/^video\/(mp4|webm|ogg|quicktime|x-msvideo)$/i;
let mediaFollowBottom=true;
$('messages').addEventListener('scroll',()=>{if(typeof postScrollAnchor!=='undefined'&&postScrollAnchor){mediaFollowBottom=false;return;}const box=$('messages');mediaFollowBottom=box.scrollHeight-box.scrollTop-box.clientHeight<100;},{passive:true});
new ResizeObserver(()=>{if(typeof maintainPostNavigation==='function'&&maintainPostNavigation())return;if(mediaFollowBottom){const box=$('messages');box.scrollTop=box.scrollHeight;}}).observe($('message-list'));
function clearMediaCache(){if(typeof closeImageViewer==='function')closeImageViewer();for(const entry of mediaCache.values()){entry.invalid=true;entry.abort?.abort();if(entry.url)URL.revokeObjectURL(entry.url);}mediaCache.clear();}
function mediaType(info){
  const type=(info.mime_type||'').split(';')[0].trim().toLowerCase();
  if(type&&type!=='application/octet-stream')return type==='image/jpg'?'image/jpeg':type;
  const ext=(info.extension||info.name?.split('.').pop()||'').toLowerCase();
  return ({png:'image/png',jpg:'image/jpeg',jpeg:'image/jpeg',gif:'image/gif',webp:'image/webp',bmp:'image/bmp',mp4:'video/mp4',m4v:'video/mp4',webm:'video/webm',mov:'video/quicktime',avi:'video/x-msvideo',ogv:'video/ogg'})[ext]||type;
}
async function fetchAttachment(id,entry){
  if(!entry.download)entry.download=(async()=>{
    const response=await mm('files/'+encodeURIComponent(id),{binary:true,signal:entry.abort?.signal});
    const reader=response.body.getReader();let size=0;const chunks=[];
    try{for(;;){const {done,value}=await reader.read();if(done)break;size+=value.length;if(size>200*1024*1024){await reader.cancel();throw Error('Вложение превышает 200 МБ');}chunks.push(value);}}finally{reader.releaseLock();}
    return new Blob(chunks,{type:response.headers.get('Content-Type')?.split(';')[0]||''});
  })();
  return entry.download;
}
function attachmentEntry(id,hint){
  if(mediaCache.has(id)){const cached=mediaCache.get(id);if(Date.now()-cached.created<10*24*60*60*1000)return cached;cached.invalid=true;cached.abort?.abort();if(cached.url)URL.revokeObjectURL(cached.url);mediaCache.delete(id);}
  const entry={created:Date.now(),invalid:false,url:null,abort:new AbortController()};mediaCache.set(id,entry);
  entry.info=(async()=>{
    let info=hint?.mime_type?{...hint}:null;
    if(!info)try{info=await mm('files/'+encodeURIComponent(id)+'/info',{signal:entry.abort.signal});}catch(error){
      if(entry.invalid||entry.abort.signal.aborted)throw error;
      // Older servers/proxies can reject /info while allowing the file itself.
      const blob=await fetchAttachment(id,entry);info={...hint,size:blob.size,mime_type:blob.type};
      if(!mediaType(info)||mediaType(info)==='application/octet-stream'){const bytes=new Uint8Array(await blob.slice(0,16).arrayBuffer());if(bytes[0]===137&&bytes[1]===80&&bytes[2]===78&&bytes[3]===71)info.mime_type='image/png';else if(bytes[0]===255&&bytes[1]===216&&bytes[2]===255)info.mime_type='image/jpeg';else if(String.fromCharCode(...bytes.slice(0,3))==='GIF')info.mime_type='image/gif';}
    }
    info.mime_type=mediaType(info);return info;
  })();
  return entry;
}
async function attachmentURL(id,entry){
  if(!entry.content)entry.content=(async()=>{
    const blob=await fetchAttachment(id,entry);
    if(entry.invalid)return null;
    const info=await entry.info;entry.url=URL.createObjectURL(new Blob([blob],{type:info.mime_type}));return entry.url;
  })();
  return entry.content;
}
function renderAttachment(bubble,id,hint){
  const wrap=document.createElement('div');wrap.className='attachment-preview';
  const download=document.createElement('button');download.className='file';download.textContent='↓ Скачать вложение';download.onclick=()=>downloadFile(id,download,hint);wrap.append(download);bubble.append(wrap);
  if(demo)return;
  const entry=attachmentEntry(id,hint);
  entry.info.then(async info=>{
    if(entry.invalid)return;
    download.onclick=()=>downloadFile(id,download,info);
    download.textContent='↓ '+(info.name||'Скачать вложение');
    const image=inlineImage.test(info.mime_type),video=inlineVideo.test(info.mime_type);if(!image&&!video)return;
    if(info.size>200*1024*1024){const note=document.createElement('small');note.textContent='Большой файл: скачайте вложение';wrap.prepend(note);return;}
    const preview=document.createElement(image?'img':'video');preview.className='inline-media';if(info.width>0&&info.height>0){preview.width=info.width;preview.height=info.height;preview.style.aspectRatio=info.width+'/'+info.height;}
    if(image){preview.alt=info.name||'Изображение';preview.loading='lazy';preview.tabIndex=0;preview.title='Нажмите, чтобы увеличить изображение';}else{preview.controls=true;preview.preload='metadata';preview.playsInline=true;}
    const error=document.createElement('small');error.hidden=true;error.textContent='Предпросмотр недоступен. Скачайте вложение.';
    preview.onerror=()=>{preview.hidden=true;error.hidden=false;};wrap.prepend(preview,error);
    try{const url=await attachmentURL(id,entry);if(url&&!entry.invalid)preview.src=url;}catch{preview.hidden=true;error.hidden=false;}
  }).catch(e=>{
    if(entry.invalid)return;
    mediaCache.delete(id);download.textContent='↓ Скачать вложение';
    const error=document.createElement('small');error.textContent='Не удалось загрузить вложение: '+errorText(e);wrap.append(error);
    const retry=document.createElement('button');retry.className='file';retry.textContent='Повторить загрузку';retry.onclick=()=>{wrap.remove();renderAttachment(bubble,id,hint);};wrap.append(retry);
  });
}
