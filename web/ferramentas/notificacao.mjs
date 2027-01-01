// Prova o aviso de verdade: o agente pergunta, o serviço de push do Google
// entrega, e tocar no aviso abre a pergunta.
//   node ferramentas/notificacao.mjs [programa]
import { spawn, spawnSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { chromium } from 'playwright-core'

const programa = resolve(process.argv[2] ?? '../painel.exe')
const pasta = mkdtempSync(join(tmpdir(), 'painel-aviso-'))
const env = { ...process.env, PAINEL_PASTA: pasta, PAINEL_DADOS: join(pasta, 'dados'), PAINEL_PORTA: '4797', PAINEL_CONVERSA: 'aviso' }
spawnSync(programa, ['agente', 'Claude Code'], { env })
const servidor = spawn(programa, ['-sem-navegador'], { env })
let codigo = ''
servidor.stdout.on('data', (d) => (codigo ||= /Código: (\w+)/.exec(String(d))?.[1] ?? ''))
servidor.stderr.on('data', (d) => process.stdout.write('servidor: ' + d))
const base = 'http://localhost:4797'
const perfil = mkdtempSync(join(tmpdir(), 'painel-push-'))
const espera = (ms) => new Promise((r) => setTimeout(r, ms))
// O Playwright desliga partes do Chrome que o push usa. Por isso o navegador é
// aberto limpo, com um perfil temporário, e só depois controlado.
const chrome = process.env.CHROME ?? { win32: 'C:/Program Files/Google/Chrome/Application/chrome.exe', darwin: '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome' }[process.platform] ?? 'google-chrome'
const proc = spawn(chrome, ['--remote-debugging-port=9377', '--user-data-dir=' + perfil, '--no-first-run', '--no-default-browser-check', '--window-position=-2400,0', '--window-size=460,900', '--disable-features=NativeNotifications,SystemNotifications', 'about:blank'])
let nav
for (let i = 0; i < 40 && !nav; i++) {
  await espera(250)
  nav = await chromium.connectOverCDP('http://127.0.0.1:9377').catch(() => null)
}
const c = nav.contexts()[0]
const registro = await c.newPage()
await registro.goto('chrome://gcm-internals')
try {
  await c.grantPermissions(['notifications'], { origin: base })
  while (!codigo) await espera(100)
  const { selo } = await (await c.request.post(base + '/api/comecar', { data: { codigo, nome: 'Rafa', email: 'rafa@exemplo.com.br', senha: 'senha de teste' }, headers: { Origin: base } })).json()
  const p = await c.newPage()
  await p.goto(base + '/entrar')
  await p.evaluate((s) => localStorage.setItem('guardado:selo', s), selo)
  await p.goto(base + '/ajustes')
  const chave = p.getByRole('switch', { name: 'Avisar neste aparelho' })
  await chave.click()
  await p.locator('[role=switch][aria-checked=true]', { hasText: 'Avisar neste' }).waitFor({ timeout: 45000 })
  console.log('ligou:', await p.evaluate(async () => new URL((await (await navigator.serviceWorker.ready).pushManager.getSubscription()).endpoint).host))
  // O Chrome fecha o aviso sozinho depois de um tempo, então o próprio service
  // worker anota o que mostrou e se deu certo.
  const sw = c.serviceWorkers().find((x) => x.url().startsWith(base))
  await sw.evaluate(() => {
    self.vistos = []
    const r = self.registration
    const mostrar = r.showNotification.bind(r)
    r.showNotification = async (titulo, o) => {
      const x = { titulo, corpo: o.body, tag: o.tag, url: o.data.url }
      try {
        await mostrar(titulo, o)
        x.naTela = (await r.getNotifications()).some((n) => n.tag === o.tag)
      } catch (e) {
        x.erro = String(e)
      }
      self.vistos.push(x)
    }
  })
  const lista = () => sw.evaluate(() => self.vistos)
  const quando = async (nome, basta, prazo) => {
    const t0 = Date.now()
    let n = await lista()
    while (!basta(n) && Date.now() - t0 < prazo) {
      await espera(300)
      n = await lista()
    }
    console.log(nome, basta(n) ? `chegou em ${Date.now() - t0} ms` : 'NÃO CHEGOU', JSON.stringify(n))
    if (!basta(n)) throw new Error(nome + ' não chegou')
  }
  const [resposta] = await Promise.all([p.waitForResponse(/testar/), p.getByRole('button', { name: 'Mandar um aviso de teste' }).click()])
  console.log('envio do teste:', resposta.status())
  await quando('teste', (n) => n.some((x) => x.tag === 'teste'), 20000)
  const uma = (t, u) => ({ frente: 'Loja de Velas', titulo: t, recomendacao: 'Sim.', se_sim: 'Sigo.', se_nao: 'Paro.', urgencia: u })
  const r = spawnSync(programa, ['perguntar', '-'], { env, input: JSON.stringify(uma('Uso a capa clara?', 'agora')) })
  const id = JSON.parse(String(r.stdout)).id
  await quando('pergunta', (n) => n.some((x) => x.url === '/p/' + id && x.titulo === 'Loja de Velas' && x.corpo === 'Uso a capa clara?'), 30000)
  spawnSync(programa, ['perguntar', '-'], { env, input: JSON.stringify(['Um?', 'Dois?', 'Três?'].map((t) => uma(t, 'hoje'))) })
  await quando('três juntas num aviso só', (n) => n.some((x) => x.titulo === '3 perguntas novas'), 40000)
  await sw.evaluate(async (id) => {
    await self.registration.showNotification('toque', { tag: 'toque', data: { url: '/p/' + id } })
    const n = (await self.registration.getNotifications()).find((x) => x.tag === 'toque')
    self.dispatchEvent(new NotificationEvent('notificationclick', { notification: n }))
  }, id)
  await p.locator('.ficha h1', { hasText: 'Uso a capa clara?' }).waitFor({ timeout: 8000 })
  console.log('tocar no aviso abriu a pergunta')
} catch (e) {
  process.exitCode = 1
  console.log(e.message.split('\n')[0])
  console.log((await registro.locator('body').innerText()).split('Receive Message Log')[1])
} finally {
  servidor.kill()
  await (await nav.newBrowserCDPSession()).send('Browser.close').catch(() => proc.kill())
  await espera(4000)
  try {
    rmSync(perfil, { recursive: true, force: true, maxRetries: 10, retryDelay: 300 })
  } catch {
    console.log('sobrou a pasta temporária', perfil)
  }
}
