'use strict';
const imageView={width:0,height:0,scale:1,fit:1,x:0,y:0,pointer:null,ready:false};
function closeImageViewer(){
  const dialog=$('image-viewer');if(dialog.open)dialog.close();
	cleanupImageViewer();
}
function cleanupImageViewer(){
  const stage=$('image-viewer-stage'),pointer=imageView.pointer;
  if(pointer&&stage.hasPointerCapture(pointer.id))stage.releasePointerCapture(pointer.id);
  imageView.ready=false;imageView.pointer=null;stage.classList.remove('dragging');
  const img=$('image-viewer-image');img.onload=null;img.onerror=null;img.removeAttribute('src');
}
function constrainImagePan(){
  const stage=$('image-viewer-stage');
  const x=Math.max(0,(imageView.width*imageView.scale-stage.clientWidth)/2+24);
  const y=Math.max(0,(imageView.height*imageView.scale-stage.clientHeight)/2+24);
  imageView.x=Math.max(-x,Math.min(x,imageView.x));imageView.y=Math.max(-y,Math.min(y,imageView.y));
}
function paintImageView(){
  if(!imageView.ready)return;constrainImagePan();const stage=$('image-viewer-stage');
  $('image-viewer-image').style.transform=`translate(${stage.clientWidth/2+imageView.x}px,${stage.clientHeight/2+imageView.y}px) scale(${imageView.scale}) translate(-50%,-50%)`;
  $('image-viewer-scale').textContent=Math.round(imageView.scale*100)+'%';
}
function fitImageView(){
  if(!imageView.ready)return;const stage=$('image-viewer-stage');
  imageView.fit=Math.min(1,(stage.clientWidth-24)/imageView.width,(stage.clientHeight-24)/imageView.height);
  imageView.scale=Math.max(0.001,imageView.fit);imageView.x=0;imageView.y=0;paintImageView();
}
function zoomImageView(next,clientX=null,clientY=null){
  if(!imageView.ready)return;const rect=$('image-viewer-stage').getBoundingClientRect();
  const x=clientX===null?0:clientX-rect.left-rect.width/2,y=clientY===null?0:clientY-rect.top-rect.height/2;
  next=Math.max(Math.min(imageView.fit,0.1),Math.min(16,next));const ratio=next/imageView.scale;
  imageView.x=x+(imageView.x-x)*ratio;imageView.y=y+(imageView.y-y)*ratio;imageView.scale=next;paintImageView();
}
function openImageViewer(source,title){
  if(!source)return;const dialog=$('image-viewer'),img=$('image-viewer-image');
  imageView.ready=false;imageView.pointer=null;imageView.x=0;imageView.y=0;
  $('image-viewer-title').textContent=title||'Изображение';$('image-viewer-scale').textContent='Загрузка…';
  img.hidden=true;img.onload=()=>{if(!dialog.open)return;imageView.width=img.naturalWidth;imageView.height=img.naturalHeight;imageView.ready=imageView.width>0&&imageView.height>0;img.hidden=false;fitImageView();};
  img.onerror=()=>{$('image-viewer-scale').textContent='Не удалось загрузить изображение';};
  if(!dialog.open)dialog.showModal();img.src=source;$('image-viewer-close').focus();
}
const imageStage=$('image-viewer-stage');
imageStage.addEventListener('wheel',e=>{e.preventDefault();zoomImageView(imageView.scale*Math.exp(Math.max(-1,Math.min(1,-e.deltaY*0.002))),e.clientX,e.clientY);},{passive:false});
imageStage.addEventListener('pointerdown',e=>{if(e.button!==0||!imageView.ready)return;e.preventDefault();imageView.pointer={id:e.pointerId,x:e.clientX,y:e.clientY};imageStage.setPointerCapture(e.pointerId);imageStage.classList.add('dragging');});
imageStage.addEventListener('pointermove',e=>{const p=imageView.pointer;if(!p||p.id!==e.pointerId)return;imageView.x+=e.clientX-p.x;imageView.y+=e.clientY-p.y;p.x=e.clientX;p.y=e.clientY;paintImageView();});
function endImageDrag(e){if(imageView.pointer?.id!==e.pointerId)return;imageView.pointer=null;imageStage.classList.remove('dragging');if(imageStage.hasPointerCapture(e.pointerId))imageStage.releasePointerCapture(e.pointerId);}
imageStage.addEventListener('pointerup',endImageDrag);imageStage.addEventListener('pointercancel',endImageDrag);imageStage.addEventListener('lostpointercapture',()=>{imageView.pointer=null;imageStage.classList.remove('dragging');});
imageStage.addEventListener('dblclick',e=>{e.preventDefault();if(Math.abs(imageView.scale-imageView.fit)<0.01)zoomImageView(imageView.fit<0.9?1:2,e.clientX,e.clientY);else fitImageView();});
$('image-viewer-close').onclick=closeImageViewer;
$('image-viewer-fit').onclick=fitImageView;
$('image-viewer-actual').onclick=()=>zoomImageView(1);
$('image-viewer-plus').onclick=()=>zoomImageView(imageView.scale*1.25);
$('image-viewer-minus').onclick=()=>zoomImageView(imageView.scale/1.25);
$('image-viewer').addEventListener('close',()=>{if(!$('image-viewer').open)cleanupImageViewer();});
$('image-viewer').addEventListener('cancel',e=>{e.preventDefault();closeImageViewer();});
$('image-viewer').addEventListener('keydown',e=>{
  if(['+','=','-','0','1','ArrowLeft','ArrowRight','ArrowUp','ArrowDown'].includes(e.key))e.preventDefault();
  if(e.key==='+'||e.key==='=')zoomImageView(imageView.scale*1.25);if(e.key==='-')zoomImageView(imageView.scale/1.25);
  if(e.key==='0')fitImageView();if(e.key==='1')zoomImageView(1);
  if(e.key==='ArrowLeft')imageView.x+=40;if(e.key==='ArrowRight')imageView.x-=40;
  if(e.key==='ArrowUp')imageView.y+=40;if(e.key==='ArrowDown')imageView.y-=40;paintImageView();
});
addEventListener('resize',()=>{if($('image-viewer').open)fitImageView();});
document.addEventListener('click',e=>{const img=e.target.closest('.message-body img,img.inline-media');if(!img)return;e.preventDefault();e.stopPropagation();openImageViewer(img.currentSrc||img.src,img.alt);});
document.addEventListener('keydown',e=>{if((e.key==='Enter'||e.key===' ')&&e.target.matches('img.inline-media')){e.preventDefault();openImageViewer(e.target.currentSrc||e.target.src,e.target.alt);}});
