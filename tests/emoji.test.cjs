const assert=require('node:assert/strict'),fs=require('node:fs'),vm=require('node:vm');
const elements=new Map();const $=id=>{if(!elements.has(id))elements.set(id,{addEventListener(){},replaceChildren(){},close(){},hidden:true});return elements.get(id);};
const context=vm.createContext({$,document:{querySelectorAll:()=>[],addEventListener(){}},addEventListener(){},setInterval(){},Map,Set,URL,AbortController});
for(const file of ['emoji-data.js','features.js','emoji.js'])vm.runInContext(fs.readFileSync('internal/assets/web/'+file,'utf8'),context);
assert.ok(vm.runInContext('mattermostEmojiData.length',context)>=3300);
for(const [input,expected]of [[':smile:','😄'],[':thumbsup:','👍'],[':+1_medium_skin_tone:','👍🏽'],[':rocket:','🚀'],[':unknown_name:',':unknown_name:'],[':party_parrot:',':party_parrot:']]){context.input=input;assert.equal(vm.runInContext('emojify(input)',context),expected);}
assert.equal(vm.runInContext("emojiAt('hello :sm',9).term",context),'sm');
assert.equal(vm.runInContext("emojiAt('https://host:sm',15)",context),null);
assert.equal(vm.runInContext("emojiAt('`:sm',4)",context),null);
assert.equal(vm.runInContext("emojiAt(':s',2)",context),null);
assert.equal(vm.runInContext("emojiBySymbol.get('👍🏽')[0]",context),'+1_medium_skin_tone');
console.log('Mattermost catalog, aliases, toned reaction names, unknown custom fallback, colon completion boundaries passed');
