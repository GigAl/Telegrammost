'use strict';
const clientAttachmentLimit=2*1024*1024*1024;
let serverAttachmentLimit=null,serverAttachmentsEnabled=true,uploadLimitsEpoch=0,uploadLimitsUpdated=0;
function resetUploadLimits(){uploadLimitsEpoch++;serverAttachmentLimit=null;serverAttachmentsEnabled=true;uploadLimitsUpdated=0;}
function formatAttachmentSize(bytes){const mib=bytes/(1024*1024);return (mib>=1?Number(mib.toFixed(1))+' МиБ':Math.ceil(bytes/1024)+' КиБ');}
async function loadUploadLimits(signal){
  if(demo||Date.now()-uploadLimitsUpdated<60000)return;
  const epoch=uploadLimitsEpoch;
  try{
    const config=await mm('config/client?format=old',{signal});if(epoch!==uploadLimitsEpoch)return;
    const limit=Number(config.MaxFileSize);serverAttachmentLimit=Number.isSafeInteger(limit)&&limit>0?limit:null;
    serverAttachmentsEnabled=String(config.EnableFileAttachments)!=='false';uploadLimitsUpdated=Date.now();
  }catch{ /* Older proxies may hide client config; the upload response remains authoritative. */ }
}
function attachmentLimitError(selected){
  if(!serverAttachmentsEnabled)return 'Вложения отключены администратором Mattermost.';
  const limit=Math.min(clientAttachmentLimit,serverAttachmentLimit||clientAttachmentLimit);
  const large=selected.find(f=>f.size>limit);
  if(!large)return '';
  return (large.name||'Файл')+' — '+formatAttachmentSize(large.size)+'. '+(serverAttachmentLimit&&serverAttachmentLimit<=clientAttachmentLimit?'Лимит сервера Mattermost: ':'Лимит клиента: ')+formatAttachmentSize(limit)+' на файл.';
}
async function uploadAttachments(channelID,selected,progress=()=>{},signal){
  await loadUploadLimits(signal);
  signal?.throwIfAborted();
  const error=attachmentLimitError(selected);if(error)throw Error(error);
  const ids=[];
  const bytes=selected.reduce((sum,file)=>sum+file.size,0);
  let completed=0;
  for(let i=0;i<selected.length;i++){
    signal?.throwIfAborted();
    const file=selected[i];
    const report=fraction=>progress(i+1,selected.length,bytes?(completed+file.size*fraction)/bytes:0);
    report(0);
    const form=new FormData();form.append('channel_id',channelID);form.append('files',file,file.name);
    try{
      const result=await mm('files',{method:'POST',body:form,onUpload:report,signal});
      signal?.throwIfAborted();
      report(1);
      completed+=file.size;
      const uploaded=(result.file_infos||[]).map(f=>f.id);if(!uploaded.length)throw Error('Сервер не вернул ID вложения');ids.push(...uploaded);
    }catch(e){
      signal?.throwIfAborted();
      throw Error((file.name||'Файл')+' ('+formatAttachmentSize(file.size)+'): '+errorText(e));}
  }
  return ids;
}
