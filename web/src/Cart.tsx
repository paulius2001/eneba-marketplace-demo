import { useEffect, useState } from "react"
import { readCart, storageKey, type Selection } from "./state"
import { money, useData } from "./api"

type Item={id:number;title:string;slug:string;seller:string;available:boolean;price:number}
export type Quote={items:Item[];total:number}

export function useCart(){
  const [items,set]=useState<Selection[]>([])
  const [message,notify]=useState("")
  const [error,warn]=useState("")
  useEffect(()=>{
    function load(){
      try{set(readCart(localStorage.getItem(storageKey)))}
      catch{warn("Could not read the saved cart. Check browser storage.")}
    }
    load()
    window.addEventListener("storage",load)
    window.addEventListener("pageshow",load)
    return ()=>{window.removeEventListener("storage",load);window.removeEventListener("pageshow",load)}
  },[])
  useEffect(()=>{
    if(message){
      const timer=setTimeout(()=>notify(""),2400)
      return ()=>clearTimeout(timer)
    }
  },[message])
  function save(next:Selection[],text:string){
    try{
      localStorage.setItem(storageKey,JSON.stringify(next))
      set(next)
      notify(text)
      warn("")
    }catch{warn("Cart could not be saved. Check browser storage.")}
  }
  function add(id:number,seen:number){
    if(items.some(i=>i.id===id))return
    if(items.length>=120){warn("The cart is full.");return}
    save([...items,{id,seen}],"Offer added to cart")
  }
  return {items,message,error,add,save}
}

export function Cart({cart,email}:{cart:ReturnType<typeof useCart>;email?:string}){
  const {items,save}=cart
  const [revision,refresh]=useState(0)
  useEffect(()=>{
    const update=()=>refresh(n=>n+1)
    window.addEventListener("focus",update)
    window.addEventListener("pageshow",update)
    return ()=>{window.removeEventListener("focus",update);window.removeEventListener("pageshow",update)}
  },[])
  const {data,error}=useData<Quote>(items.length?"/api/cart?ids="+items.map(i=>i.id).join(","):"",0,revision)
  return <>
    <div className="row"><h1>Your cart</h1><a href="/store">Browse store →</a></div>
    {!items.length?<p>Your cart is empty. Choose a seller on a game page to get started.</p>:
    !data?<p role="status">{error||"Checking current offers…"}</p>:
    <div className="basket">
      <section>{data.items.map(i=>{
        const seen=items.find(entry=>entry.id===i.id)?.seen
        return <div key={i.id} className="offer">
          <div className="item">
            {i.available?<a href={"/products/"+i.slug}>{i.title}</a>:<strong>{i.title||"Offer #"+i.id} · Unavailable</strong>}
            <p>{i.seller}</p>
            {i.available&&seen!==i.price&&<small role="status">Price changed {seen?"from "+money(seen):""} to {money(i.price)}.{" "}
              <button onClick={()=>save(items.map(entry=>entry.id===i.id?{id:i.id,seen:i.price}:entry),"Price acknowledged")}>Accept price</button>
            </small>}
          </div>
          <strong>{i.available?money(i.price):"Excluded"}</strong>
          <button className="quiet" aria-label={"Remove "+i.title+" "+i.seller} onClick={()=>save(items.filter(entry=>entry.id!==i.id),"Offer removed")}>Remove</button>
        </div>
      })}</section>
      <aside>
        <h2>Cart summary</h2>
        <p>Available offers only · One key per offer</p>
        <div className="row"><strong>Current total</strong><strong>{money(data.total)}</strong></div>
        <button className="quiet" onClick={()=>refresh(n=>n+1)}>Refresh prices</button>
        <a className="cta" href={email?"/checkout":"/login?next=checkout"}>{email?"Go to checkout":"Sign in to checkout"} →</a>
        <p>Simulated payments only. This demo cart stays in this browser, including after sign-out.</p>
      </aside>
    </div>}
  </>
}
