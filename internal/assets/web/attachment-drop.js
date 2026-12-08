'use strict';
const dropOverlay=document.createElement('div');dropOverlay.id='file-drop-overlay';dropOverlay.hidden=true;
const dropTitle=document.createElement('strong');dropTitle.textContent='Добавить вложения';
const dropHint=document.createElement('span');dropHint.textContent='Отпустите файлы здесь — они добавятся к сообщению';dropOverlay.append(dropTitle,dropHint);$('chat').append(dropOverlay);
let fileDragDepth=0;
function hasDraggedFiles(data){return Array.from(data?.types||[]).some(t=>t.toLowerCase()==='files')||Array.from(data?.items||[]).some(item=>item.kind==='file')||!!data?.files?.length;}
function hideFileDrop(){fileDragDepth=0;dropOverlay.hidden=true;}
// Capture before video controls, links or editor handlers can consume the drop.
window.addEventListener('dragover',e=>{if(hasDraggedFiles(e.dataTransfer)){e.preventDefault();e.dataTransfer.dropEffect=busy?'none':'copy';}},{capture:true});
window.addEventListener('drop',e=>{
  if(!hasDraggedFiles(e.dataTransfer))return;e.preventDefault();e.stopImmediatePropagation();hideFileDrop();
  if(!current||!e.target.closest?.('#chat')){toast('Откройте нужный чат и перетащите файлы в область переписки');return;}
  const entries=Array.from(e.dataTransfer.items||[]).filter(i=>i.kind==='file');
  if(entries.some(i=>i.webkitGetAsEntry?.()?.isDirectory)){toast('Перетаскивайте файлы, а не папки');return;}
  let selected=Array.from(e.dataTransfer.files||[]);
  if(!selected.length)selected=entries.map(item=>item.getAsFile()).filter(Boolean);
  if(queueAttachments(selected))$('message').focus({preventScroll:true});
},{capture:true});
$('chat').addEventListener('dragenter',e=>{if(!current||!hasDraggedFiles(e.dataTransfer))return;e.preventDefault();fileDragDepth++;dropOverlay.hidden=false;});
$('chat').addEventListener('dragover',e=>{if(!current||!hasDraggedFiles(e.dataTransfer))return;e.preventDefault();e.dataTransfer.dropEffect=busy?'none':'copy';dropOverlay.hidden=busy;});
$('chat').addEventListener('dragleave',e=>{if(!hasDraggedFiles(e.dataTransfer))return;fileDragDepth=Math.max(0,fileDragDepth-1);if(!fileDragDepth)dropOverlay.hidden=true;});
document.addEventListener('dragend',hideFileDrop);addEventListener('blur',hideFileDrop);
