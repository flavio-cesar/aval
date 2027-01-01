// A foto do painel, as respostas que saem daqui e a fila de quando não há rede.
import { computed, reactive, ref, shallowRef } from 'vue'
import { esquecerTudo, Falha, guardar, lerGuardado, ouvir, pedir, saida } from './api'
import type { Frente, Painel, Pergunta, Resposta, Tipo } from './tipos'

export const painel = shallowRef<Painel | null>(lerGuardado<Painel>('painel'))
export const semRede = ref(false)
export const carregou = ref(false)
export const agora = ref(Date.now())
setInterval(() => (agora.value = Date.now()), 20_000)

// ---- respostas que ainda não chegaram ao painel ----

/** O que ele respondeu, sem os detalhes de envio. */
export interface Dito {
  tipo: Tipo
  texto: string
  /** Nomes das opções, só quando tipo é escolha. */
  escolhidas: string[]
  /** O texto para revisar, se ele mexeu. */
  textoFinal: string
}
interface Pendente {
  id: string
  titulo: string
  corpo: Dito & { versao: number; confirmou: boolean; chave: string; corrige: string; viu: boolean }
  em: number
}
/** Resposta recusada porque a pergunta mudou enquanto não havia rede. */
interface Recusada extends Dito {
  porque: string
}
export const pendentes = ref<Pendente[]>(lerGuardado<Pendente[]>('saida') ?? [])
export const recusadas = reactive<Record<string, Recusada>>(lerGuardado<Record<string, Recusada>>('recusadas') ?? {})
const guardarSaida = () => guardar('saida', pendentes.value.length ? pendentes.value : null)
const guardarRecusadas = () => guardar('recusadas', recusadas)

const comPendencia = computed(() => new Set(pendentes.value.map((p) => p.id)))
const todas = computed(() => painel.value?.perguntas ?? [])
export const frentes = computed(() => new Map((painel.value?.frentes ?? []).map((f) => [f.id, f])))
export const frenteDe = (id: number): Frente =>
  frentes.value.get(id) ?? { id, nome: 'Frente', icone: 'pasta', cor: 7, estado: '', texto: '', agente: '', atualizadaEm: 0, vistoEm: null, arquivada: false }

/** As do mesmo assunto ficam coladas na primeira delas. */
export const esperando = computed(() => {
  const l = todas.value.filter((p) => p.estado === 'aberta' && !comPendencia.value.has(p.id))
  const saida: Pergunta[] = []
  const vistos = new Set<string>()
  for (const p of l) {
    if (vistos.has(p.id)) continue
    for (const q of p.grupo ? l.filter((x) => x.grupo === p.grupo) : [p]) {
      vistos.add(q.id)
      saida.push(q)
    }
  }
  return saida
})
export const adiadas = computed(() => todas.value.filter((p) => p.estado === 'adiada').sort((a, b) => (a.voltaEm ?? 0) - (b.voltaEm ?? 0)))
export const comAgente = computed(() => todas.value.filter((p) => p.estado === 'explicando'))
export const respondidas = computed(() => todas.value.filter((p) => p.estado === 'respondida').sort((a, b) => (b.resposta?.criadaEm ?? 0) - (a.resposta?.criadaEm ?? 0)))
export const semLeitor = computed(() => respondidas.value.filter((p) => p.ninguemLeu))
export const acharPergunta = (id: string) => todas.value.find((p) => p.id === id)

let buscando: Promise<void> | null = null
let outraVez = false
export function carregar(): Promise<void> {
  if (buscando) {
    outraVez = true
    return buscando
  }
  buscando = (async () => {
    do {
      outraVez = false
      try {
        const v = await pedir<Painel>('GET', '/painel')
        painel.value = v
        semRede.value = false
        carregou.value = true
        agora.value = Date.now()
        guardar('painel', v)
        contarNoIcone()
      } catch (e) {
        if (e instanceof Falha && e.semRede) semRede.value = true
        else if (!(e instanceof Falha && e.codigo === 401)) avisarErro(e)
      }
    } while (outraVez)
  })().finally(() => (buscando = null))
  return buscando
}

