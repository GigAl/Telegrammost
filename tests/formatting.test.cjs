const assert=require('node:assert/strict');const vm=require('node:vm');const fs=require('node:fs');
const element={addEventListener(){}};const context=vm.createContext({$:()=>element,document:{querySelectorAll:()=>[]}});
vm.runInContext(fs.readFileSync('internal/assets/web/formatting.js','utf8'),context);
function edit(text,start,end,kind){return vm.runInContext(`formattedEdit(${JSON.stringify(text)},${start},${end},${JSON.stringify(kind)})`,context);}
assert.equal(edit('Hello world',6,11,'bold').value,'Hello **world**');
assert.equal(edit('Hello **world**',8,13,'bold').value,'Hello world');
assert.equal(edit('**word**',0,8,'bold').value,'word');
assert.equal(edit('one\ntwo',0,7,'bullet').value,'- one\n- two');
assert.equal(edit('- one\n- two',0,11,'bullet').value,'one\ntwo');
assert.equal(edit('one\ntwo',0,7,'numbered').value,'1. one\n2. two');
assert.equal(edit('\nword',0,5,'quote').value,'> \n> word');
assert.equal(edit('abc',0,3,'codeblock').value,'```\nabc\n```');
assert.equal(edit('a`b',0,3,'code').value,'``a`b``');
const placeholder=edit('',0,0,'italic');assert.equal(placeholder.value.slice(placeholder.start,placeholder.end),'текст');
const quote=edit('',0,0,'quote');assert.equal(quote.value,'> ');assert.equal(quote.start,2);assert.equal(quote.end,2);
const caret=edit('hello',3,3,'bullet');assert.equal(caret.value,'- hello');assert.equal(caret.start,5);
console.log('Formatting selection, toggling, multiline lists, code fences and placeholders passed');
