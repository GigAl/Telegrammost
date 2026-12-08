const assert=require('node:assert/strict');const vm=require('node:vm');const fs=require('node:fs');
const element={addEventListener(){}};
const context=vm.createContext({$:()=>element,document:{querySelectorAll:()=>[],addEventListener(){}},addEventListener(){},setInterval(){}});
vm.runInContext(fs.readFileSync('internal/assets/web/features.js','utf8'),context);
for(const [width,height]of [[486,600],[262,256],[262,136],[700,300]]){
 const result=vm.runInContext(`emojiLayout(69,${width},${height})`,context),rows=Math.ceil(69/result.columns);
 assert.ok(result.cell>0);
 assert.ok(result.columns*result.cell+(result.columns-1)*3<=width,'emoji columns overflow');
 assert.ok(rows*result.cell+(rows-1)*3<=height,'emoji rows overflow');
}
assert.equal(vm.runInContext('emojiLayout(69,486,600).columns',context),8,'desktop should use a balanced grid');
console.log('Emoji grid fits desktop, narrow and short viewports without overflow');
