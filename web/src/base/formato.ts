import type { SemVolta, Tipo } from './tipos'

const M = 60_000
/** Há quanto tempo, curto. */
export function ha(em: number, agora: number): string {
  const d = Math.max(0, agora - em)
  if (d < M) return 'agora'
  if (d < 60 * M) return `${Math.floor(d / M)} min`
  if (d < 24 * 60 * M) return `${Math.floor(d / (60 * M))} h`
  const n = Math.floor(d / (24 * 60 * M))
  return n === 1 ? 'ontem' : `${n} dias`
}
export function quando(em: number, agora: number): string {
  const d = new Date(em)
  const hora = d.toLocaleTimeString('pt-BR', { hour: '2-digit', minute: '2-digit' })
  const dia = (x: number) => new Date(x).toDateString()
  if (dia(em) === dia(agora)) return `hoje, ${hora}`
  if (dia(em) === dia(agora + 24 * 60 * M)) return `amanhã, ${hora}`
  if (dia(em) === dia(agora - 24 * 60 * M)) return `ontem, ${hora}`
  return `${d.toLocaleDateString('pt-BR', { day: '2-digit', month: '2-digit' })}, ${hora}`
}
export const dominio = (url: string) => {
  try {
    return new URL(url).host
  } catch {
    return url
  }
}
export const NOME_TIPO: Record<Tipo, string> = { sim: 'Sim', nao: 'Não', texto: 'Você escreveu', explica: 'Pediu explicação', escolha: 'Você escolheu', dispensa: 'Dispensou' }
/** faixa: antes de decidir. verbo e botao: na confirmação. */
export const NOME_SEM_VOLTA: Record<SemVolta, { faixa: string; verbo: string; botao: string }> = {
  apagar: { faixa: 'O sim apaga', verbo: 'Vai apagar', botao: 'Sim, apagar' },
  gastar: { faixa: 'O sim gasta dinheiro', verbo: 'Vai gastar dinheiro', botao: 'Sim, gastar' },
  publicar: { faixa: 'O sim publica', verbo: 'Vai publicar', botao: 'Sim, publicar' },
  enviar: { faixa: 'O sim envia', verbo: 'Vai enviar', botao: 'Sim, enviar' },
  outra: { faixa: 'O sim é definitivo', verbo: 'Não dá para desfazer', botao: 'Sim, pode fazer' },
}
export const plural = (n: number, um: string, varios: string) => `${n} ${n === 1 ? um : varios}`
