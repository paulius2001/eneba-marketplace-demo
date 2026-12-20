import { useEffect, useState } from "react"
import { createRoot } from "react-dom/client"
import { Cover, Landscape } from "./Art"
import { Snow } from "./Snow"
import { insights } from "./prices"
import { Account, useSession } from "./Account"
import { Cart, useCart } from "./Cart"
import { Filters, useFilters } from "./Filters"
import { useData, money } from "./api"
import { Purchases } from "./Purchases"
import "./style.css"

type Game = {slug:string; title:string; platform:string; region:string; price:number; description:string}
type Detail = Game & {offers:{id:number; seller:string; price:number}[]}
type Results = {items:Game[]; platforms:string[]; regions:string[]}
type Block = {code:string; kind:string; heading:string; body:string; destination:string; ends:string|null; expiresIn:number; items:Game[]}
const params = new URLSearchParams(location.search)
const path = location.pathname
const term = path==="/store" ? params.get("q")??"" : ""

function State({error}:{error?:string}){
  return <section className="notice" role="status">{error?
    <><h2>{error}</h2><button onClick={()=>location.reload()}>Retry</button> <a href="/store">Browse store</a></>:
    "Loading games…"}</section>
}

function Search(){
  const [q,setQ]=useState(term)
  const [open,show]=useState(false)
  const active=open && q.trim()!==""
  const {data,error}=useData<Results>(active?"/api/products?suggest=1&q="+encodeURIComponent(q.trim()):"",220)
  return <form className="search" role="search" action="/store"
    onBlur={e=>{if(!e.currentTarget.contains(e.relatedTarget))show(false)}}
    onKeyDown={e=>{if(e.key==="Escape")show(false)}}>
    <input type="search" name="q" maxLength={100} aria-label="Search games" placeholder="Search for a game…" autoComplete="off"
      value={q} onFocus={()=>show(true)} onChange={e=>{setQ(e.target.value);show(true)}}/>
    <button aria-label="Search"><svg width="23" height="23" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><circle cx="10" cy="10" r="7"/><path d="M15 15L22 22"/></svg></button>
    {active && <div className="suggest">
      <span role="status">{error||(!data?"Searching…":data.items.length?"Suggestions":"No matching games")}</span>
      {data?.items.map(g=><a key={g.slug} className="suggestion" href={"/products/"+g.slug}>
        <Cover {...g}/>
        <div>{g.title}<small>{g.platform} · {money(g.price)}</small></div>
      </a>)}
      <a href={"/store?q="+encodeURIComponent(q.trim())}>Search the store →</a>
    </div>}
  </form>
}

function Grid({items}:{items:Game[]}){
  return <div className="grid">{items.map(g=>
    <a key={g.slug} className="card" href={"/products/"+g.slug}>
      <Cover {...g}/>
      <div className="copy"><small>{g.platform} · {g.region}</small><h3>{g.title}</h3>
        <div className="price">From <strong>{money(g.price)}</strong><span>↗</span></div>
      </div>
    </a>)}</div>
}

function Banner({block:b}:{block:Block}){
  const winter=b.code==="winter"
  useEffect(()=>{
    if(!b.ends)return
    const remaining=b.expiresIn
    const timer=setTimeout(()=>location.reload(),Math.min(2147483647,Math.max(1000,remaining+500)))
    return ()=>clearTimeout(timer)
  },[b.ends,b.expiresIn])
  return <section className="hero">
    <Landscape winter={winter}/>
    <Snow/>
    <div><h1>{b.heading}</h1><p>{b.body}</p><a className="cta" href={b.destination}>Explore store →</a></div>
  </section>
}

function Home(){
  const {data,error}=useData<Block[]>("/api/home")
  if(!data)return <State error={error}/>
  if(!data.length)return <a href="/store">Browse the store →</a>
  return data.map(b=>b.kind==="banner"?<Banner block={b} key={b.code}/>:
    <section key={b.code}>
      <div className="row"><h2>{b.heading}</h2><a href={b.destination}>View store →</a></div>
      {b.body&&<p>{b.body}</p>}
      {b.items?.length?<Grid items={b.items}/>:<p>No games available yet.</p>}
    </section>)
}

function Store(){
  const filters=useFilters()
  const {data,error}=useData<Results>(filters.url,filters.delay)
  return <>
    <h1>{term?`Results for “${term}”`:"Game store"}</h1>
    <Filters filters={filters} options={data}/>
    {filters.warning?null:!data?<State error={error}/>:data.items.length?
      <><p role="status">{data.items.length} {data.items.length===1?"game":"games"}</p><Grid items={data.items}/></>:
      <section className="notice"><h2>No games found</h2><p>Try a shorter name or widen your price range.</p><a href="/store">Clear search and filters</a></section>}
  </>
}

