import { useState } from "react"
import { money, useData } from "./api"
import { readCart, storageKey } from "./state"
import { remaining, sameCart, type Purchase } from "./purchase"
import type { Quote, useCart } from "./Cart"
import type { useSession } from "./Account"

type CartState=ReturnType<typeof useCart>
type Session=ReturnType<typeof useSession>
type PurchasedItem={
  id:number; title:string; seller:string; platform:string
  region:string; price:number; key:string
}
type Order={id:number;date:string;total:number;items:PurchasedItem[]}
const path=location.pathname
const login="/login?next="+encodeURIComponent(path.slice(1))

export function Purchases({session,cart}:{session:Session;cart:CartState}){
  if(session.error)return <Retry text={session.error}/>
  if(session.id===undefined)return <p role="status">Checking your session…</p>
  if(!session.id)return <section className="notice">
    <h1>Sign in to continue</h1><p>Your cart stays in this browser.</p>
    <a className="cta" href={login}>Sign in or register →</a>
  </section>
  return path==="/checkout"?<Checkout key={session.id} buyer={session.id} cart={cart}/>:
    <Orders key={session.id}/>
}

function Retry({text}:{text:string}){
  return <section className="notice"><p role="alert">{text}</p>
    <button onClick={()=>location.reload()}>Reload</button> <a href="/orders">Order history</a>
  </section>
}

function Checkout({buyer,cart}:{buyer:number;cart:CartState}){
  const pendingKey="market.pending."+buyer
  const [outcome,choose]=useState<Purchase["outcome"]>("approve")
  const [busy,setBusy]=useState(false)
  const [message,setMessage]=useState("")
  const [revision,refresh]=useState(0)
  const [pending,setPending]=useState<Purchase|null|undefined>(()=>{
    try{
      const saved=localStorage.getItem(pendingKey)
      if(!saved)return null
      const value=JSON.parse(saved)
      if(typeof value?.checkoutId==="string"&&Array.isArray(value.items)&&
        value.items.every((i:unknown)=>typeof i==="object"&&i!==null&&"price" in i&&Number.isSafeInteger(i.price)))return value
    }catch{ /* Keep the cart intact if the browser blocks storage. */ }
    return undefined
  })
  const {items}=cart
  const ids=items.map(i=>i.id).join(",")
  const {data,error}=useData<Quote>(ids?"/api/cart?ids="+ids+"&refresh="+revision:"")
  const blocked=pending===undefined||!data||!data.items.length||data.items.some(i=>!i.available||items.find(c=>c.id===i.id)?.seen!==i.price)

  async function submit(request:Purchase){
    const stored=localStorage.getItem(pendingKey)
    if(stored!== (pending?JSON.stringify(pending):null)){
      location.reload()
      return
    }
    if(!pending&&!sameCart(readCart(localStorage.getItem(storageKey)),request)){
      setMessage("Your cart changed. Reload and review it before paying.")
      return
    }
    localStorage.setItem(pendingKey,JSON.stringify(request))
    setPending(request)
    const response=await fetch("/api/checkout",{
      method:"POST", headers:{"Content-Type":"application/json","X-Market-Request":"1","X-Market-Buyer":String(buyer)},
      body:JSON.stringify(request),signal:AbortSignal.timeout(20000)
    })
    const result=await response.json()
    if(response.status===401){location.replace(login);return}
    if(response.status>=500||response.status===408)throw Error()
    if(response.ok){
      const order:Order=result
      if(!Number.isSafeInteger(order.id)||!Array.isArray(order.items))throw Error()
      const latest=readCart(localStorage.getItem(storageKey))
      localStorage.setItem(storageKey,JSON.stringify(remaining(latest,order.items)))
      localStorage.removeItem(pendingKey)
      location.replace("/orders/"+order.id+"?confirmed=1")
      return
    }
    localStorage.removeItem(pendingKey)
    setPending(null)
    setMessage(result.error)
    refresh(n=>n+1)
  }

  async function pay(){
    if(busy||(!pending&&blocked))return
    setBusy(true)
    setMessage("")
    try{
      const request=pending??{
        checkoutId:crypto.randomUUID(),outcome,
        items:items.map(i=>({id:i.id,price:i.seen}))
      }
      // Share a pending request across tabs. PostgreSQL handles duplicate submissions.
      if(navigator.locks)await navigator.locks.request(pendingKey,()=>submit(request))
      else await submit(request)
    }catch{
      setMessage("Could not confirm payment. Check order history and retry the original request. Keep browser storage enabled.")
    }finally{setBusy(false)}
  }

  if(pending===undefined)return <Retry text="Cannot read your saved payment. Check browser storage and order history before retrying."/>
  return <>
    <div className="row"><h1>Checkout</h1><a href="/cart">← Edit cart</a></div>
    {message&&<p className="notice" role="alert">{message}</p>}
    {busy&&<button className="pay" disabled>Processing simulated payment…</button>}
    {pending?<section className="notice">
      <h2>{busy?"Confirming payment…":"Unconfirmed demo payment"}</h2>
      <p>{pending.items.length} offers · {money(pending.items.reduce((sum,i)=>sum+i.price,0))} · Simulated {pending.outcome==="approve"?"success":"decline"}. No real money is charged.</p>
      {!busy&&<><p>Retrying returns the existing order or completes the original request if it was never processed. Later cart edits are separate.</p>
        <button onClick={pay}>Retry original payment</button> <a href="/orders">Check orders</a></>}
    </section>:!items.length?<p>Your cart is empty. <a href="/store">Explore games →</a></p>:
    error?<Retry text={error}/>:!data?<p role="status">Checking offers…</p>:
    <div className="basket checkout">
      <section>
        <h2>Review your games</h2>
        {data.items.map(i=>{
          const seen=items.find(c=>c.id===i.id)?.seen
          return <div key={i.id} className="offer">
            <div className="item">
              <strong>{i.title||"Offer #"+i.id}</strong><p>{i.seller}</p>
              {!i.available?<small>Unavailable. Remove this offer before paying.</small>:
                seen!==i.price&&<small>Price changed from {money(seen??0)} to {money(i.price)}.{" "}
                  <button onClick={()=>cart.save(items.map(c=>c.id===i.id?{...c,seen:i.price}:c),"Price acknowledged")}>Accept {money(i.price)}</button>
                </small>}
            </div>
            {i.available?<strong>{money(i.price)}</strong>:
              <button onClick={()=>cart.save(items.filter(c=>c.id!==i.id),"Removed unavailable offer")}>Remove</button>}
          </div>
        })}
        <fieldset className="notice">
          <legend>Payment simulation</legend>
          <p>Choose an outcome. No real money will be charged.</p>
          <label><input type="radio" name="payment" checked={outcome==="approve"} onChange={()=>choose("approve")}/> Simulate success</label>
          <label><input type="radio" name="payment" checked={outcome==="decline"} onChange={()=>choose("decline")}/> Simulate decline</label>
        </fieldset>
      </section>
      <aside>
        <h2>Order summary</h2>
        <p>{data.items.filter(i=>i.available).length} digital keys · No fees</p>
        <div className="row"><strong>Total</strong><strong>{money(data.total)}</strong></div>
        {blocked&&<p role="alert">Review the offers above to continue.</p>}
        <button className="pay" disabled={busy||blocked} onClick={pay}>Pay {money(data.total)} · Simulation</button>
        <p>Demo only. Keys cannot be redeemed.</p>
      </aside>
    </div>}
  </>
}

