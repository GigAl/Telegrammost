'use strict';
const markdown=window.markdownit({html:false,linkify:true,breaks:true,typographer:false});
function renderMarkdown(container,text){
  container.classList.add('markdown');
  // Raw HTML is disabled. Only Markdown-it generates markup; message HTML is escaped.
  container.innerHTML=markdown.render(String(text));
  const base=($('server').value||location.origin).replace(/\/$/,'')+'/';
  for(const a of container.querySelectorAll('a')){
    try{
      const url=new URL(a.getAttribute('href'),base);if(!['https:','http:','mailto:'].includes(url.protocol))throw Error('Unsafe link');
      a.href=url.href;const id=linkedPost(url);
      if(id){a.onclick=e=>{e.preventDefault();jumpToPost(id);};}
      else{a.target='_blank';a.rel='noopener noreferrer';}
    }catch{a.replaceWith(document.createTextNode(a.textContent));}
  }
  for(const img of container.querySelectorAll('img')){
    try{const url=new URL(img.getAttribute('src'),base);if(!['https:','http:'].includes(url.protocol))throw Error('Unsafe image');img.src=url.href;img.loading='lazy';img.referrerPolicy='no-referrer';}
    catch{img.replaceWith(document.createTextNode(img.alt));}
  }
  const walker=document.createTreeWalker(container,NodeFilter.SHOW_TEXT);let node;
  const textNodes=[];while((node=walker.nextNode()))if(!node.parentElement.closest('code,pre'))textNodes.push(node);
  for(const node of textNodes)node.nodeValue=emojify(node.nodeValue);
  for(const li of container.querySelectorAll('li')){
    const node=(li.firstElementChild?.tagName==='P'?li.firstElementChild:li).firstChild;
    if(node?.nodeType!==Node.TEXT_NODE)continue;const match=node.nodeValue.match(/^\[([ xX])\]\s/);if(!match)continue;
    const check=document.createElement('input');check.type='checkbox';check.disabled=true;check.checked=match[1]!==' ';node.nodeValue=node.nodeValue.slice(match[0].length);node.before(check);li.classList.add('task-item');
  }
}
