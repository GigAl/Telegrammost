'use strict';
const customEmoji=new Map(),customEmojiImages=new Map();
const emojiBySymbol=new Map(mattermostEmojiData.map(e=>[e[2],e]));
let customEmojiEpoch=0,customEmojiLoading=null,customEmojiLoadedAt=0,customEmojiError='',emojiPageSize=200;

function clearCustomEmoji(){
  customEmojiEpoch++;customEmojiLoading=null;customEmojiLoadedAt=0;customEmojiError='';customEmoji.clear();
  for(const entry of customEmojiImages.values()){entry.abort.abort();if(entry.url)URL.revokeObjectURL(entry.url);}
  customEmojiImages.clear();hideEmojiSuggestions();$('emoji-dialog').close();$('emoji-grid').replaceChildren();
}
async function loadCustomEmoji(){
  if(demo||!me)return;
  if(customEmojiLoading)return customEmojiLoading;
  if(Date.now()-customEmojiLoadedAt<60000)return;
  const epoch=customEmojiEpoch;
  customEmojiLoading=(async()=>{
    const found=new Map();
    try{
      for(let page=0;page<100;page++){
        const list=await mm('emoji?'+new URLSearchParams({page:String(page),per_page:'200',sort:'name'}));
        if(epoch!==customEmojiEpoch)return;
        if(!Array.isArray(list))throw Error('Сервер вернул неверный каталог');
        for(const e of list)if(/^[a-zA-Z0-9_+\-]+$/.test(e.name)&&/^[a-zA-Z0-9]+$/.test(e.id)&&!e.delete_at)found.set(e.name,{id:e.id,name:e.name});
        if(list.length<200)break;
      }
      if(epoch!==customEmojiEpoch)return;
      customEmoji.clear();for(const [name,e] of found)customEmoji.set(name,e);
      customEmojiLoadedAt=Date.now();customEmojiError='';
      if(current){const box=$('messages'),top=box.scrollTop;renderMessages();box.scrollTop=top;}
      if(!$('composer-preview').hidden)updateComposerPreview();
    }catch(e){if(epoch===customEmojiEpoch)customEmojiError='Серверные смайлики недоступны: '+errorText(e);}
    finally{if(epoch===customEmojiEpoch){customEmojiLoading=null;if($('emoji-dialog').open)renderEmojiPicker();}}
  })();
  return customEmojiLoading;
}
function customEmojiURL(emoji){
  let entry=customEmojiImages.get(emoji.id);if(entry)return entry.promise;
  const epoch=customEmojiEpoch;entry={abort:new AbortController(),url:null};customEmojiImages.set(emoji.id,entry);
  entry.promise=(async()=>{
    try{
      const res=await mm('emoji/'+emoji.id+'/image',{binary:true,signal:entry.abort.signal});
      if(!/^image\/(png|jpeg|gif|webp)(;|$)/i.test(res.headers.get('Content-Type')||''))return null;
      const reader=res.body.getReader(),chunks=[];let size=0;
      try{for(;;){const {done,value}=await reader.read();if(done)break;size+=value.length;if(size>2*1024*1024){await reader.cancel();return null;}chunks.push(value);}}finally{reader.releaseLock();}
      if(epoch!==customEmojiEpoch||entry.abort.signal.aborted)return null;
      entry.url=URL.createObjectURL(new Blob(chunks,{type:res.headers.get('Content-Type')}));return entry.url;
    }catch{return null;}
  })();return entry.promise;
}
function appendEmoji(container,name,symbol=null){
  const emoji=customEmoji.get(name);
  if(!emoji){container.append(document.createTextNode(symbol||emojiNames[name]||':'+name+':'));return;}
  const fallback=document.createTextNode(':'+name+':');container.append(fallback);
  customEmojiURL(emoji).then(url=>{
    if(!url||!fallback.parentNode)return;
    const img=document.createElement('img');img.className='custom-emoji';img.alt=':'+name+':';img.title=':'+name+':';img.src=url;
    img.onerror=()=>img.replaceWith(document.createTextNode(':'+name+':'));fallback.replaceWith(img);
  });
}
function renderEmojiText(node){
  const text=emojify(node.nodeValue),pattern=/:([a-zA-Z0-9_+\-]+):/g,fragment=document.createDocumentFragment();let offset=0,match;
  while((match=pattern.exec(text))){
    if(!customEmoji.has(match[1]))continue;
    fragment.append(document.createTextNode(text.slice(offset,match.index)));appendEmoji(fragment,match[1]);offset=pattern.lastIndex;
  }
  if(!offset){node.nodeValue=text;return;}
  fragment.append(document.createTextNode(text.slice(offset)));node.replaceWith(fragment);
}
function renderEmojiPicker(){
  const query=$('emoji-search').value.trim().toLowerCase().replace(/^:|:$/g,''),tone=$('emoji-tone').value;
  const items=[];
  const seen=new Set();
  for(const e of mattermostEmojiData)if(e[1].some(name=>name.toLowerCase().includes(query))){
    const symbol=e[3][tone]||e[2],name=emojiBySymbol.get(symbol)?.[0]||e[0];
    if(seen.has(name))continue;seen.add(name);items.push({name,symbol});
  }
  for(const e of customEmoji.values())if(e.name.toLowerCase().includes(query))items.push({name:e.name,custom:true});
  // Show matching server images first when searching for a named custom emoji.
  if(query)items.sort((a,b)=>(a.name===query?-1:b.name===query?1:0));
  const grid=$('emoji-grid');grid.replaceChildren();
  for(const item of items.slice(0,emojiPageSize)){
    const b=document.createElement('button');b.type='button';b.className='emoji-option';b.title=':'+item.name+':';b.setAttribute('aria-label',item.name);
    appendEmoji(b,item.name,item.symbol);
    b.onclick=async()=>{
      $('emoji-dialog').close();
      if(emojiTarget){await toggleReaction(emojiTarget,item.name);return;}
      const input=$('message'),[start,end]=emojiSelection;
      input.setRangeText(item.custom?':'+item.name+':':item.symbol,start,end,'end');input.focus();input.dispatchEvent(new Event('input'));
    };grid.append(b);
  }
  $('emoji-more').hidden=items.length<=emojiPageSize;
  $('emoji-status').textContent=(items.length?'Найдено: '+items.length:'Смайлики не найдены')+(customEmojiError?' · '+customEmojiError:customEmojiLoading?' · Загружаем серверные смайлики…':' · Серверных: '+customEmoji.size);
}
$('emoji-search').oninput=()=>{emojiPageSize=200;renderEmojiPicker();};
$('emoji-tone').onchange=renderEmojiPicker;
$('emoji-more').onclick=()=>{emojiPageSize+=200;renderEmojiPicker();};

