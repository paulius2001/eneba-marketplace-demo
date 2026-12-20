import test from "node:test"
import assert from "node:assert/strict"
import { insights } from "./src/prices.ts"

test("even count, half cents and unsorted input",()=>{
  assert.deepEqual(insights([724,499,649,574]),{lowest:499,average:611.5,median:611.5,spread:225,savings:112.5})
})
test("outliers affect the mean but not the middle offer",()=>{
  assert.deepEqual(insights([100,200,900]),{lowest:100,average:400,median:200,spread:800,savings:100})
})
test("empty, tied and single offers",()=>{
  assert.equal(insights([]),null)
  assert.equal(insights([200,200]).savings,0)
  assert.equal(insights([120]).spread,0)
})
