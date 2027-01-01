export class Falha extends Error {
  constructor(
    public codigo: number,
    mensagem: string,
    public campo = '',
    public motivo = '',
  ) {
    super(mensagem)
  }
  get semRede() {
    return this.codigo === 0
  }
}

/** Avisa o app quando a sessão acaba. */
export const saida = { aoPerder: () => {} }

/** O selo da sessão. Fica no navegador, separado por porta, porque o cookie de
 * localhost vai para qualquer programa deste computador. */
const SELO = 'guardado:selo'
export const guardarSelo = (s: string) => localStorage.setItem(SELO, s)
const cabecalhos = (): Record<string, string> => ({ 'X-Painel-Selo': localStorage.getItem(SELO) ?? '' })

/** Imagem não consegue mandar o selo sozinha: vem por aqui e vira um endereço só desta tela. */
export async function pedirImagem(id: string): Promise<string> {
  const r = await fetch(`/api/imagens/${id}`, { headers: cabecalhos(), signal: AbortSignal.timeout(30_000) })
  if (!r.ok) throw new Falha(r.status, 'Não consegui abrir a imagem.')
  return URL.createObjectURL(await r.blob())
}

/** Lê os avisos ao vivo até a conexão cair. Sem sinal por 40 s, desiste e reconecta. */
export async function ouvir(sinal: AbortSignal, f: (tipo: string) => void): Promise<void> {
  const mudo = new AbortController()
  let relogio = window.setTimeout(() => mudo.abort(), 40_000)
  try {
    const r = await fetch('/api/ao-vivo', { headers: cabecalhos(), signal: AbortSignal.any([sinal, mudo.signal]) })
    if (!r.ok || !r.body) throw new Falha(r.status, 'O painel não respondeu direito.')
    const leitor = r.body.pipeThrough(new TextDecoderStream()).getReader()
    let resto = ''
    for (;;) {
      const { done, value } = await leitor.read()
      if (done) return
      clearTimeout(relogio)
      relogio = window.setTimeout(() => mudo.abort(), 40_000)
      const partes = (resto + value).split('\n\n')
      resto = partes.pop() ?? ''
      for (const x of partes) f(/^event: (\w+)/.exec(x)?.[1] ?? '')
    }
  } finally {
    clearTimeout(relogio)
  }
}

export async function pedir<T = void>(metodo: string, rota: string, corpo?: unknown): Promise<T> {
  let r: Response
  try {
    r = await fetch('/api' + rota, {
      method: metodo,
      headers: corpo === undefined ? cabecalhos() : { ...cabecalhos(), 'Content-Type': 'application/json' },
      body: corpo === undefined ? undefined : JSON.stringify(corpo),
      signal: AbortSignal.timeout(20_000),
    })
  } catch {
    throw new Falha(0, 'Sem conexão com o painel.')
  }
  if (r.status === 204) return undefined as T
  let v: unknown
  try {
    v = await r.json()
  } catch {
    // Proxy no meio do caminho responde página: vale como rede fora.
    throw new Falha(r.status >= 500 ? 0 : r.status, 'O painel não respondeu direito. Tente de novo.')
  }
  if (!r.ok) {
    const e = v as { erro?: string; campo?: string; motivo?: string }
    if (r.status === 401 && rota !== '/entrar') saida.aoPerder()
    throw new Falha(r.status, e.erro ?? 'Deu erro. Tente de novo.', e.campo, e.motivo)
  }
  return v as T
}

const PREFIXO = 'guardado:'
export function lerGuardado<T>(chave: string): T | null {
  try {
    return JSON.parse(localStorage.getItem(PREFIXO + chave) ?? 'null') as T | null
  } catch {
    return null
  }
}
export function guardar(chave: string, v: unknown) {
  try {
    if (v === null) localStorage.removeItem(PREFIXO + chave)
    else localStorage.setItem(PREFIXO + chave, JSON.stringify(v))
  } catch {
    // Sem espaço: a tela segue com o que está na memória.
  }
}
export function esquecerTudo() {
  for (const k of Object.keys(localStorage)) if (k.startsWith(PREFIXO)) localStorage.removeItem(k)
}
