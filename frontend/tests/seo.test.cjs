const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs'),vm=require('node:vm'),ts=require('typescript');
const load=(file,extra={})=>{const ctx={exports:{},process:{env:{NEXT_PUBLIC_SITE_URL:'https://x.test/'}},URL,...extra};vm.runInNewContext(ts.transpileModule(fs.readFileSync(file,'utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS}}).outputText,ctx);return ctx.exports;};
test('site name is never repeated in a title',()=>{
 const {pageTitle}=load('lib/seo.ts');
 assert.equal(pageTitle('Çerez Politikası | İstanbul Vitamin').absolute,'Çerez Politikası | İstanbul Vitamin');
 assert.equal(pageTitle('Serumlar'),'Serumlar');
});
test('meta description is plain text with a sensible length',()=>{
 const {metaDescription}=load('lib/seo.ts');
 assert.equal(metaDescription('<p>Nem &amp; bakım</p>\n<b>ürünü</b>'),'Nem & bakım ürünü');
 const long=metaDescription('kelime '.repeat(60));assert(long.length<=160&&long.endsWith('…')&&!long.includes('keli…'));
 assert.equal(metaDescription('',undefined,'Yedek'),'Yedek');
});
test('a category has one canonical address however it is reached',()=>{
 const {categoryPath}=load('lib/seo.ts');
 const tree=[{id:1,slug:'cilt',children:[{id:2,slug:'serum',children:[{id:3,slug:'c-vitamini'}]}]}];
 assert.equal(categoryPath(tree,3),'/cilt/serum/c-vitamini');
 assert.equal(categoryPath(tree,9),null);
});
test('only a real 404 is reported as missing',async()=>{
 const setup=status=>load('lib/fetch-api.ts',{fetch:async()=>({ok:status===200,status,json:async()=>({data:{brand:{id:1}}})})}).fetchEntity;
 assert.equal((await setup(200)('/x')).id,1);
 assert.equal(await setup(404)('/x'),null);
 await assert.rejects(setup(503)('/x'));
});