function contarNoIcone() {
  const n = esperando.value.length
  document.title = n ? `(${n}) ${MARCA}` : MARCA
  const nav = navigator as Navigator & { setAppBadge?: (n: number) => Promise<void>; clearAppBadge?: () => Promise<void> }
  void (n ? nav.setAppBadge?.(n) : nav.clearAppBadge?.())?.catch(() => {})
}
export const MARCA = document.title

// ---- responder ----

const novaChave = () => (crypto.randomUUID ? crypto.randomUUID() : Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join(''))

export interface Dada extends Dito {
  grupo: string
  id: string
}
/** A última resposta, para oferecer a mesma às do mesmo assunto. */
export const ultima = shallowRef<Dada | null>(null)

/** Devolve true se a resposta foi aceita ou ficou na fila daqui. */
export async function responder(p: Pergunta, dito: Partial<Dito> & { tipo: Tipo }, op: { confirmou?: boolean; corrige?: string } = {}): Promise<boolean> {
  const d: Dito = { texto: '', escolhidas: [], textoFinal: '', ...dito }
  const tipo = d.tipo
  const corpo = { versao: p.versao, ...d, confirmou: op.confirmou ?? false, chave: novaChave(), corrige: op.corrige ?? '', viu: entendidas[p.id] === p.versao }
  try {
    const r = await pedir<Resposta>('POST', `/perguntas/${p.id}/responder`, corpo)
    ultima.value = { ...d, grupo: p.grupo, id: p.id }
    aoDecidir.valor?.(p.id)
    trocar(p.id, { estado: tipo === 'explica' ? 'explicando' : 'respondida', resposta: r })
    delete recusadas[p.id]
    guardarRecusadas()
    void carregar()
    avisar(op.corrige ? 'Correção enviada' : { sim: 'Sim', nao: 'Não', texto: 'Resposta guardada', explica: 'Explicação pedida', escolha: d.escolhidas.join(', '), dispensa: 'Dispensada' }[tipo], 'certo', {
      nome: 'Desfazer',
      fazer: () => desfazer(r.id, p.id),
    }, p.conteudo.titulo)
    return true
  } catch (e) {
    if (e instanceof Falha && e.semRede) {
      // Só um "pode ter chegado": a chave garante que reenviar não duplica.
      ultima.value = { ...d, grupo: p.grupo, id: p.id }
      aoDecidir.valor?.(p.id)
      pendentes.value = [...pendentes.value.filter((x) => x.id !== p.id), { id: p.id, titulo: p.conteudo.titulo, corpo, em: Date.now() }]
      guardarSaida()
      semRede.value = true
      avisar('Sem conexão com o painel. A resposta sai quando ela voltar.', 'certo', { nome: 'Cancelar', fazer: () => cancelarPendente(p.id) }, p.conteudo.titulo)
      return true
    }
    avisarErro(e)
    await carregar()
    return false
  }
}

export function cancelarPendente(id: string) {
  pendentes.value = pendentes.value.filter((x) => x.id !== id)
  guardarSaida()
}

let enviando = false
/** Manda o que ficou guardado. O painel confere a versão como em qualquer resposta. */
export async function enviarPendentes() {
  if (enviando) return
  enviando = true
  try {
    for (const x of [...pendentes.value]) {
      if (!pendentes.value.includes(x)) continue
      try {
        await pedir('POST', `/perguntas/${x.id}/responder`, x.corpo)
      } catch (e) {
        if (!(e instanceof Falha) || e.semRede || e.codigo === 401 || e.codigo === 429 || e.codigo >= 500) return
        const { tipo, texto, escolhidas, textoFinal } = x.corpo
        recusadas[x.id] = { tipo, texto, escolhidas, textoFinal, porque: e.message }
        guardarRecusadas()
        avisar(e.message, 'erro')
      }
      cancelarPendente(x.id)
    }
  } finally {
    enviando = false
  }
  await carregar()
}

export function esquecerRecusada(id: string) {
  delete recusadas[id]
  guardarRecusadas()
}