function Key({value}:{value:string}){
  const [label,set]=useState("Copy key")
  async function copy(){
    try{await navigator.clipboard.writeText(value);set("Copied ✓")}
    catch{set("Select the key to copy manually")}
  }
  return <div className="key"><code>{value}</code><button onClick={copy} aria-live="polite">{label}</button></div>
}

function Orders(){
  const single=path!=="/orders"
  const {data,error}=useData<Order|Order[]>("/api"+path)
  if(error)return <Retry text={error}/>
  if(!data)return <p role="status">Loading purchases…</p>
  const orders=Array.isArray(data)?data:[data]
  const confirmed=single&&location.search==="?confirmed=1"
  return <>
    {confirmed&&<div className="celebrate" aria-hidden="true">
      {Array.from({length:18},(_,i)=><i key={i}/>)}
    </div>}
    <h1>{confirmed?"Purchase confirmed ✓":single?"Order details":"Order history"}</h1>
    <p>Simulated purchases only. No money was charged. These demo keys cannot be redeemed.</p>
    {!orders.length&&<p>You haven’t purchased any games yet.</p>}
    {orders.map(o=><section className="receipt notice" key={o.id}>
      <div className="row"><h2><a href={"/orders/"+o.id}>Order #{o.id}</a></h2><strong>{money(o.total)}</strong></div>
      <p>{new Date(o.date).toLocaleString("en-GB",{dateStyle:"medium",timeStyle:"short"})}</p>
      {o.items.map(i=><div key={i.id} className="line">
        <div className="row"><strong>{i.title}</strong><strong>{money(i.price)}</strong></div>
        <p>{i.platform} · {i.region} · {i.seller}</p>
        <Key value={i.key}/>
      </div>)}
    </section>)}
    <div className="row">{single&&<a href="/orders">Order history</a>}<a className="cta" href="/store">Continue shopping →</a></div>
  </>
}
