export type Selection = {id:number; seen:number}
export const storageKey = "market.cart.v1"

export function readCart(raw:string|null):Selection[]{
  const entries:Selection[] = JSON.parse(raw??"[]")
  if (!Array.isArray(entries)) throw Error("Invalid cart")
  const unique = new Map<number,Selection>()
  for(const entry of entries){
    if(Number.isSafeInteger(entry?.id)&&entry.id>0){
      unique.set(entry.id,{id:entry.id,seen:Number.isSafeInteger(entry.seen)?entry.seen:0})
    }
  }
  return [...unique.values()].slice(0,120)
}

export function priceWarning(min:string,max:string){
  const valid=(s:string)=>!s||(/^\d+(\.\d{0,2})?$/.test(s)&&Number(s)<=21474836.47)
  if(!valid(min)||!valid(max))return "Enter a non-negative price with up to two decimal places."
  if(min&&max&&Number(min)>Number(max))return "Minimum price cannot exceed maximum price."
  return ""
}

export function stepPrice(raw:string,direction:number){
  const cents = priceWarning(raw,"")?0:Math.round(Number(raw)*100)
  return (Math.min(2147483647,Math.max(0,cents+direction*10))/100).toFixed(2)
}
