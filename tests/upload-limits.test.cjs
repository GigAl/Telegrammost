const assert=require('node:assert/strict'),vm=require('node:vm'),fs=require('node:fs');
const {File}=require('node:buffer');
let calls=0,inflight=0,maxInflight=0;
const context=vm.createContext({demo:false,FormData,Date,errorText:e=>e.message,
  mm:async(path,options)=>{
    if(path.startsWith('config/client'))return {MaxFileSize:String(250*1024*1024),EnableFileAttachments:'true'};
    assert.equal(path,'files');assert.equal(options.body.getAll('files').length,1);assert.equal(options.body.get('channel_id'),'room');
    calls++;inflight++;maxInflight=Math.max(maxInflight,inflight);await new Promise(r=>setTimeout(r,5));inflight--;return {file_infos:[{id:'file'+calls}]};
  }
});
vm.runInContext(fs.readFileSync('internal/assets/web/upload-limits.js','utf8'),context);
context.big={name:'movie.mp4',size:200*1024*1024};
(async()=>{
 await vm.runInContext('loadUploadLimits()',context);assert.equal(vm.runInContext('attachmentLimitError([big])',context),'','200 MiB must be accepted when server allows 250 MiB');
 vm.runInContext('serverAttachmentLimit=100*1024*1024',context);const error=vm.runInContext('attachmentLimitError([big])',context);assert.ok(error.includes('movie.mp4')&&error.includes('200 МиБ')&&error.includes('Лимит сервера Mattermost: 100 МиБ'));
 vm.runInContext('resetUploadLimits()',context);assert.equal(vm.runInContext('attachmentLimitError([big])',context),'','hidden server config must not impose old 45 MiB cap');
 vm.runInContext('serverAttachmentsEnabled=false',context);assert.ok(vm.runInContext('attachmentLimitError([big])',context).includes('отключены'));
 vm.runInContext('resetUploadLimits()',context);context.selected=[new File(['a'],'one.png',{type:'image/png'}),new File(['bbb'],'two.mp4',{type:'video/mp4'})];
 // Первый из двух файлов занимает четверть общего объёма.
 const progress=[];
 context.report=(index,total,fraction)=>progress.push([index,total,fraction]);
 const ids=await vm.runInContext('uploadAttachments("room",selected,report)',context);
 assert.deepEqual(progress,[[1,2,0],[1,2,0.25],[2,2,0.25],[2,2,1]]);
 assert.deepEqual(Array.from(ids),['file1','file2']);assert.equal(maxInflight,1);
 console.log('Server upload limits, clear size errors, 200 MiB selection and sequential single-file uploads passed');
})().catch(e=>{console.error(e);process.exitCode=1;});
