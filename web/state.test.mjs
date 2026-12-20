import test from "node:test"
import assert from "node:assert/strict"
import {readCart,stepPrice,priceWarning} from "./src/state.ts"

test("saved selection keeps one valid offer and ignores injected totals",()=>{
  assert.deepEqual(readCart('[{"id":2,"seen":999},{"id":2,"seen":200,"total":1},{"id":0},{"id":1.5}]'),[{id:2,seen:200}])
  assert.deepEqual(readCart(null),[])
  assert.throws(()=>readCart("broken"))
})
test("ten cent controls preserve exact cents",()=>{
  assert.equal(stepPrice("5.99",1),"6.09")
  assert.equal(stepPrice("5.99",-1),"5.89")
  assert.equal(stepPrice("0.04",-1),"0.00")
})
test("price bounds accept cents and reject inverted or invalid ranges",()=>{
  assert.equal(priceWarning("5.99","5.99"),"")
  assert.equal(priceWarning("",""),"")
  for(const s of ["1.234","-2","1e3","NaN","10"])assert.ok(priceWarning(s,"9"))
})
