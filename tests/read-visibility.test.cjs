const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');

function fixture(){
 const element={addEventListener(){}};
 const room={id:'room',total_msg_count:12,_unread:2};
 let calls=0,renders=0,refreshes=0;
 const context=vm.createContext({
  $:()=>element,document:{hidden:false,hasFocus:()=>true,querySelectorAll:()=>[],addEventListener(){}},
  addEventListener(){},setInterval(){},generation:1,demo:false,me:{id:'me'},current:room,
  channels:[room],readCounts:new Map(),renderChannels(){renders++;},
  post:async()=>{calls++;return {status:'OK'};},api:async()=>({}),
  requestLiveRefresh(){refreshes++;},refreshPresence(){},
 });
 vm.runInContext(fs.readFileSync('internal/assets/web/features.js','utf8'),context);
 return {context,room,run:code=>vm.runInContext(code,context),stats:()=>({calls,renders,refreshes})};
}

(async()=>{
 let f=fixture();
 f.run('nativeAppVisible=false;resumeChatUpdates()');
 assert.equal(f.run('nativeAppVisible'),false,'DOM focus must not override native tray state');
 assert.equal(f.stats().refreshes,0);
 await f.run('markChannelRead(current)');
 assert.equal(f.stats().calls,0,'hidden WebView must not send a read request even with DOM focus');
 assert.equal(f.room._unread,2);

 for(const state of ['document.hidden=true','document.hasFocus=()=>false']){
  f=fixture();f.run(state);await f.run('markChannelRead(current)');
  assert.equal(f.stats().calls,0);assert.equal(f.room._unread,2);
 }

 f=fixture();f.context.post=async()=>({marked:false});
 await f.run('markChannelRead(current)');assert.equal(f.room._unread,2);
 assert.equal(f.context.readCounts.size,0,'native rejection must preserve unread counts');

 f=fixture();let complete;
 f.context.post=()=>new Promise(resolve=>{complete=resolve;});
 const pending=f.run('markChannelRead(current)');
 f.run('nativeAppVisible=false');complete({status:'OK'});await pending;
 assert.equal(f.room._unread,2,'a late response must not clear badges after hiding');
 assert.equal(f.context.readCounts.size,0);

 f=fixture();await f.run('markChannelRead(current)');
 assert.equal(f.stats().calls,1);assert.equal(f.room._unread,0);
 assert.equal(f.context.readCounts.get('room'),12);
 console.log('Read state preserves unread messages in tray, on blur, on native rejection and during pending requests; active reading succeeds');
})().catch(error=>{console.error(error);process.exitCode=1;});
