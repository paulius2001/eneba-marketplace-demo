import { useEffect, useState } from "react"
import { priceWarning, stepPrice } from "./state"

export function useFilters(){
  const [values,set]=useState(()=>new URLSearchParams(location.search))
  const [delay,wait]=useState(0)
  const warning=priceWarning(values.get("min")||"",values.get("max")||"")
  function change(key:string,value:string){
    const next=new URLSearchParams(values)
    next.delete("suggest")
    if(value)next.set(key,value)
    else next.delete(key)
    history.replaceState(null,"",next.size?"/store?"+next:"/store")
    set(next)
    wait(key==="min"||key==="max"?300:0)
  }
  const query=new URLSearchParams(values)
  query.delete("suggest")
  return {values,change,warning,delay,url:warning?"":"/api/products?"+query}
}

type Options={platforms:string[];regions:string[]}
export function Filters({filters,options}:{filters:ReturnType<typeof useFilters>;options?:Options}){
  const {values,change,warning}=filters
  const [last,remember]=useState<Options>({platforms:[],regions:[]})
  useEffect(()=>{if(options)remember(options)},[options])
  function select(key:string){
    return {name:key,value:values.get(key)??"",onChange:(e:React.ChangeEvent<HTMLSelectElement>)=>change(key,e.target.value)}
  }
  return <>
    <div className="filters">
      {(["platform","region"] as const).map(key=>{
        const choices=(options??last)[key==="platform"?"platforms":"regions"]
        const current=values.get(key)
        return <label key={key}>{key}
          <select {...select(key)}>
            <option value="">All</option>
            {current&&!choices.includes(current)&&<option>{current}</option>}
            {choices.map(x=><option key={x}>{x}</option>)}
          </select>
        </label>
      })}
      {["min","max"].map(key=>{
        const value=values.get(key)??""
        const step=(direction:number)=>change(key,stepPrice(value,direction))
        return <div key={key}>
          <label htmlFor={key}>{key} (€)</label>
          <div className="stepper">
            <input id={key} inputMode="decimal" placeholder="Any" value={value}
              aria-invalid={!!warning} aria-describedby={warning?"range-error":undefined}
              onChange={e=>change(key,e.target.value.replace(",","."))}
              onKeyDown={e=>{
                if(e.key==="ArrowUp"||e.key==="ArrowDown"){
                  e.preventDefault()
                  step(e.key==="ArrowUp"?1:-1)
                }
              }}/>
            <button aria-label={"Increase "+key+" by ten cents"} onClick={()=>step(1)}>▴</button>
            <button aria-label={"Decrease "+key+" by ten cents"} onClick={()=>step(-1)}>▾</button>
          </div>
        </div>
      })}
      <label className="sort">Sort by<select {...select("sort")}>
        <option value="">{values.get("q")?"Relevance":"Title A–Z"}</option>
        <option value="price">Price: low to high</option>
        <option value="high">Price: high to low</option>
        {values.get("q")&&<option value="title">Title A–Z</option>}
      </select></label>
      <a href="/store">Reset</a>
    </div>
    {warning&&<p id="range-error" role="alert">{warning}</p>}
  </>
}
