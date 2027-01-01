// Service worker: abre sem internet, recebe notificações e abre a tela certa.
// As respostas da API não passam por aqui: perguntas velhas só aparecem com
// aviso, e quem cuida disso é a tela.
const CASCA = 'casca-1'
const FIXOS = 'fixos-1'

self.addEventListener('install', (e) => {
  e.waitUntil(
    (async () => {
      const r = await fetch('/', { cache: 'reload' })
      const html = await r.clone().text()
      await (await caches.open(CASCA)).put('/', r)
      const fixos = [...html.matchAll(/(?:src|href)="(\/assets\/[^"]+)"/g)].map((m) => m[1])
      await (await caches.open(FIXOS)).addAll(fixos)
    })(),
  )
})
self.addEventListener('activate', (e) => {
  e.waitUntil(
    (async () => {
      for (const n of await caches.keys()) if (n !== CASCA && n !== FIXOS) await caches.delete(n)
      await self.clients.claim()
    })(),
  )
})
self.addEventListener('message', (e) => {
  if (e.data === 'trocar') self.skipWaiting()
})

self.addEventListener('fetch', (e) => {
  const u = new URL(e.request.url)
  if (e.request.method !== 'GET' || u.origin !== location.origin || u.pathname.startsWith('/api/') || u.pathname.startsWith('/avisos/')) return
  if (u.pathname.startsWith('/assets/')) {
    // O nome do arquivo muda quando o conteúdo muda.
    e.respondWith(
      (async () => {
        const c = await caches.open(FIXOS)
        const g = await c.match(e.request)
        if (g) return g
        const r = await fetch(e.request)
        if (r.ok) {
          await c.put(e.request, r.clone())
          const k = await c.keys()
          for (const x of k.slice(0, Math.max(0, k.length - 120))) await c.delete(x)
        }
        return r
      })(),
    )
    return
  }
  if (e.request.mode === 'navigate') {
    e.respondWith(
      (async () => {
        const c = await caches.open(CASCA)
        try {
          const r = await fetch(e.request, { signal: AbortSignal.timeout(6000) })
          if (r.ok) await c.put('/', r.clone())
          return r
        } catch {
          return (await c.match('/')) ?? Response.error()
        }
      })(),
    )
  }
})

self.addEventListener('push', (e) => {
  let d = {}
  try {
    d = e.data.json()
  } catch {
    d = {}
  }
  e.waitUntil(
    self.registration.showNotification(d.titulo || 'Um agente precisa de você', {
      body: d.corpo || '',
      // A mesma notificação que chega duas vezes substitui a primeira.
      tag: d.tag || undefined,
      icon: '/icones/192.png',
      badge: '/icones/selo-96.png',
      timestamp: d.em ? d.em * 1000 : Date.now(),
      lang: 'pt-BR',
      data: { url: d.url || '/' },
    }),
  )
})
self.addEventListener('notificationclick', (e) => {
  e.notification.close()
  const url = new URL(e.notification.data?.url || '/', location.origin)
  if (url.origin !== location.origin) return
  e.waitUntil(
    (async () => {
      const telas = await self.clients.matchAll({ type: 'window', includeUncontrolled: true })
      const t = telas.find((x) => x.focused) || telas[0]
      if (t) {
        await t.focus().catch(() => {}) // se não puder vir para a frente, ao menos abre a tela
        t.postMessage({ tipo: 'abrir', url: url.pathname + url.search })
      } else await self.clients.openWindow(url.href)
    })(),
  )
})
