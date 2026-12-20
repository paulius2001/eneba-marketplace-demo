import { useId, useState } from "react"

// Slug-based compositions stay consistent across all views.
const palettes = [
  ["#1d2377","#23bcf4","#ffd488"], ["#301058","#ff4888","#ffd559"],
  ["#173955","#00c599","#ffec90"], ["#432380","#ad71ff","#65fff7"],
  ["#62144b","#fa6544","#fff0ae"], ["#18205f","#4766ff","#ff8cbb"]
]
export function Cover({slug,title}:{slug:string;title:string}) {
  const id = useId()
  const [failed,setFailed] = useState("")
  const src = art[`../covers/${slug}.webp`]
  if(src && failed!==src) return <div className="cover" aria-hidden="true">
    <img loading="lazy" src={src} alt="" onError={()=>setFailed(src)}/>
  </div>
  const seed = [...slug].reduce((n,c)=> (31*n+c.charCodeAt(0))>>>0,0)
  const [sky,haze,sun] = palettes[seed%palettes.length]
  const x = 70 + seed%110
  const scene = seed%5
  return <div className="cover" aria-hidden="true">
    <svg viewBox="0 0 240 300">
      <defs>
        <linearGradient id={id} x2="0" y2="1">
          <stop stopColor={sky}/><stop offset=".62" stopColor={haze}/><stop offset="1" stopColor={sun}/>
        </linearGradient>
      </defs>
      <rect width="240" height="300" fill={`url(#${id})`}/>
      {Array.from({length:42},(_,i)=><circle key={i} cx={(i*71)%240} cy={i*i%140} r={i%3*.45+.3} fill="white"/>)}
      <circle cx={x} cy="148" r="73" fill={sun} opacity=".18"/>
      <circle cx={x} cy="148" r="58" fill={sun}/>
      {scene===0 && <ellipse cx={x} cy="148" rx="100" ry="15" fill="none" stroke={haze} strokeWidth="8" transform={`rotate(-24 ${x} 148)`}/>}
      {scene===1 ? Array.from({length:20},(_,i)=><rect key={i} x={i*13} y={110+(seed+i*i*7)%95} width="12" height="170" fill={sky}/>) :
      <path d={`M0 164 L48 200 L${230-x} 110 L194 203 L240 160 V300 H0Z`} fill={sky} opacity=".76"/>}
      <path d="M0 185L67 211L143 218L240 175V300H0Z" fill={sky}/>
      <path d="M128 215 Q65 226 119 232 T87 260 L38 300 H183 Q208 267 137 247 T128 215" fill={haze}/>
      {scene>1 && [6,26,48,192,218,237].map((v,i)=><path key={v} transform={`translate(${v},249) scale(${1+i%3*.45})`} fill={sky} d="M-14 0L-6 -23H-11L0 -65L11 -23H6L14 0Z"/>)}
    </svg>
    <b>{title}</b>
  </div>
}
const art = import.meta.glob<string>("../covers/*.webp",{eager:true,import:"default",query:"?url"})

export function Landscape({winter}:{winter:boolean}) {
  return <svg className="landscape" viewBox="0 0 760 320" preserveAspectRatio="xMaxYMid slice" aria-hidden="true">
    <defs>
      <linearGradient id="sky" x2="0" y2="1">
        <stop stopColor="#4222b2"/><stop offset=".55" stopColor={winter?"#66dafa":"#fa7198"}/><stop offset=".8" stopColor="#ffe5ae"/>
      </linearGradient>
      <linearGradient id="glow" x2="0" y2="1"><stop stopColor="#6dffe4" stopOpacity="0"/><stop offset="1" stopColor="#6dffe4" stopOpacity=".75"/></linearGradient>
      <path id="pine" d="M-19 0L-9 -24H-15L-6 -46H-10L0 -86L10 -46H6L15 -24H9L19 0Z"/>
    </defs>
    <rect width="760" height="320" fill="url(#sky)"/>
    {winter && <path d="M0 0H760V32Q650 1 526 68T300 74T0 100Z" fill="url(#glow)"/>}
    <circle cx="540" cy="94" r="62" fill="#ffffdf" opacity=".17"/><circle cx="540" cy="94" r="48" fill="#fffada"/>
    {Array.from({length:66},(_,i)=><circle key={i} cx={i*113%760} cy={i*i*3%120} r={i%3*.52+.4} fill="white"/>)}
    <path d="M0 210L230 142L273 163L380 67L466 165L487 145L543 180L674 72L760 170V320H0Z" fill="#7267db"/>
    <path d="M380 67L364 130L398 166L383 153L422 197L466 165Z M674 72L635 166L712 196L760 170Z" fill="#494bb1"/>
    <path d="M314 126L380 67L433 128L390 105L398 122L371 103L350 125L354 110Z M603 131L674 72L724 129L678 104L658 132L662 107Z" fill={winter?"#e6fcff":"#ffb794"}/>
    <path d="M0 178Q341 236 520 205T760 176V320H0Z" fill="#4842a6"/>
    {Array.from({length:40},(_,i)=><use key={i} href="#pine" fill="#353287" transform={`translate(${i*20},${226-i*.75}) scale(${.2+i*i%7*.07})`}/>)}
    <path d="M0 280Q400 240 760 181V320H0Z" fill={winter?"#b8e4ff":"#9d67d7"}/>
    <g transform="translate(485 160)">
      <path d="M0 37L43 1L92 39V71H0Z" fill="#482568"/>
      <path d="M43 1H109L151 38H88Z" fill="#955db9"/>
      <path d="M89 38H151V65L89 71Z" fill="#351857"/>
      <path d="M-6 42L43 0L90 39H154" fill="none" stroke={winter?"white":"#ffb375"} strokeWidth="7"/>
      {[12,37,62,99,126].map(x=><rect key={x} x={x} y="44" width="12" height="15" fill="#ffca59"/>)}
      <circle cx="43" cy="26" r="7" fill="#ffc451"/>
    </g>
    <path d="M0 238Q242 191 510 242T760 208V320H0Z" fill={winter?"#ebfaff":"#d588c8"}/>
    <path d="M0 240Q284 222 458 279T760 227V320H0Z" fill="#8670df"/>
    {[245,292,330,655,694,745].map((x,i)=><use key={x} href="#pine" fill="#302272" transform={`translate(${x},300) scale(${1+i%3*.6})`}/>)}
    <path d="M0 261Q337 239 513 298Q665 257 760 270V320H0Z" fill="#372678"/>
  </svg>
}
