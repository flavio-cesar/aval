import { computed, ref, onBeforeUnmount, onMounted, watch, shallowRef } from 'vue'
import {
  responder,
  rascunhar,
  rascunhos,
  marcarLida,
  entender,
  adiar,
  ultima,
  recusadas,
  pendentes,
  devolvidas,
  tirarDevolvida,
  type Dito,
} from '@/base/estado'
import { TRAVA } from '@/base/trava'
import type { Pergunta, Tipo, SemVolta, Conteudo } from '@/base/tipos'

export function riscos(c: Conteudo, tipo: Tipo, nomes: string[]) {
  if (tipo === 'sim') return c.sem_volta ? [c.sem_volta] : []
  if (tipo !== 'escolha') return []
  const opcoes = c.opcoes ?? []
  const perigos = opcoes.filter((o) => nomes.includes(o.nome) && o.sem_volta).map((o) => o.sem_volta!)
  if (c.sem_volta) perigos.push(c.sem_volta)
  return [...new Set(perigos)]
}

export function decisao(props: { p: Pergunta; irma: boolean }, vizinha: (n: number) => void) {
  // A ficha é remontada se mudar a pergunta, a versão ou a resposta em vigor.
  const { id, versao, conteudo: c } = props.p
  const binaria = !c.tipo || c.tipo === 'sim_nao'
  const corrigindo = props.p.estado === 'respondida'
  const anterior = corrigindo ? props.p.resposta : null
  const chave = id + ':' + versao + ':' + (anterior?.id ?? '')
  const chaveTexto = anterior ? chave : id
  // Desfez a resposta: volta tudo o que ele tinha escrito e marcado.
  const devolvida = devolvidas[id]
  if (devolvida && devolvida.de !== anterior?.id) {
    if (devolvida.texto) rascunhar(chaveTexto, devolvida.texto)
    if (devolvida.versao === versao) {
      if (devolvida.escolhidas.length) rascunhar(chave + ':opcoes', JSON.stringify(devolvida.escolhidas))
      if (devolvida.textoFinal) rascunhar(chave + ':revisao', devolvida.textoFinal)
    }
    tirarDevolvida(id)
  }
  const texto = ref(rascunhos[chaveTexto] ?? anterior?.texto ?? '')
  const revisao = ref(rascunhos[chave + ':revisao'] ?? (anterior?.textoFinal || c.texto || ''))
  const escolhas = ref<string[]>(JSON.parse(rascunhos[chave + ':opcoes'] ?? 'null') ?? anterior?.escolhidas ?? [])
  watch(texto, (v) => rascunhar(chaveTexto, v), { flush: 'sync' })
  watch(revisao, (v) => rascunhar(chave + ':revisao', v), { flush: 'sync' })
  watch(escolhas, (v) => rascunhar(chave + ':opcoes', JSON.stringify(v)), { flush: 'sync' })
  const campo = ref<HTMLTextAreaElement>()
  const trava = ref(true)
  const enviando = ref(false)
  const adiando = ref(false)
  const viu = ref(false)
  const mudou = computed(() => !!props.p.lida && !viu.value)
  const bloqueada = computed(
    () => trava.value || enviando.value || mudou.value || !!props.p.lixeiraEm || props.p.estado === 'retirada',
  )
  const confirmacao = shallowRef<{ dito: Dito; perigos: SemVolta[] }>()
  const liberou = ref(false)
  let relogio = 0,
    segundo = 0
  function travar() {
    clearTimeout(relogio)
    trava.value = true
    relogio = window.setTimeout(() => (trava.value = false), TRAVA)
  }
  watch(mudou, (m) => {
    if (m) {
      confirmacao.value = undefined
      adiando.value = false
    }
  })
  function reconhecer() {
    if (trava.value) return
    entender(props.p)
    viu.value = true
    travar()
  }
  const similar = computed((): { origem: string; dito: Dito } | null => {
    if (corrigindo) return null
    const u = ultima.value
    if (u && u.id !== id && u.tipo !== 'explica' && ((u.grupo && u.grupo === props.p.grupo) || props.irma)) {
      return { origem: 'No mesmo assunto', dito: { tipo: u.tipo, texto: u.texto, escolhidas: u.escolhidas, textoFinal: '' } }
    }
    const r = recusadas[id]
    if (r) return { origem: r.porque, dito: r }
    const a = props.p.antes?.resposta
    if (a && a.tipo !== 'explica') return { origem: 'Sua resposta anterior', dito: a }
    const d = props.p.jaDecidiu
    if (d)
      return {
        origem: d.titulo,
        dito: { tipo: d.decisao, texto: d.palavras, escolhidas: d.escolhidas ?? [], textoFinal: '' },
      }
    return null
  })
  const reutilizavel = computed(() => {
    const d = similar.value?.dito
    if (!d || (d.tipo === 'sim' && !binaria)) return false
    if (d.tipo === 'escolha')
      return (
        !!d.escolhidas?.length &&
        (c.tipo === 'varias' || d.escolhidas.length === 1) &&
        d.escolhidas.every((n) => c.opcoes?.some((o) => o.nome === n))
      )
    return true
  })
  function escolher(i: number) {
    const nome = c.opcoes?.[i]?.nome
    if (!nome || bloqueada.value) return
    escolhas.value = escolhas.value.includes(nome)
      ? escolhas.value.filter((x) => x !== nome)
      : c.tipo === 'varias'
        ? [...escolhas.value, nome]
        : [nome]
  }
  async function enviar(dito: Dito, confirmou = false) {
    if (bloqueada.value) return
    enviando.value = true
    const ok = await responder(props.p, dito, { confirmou, corrige: anterior?.id })
    // Se cancelar o envio sem rede, a ficha precisa reabrir com o rascunho.
    if (ok && !pendentes.value.some((x) => x.id === id)) {
      for (const k of [chaveTexto, chave + ':opcoes', chave + ':revisao']) rascunhar(k, '')
    }
    enviando.value = false
  }
  function mandar(tipo: Tipo, mesma = false) {
    if (bloqueada.value || confirmacao.value || adiando.value) return
    if (tipo === 'sim' && !binaria) return
    const anteriorDito = mesma ? similar.value?.dito : null
    const dito: Dito = {
      tipo,
      texto: anteriorDito?.texto ?? texto.value,
      escolhidas: tipo === 'escolha' ? [...(anteriorDito?.escolhidas ?? escolhas.value)] : [],
      textoFinal: revisao.value === c.texto ? '' : revisao.value,
    }
    if (tipo === 'escolha' && !dito.escolhidas.length) return
    if (tipo === 'texto' && !dito.texto.trim()) return campo.value?.focus()
    const perigos = riscos(c, tipo, dito.escolhidas)
    if (perigos.length) {
      confirmacao.value = { dito, perigos }
      liberou.value = false
      clearTimeout(segundo)
      segundo = window.setTimeout(() => (liberou.value = true), 450)
    } else void enviar(dito)
  }
  function confirmar() {
    if (!confirmacao.value || !liberou.value || bloqueada.value) return
    const { dito } = confirmacao.value
    confirmacao.value = undefined
    // A folha devolve a entrada do histórico antes de navegar.
    enviando.value = true
    window.setTimeout(() => {
      enviando.value = false
      void enviar(dito, true)
    }, 90)
  }
  function depois(ate: number) {
    if (bloqueada.value) return
    adiando.value = false
    enviando.value = true
    window.setTimeout(async () => {
      await adiar(props.p, ate)
      enviando.value = false
    }, 90)
  }
  function tecla(e: KeyboardEvent) {
    if (e.altKey || e.repeat || e.isComposing || document.querySelector('dialog[open]')) return
    if (e.target instanceof HTMLInputElement || e.target instanceof HTMLSelectElement) return
    if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
      e.preventDefault()
      mandar(escolhas.value.length ? 'escolha' : 'texto')
      return
    }
    if (e.ctrlKey || e.metaKey || /^(INPUT|SELECT|TEXTAREA)$/.test((e.target as HTMLElement).tagName)) return
    const k = e.key.toLowerCase()
    if (enviando.value) return
    if (k === 'j' || k === 'k') return vizinha(k === 'j' ? 1 : -1)
    if (k === 't') return void (e.preventDefault(), campo.value?.focus())
    if (bloqueada.value) return
    if (/^[1-9]$/.test(k)) escolher(Number(k) - 1)
    if (k === 's' && binaria && !escolhas.value.length) mandar('sim')
    if (k === 'n') mandar('nao')
    if (k === 'd' && !corrigindo && props.p.estado !== 'explicando') adiando.value = true
    if (k === 'e') mandar('explica')
  }
  onMounted(() => {
    if (!props.p.lida && !corrigindo && props.p.estado !== 'retirada') marcarLida(props.p)
    travar()
    addEventListener('keydown', tecla)
  })
  onBeforeUnmount(() => {
    clearTimeout(relogio)
    clearTimeout(segundo)
    removeEventListener('keydown', tecla)
  })
  return {
    campo,
    texto,
    revisao,
    escolhas,
    travada: trava,
    bloqueada,
    mudou,
    viu,
    similar,
    reutilizavel,
    adiando,
    confirmacao,
    liberou,
    binaria,
    corrigindo,
    enviando,
    mandar,
    escolher,
    confirmar,
    depois,
    reconhecer,
  }
}
