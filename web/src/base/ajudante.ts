// Instalação do app, atualização e ligação com o service worker.
import { ref, shallowRef } from 'vue'
import { pedir } from './api'

interface Instalador extends Event {
  prompt(): Promise<void>
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>
}
export const instalador = shallowRef<Instalador | null>(null)
export const versaoNova = ref(false)
let registro: ServiceWorkerRegistration | null = null
let esperando: ServiceWorker | null = null

export const aparelho = {
  get instalado() {
    return matchMedia('(display-mode: standalone)').matches || (navigator as { standalone?: boolean }).standalone === true
  },
  /** Dentro do aplicativo de Android, que cuida dos avisos sozinho. */
  get app() {
    return /PainelApp\//.test(navigator.userAgent)
  },
  get ios() {
    return /iPhone|iPad|iPod/.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1)
  },
  get safari() {
    return this.ios && !/CriOS|FxiOS|EdgiOS|Instagram|FBAN|FBAV/.test(navigator.userAgent)
  },
  get temPush() {
    return 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window
  },
}

export function guardarInstalador() {
  addEventListener('beforeinstallprompt', (e) => {
    e.preventDefault()
    instalador.value = e as Instalador
  })
  addEventListener('appinstalled', () => (instalador.value = null))
}
export async function instalar(): Promise<boolean> {
  const i = instalador.value
  if (!i) return false
  await i.prompt()
  const { outcome } = await i.userChoice
  instalador.value = null
  return outcome === 'accepted'
}

export function registrarAjudante(abrir: (url: string) => void) {
  if (!('serviceWorker' in navigator) || import.meta.env.DEV) return
  const tinha = !!navigator.serviceWorker.controller
  navigator.serviceWorker
    .register('/sw.js', { updateViaCache: 'none' })
    .then((r) => {
      registro = r
      const olhar = (w: ServiceWorker | null) => {
        w?.addEventListener('statechange', () => {
          if (w.state === 'installed' && tinha) {
            esperando = w
            versaoNova.value = true
          }
        })
      }
      if (r.waiting && tinha) {
        esperando = r.waiting
        versaoNova.value = true
      }
      olhar(r.installing)
      r.addEventListener('updatefound', () => olhar(r.installing))
      setInterval(() => void r.update().catch(() => {}), 60 * 60 * 1000)
    })
    .catch((e: unknown) => console.warn('service worker', e))
  navigator.serviceWorker.addEventListener('message', (e: MessageEvent<{ tipo: string; url: string }>) => {
    if (e.data.tipo === 'abrir') abrir(e.data.url)
  })
}
export function usarVersaoNova() {
  navigator.serviceWorker.addEventListener('controllerchange', () => location.reload(), { once: true })
  esperando?.postMessage('trocar')
}

// ---- notificações neste aparelho ----

const bytes = (b64: string) => Uint8Array.from(atob(b64.replace(/-/g, '+').replace(/_/g, '/')), (c) => c.charCodeAt(0))

async function pronto() {
  return registro ?? (await navigator.serviceWorker.ready)
}
export async function inscricaoAtual(): Promise<PushSubscription | null> {
  if (!aparelho.temPush || import.meta.env.DEV) return null
  return (await pronto()).pushManager.getSubscription()
}

function nomeDoAparelho(): string {
  const u = navigator.userAgent
  const sis = /iPhone/.test(u) ? 'iPhone' : /iPad/.test(u) || aparelho.ios ? 'iPad' : /Android/.test(u) ? 'Android' : /Windows/.test(u) ? 'Windows' : /Mac/.test(u) ? 'Mac' : 'Computador'
  const nav = aparelho.app ? 'Aplicativo' : /Edg/.test(u) ? 'Edge' : /OPR/.test(u) ? 'Opera' : /SamsungBrowser/.test(u) ? 'Samsung Internet' : /Firefox/.test(u) ? 'Firefox' : /Chrome/.test(u) ? 'Chrome' : 'Safari'
  return `${nav} no ${sis}`
}

/** Pede permissão e inscreve. Precisa ser chamado por um toque. */
export async function ligarNotificacoes(chave: string): Promise<'ligou' | 'negou'> {
  const p = await Notification.requestPermission()
  if (p !== 'granted') return 'negou'
  const r = await pronto()
  let i = await r.pushManager.getSubscription()
  // Inscrição feita com a chave de outra instalação não serve: refaz.
  const k = i?.options.applicationServerKey
  if (i && k && btoa(String.fromCharCode(...new Uint8Array(k))) !== btoa(String.fromCharCode(...bytes(chave)))) {
    await i.unsubscribe()
    i = null
  }
  i ??= await r.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: bytes(chave) })
  await guardarInscricao(i)
  return 'ligou'
}
function guardarInscricao(i: PushSubscription) {
  const j = i.toJSON()
  return pedir('POST', '/aparelhos', { endereco: i.endpoint, p256dh: j.keys!.p256dh, auth: j.keys!.auth, nome: nomeDoAparelho() })
}
/** O navegador às vezes troca a inscrição sozinho: ao abrir, confirma com o servidor. */
export async function confirmarInscricao() {
  if (!aparelho.temPush || Notification.permission !== 'granted') return
  const i = await inscricaoAtual().catch(() => null)
  if (i) await guardarInscricao(i).catch(() => {})
}
export async function desligarNotificacoes() {
  const i = await inscricaoAtual()
  if (!i) return
  await pedir('POST', '/aparelhos/desligar', { endereco: i.endpoint })
  await i.unsubscribe()
}