function PriceChart({offers,lowest,median}:{offers:Detail["offers"];lowest:number;median:number}){
  const max=Math.max(...offers.map(o=>o.price))
  const width=(price:number)=>100*price/max+"%"
  return <figure className="comparison">
    <figcaption>Active offers <span>Median {money(median)}</span></figcaption>
    {offers.map(o=><div key={o.id}>
      <div className="barLabel"><span>{o.seller.replace(/^Demo · /,"")}</span>
        <strong>{o.price===lowest?"Lowest · ":""}{money(o.price)}</strong>
      </div>
      <svg width="100%" height="14" aria-hidden="true">
        <rect y="3" height="8" width="100%" rx="4" fill="#260f5b"/>
        <rect y="3" height="8" width={width(o.price)} rx="4" fill={o.price===lowest?"#ffdf38":"#b997ff"}/>
        <line x1={width(median)} x2={width(median)} y2="14" stroke="white" strokeWidth="2"/>
      </svg>
    </div>)}
  </figure>
}

function Product({cart}:{cart:ReturnType<typeof useCart>}){
  const {data:g,error}=useData<Detail>("/api"+path)
  if(!g)return <State error={error}/>
  const stats=insights(g.offers.map(o=>o.price))
  return <>
    <a href="/store">← Game store</a>
    <article>
      <Cover {...g}/>
      <div className="sellerColumn"><small>{g.platform} · {g.region} · Digital key</small><h1>{g.title}</h1><p>{g.description}</p>
        <h2>Seller offers</h2>
        {g.offers.map(o=><div className="offer" key={o.id}>
          <div>{o.seller}{o.price===stats?.lowest&&<small>Lowest</small>}</div>
          <strong>{money(o.price)}</strong>
          {cart.items.some(i=>i.id===o.id)?<a className="added" href="/cart">In cart ✓</a>:
            <button aria-label={"Add offer from "+o.seller+" to cart"} onClick={()=>cart.add(o.id,o.price)}>Add to cart</button>}
        </div>)}
        {!stats&&<p>No active offers.</p>}
      </div>
      {stats&&<aside><h2>Smart Price Insights</h2>
        <PriceChart offers={g.offers} lowest={stats.lowest} median={stats.median}/>
        <dl>{Object.entries(stats).map(([name,value])=><div key={name}>
          <dt>{name==="savings"?"Potential savings":name}</dt><dd>{money(value)}</dd>
        </div>)}</dl>
        <p>Across {g.offers.length} active offers. Spread is highest minus lowest. Savings compare the lowest price with the median, rounded to cents.</p>
      </aside>}
    </article>
  </>
}

function App(){
  const session=useSession()
  const cart=useCart()
  return <>
    <header><nav>
      <a href="/" className="brand"><svg viewBox="0 0 40 40" width="38" aria-hidden="true"><path fill="#ffdb36" d="M10 3H39L32 12H3ZM7 16H31L24 25H0ZM8 29H33L26 38H1Z"/></svg>Eneba <span>Demo</span></a>
      <Search/>
      <a href="/" aria-current={path==="/"?"page":undefined}>Home</a>
      <a href="/store" aria-current={path==="/store"?"page":undefined}>Store</a>
      {session.email&&<a href="/orders">Orders</a>}
      <a href="/cart" className="cartLink">Cart <span key={cart.items.length}>{cart.items.length}</span></a>
      {session.email?<button className="quiet" title={session.email} onClick={session.logout}>Sign out</button>:
        <a href={["/cart","/checkout","/orders"].includes(path)||path.startsWith("/orders/")?"/login?next="+encodeURIComponent(path.slice(1)):"/login"}>Sign in</a>}
    </nav></header>
    {(session.error||cart.error)&&<p className="notice" role="alert">{session.error||cart.error}</p>}
    <div role="status">{cart.message&&<a href="/cart" className="toast">{cart.message} · View cart →</a>}</div>
    <main>{path==="/"?<Home/>:path==="/store"?<Store/>:
      path==="/checkout"||path==="/orders"||path.startsWith("/orders/")?<Purchases session={session} cart={cart}/>: 
      path==="/cart"?<Cart cart={cart} email={session.email}/>:
      path==="/login"||path==="/register"?<Account register={path==="/register"} session={session}/>:
      path.startsWith("/products/")?<Product cart={cart}/>: <State error="Page not found"/>}</main>
    <footer>Unofficial internship assignment · Not affiliated with Eneba.<br/>This marketplace, its sellers, offers, transactions and digital keys are fictional. No money changes hands.</footer>
  </>
}
createRoot(document.getElementById("root")!).render(<App/>)
