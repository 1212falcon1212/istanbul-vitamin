const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs'),vm=require('node:vm'),ts=require('typescript');
const load=file=>{const ctx={exports:{},require:name=>load(name.replace('./','lib/')+'.ts')};vm.runInNewContext(ts.transpileModule(fs.readFileSync(file,'utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS}}).outputText,ctx);return ctx.exports;};
const {fillPageTokens}=load('lib/page-tokens.ts');
test('page tokens follow settings and are escaped',()=>{
 assert.equal(fillPageTokens('<p>{{adres}}</p>',{address:'A & B <x>'}),'<p>A &amp; B &lt;x&gt;</p>');
 assert.equal(fillPageTokens('<a href="tel:{{telefon_link}}">{{telefon}}</a>',{phone:'0532 200 09 55'}),'<a href="tel:05322000955">0532 200 09 55</a>');
 assert.match(fillPageTokens('<li>{{standart_kargo}} ({{ucretsiz_kargo}} üzeri ücretsiz), {{hizli_kargo}}</li>',{default_cargo_fee:'49,90'}),/49,90 TL \(500 TL üzeri ücretsiz\), 59,90 TL/);
});
test('a line whose information is missing is dropped, never shown empty',()=>{
 const html='<ul><li>Ünvan: {{unvan}}</li><li>MERSİS: {{mersis}}</li></ul><p>Metin</p><p>{{bilinmeyen}}</p>';
 assert.equal(fillPageTokens(html,{company_legal_name:'X Ltd.'}),'<ul><li>Ünvan: X Ltd.</li></ul><p>Metin</p>');
});
