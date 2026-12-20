import { useState, useEffect } from "react"

async function account(action:string,body?:object){
  const response = await fetch("/api/auth/"+action,body ? {
    method:"POST", headers:{"Content-Type":"application/json","X-Market-Request":"1"},
    body:JSON.stringify(body)
  }:{cache:"no-store"})
  if(action==="session"&&response.status===401)return {email:"",id:0}
  const data=await response.json()
  if(!response.ok)throw Error(data.error||"Account service unavailable.")
  return data as {email:string; id:number}
}

export function useSession(){
  const [user,setUser]=useState<{email:string;id:number}>()
  const [error,setError]=useState("")
  useEffect(()=>{
    let current=0
    function refresh(){
      const request=++current
      account("session").then(value=>{
        if(current===request){setUser(value);setError("")}
      }).catch(()=>{if(current===request){setUser(undefined);setError("Cannot verify session. Refresh to retry.")}})
    }
    // Clear private views before a page can enter the back/forward cache.
    function hide(){current++;setUser(undefined)}
    refresh()
    window.addEventListener("pagehide",hide)
    window.addEventListener("focus",refresh)
    window.addEventListener("pageshow",refresh)
    return ()=>{current++;window.removeEventListener("pagehide",hide);window.removeEventListener("focus",refresh);window.removeEventListener("pageshow",refresh)}
  },[])
  async function logout(){
    try{
      setUser(undefined)
      await account("logout",{})
      location.reload()
    }catch{setError("Sign out failed. Reload and retry.")}
  }
  return {email:user?.email,id:user?.id,error,logout}
}

export function Account({register,session}:{register:boolean;session:ReturnType<typeof useSession>}){
  const [busy,setBusy]=useState(false)
  const [error,setError]=useState("")
  const next=new URLSearchParams(location.search).get("next")??""
  const destination=/^(cart|checkout|orders(\/[1-9]\d*)?)$/.test(next)?"/"+next:"/"
  const title=register?"Create account":"Sign in"
  if(session.email)return <section className="notice"><h1>Signed in</h1><p>{session.email}</p><a href="/cart">View cart →</a></section>
  return <form className="account notice" method="post" onSubmit={async e=>{
    e.preventDefault()
    if(busy)return
    setBusy(true)
    setError("")
    const form=new FormData(e.currentTarget)
    try{
      await account(register?"register":"login",{email:form.get("email"),password:form.get("password")})
      location.replace(destination)
    }catch(e){setError(e instanceof Error?e.message:"Please try again.");setBusy(false)}
  }}>
    <small>ENEBA DEMO</small>
    <h1>{title}</h1>
    <p>Use a demo email and a unique password. No email will be sent.</p>
    <label>Email<input type="email" autoComplete="email" name="email" maxLength={254} required/></label>
    <label>Password<input type="password" name="password" autoComplete={register?"new-password":"current-password"} required/></label>
    <p>15–128 characters</p>
    {error&&<p role="alert">{error}</p>}
    <button disabled={busy}>{busy?"Please wait…":title}</button>
    <a href={(register?"/login":"/register")+(destination!=="/"?"?next="+encodeURIComponent(next):"")}>{register?"Already registered? Sign in":"Create a demo account"}</a>
  </form>
}
