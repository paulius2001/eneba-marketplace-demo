import { useEffect, useRef } from "react"

export function Snow(){
  const ref = useRef<HTMLCanvasElement>(null)
  useEffect(()=>{
    const canvas=ref.current!
    const ctx=canvas.getContext("2d")!
    const parent=canvas.parentElement!
    const media=matchMedia("(prefers-reduced-motion: reduce)")
    let frame=0, wind=0, last=0
    const flakes=Array.from({length:48},()=>({x:Math.random(),y:Math.random(),size:Math.random()+.6}))
    const sparks:{x:number;y:number;angle:number;age:number}[]=[]
    function draw(now:number){
      frame=requestAnimationFrame(draw)
      const dt=Math.min(50,now-last)
      if(dt<30)return
      last=now
      const w=canvas.clientWidth,h=canvas.clientHeight
      if(canvas.width!==w || canvas.height!==h){canvas.width=w;canvas.height=h}
      ctx.clearRect(0,0,w,h)
      ctx.fillStyle="#ffffffbc"
      wind*=.96
      for(const f of flakes){
        f.y=(f.y+dt*f.size*.000085)%1
        f.x=(1+f.x+dt*(wind+.18*Math.sin(f.y*8))*.0001)%1
        ctx.beginPath()
        ctx.arc(f.x*w,f.y*h,f.size,0,Math.PI*2)
        ctx.fill()
      }
      for(const s of sparks){
        s.age+=dt
        const r=s.age/14
        ctx.fillRect(s.x+r*Math.cos(s.angle),s.y+r*Math.sin(s.angle),3,3)
      }
      while(sparks[0]?.age>=360)sparks.shift()
    }
    function move(e:PointerEvent){wind=Math.max(-1,Math.min(1,e.movementX*.15))}
    function burst(e:MouseEvent){
      if(media.matches||!e.detail)return
      const box=canvas.getBoundingClientRect()
      for(let i=0;i<8;i++)sparks.push({x:e.clientX-box.left,y:e.clientY-box.top,angle:i*Math.PI/4,age:0})
    }
    function sync(){
      cancelAnimationFrame(frame)
      ctx.clearRect(0,0,canvas.width,canvas.height)
      if(!document.hidden&&!media.matches)frame=requestAnimationFrame(draw)
    }
    sync()
    document.addEventListener("visibilitychange",sync)
    media.addEventListener("change",sync)
    parent.addEventListener("pointermove",move)
    parent.addEventListener("click",burst)
    return ()=>{
      cancelAnimationFrame(frame)
      document.removeEventListener("visibilitychange",sync)
      media.removeEventListener("change",sync)
      parent.removeEventListener("pointermove",move)
      parent.removeEventListener("click",burst)
    }
  },[])
  return <canvas aria-hidden="true" ref={ref}/>
}
