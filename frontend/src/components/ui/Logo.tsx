// Marca do SCAP — a sigla em bloco: retângulo no azul-marinho da marca,
// "SCAP" em branco e o traço em tinta de carimbo (#8a1c1c) na base.
//
// Sem <defs>/gradientes de propósito: quando dois <Logo> coexistem no DOM
// (ex.: variante desktop + variante mobile na tela de login, uma delas com
// display:none), IDs de gradiente repetidos fazem o navegador resolver o
// paint pelo primeiro <svg> — que, oculto, não pinta. Fills sólidos
// eliminam isso.
//
// JSX inline (não um <img src="/icon.svg">) pra não pagar uma requisição
// de rede por um asset tão pequeno e poder redimensionar via prop. É o
// mesmo desenho de app/icon.svg (favicon) e app/apple-icon.png — mantidos
// em sincronia à mão.
export function Logo({ size = 32, className = "" }: { size?: number; className?: string }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 28 28"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      role="img"
      aria-label="SCAP"
      className={`shrink-0 ${className}`}
    >
      <rect x="1" y="1" width="26" height="26" rx="6" fill="#16305a" />

      {/* A sigla em bloco */}
      <text
        x="14"
        y="17"
        textAnchor="middle"
        fill="#F8FAFC"
        fontSize="8.4"
        fontWeight="900"
        fontFamily="sans-serif"
        letterSpacing="-0.2"
      >
        SCAP
      </text>

      {/* Traço em tinta de carimbo */}
      <rect x="6" y="19.6" width="16" height="1.4" fill="#8a1c1c" />

      <rect
        x="1.5"
        y="1.5"
        width="25"
        height="25"
        rx="5.5"
        fill="none"
        stroke="rgba(255,255,255,0.18)"
        strokeWidth="0.75"
      />
    </svg>
  );
}
