import test from "node:test"
import assert from "node:assert/strict"
import { readFileSync, readdirSync } from "node:fs"
import { createHash } from "node:crypto"

test("each seeded game has a distinct 4:5 WebP with the exact slug",()=>{
  const seed=readFileSync(new URL("../db/seed.sql",import.meta.url),"utf8")
  const products=seed.split("INSERT INTO demo_products VALUES")[1].split(";")[0]
  const slugs=Array.from(products.matchAll(/\('([a-z0-9-]+)',/g),match=>match[1])
  const folder=new URL("./covers/",import.meta.url)
  assert.equal(slugs.length,30)
  assert.deepEqual(readdirSync(folder).filter(n=>n.endsWith(".webp")).sort(),slugs.map(s=>s+".webp").sort())
  const hashes=new Set()
  for(const slug of slugs){
    const bytes=readFileSync(new URL(slug+".webp",folder))
    // Lossy VP8 frame header in the exported RGB WebPs.
    assert.equal(bytes.toString("ascii",8,16),"WEBPVP8 ",slug)
    const width=bytes.readUInt16LE(26)&0x3fff
    const height=bytes.readUInt16LE(28)&0x3fff
    assert.ok(width>0&&width*5===height*4,slug)
    hashes.add(createHash("sha256").update(bytes).digest("hex"))
  }
  assert.equal(hashes.size,slugs.length)
})
