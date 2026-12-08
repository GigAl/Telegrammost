'use strict';
let formatLinkSelection=null;
function formattedEdit(text,start,end,kind){
  const selected=text.slice(start,end);
  if(['quote','bullet','numbered'].includes(kind)){
    const from=start===0?0:text.lastIndexOf('\n',start-1)+1;
    let to=text.indexOf('\n',end>start&&text[end-1]==='\n'?end-1:end);if(to<0)to=text.length;
    const lines=text.slice(from,to).split('\n'),pattern=kind==='quote'?/^> ?/:kind==='bullet'?/^[-*+] /:/^\d+\. /;
    const remove=lines.every(line=>pattern.test(line));
    const replacement=lines.map((line,i)=>remove?line.replace(pattern,''):(kind==='quote'?'> ':kind==='bullet'?'- ':(i+1)+'. ')+line).join('\n');
    if(start===end){const caret=Math.max(from,start+replacement.length-(to-from));return {value:text.slice(0,from)+replacement+text.slice(to),start:caret,end:caret};}
    return {value:text.slice(0,from)+replacement+text.slice(to),start:from,end:from+replacement.length};
  }
  let before,after,content=selected||(['code','codeblock'].includes(kind)?'код':'текст');
  if(kind==='codeblock'){
    const longest=Math.max(0,...(content.match(/`+/g)||[]).map(s=>s.length));const fence='`'.repeat(Math.max(3,longest+1));
    before=(start>0&&text[start-1]!=='\n'?'\n':'')+fence+'\n';after='\n'+fence+(end<text.length&&text[end]!=='\n'?'\n':'');
  }else{
    const markers={bold:'**',italic:'*',strike:'~~',code:'`'};before=markers[kind];if(!before)return {value:text,start,end};
    if(kind==='code')before='`'.repeat(Math.max(0,...(content.match(/`+/g)||[]).map(s=>s.length))+1);after=before;
    if(start>=before.length&&text.slice(start-before.length,start)===before&&text.slice(end,end+after.length)===after){
      return {value:text.slice(0,start-before.length)+selected+text.slice(end+after.length),start:start-before.length,end:end-before.length};
    }
    if(selected.startsWith(before)&&selected.endsWith(after)&&selected.length>=before.length+after.length){
      content=selected.slice(before.length,-after.length);return {value:text.slice(0,start)+content+text.slice(end),start,end:start+content.length};
    }
  }
  return {value:text.slice(0,start)+before+content+after+text.slice(end),start:start+before.length,end:start+before.length+content.length};
}
function applyFormatting(kind){
  if(kind==='link'){openFormatLink();return;}
  const input=$('message'),edit=formattedEdit(input.value,input.selectionStart,input.selectionEnd,kind);
  input.focus();input.setRangeText(edit.value,0,input.value.length,'end');input.setSelectionRange(edit.start,edit.end);input.dispatchEvent(new Event('input'));
}
function openFormatLink(){
  const input=$('message'),text=input.value.slice(input.selectionStart,input.selectionEnd);
  formatLinkSelection={start:input.selectionStart,end:input.selectionEnd,generation,text:input.value};
  $('format-link-text').value=text;$('format-link-url').value=/^https?:\/\//i.test(text)?text:'';$('format-link-error').textContent='';
  $('format-link-dialog').showModal();(text?$('format-link-url'):$('format-link-text')).focus();
}
$('format-link-close').onclick=()=>$('format-link-dialog').close();
$('format-link-form').onsubmit=e=>{
  e.preventDefault();const selection=formatLinkSelection,input=$('message');
  if(!selection||selection.generation!==generation||selection.text!==input.value){$('format-link-dialog').close();return;}
  try{
    const url=new URL($('format-link-url').value.trim());if(!['http:','https:','mailto:'].includes(url.protocol))throw Error('Используйте ссылку https:// или http://');
    const label=$('format-link-text').value.replace(/([\\\[\]])/g,'\\$1').replace(/\r?\n/g,' '),href=url.href.replace(/\(/g,'%28').replace(/\)/g,'%29');
    input.setRangeText('['+label+']('+href+')',selection.start,selection.end,'end');$('format-link-dialog').close();input.focus();input.dispatchEvent(new Event('input'));
  }catch(err){$('format-link-error').textContent=err.message;}
};
for(const button of document.querySelectorAll('[data-format]')){
  button.addEventListener('mousedown',e=>e.preventDefault());button.onclick=()=>applyFormatting(button.dataset.format);
}
function formatShortcut(e){
  if(!(e.ctrlKey||e.metaKey)||e.altKey||e.isComposing)return false;
  const kind=({b:'bold',i:'italic',e:'code',k:'link'})[e.key.toLowerCase()]||({KeyB:'bold',KeyI:'italic',KeyE:'code',KeyK:'link'})[e.code]||(e.shiftKey&&e.code==='KeyX'?'strike':null);
  if(!kind)return false;e.preventDefault();applyFormatting(kind);return true;
}
function updateComposerPreview(){if(!$('composer-preview').hidden)renderMarkdown($('composer-preview'),$('message').value);}
$('message').addEventListener('input',updateComposerPreview);
$('format-preview-toggle').addEventListener('mousedown',e=>e.preventDefault());
$('format-preview-toggle').onclick=()=>{
  const preview=$('composer-preview');preview.hidden=!preview.hidden;$('format-preview-toggle').setAttribute('aria-pressed',String(!preview.hidden));updateComposerPreview();
};
function resetFormatting(){
  formatLinkSelection=null;$('format-link-dialog').close();$('composer-preview').hidden=true;$('composer-preview').replaceChildren();$('format-preview-toggle').setAttribute('aria-pressed','false');
}
