const assert=require('node:assert/strict'),vm=require('node:vm'),fs=require('node:fs');
const elements=new Map();const $=id=>{if(!elements.has(id))elements.set(id,{value:'',textContent:'',disabled:false,open:false,scrollTop:25,addEventListener(){},focus(){},showModal(){this.open=true;},close(){this.open=false;}});return elements.get(id);};
let calls=0,fail=true;
const original={id:'post1',user_id:'me',channel_id:'room1',message:'old',file_ids:['file1']};
const context=vm.createContext({$,document:{addEventListener(){}},addEventListener(){},me:{id:'me'},generation:1,demo:false,posts:new Map([['post1',original]]),order:['post1'],channels:[],current:null,notePostChange(){},renderMessages(){},toast(){},errorText:String,
 syncDiscussionPost(){},mm:async(path,options)=>{calls++;assert.equal(path,'posts/post1/patch');assert.equal(options.method,'PUT');assert.deepEqual(JSON.parse(options.body),{message:'new'});if(fail)throw Error('offline');return {...original,message:'new',edit_at:123};}
});
vm.runInContext(fs.readFileSync('internal/assets/web/context-menu.js','utf8'),context);
(async()=>{
 vm.runInContext("openEditMessage(posts.get('post1'))",context);assert.equal($('edit-message-text').value,'old');
 $('edit-message-text').value='new';const submit=$('edit-message-form').onsubmit;
 await submit({preventDefault(){}});assert.equal($('edit-message-dialog').open,true);assert.equal($('edit-message-text').value,'new');assert.match($('edit-message-error').textContent,/offline/);assert.equal(context.posts.get('post1').message,'old');
 fail=false;await submit({preventDefault(){}});assert.equal($('edit-message-dialog').open,false);assert.equal(context.posts.get('post1').message,'new');assert.deepEqual(context.posts.get('post1').file_ids,['file1']);assert.equal(calls,2);
 vm.runInContext("openEditMessage(posts.get('post1'));generation++",context);$('edit-message-text').value='newer';await submit({preventDefault(){}});assert.equal(calls,2);
 console.log('Editing: patch endpoint, preserved attachments, failed draft, retry and stale session passed');
})().catch(err=>{console.error(err);process.exitCode=1;});
