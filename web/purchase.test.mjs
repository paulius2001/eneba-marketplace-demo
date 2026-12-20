import test from "node:test"
import assert from "node:assert/strict"
import {remaining,sameCart} from "./src/purchase.ts"

const items=[{id:1,seen:199},{id:2,seen:299}]
const request={items:[{id:2,price:299},{id:1,price:199}]}
test("a stale checkout cannot silently use a different cart",()=>{
  assert.equal(sameCart(items,request),true)
  assert.equal(sameCart(items.slice(1),request),false)
  assert.equal(sameCart([{id:1,seen:200},items[1]],request),false)
})
test("confirmation preserves offers added while payment was pending",()=>{
  const extra={id:3,seen:399}
  assert.deepEqual(remaining([...items,extra],request.items),[extra])
  assert.deepEqual(remaining([extra],request.items),[extra])
})