let emojiSuggestions=[],emojiSuggestionIndex=0,emojiSuggestionContext=null;
function emojiAt(text,caret){
  const before=text.slice(0,caret),match=before.match(/(?:^|[\s(]):([a-zA-Z0-9_+\-]{2,})$/);
  if(!match)return null;
  if((before.match(/`/g)||[]).length%2)return null;
  return {start:caret-match[1].length-1,end:caret,term:match[1].toLowerCase()};
}
function hideEmojiSuggestions(){emojiSuggestions=[];emojiSuggestionContext=null;$('emoji-suggestions').hidden=true;}
function selectEmojiSuggestion(item){
  if(!item||!emojiSuggestionContext)return;
  const input=$('message'),ctx=emojiSuggestionContext;
  input.setRangeText(':'+item.name+': ',ctx.start,ctx.end,'end');hideEmojiSuggestions();input.focus();input.dispatchEvent(new Event('input'));
}
function highlightEmojiSuggestion(){
  [...$('emoji-suggestions').children].forEach((b,i)=>{b.classList.toggle('selected',i===emojiSuggestionIndex);b.setAttribute('aria-selected',String(i===emojiSuggestionIndex));});
}
function updateEmojiSuggestions(){
  const input=$('message'),ctx=emojiAt(input.value,input.selectionStart);
  if(!current||!me||input.selectionStart!==input.selectionEnd||!ctx){hideEmojiSuggestions();return;}
  const matches=[];
  for(const name of customEmoji.keys())if(name.toLowerCase().includes(ctx.term))matches.push({name});
  for(const e of mattermostEmojiData)if(e[1].some(n=>n.includes(ctx.term)))matches.push({name:e[0],symbol:e[2]});
  matches.sort((a,b)=>(a.name.startsWith(ctx.term)?0:1)-(b.name.startsWith(ctx.term)?0:1));
  emojiSuggestions=matches.slice(0,8);emojiSuggestionIndex=0;emojiSuggestionContext=ctx;
  const box=$('emoji-suggestions');box.replaceChildren();
  for(const item of emojiSuggestions){const b=document.createElement('button');b.type='button';b.className='mention-option';b.setAttribute('role','option');b.tabIndex=-1;appendEmoji(b,item.name,item.symbol);b.append(document.createTextNode(' :'+item.name+':'));b.onmousedown=e=>e.preventDefault();b.onclick=()=>selectEmojiSuggestion(item);box.append(b);}
  box.hidden=!emojiSuggestions.length;highlightEmojiSuggestion();
}
function emojiSuggestionKey(e){
  if(e.isComposing||$('emoji-suggestions').hidden)return false;
  if(e.key==='Escape'){e.preventDefault();hideEmojiSuggestions();return true;}
  if(e.key==='ArrowDown'||e.key==='ArrowUp'){e.preventDefault();emojiSuggestionIndex=(emojiSuggestionIndex+(e.key==='ArrowDown'?1:-1)+emojiSuggestions.length)%emojiSuggestions.length;highlightEmojiSuggestion();return true;}
  if((e.key==='Enter'||e.key==='Tab')&&!e.shiftKey){e.preventDefault();selectEmojiSuggestion(emojiSuggestions[emojiSuggestionIndex]);return true;}
  return false;
}
$('message').addEventListener('input',updateEmojiSuggestions);
$('message').addEventListener('click',updateEmojiSuggestions);
$('message').addEventListener('keyup',e=>{if(['ArrowLeft','ArrowRight','Home','End'].includes(e.key))updateEmojiSuggestions();});
document.addEventListener('pointerdown',e=>{if(e.target!==$('message')&&!$('emoji-suggestions').contains(e.target))hideEmojiSuggestions();});