/** O que ele tinha dito nas respostas que desfez. A ficha usa ao reabrir. */
export const devolvidas = reactive<Record<string, Dito & { de: string; versao: number }>>(lerGuardado('devolvidas') ?? {})
export function tirarDevolvida(id: string) {
  delete devolvidas[id]
  guardar('devolvidas', devolvidas)
}

async function desfazer(resposta: string, pergunta: string) {
  const r = acharPergunta(pergunta)?.resposta
  try {
    await pedir('POST', `/respostas/${resposta}/desfazer`)
    if (r?.id === resposta) {
      // Se ele já estava editando, vale o que está na tela, não o que foi enviado.
      const k = `${pergunta}:${r.versao}:${r.id}`
      devolvidas[pergunta] = {
        de: r.id,
        versao: r.versao,
        tipo: r.tipo,
        texto: rascunhos[k] ?? r.texto,
        escolhidas: JSON.parse(rascunhos[k + ':opcoes'] ?? 'null') ?? r.escolhidas ?? [],
        textoFinal: rascunhos[k + ':revisao'] ?? r.textoFinal,
      }
      guardar('devolvidas', devolvidas)
    }
    ultima.value = null
    await carregar()
    abrir.valor?.(pergunta)
  } catch (e) {
    if (e instanceof Falha && e.motivo === 'lida') {
      avisar('O agente já leu. Dá para mandar uma correção.', 'erro', { nome: 'Corrigir', fazer: () => abrir.valor?.(pergunta) })
    } else avisarErro(e)
  }
}
export { desfazer }
/** Quem sabe navegar registra aqui como abrir uma pergunta. */
/** Chamado antes de a pergunta sair da fila, enquanto ainda dá para saber qual é a próxima. */
export const aoDecidir: { valor: ((id: string) => void) | null } = { valor: null }
export const abrir: { valor: ((id: string) => void) | null } = { valor: null }

export async function adiar(p: Pergunta, ate: number): Promise<boolean> {
  try {
    await pedir('POST', `/perguntas/${p.id}/adiar`, { versao: p.versao, ate })
    if (ate) aoDecidir.valor?.(p.id)
    trocar(p.id, ate ? { estado: 'adiada', voltaEm: ate } : { estado: 'aberta', voltaEm: null })
    void carregar()
    if (ate) avisar('Guardada para depois', 'certo', { nome: 'Desfazer', fazer: () => void adiar(p, 0).then(() => abrir.valor?.(p.id)) }, p.conteudo.titulo)
    return true
  } catch (e) {
    avisarErro(e)
    void carregar()
    return false
  }
}

// ---- organizar ----

/** Faz, atualiza a tela e diz se deu certo. */
async function mexer(f: () => Promise<unknown>): Promise<boolean> {
  try {
    await f()
    await carregar()
    return true
  } catch (e) {
    avisarErro(e)
    return false
  }
}
/** Manda as respostas acumuladas para quem está esperando. Sem ids, todas. */
export const entregar = (perguntas: string[] = []) => mexer(() => pedir('POST', '/entregar', { perguntas }))
export const lixeira = (id: string, sim: boolean) => mexer(() => pedir('POST', `/perguntas/${id}/lixeira`, { sim }))
export const organizar = (id: string, com: { urgencia?: 1 | 2 | 3; frente?: number }) => mexer(() => pedir('PATCH', `/perguntas/${id}`, com))
export const mudarFrente = (id: number, com: { nome: string; icone: string; cor: number }) => mexer(() => pedir('PATCH', `/frentes/${id}`, com))
export const arquivarFrente = (id: number, sim: boolean) => mexer(() => pedir('POST', `/frentes/${id}/arquivar`, { sim }))

function trocar(id: string, com: Partial<Pergunta>) {
  if (!painel.value) return
  painel.value = { ...painel.value, perguntas: painel.value.perguntas.map((p) => (p.id === id ? { ...p, ...com } : p)) }
}

// ---- o que ele já leu fica no painel, para valer em qualquer aparelho ----

