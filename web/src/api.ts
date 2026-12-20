import { useEffect, useState } from "react"
const euro = new Intl.NumberFormat("en-IE",{style:"currency",currency:"EUR"})
export const money = (cents:number)=>euro.format(cents/100)
export function useData<T>(url:string,delay=0,revision=0){
  const [state,set]=useState<{url:string;data?:T;error?:string}>({url:""})
  useEffect(()=>{
    if(!url){set({url:""});return}
    const controller=new AbortController()
    const timer=setTimeout(async()=>{
      try{
        const res=await fetch(url,{signal:controller.signal})
        const data=await res.json()
        if(!controller.signal.aborted)set(res.ok?{url,data}:{url,error:data.error||"Could not load this page."})
      }catch{
        if(!controller.signal.aborted)set({url,error:"Could not reach the marketplace."})
      }
    },delay)
    return ()=>{clearTimeout(timer);controller.abort()}
  },[url,delay,revision])
  return state.url===url?state:{url}
}

