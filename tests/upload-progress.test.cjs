const assert=require('node:assert/strict');
const fs=require('node:fs');
const vm=require('node:vm');

const source=fs.readFileSync('internal/assets/web/app.js','utf8');
const submit=source.slice(source.indexOf("$('composer').onsubmit="),source.indexOf("$('message').onkeydown="));
function fixture(){
  const nodes={};
  const get=id=>nodes[id]??={hidden:true};
  get('message').value='Черновик';
  const context=vm.createContext({
    attachmentDrafts:new Map([['room',[]]]),renderFiles(){get('attachments').count=context.files.length;},
    $:get,AbortController,current:{id:'room'},generation:1,busy:false,reply:null,demo:false,
    files:[{name:'a.txt'},{name:'b.txt'}],discussionReplyProps:()=>({}),toast(){},errorText:e=>e.message
  });
  vm.runInContext(submit,context);
  return {get,context,send:()=>get('composer').onsubmit({preventDefault(){}})};
}

// Полоса исчезает при 100 %, даже если сервер ещё не подтвердил публикацию.
async function testUploadComplete(){
  // Arrange
  const {get,context,send}=fixture();
  let published=false;
  context.uploadAttachments=async(id,files,report)=>{report(2,2,1);return ['a','b'];};
  context.post=async()=>{
    published=true;
    const hidden=get('send-progress').hidden&&get('cancel-upload').hidden;
    context.hiddenAtPost=hidden;
    throw Error('Отказ сервера');
  };
  // Act
  await send();
  // Assert
  assert.ok(published);
  assert.equal(context.hiddenAtPost,true);
  assert.equal(context.files.length,2);
  assert.equal(get('send').disabled,false);
}

// Отмена убирает плашки и сохранённые вложения, оставляя текст сообщения.
async function testUploadCancel(){
  // Arrange
  const {get,context,send}=fixture();
  let published=false;
  context.post=()=>{published=true;};
  context.uploadAttachments=async(id,files,report,signal)=>{
    report(1,2,0.25);
    get('cancel-upload').onclick();
    context.aborted=signal.aborted;
    return ['a'];
  };
  // Act
  await send();
  // Assert
  assert.equal(context.aborted,true);
  assert.equal(published,false);
  assert.equal(get('message').value,'Черновик');
  assert.equal(context.files.length,0);
  assert.equal(get('attachments').count,0);
  assert.equal(context.attachmentDrafts.has('room'),false);
  assert.ok(get('send-progress').hidden&&get('cancel-upload').hidden);
  assert.equal(get('send').disabled,false);
}

// После перехода в другой чат отмена затрагивает только исходный черновик.
async function testCancelAfterChatChange(){
  // Arrange
  const {get,context,send}=fixture();
  const other=[{name:'other.txt'}];
  context.uploadAttachments=async()=>{
    context.current={id:'other'};
    context.files=other;
    get('cancel-upload').onclick();
    return [];
  };
  // Act
  await send();
  // Assert
  assert.equal(context.attachmentDrafts.has('room'),false);
  assert.equal(context.files,other);
  assert.equal(context.files.length,1);
}

Promise.all([testUploadComplete(),testUploadCancel(),testCancelAfterChatChange()]).catch(e=>{console.error(e);process.exitCode=1;});
