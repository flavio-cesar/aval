// Fotografa as telas e mede o que dá para medir: erro no console, rolagem para
// o lado, alvo pequeno e texto cortado.
// node ferramentas/telas.mjs [390,1366,1536,1920] [filtro]    PAINEL=http://localhost:4786
import { mkdir } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright-core'
const [larguras = '390,1366,1536,1920', filtro = ''] = process.argv.slice(2)
const base = process.env.PAINEL ?? 'http://localhost:4786'
const pasta = process.env.PASTA ?? fileURLToPath(new URL('../../capturas/', import.meta.url))
await mkdir(pasta, { recursive: true })
const ALTURA = { 390: 844, 844: 390, 768: 1024, 1024: 740, 1366: 650, 1536: 740, 1920: 950, 2560: 1300 }
const nav = await chromium.launch({ channel: 'chrome', args: ['--disable-gpu'] })
const espera = (ms) => new Promise((r) => setTimeout(r, ms))
const entrada = await (await fetch(base + '/api/estado')).json()
const login = entrada.exemplo ?? { email: process.env.EMAIL, senha: process.env.SENHA }
const c0 = await nav.newContext()
const { selo } = await (await c0.request.post(base + '/api/entrar', { data: login, headers: { Origin: base } })).json()
const estado = { ...(await c0.storageState()), origins: [{ origin: base, localStorage: [{ name: 'guardado:selo', value: selo }] }] }
const painel = await (await c0.request.get(base + '/api/painel', { headers: { 'X-Painel-Selo': selo } })).json()
const achar = (t) => painel.perguntas.find((p) => p.conteudo.titulo.includes(t))?.id
const telas = {
  fila: ['/'],
  imagem: ['/p/' + achar('capa clara')],
  publicar: ['/p/' + achar('episódio 14')],
  confirmar: ['/p/' + achar('cópias de segurança'), async (p) => { await p.getByRole('button', { name: 'Sim', exact: true }).click(); await espera(500) }],
  opcoes: ['/p/' + achar('Qual cor')],
  irmas: ['/p/' + achar('Mando desculpa')],
  mudou: ['/p/' + achar('descanso')],
  escrito: ['/p/' + achar('página nova'), async (p) => { await p.getByRole('textbox').fill('Sim, mas troca a foto do pão por uma mais clara e põe o telefone maior') }],
  depois: ['/p/' + achar('página nova'), async (p) => { await p.getByRole('button', { name: 'Depois' }).click(); await espera(500) }],
  respondida: ['/p/' + achar('hospedagem')],
  frentes: ['/frentes'],
  historico: ['/historico'],
  ajustes: ['/ajustes'],
}
const problemas = []
const inicio = Date.now()
for (const l of larguras.split(',').map(Number)) {
  const cel = l < 700 || l === 844
  const c = await nav.newContext({ storageState: estado, viewport: { width: l, height: ALTURA[l] ?? 800 }, deviceScaleFactor: cel ? 2 : 1, isMobile: cel, hasTouch: cel, locale: 'pt-BR', timezoneId: 'America/Sao_Paulo', serviceWorkers: 'block' })
  // Cada tela aberta segura uma conexão ao vivo, e o navegador só aceita seis.
  const fila = Object.entries(telas).filter(([n]) => n.includes(filtro))
  const uma = async ([nome, [url, acao]]) => {
    const p = await c.newPage()
    p.setDefaultTimeout(8000)
    const nota = (t) => problemas.push(`${l} ${nome}: ${t}`)
    p.on('console', (m) => m.type() === 'error' && nota('console: ' + m.text()))
    p.on('pageerror', (e) => nota('erro: ' + e.message))
    try {
      await p.goto(base + url)
      await p.locator(url === '/' ? '.linha:visible' : url.startsWith('/p/') ? '.ficha:visible' : '.pagina:visible').first().waitFor()
      await espera(1500)
      if (acao) { await acao(p); await espera(300) }
      await p.screenshot({ path: `${pasta}/${l}-${nome}.png` })
      for (const x of await p.evaluate(() => {
        const r = []
        if (document.documentElement.scrollWidth > innerWidth + 1) r.push('rola para o lado: ' + document.documentElement.scrollWidth)
        for (const e of document.querySelectorAll('a,button,input,textarea,summary')) {
          const b = e.getBoundingClientRect()
          if (!b.width || !b.height || getComputedStyle(e).visibility === 'hidden') continue
          if (b.height < 40 || b.width < 40) r.push(`alvo pequeno ${Math.round(b.width)}x${Math.round(b.height)}: ${(e.getAttribute('aria-label') || e.textContent).trim().slice(0, 30)}`)
          if (e.tagName === 'BUTTON' && !(e.getAttribute('aria-label') || e.textContent.trim())) r.push('botão sem nome')
          if (b.right > innerWidth + 1 && !e.closest('.filtros')) r.push('sai da tela: ' + e.textContent.trim().slice(0, 30))
        }
        return r
      })) nota(x)
    } catch (e) { nota('NÃO ABRIU: ' + e.message.split('\n')[0]); await p.screenshot({ path: `${pasta}/${l}-${nome}.png` }).catch(() => {}) }
    await p.close()
  }
  await Promise.all([1, 2, 3, 4].map(async () => { while (fila.length) await uma(fila.shift()) }))
  await c.close()
}
await nav.close()
console.log(problemas.length ? problemas.join('\n') : 'nenhum problema medido')
