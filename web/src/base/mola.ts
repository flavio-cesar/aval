// Molas de forma fechada, as mesmas da motion-editor-senior. O movimento
// acelera, passa um fio e assenta, em vez de seguir uma curva fixa.

export interface Mola {
  k: number
  d: number
}

export const MOLA = {
  rapida: { k: 320, d: 30 }, // botão, chave, indicador de aba
  padrao: { k: 170, d: 26 }, // cartão, folha
  sutil: { k: 180, d: 17 }, // o que entra e pede atenção
  pesada: { k: 140, d: 25 }, // número grande
} satisfies Record<string, Mola>

/** Posição de 0 a 1 no instante t, em segundos, com massa 1. */
export function posicao({ k, d }: Mola, t: number): number {
  if (t <= 0) return 0
  const w = Math.sqrt(k)
  const z = d / (2 * w)
  if (z < 1) {
    const wd = w * Math.sqrt(1 - z * z)
    return 1 - Math.exp(-z * w * t) * (Math.cos(wd * t) + ((z * w) / wd) * Math.sin(wd * t))
  }
  if (z === 1) return 1 - Math.exp(-w * t) * (1 + w * t)
  const r = w * Math.sqrt(z * z - 1)
  const a = -z * w + r
  const b = -z * w - r
  return 1 + (b * Math.exp(a * t) - a * Math.exp(b * t)) / (a - b)
}

/** Tempo até ficar a 0,2% do destino. */
export function duracao(m: Mola): number {
  let fim = 0
  for (let t = 0; t < 3; t += 1 / 120) if (Math.abs(1 - posicao(m, t)) > 0.002) fim = t
  return fim + 1 / 120
}

function curva(m: Mola): string {
  const T = duracao(m)
  const n = 40
  const p = Array.from({ length: n + 1 }, (_, i) => +posicao(m, (T * i) / n).toFixed(4))
  p[n] = 1
  return `linear(${p.join(',')})`
}

export const CURVA = Object.fromEntries(Object.entries(MOLA).map(([n, m]) => [n, { easing: curva(m), duration: Math.round(duracao(m) * 1000) }])) as Record<
  keyof typeof MOLA,
  { easing: string; duration: number }
>

/** Põe as molas no CSS: transition: transform var(--t-padrao) var(--mola-padrao). */
export function molasNoCSS(raiz: HTMLElement = document.documentElement) {
  for (const [n, c] of Object.entries(CURVA)) {
    raiz.style.setProperty(`--mola-${n}`, c.easing)
    raiz.style.setProperty(`--t-${n}`, `${c.duration}ms`)
  }
}

/** Anima um número com mola e chama f a cada quadro. Devolve como parar. */
export function animarNumero(de: number, para: number, m: Mola, f: (v: number, fim: boolean) => void, atraso = 0): () => void {
  const T = duracao(m)
  let id = 0
  let t0 = 0
  const passo = (agora: number) => {
    t0 ||= agora + atraso
    const t = (agora - t0) / 1000
    if (t >= T) return f(para, true)
    f(de + (para - de) * posicao(m, Math.max(0, t)), false)
    id = requestAnimationFrame(passo)
  }
  id = requestAnimationFrame(passo)
  return () => cancelAnimationFrame(id)
}
