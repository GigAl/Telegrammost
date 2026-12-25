const assert=require('node:assert/strict'),fs=require('node:fs'),vm=require('node:vm');
function fixture(){
 const element={addEventListener(){},replaceChildren(){},focus(){},classList:{add(){},remove(){}}};
 const context=vm.createContext({$:()=>element,document:{querySelector:()=>element,activeElement:null},
  addEventListener(){},current:{id:'room'},posts:new Map(),demo:false,hydrate:async()=>{},queuePostNavigation(){},errorText:String,mm:async()=>({posts:{}})});
 vm.runInContext(fs.readFileSync('internal/assets/web/discussion.js','utf8'),context);
 // Rendering is exercised with the real DOM in tools/discussion-smoke.cjs.
 vm.runInContext('renderDiscussion=()=>{};syncDiscussionSize=()=>{}',context);
 return {context,run:code=>vm.runInContext(code,context)};
}
const post=(id,root='',parent='',channel='room')=>({id,channel_id:channel,root_id:root,user_id:'me',create_at:1,message:id,props:parent?{telegrammost_parent_id:parent}:{}});
(async()=>{
 let f=fixture();f.context.values=[post('root'),post('old','root'),post('a','root','root'),post('b','root','a'),post('other','root','a','private'),post('unrelated')];
 const tree=f.run("buildDiscussionTree(values,'root','room')");
 assert.deepEqual(Array.from(tree.root.children,n=>n.id),['a','old']);
 assert.equal(tree.nodes.get('b').parentID,'a');assert.equal(tree.nodes.size,4);
 assert.equal(f.run("discussionParentID({root_id:'root',props:{telegrammost_parent_id:{bad:true}}})"),'root');
 assert.equal(f.run("discussionParentID({root_id:'root',props:{telegrammost_parent_id:'<script>'}})"),'root');
 assert.equal(f.run("discussionReplyProps({id:'answer'}).telegrammost_parent_id"),'answer');

 f.context.values=[post('a','root','b'),post('b','root','a'),post('missing','root','gone'),{...post('deleted','root'),delete_at:123},post('self','root','self')];
 const broken=f.run("buildDiscussionTree(values,'root','room')");
 assert.equal(broken.root.post,null,'missing origin needs a placeholder');
 assert.equal(broken.nodes.get('missing').parentID,'root');assert.equal(broken.nodes.get('missing').uncertain,true);
 assert.equal(broken.nodes.get('deleted').post.delete_at,123,'deleted nodes must preserve their descendants');
 for(const node of broken.nodes.values()){
  const seen=new Set();let item=node;
  while(item){assert.ok(!seen.has(item.id),'cycle survived');seen.add(item.id);item=broken.nodes.get(item.parentID);}
 }
 f.context.values=[post('root')];for(let i=0;i<3000;i++)f.context.values.push(post('p'+i,'root',i?'p'+(i-1):'root'));
 assert.equal(f.run("buildDiscussionTree(values,'root','room').nodes.size"),3001);

 f=fixture();const root=post('root'),reply=post('reply','root','root');
 f.context.posts.set(root.id,root);let complete;
 f.context.mm=path=>{assert.equal(path,'posts/root/thread');return new Promise(resolve=>{complete=resolve;});};
 const loading=f.run("openDiscussion(posts.get('root'))");
 f.context.event=reply;f.run('syncDiscussionPost(event)');complete({posts:{root}});await loading;
 assert.equal(f.run("discussion.rows.get('reply').message"),'reply','live arrivals must survive a pending history response');
 f.run('closeDiscussion()');

 let finishHydrate;f.context.hydrate=()=>new Promise(resolve=>{finishHydrate=resolve;});
 const pending=f.run("openDiscussion(posts.get('root'))");complete({posts:{root,reply}});await new Promise(setImmediate);
 f.context.event={...reply,message:'edited during hydration'};f.run('syncDiscussionPost(event)');finishHydrate();await pending;
 assert.equal(f.run("discussion.rows.get('reply').message"),'edited during hydration');
 f.context.hydrate=async()=>{};

 f.run('closeDiscussion()');const abandoned=f.run("openDiscussion(posts.get('root'))");f.run('closeDiscussion()');complete({posts:{root}});await abandoned;
 assert.equal(f.run('discussion'),null,'closed or switched threads must ignore stale responses');
 f.context.mm=async()=>{throw Error('forbidden');};await f.run("openDiscussion(posts.get('root'))");
 assert.match(f.run('discussion.error'),/forbidden/);assert.equal(f.run('discussion.loading'),false);
 console.log('Discussion tree: exact parents, old replies, channel isolation, cycles, deleted origins, deep threads, live races, stale requests and errors passed');
})().catch(error=>{console.error(error);process.exitCode=1;});
