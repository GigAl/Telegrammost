const assert=require('node:assert/strict');
const vm=require('node:vm');
const fs=require('node:fs');
const calls=[];
const box={addEventListener(){},scrollTop:0,scrollHeight:0,clientHeight:0};
const context=vm.createContext({Blob,URL,Uint8Array,AbortController,ResizeObserver:class{observe(){}},$:()=>box,
  mm:async path=>{calls.push(path);if(path.endsWith('/info'))throw Error('HTTP 404');return new Response(new Uint8Array([137,80,78,71,13,10,26,10]),{headers:{'Content-Type':'application/octet-stream'}});}
});
vm.runInContext(fs.readFileSync('internal/assets/web/media.js','utf8'),context);
(async()=>{
  assert.equal(vm.runInContext("mediaType({mime_type:'Image/JPEG; charset=binary'})",context),'image/jpeg');
  assert.equal(vm.runInContext("mediaType({mime_type:'application/octet-stream',name:'photo.PNG'})",context),'image/png');
  const info=await vm.runInContext("attachmentEntry('photo1').info",context);
  assert.equal(info.mime_type,'image/png');
  const url=await vm.runInContext("attachmentURL('photo1',attachmentEntry('photo1'))",context);
  assert.ok(url.startsWith('blob:'));
  assert.equal(calls.length,2,'fallback must reuse the downloaded file');
  const hint=await vm.runInContext("attachmentEntry('photo2',{mime_type:'image/png',name:'photo.png'}).info",context);
  assert.equal(hint.name,'photo.png');assert.equal(calls.length,2,'post metadata must avoid /info');
  const abort=vm.runInContext("attachmentEntry('photo1').abort",context);
  vm.runInContext('clearMediaCache()',context);
  assert.equal(abort.signal.aborted,true,'changing chats must abort outstanding media requests');
  assert.equal(vm.runInContext('mediaCache.size',context),0);
  console.log('Media metadata, MIME normalization, binary fallback and cache tests passed');
})().catch(e=>{console.error(e);process.exitCode=1;});
