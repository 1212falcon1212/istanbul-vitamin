const {test}=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs'),vm=require('node:vm'),ts=require('typescript');
const ctx={exports:{}};
vm.runInNewContext(ts.transpileModule(fs.readFileSync('lib/checkout-pricing.ts','utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS}}).outputText,ctx);
const {shippingRates,shippingCost,checkoutTotals}=ctx.exports;
const same=(a,b)=>assert.deepEqual(JSON.parse(JSON.stringify(a)),b);
// Beklenen değerler backend/internal/pricing ve order_flow_test.go ile aynıdır.
test('shipping follows admin settings and falls back on invalid values',()=>{
 same(shippingRates({}),{standard:39.9,express:59.9,freeOver:500});
 same(shippingRates({default_cargo_fee:'49,90',express_cargo_fee:'80',min_free_shipping:'750'}),{standard:49.9,express:80,freeOver:750});
 for(const bad of ['','abc','-5','Infinity']) same(shippingRates({default_cargo_fee:bad,express_cargo_fee:bad,min_free_shipping:bad}),{standard:39.9,express:59.9,freeOver:500});
 assert.equal(shippingCost(shippingRates({}),'standard',499.99),39.9);
 assert.equal(shippingCost(shippingRates({}),'standard',500),0);
 assert.equal(shippingCost(shippingRates({}),'express',5000),59.9);
 assert.equal(shippingCost(shippingRates({min_free_shipping:'0'}),'standard',1),0);
});
test('VAT is inside the total, never added to it',()=>{
 same(checkoutTotals([{gross:400,rate:20}],0,39.9),{subtotal:400,discount:0,shipping:39.9,tax:66.67,total:439.9});
 same(checkoutTotals([{gross:600,rate:0}],0,0),{subtotal:600,discount:0,shipping:0,tax:0,total:600});
});
test('coupon is split across VAT rates to the kuruş',()=>{
 same(checkoutTotals([{gross:99.99,rate:20},{gross:110,rate:10},{gross:50,rate:0}],26,0),{subtotal:259.99,discount:26,shipping:0,tax:24,total:233.99});
 assert.equal(checkoutTotals([{gross:100,rate:20}],250,0).total,0);
});
