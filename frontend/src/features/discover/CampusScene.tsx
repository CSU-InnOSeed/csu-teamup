export function CampusScene() {
  return (
    <svg className="campus-scene" viewBox="0 0 352 160" aria-hidden="true" fill="none">
      <defs>
        <g id="campus-tree" stroke="currentColor" strokeWidth="1.35" strokeLinejoin="round" strokeLinecap="round">
          <path d="M0 0V-11" />
          <path d="M0-9C-17-9-9-44 0-46 10-44 16-9 0-9Z" fill="#d4e5da" />
          <path d="M0-9V-31M0-18l-5-6M0-24l4-5" />
        </g>
        <path id="campus-windows" d="M0 0v6m6-6v6m6-6v6m6-6v6m6-6v6" stroke="currentColor" strokeWidth="2.7" />
      </defs>
      <circle cx="122" cy="68" r="39" fill="#f5e7cc" />
      <path d="M7 125Q61 54 112 95T221 83Q258 47 287 77L341 125Z" fill="#e9f1ec" />
      <path d="M10 126Q46 98 86 105T167 115Q197 122 234 98T310 102L341 127Z" fill="#d8e8df" />
      <g stroke="currentColor" strokeLinecap="round" strokeLinejoin="round">
        <path d="M22 52h20q2-9 12-6 8-16 23 2 8-2 11 4h10m-64 7h32M272 71h10q2-7 8-6 8-14 18 2 8-1 10 4h11" stroke="#afc9bc" />
        <path d="M15 132H337m-292 6h70m125 0h67m-38 6h12M104 144h22" strokeWidth="1.4" />
        <g fill="#fbfcf8" strokeWidth="1.55">
          <path d="M77 94h198v38H77z" />
          <path d="M71 94h210l-7-6H78z" fill="#93b6a6" />
          <path d="M114 82h124v50H114z" />
          <path d="M108 83h136l-9-8H117z" fill="#b0cdbf" />
          <path d="M160 79V52h32v27" />
          <path d="m156 52 20-15 20 15z" fill="#538574" />
          <path d="M176 37V23l14 4-14 5" fill="#ddb36d" />
          <circle cx="176" cy="62" r="7" />
          <path d="M176 57v5l3 2" />
          <path d="M142 88h68v44h-68z" />
          <path d="m137 88 39-17 39 17z" fill="#eef4ed" />
          <path d="M137 88v4h78v-4M149 87l27-11 27 11" />
          <path d="M146 93v35m7-35v35m9-35v35m28-35v35m9-35v35m7-35v35" />
          <path d="M169 128v-18a7 7 0 1 1 14 0v18" fill="#83aa98" />
          <path d="M138 132v-4h76v4M135 136h82m-85 4h88" />
          <path d="M122 91h12v13h-12zm0 20h12v12h-12zm96-20h12v13h-12zm0 20h12v12h-12z" fill="#d9e8e0" />
        </g>
        <path d="M93 24c19 1 25 24 48 15s-9-25-8-7 59 9 88 5c27-4 27-24 14-20s-1 33 30 10" strokeDasharray="3 5" />
        <path d="m268 25 40-16-15 34-7-11-8 5v-9z" fill="#fcfdfb" strokeWidth="1.6" />
        <path d="m278 28 30-19-22 23-8 5z" fill="#87b49f" strokeWidth="1.3" />
      </g>
      <use href="#campus-windows" x="84" y="101" /><use href="#campus-windows" x="84" y="115" />
      <use href="#campus-windows" x="244" y="101" /><use href="#campus-windows" x="244" y="115" />
      <use href="#campus-tree" x="49" y="132" /><use href="#campus-tree" transform="translate(68 132) scale(.75)" />
      <use href="#campus-tree" x="289" y="132" /><use href="#campus-tree" transform="translate(307 132) scale(.7)" />
      <path d="M141 155l19-11m32 0 19 11m-55-6h40" stroke="#b3cdbf" strokeLinecap="round" />
    </svg>
  )
}