const entendidas: Record<string, number> = {}
/** Lidas sem internet, para contar ao painel quando ela voltar. */
let leituras: Record<string, number> = lerGuardado<Record<string, number>>('leituras') ?? {}
/** Primeira vez que abre: o painel anota a versão que ele leu. */
export function marcarLida(p: Pergunta) {
  if (leituras[p.id]) return
  leituras[p.id] = p.versao
  guardar('leituras', leituras)
  void enviarLeituras()
}
async function enviarLeituras() {
  for (const [id, versao] of Object.entries(leituras)) {
    try {
      await pedir('POST', `/perguntas/${id}/ler`, { versao })
    } catch (e) {
      if (!(e instanceof Falha) || e.semRede || e.codigo === 401 || e.codigo >= 429) return
    }
    delete leituras[id]
  }
  guardar('leituras', leituras)
}
/** Ele tocou em "entendi": só agora a versão nova conta como lida. */
export function entender(p: Pergunta) {
  entendidas[p.id] = p.versao
  void pedir('POST', `/perguntas/${p.id}/ler`, { versao: p.versao, viu: true }).catch(() => {})
}

// ---- rascunho: o que ele começou a escrever não se perde ----

export const rascunhos = reactive<Record<string, string>>(lerGuardado<Record<string, string>>('rascunhos') ?? {})
export function rascunhar(id: string, texto: string) {
  if (texto) rascunhos[id] = texto
  else delete rascunhos[id]
  guardar('rascunhos', rascunhos)
}

// ---- ao vivo ----

let linha: AbortController | null = null
const chegou = async () => (await enviarLeituras(), pendentes.value.length ? void enviarPendentes() : void carregar())
/** Fica ouvindo o painel. É fetch, e não EventSource, porque precisa mandar o selo. */
export function ligarAoVivo() {
  if (linha) return
  const minha = (linha = new AbortController())
  addEventListener('online', voltou)
  void (async () => {
    while (!minha.signal.aborted) {
      try {
        await ouvir(minha.signal, (tipo) => {
          if (tipo === 'ola') void chegou()
          else if (tipo === 'mudou') void carregar()
          else if (tipo === 'pulso' && pendentes.value.length) void enviarPendentes()
          else if (tipo === 'fim') saida.aoPerder()
        })
      } catch (e) {
        if (e instanceof Falha && e.codigo === 401) return saida.aoPerder()
        if (!minha.signal.aborted) void carregar() // mostra que está sem conexão
      }
      await new Promise((ok) => {
        acordar = ok as () => void
        setTimeout(ok, 3000)
      })
    }
  })()
}
let acordar = () => {}
const voltou = () => (acordar(), void chegou())
export function desligar() {
  linha?.abort()
  linha = null
  removeEventListener('online', voltou)
}
export function esquecer() {
  desligar()
  painel.value = null
  carregou.value = false
  pendentes.value = []
  for (const k of Object.keys(recusadas)) delete recusadas[k]
  for (const k of Object.keys(rascunhos)) delete rascunhos[k]
  for (const k of Object.keys(devolvidas)) delete devolvidas[k]
  leituras = {}
  esquecerTudo()
}

// ---- recados ----

export interface Recado {
  id: number
  texto: string
  /** De qual pergunta se fala: a tela já mostra a próxima. */
  sobre: string
  tipo: 'certo' | 'erro'
  acao?: { nome: string; fazer: () => void }
}
export const recados = reactive<Recado[]>([])
let proximo = 1
export function avisar(texto: string, tipo: Recado['tipo'] = 'certo', acao?: Recado['acao'], sobre = '') {
  const id = proximo++
  recados.splice(0, recados.length, { id, texto, tipo, acao, sobre })
  setTimeout(() => tirarRecado(id), acao ? 7000 : 4500)
}
export function tirarRecado(id: number) {
  const i = recados.findIndex((r) => r.id === id)
  if (i >= 0) recados.splice(i, 1)
}
export const avisarErro = (e: unknown) => avisar(e instanceof Error ? e.message : 'Deu erro. Tente de novo.', 'erro')
