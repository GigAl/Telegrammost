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
// Содержимое template остаётся вне страницы, включая изображения и скрипты.
function clipboardMarkdown(html){
  if(!html)return '';
  const template=document.createElement('template');
  template.innerHTML=html;
  const root=template.content;
  root.querySelectorAll('script,style,noscript,iframe,object,[hidden]').forEach(node=>node.remove());
  let linked=false;
  for(const anchor of root.querySelectorAll('a[href]')){
    const label=anchor.textContent.trim();
    if(!label)continue;
    let url;
    try{url=new URL(anchor.getAttribute('href'));}catch{continue;}
    if(!['http:','https:','mailto:'].includes(url.protocol))continue;
    const text=label.replace(/\s+/g,' ').replace(/([\\\[\]*_~\x60])/g,'\\$1');
    const href=url.href.replace(/\(/g,'%28').replace(/\)/g,'%29');
    anchor.replaceWith('['+text+']('+href+')');
    linked=true;
  }
  if(!linked)return '';
  let result='';
  function line(){if(result&&!result.endsWith('\n'))result+='\n';}
  function visit(node){
    if(node.nodeType===Node.TEXT_NODE){result+=node.data.replace(/[\r\n\t]+/g,' ');return;}
    if(node.nodeName==='BR'){result+='\n';return;}
    const block=node.matches?.('div,p,li,tr,blockquote,h1,h2,h3,h4,h5,h6,pre');
    if(block)line();
    node.childNodes.forEach(visit);
    if(block)line();
  }
  visit(root);
  return result.trim();
}
function pasteMessage(event){
  const markdown=clipboardMarkdown(event.clipboardData?.getData?.('text/html'));
  if(markdown){
    event.preventDefault();
    const input=event.currentTarget;
    if(document.activeElement!==input||!document.execCommand('insertText',false,markdown)){
      input.setRangeText(markdown,input.selectionStart,input.selectionEnd,'end');
      input.dispatchEvent(new Event('input',{bubbles:true}));
    }
    return;
  }
  if(event.currentTarget?.id==='edit-message-text')return;
  const selected=clipboardImageFiles(event.clipboardData);
  if(!selected.length)return;
  event.preventDefault();
  if(current)queueAttachments(selected);
}
$('message').addEventListener('paste',pasteMessage);
$('edit-message-text').addEventListener('paste',pasteMessage);
