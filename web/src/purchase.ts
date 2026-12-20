import type { Selection } from "./state"

export type Purchase = {
  checkoutId:string
  outcome:"approve"|"decline"
  items:{id:number;price:number}[]
}

export function remaining(cart:Selection[], purchased:{id:number}[]){
  const ids=new Set(purchased.map(i=>i.id))
  return cart.filter(i=>!ids.has(i.id))
}

export function sameCart(cart:Selection[],request:Purchase){
  return cart.length===request.items.length&&request.items.every(
    item=>cart.some(entry=>entry.id===item.id&&entry.seen===item.price)
  )
}
