const assert=require('node:assert/strict');
const vm=require('node:vm');
const fs=require('node:fs');
const MarkdownIt=require('../internal/assets/web/vendor/markdown-it.min.js');
const md=new MarkdownIt({html:false,linkify:true});
const html=md.render('**bold** _italic_ ~~deleted~~\n\n| A | B |\n|---|---|\n|1|2|\n\n```go\nfmt.Println(1)\n```\n\n<script>alert(1)</script>\n[x](javascript:alert(1))');
assert.ok(html.includes('<strong>bold</strong>')&&html.includes('<table>')&&html.includes('language-go'));
assert.ok(!html.includes('<script>')&&!html.includes('href="javascript:'));
function element(){return {children:[],hidden:false,disabled:false,textContent:'',setAttribute(){},append(...items){this.children.push(...items);},replaceChildren(){this.children=[];},close(){}};}
const elements=new Map();const $=id=>{if(!elements.has(id))elements.set(id,element());return elements.get(id);};
const context=vm.createContext({$,document:{createElement:element},addEventListener(){},me:{id:'me'},generation:1,teams:[],demo:false,Date,Map,Set,encodeURIComponent,URLSearchParams,
 hydrate:async()=>{},userName:()=> 'Anna',messagePreview:s=>s,
 post:async()=>({order:['p1'],posts:{p1:{id:'p1',user_id:'anna',message:'History result',create_at:1}},next:false})});
vm.runInContext(fs.readFileSync('internal/assets/web/advanced.js','utf8'),context);
vm.runInContext("presence.set('anna',{user_id:'anna',status:'offline',last_activity_at:0})",context);
assert.ok(vm.runInContext("presenceText('anna')",context).includes('недоступно'));
const meta=element();context.meta=meta;
vm.runInContext('renderChecks(meta,{metadata:{}})',context);assert.equal(meta.children[0].textContent,'✓');
vm.runInContext("renderChecks(meta,{metadata:{acknowledgements:[{user_id:'anna'}]}})",context);assert.equal(meta.children[1].textContent,'✓✓');
(async()=>{
 vm.runInContext("searchTeams=[{id:'team',display_name:'Team'}];searchQuery='History'",context);
 await vm.runInContext('fetchSearchPage(0)',context);
 assert.equal($('server-search-results').children.length,1);
 await vm.runInContext('fetchSearchPage(0)',context);
 assert.equal($('server-search-results').children.length,1,'search results duplicated');
 assert.equal($('server-search-more').hidden,true);
 console.log('Markdown safety, status fallback, confirmations and search deduplication passed');
})().catch(e=>{console.error(e);process.exitCode=1;});
