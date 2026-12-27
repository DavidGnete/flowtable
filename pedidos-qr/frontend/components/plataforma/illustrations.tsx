// Ilustración plana del inicio, con la paleta de docs/diseno/DISENO.md:
// montañas, un pueblo de casas de colores, una cometa y un cable aéreo.

export function HeroIllustration({ className = "" }: { className?: string }) {
  return (
    <svg
      aria-hidden="true"
      focusable="false"
      viewBox="0 0 480 360"
      className={className}
      preserveAspectRatio="xMidYMid slice"
    >
      <rect width="480" height="360" fill="#BFE0EA" />
      <circle cx="402" cy="70" r="30" fill="#F2B705" />
      {/* Cometa */}
      <path d="M96 52 L122 78 L100 108 L76 78Z" fill="#C8372D" />
      <path d="M96 52 L100 108 M76 78 L122 78" stroke="#FFFFFF" strokeWidth="3" />
      <path d="M100 108 Q86 140 108 166 T112 214" stroke="#17231F" strokeWidth="2.5" fill="none" />
      {/* Montañas */}
      <path d="M0 196 L92 120 L168 170 L268 88 L360 150 L420 112 L480 150 V360 H0Z" fill="#4E8F6E" />
      <path d="M0 240 Q120 190 240 232 T480 214 V360 H0Z" fill="#0B5D4B" />
      {/* Cable aéreo */}
      <path d="M168 170 L480 96" stroke="#17231F" strokeWidth="2.5" />
      <path d="M326 132 V142 M414 112 V122" stroke="#17231F" strokeWidth="2.5" />
      <rect x="312" y="142" width="28" height="22" rx="4" fill="#C8372D" />
      <rect x="400" y="122" width="28" height="22" rx="4" fill="#F2B705" />
      <rect x="316" y="146" width="20" height="8" fill="#BFE0EA" />
      <rect x="404" y="126" width="20" height="8" fill="#BFE0EA" />
      {/* Casas */}
      <path d="M20 360 V276 L58 248 L96 276 V360Z" fill="#FFFFFF" />
      <path d="M14 280 L58 244 L102 280Z" fill="#C8372D" />
      <path d="M44 300h14v18H44zM66 300h14v18H66zM51 330h16v30H51z" fill="#1F4FA3" />
      <rect x="108" y="262" width="62" height="98" fill="#F7D560" />
      <path d="M118 278h14v16h-14zM146 278h14v16h-14zM118 306h14v16h-14zM146 306h14v16h-14z" fill="#7A1F2B" />
      <rect x="132" y="334" width="16" height="26" fill="#7A1F2B" />
      <path d="M180 360 V250 L212 214 L244 250 V360Z" fill="#1F4FA3" />
      <circle cx="212" cy="250" r="10" fill="#F7D560" />
      <path d="M200 300h24v60h-24z" fill="#F7D560" />
      <rect x="254" y="282" width="70" height="78" fill="#FFFFFF" />
      <path d="M248 286 L289 258 L330 286Z" fill="#0B5D4B" />
      <path d="M264 300h14v16h-14zM300 300h14v16h-14zM282 330h16v30h-16z" fill="#C8372D" />
      <path d="M254 320 H324" stroke="#0B5D4B" strokeWidth="4" />
      <rect x="334" y="270" width="58" height="90" fill="#D98A2B" />
      <path d="M344 284h14v16h-14zM368 284h14v16h-14zM344 312h14v16h-14zM368 312h14v16h-14z" fill="#FFFFFF" />
      <rect x="402" y="290" width="78" height="70" fill="#8CC7D6" />
      <path d="M396 294 L441 266 L486 294Z" fill="#C8372D" />
      <path d="M414 306h14v16h-14zM450 306h14v16h-14z" fill="#FFFFFF" />
      <rect y="344" width="480" height="16" fill="#D9DEDA" />
    </svg>
  );
}
