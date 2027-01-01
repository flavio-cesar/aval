// A jornada inteira, com o programa de verdade: primeiro acesso, ligar um
// agente, perguntar, responder no celular e no computador, ficar sem internet,
// e conferir que o agente recebeu cada resposta uma vez.
//   node ferramentas/jornada.mjs [caminho do programa] [celular|cuidado|teclado|historico]
import { spawn } from 'node:child_process'
import { mkdtemp, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright-core'

const raiz = fileURLToPath(new URL('../../', import.meta.url))
const programa = resolve(process.argv[2] ?? raiz + (process.platform === 'win32' ? 'painel.exe' : 'painel'))
const parte = process.argv[3] ?? ''
const pasta = await mkdtemp(join(tmpdir(), 'painel-jornada-'))
const porta = String(20000 + Math.floor(Math.random() * 20000))
const base = 'http://localhost:' + porta
const env = { ...process.env, PAINEL_PASTA: pasta, PAINEL_DADOS: join(pasta, 'dados'), PAINEL_PORTA: porta, PAINEL_CONVERSA: 'jornada', PAINEL_AGENTE: 'claude-code' }
const espera = (ms) => new Promise((r) => setTimeout(r, ms))
let feitos = 0
const certo = (ok, nome, extra = '') => {
  if (!ok) throw new Error('FALHOU: ' + nome + ' ' + extra)
  feitos++
  console.log('  ok  ' + nome)
}
const filhos = new Set()
const rodar = (args, entrada) => new Promise((ok) => {
  const p = spawn(programa, args, { env })
  filhos.add(p)
  p.on('close', () => filhos.delete(p))
  let saida = '', erro = ''
  p.stdout.on('data', (d) => (saida += d))
  p.stderr.on('data', (d) => (erro += d))
  p.on('close', (codigo) => ok({ codigo, saida, erro, linhas: () => saida.trim().split('\n').filter(Boolean).map((l) => JSON.parse(l)) }))
  if (entrada !== undefined) p.stdin.end(entrada)
})
const ate = async (f, nome, ms = 12000) => {
  const fim = Date.now() + ms
  for (;;) {
    const v = await f()
    if (v) return v
    if (Date.now() > fim) throw new Error('demorou: ' + nome)
    await espera(100)
  }
}

let codigo = ''
const servidor = spawn(programa, ['-sem-navegador'], { env })
servidor.stdout.on('data', (d) => (codigo ||= /Código: (\w+)/.exec(String(d))?.[1] ?? ''))
let quebrou = ''
servidor.stderr.on('data', (d) => (quebrou += d))
const nav = await chromium.launch({ channel: process.env.CI ? undefined : 'chrome', args: ['--disable-gpu'] })
const erros = []
const olhar = (p) => {
  p.setDefaultTimeout(8000)
  p.on('pageerror', (e) => erros.push(e.message))
  p.on('console', (m) => m.type() === 'error' && !/ERR_INTERNET_DISCONNECTED|status of (401|409)|ERR_CONNECTION/.test(m.text()) && erros.push(m.text()))
}
const t = (p, nome) => p.locator(`[data-teste="${nome}"]:visible`)
const pronta = (p) => p.locator('[data-teste="ficha"][data-travada="nao"]:visible').waitFor()
const naTela = async (p, texto) => { await t(p, 'titulo').filter({ hasText: texto }).waitFor(); await pronta(p) }
const linha = (p, texto) => t(p, 'linha').filter({ hasText: texto }).first()
const perguntar = async (l) => (await rodar(['perguntar', '-'], JSON.stringify(l))).linhas()
const buscar = async (...ids) => (await rodar(['respostas', ...ids])).linhas()[0].respostas
const base10 = (i, mais = {}) => ({ frente: ['Loja de Velas', 'Podcast', 'Servidor'][i % 3], titulo: `Pergunta número ${i} da jornada?`, contexto: 'Um contexto curto.', decisao: 'Decidir isto.', recomendacao: 'Eu faria.', recomenda: 'sim', se_sim: `Sigo com a opção ${i}.`, se_nao: 'Fica como está.', ...mais })
const opcoes = (...l) => ({ se_sim: undefined, se_nao: undefined, recomenda: undefined, opcoes: l.map((nome) => ({ nome, explica: `O que acontece com ${nome}.` })) })
const faz = (x) => !parte || parte === x

try {
  await ate(() => codigo, 'ligar o painel')
  const cel = await nav.newContext({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2, locale: 'pt-BR' })
  const p = await cel.newPage()
  olhar(p)
  await p.goto(base + '/comecar#' + codigo)
  await p.getByLabel('Seu nome').fill('Rafa')
  await p.getByLabel('E-mail').fill('rafa@exemplo.com.br')
  await p.getByLabel('Senha').fill('senha da jornada')
  await p.locator('button[type=submit], form button').first().tap()
  await p.waitForURL((u) => !/comecar/.test(u.pathname))
  await rodar(['agente', 'Claude Code'])
  await p.goto(base)

  // ---- só com o polegar, todos os tipos ----
  if (faz('celular')) {
    const fala = 'pode, mas "troca" a foto 🌿\ne me mostra antes'
    const dez = [
      base10(0), base10(1), base10(2, { tipo: 'aberta', se_sim: undefined, se_nao: undefined, recomenda: undefined }),
      base10(3, { tipo: 'escolha', ...opcoes('Azul', 'Verde', 'Coral', 'Branco', 'Preto') }), base10(4, { se_sim: 'Apago a pasta velha.', sem_volta: 'apagar' }),
      base10(5, { tipo: 'varias', ...opcoes(...Array.from({ length: 12 }, (_, i) => `Item ${i + 1}`)) }), base10(6, { texto: 'Oi, tudo bem?' }),
      base10(7, { tipo: 'escolha', ...opcoes('Um', 'Dois') }), base10(8), base10(9),
    ]
    const criadas = await perguntar(dez)
    certo(criadas.length === 10 && criadas.every((c) => c.id), 'dez perguntas pelo terminal')
    await ate(async () => (await t(p, 'linha').count()) >= 10, 'mostrar as dez sem recarregar')
    const espero = rodar(['esperar', ...criadas.map((c) => c.id), '-todas', '-prazo', '90s'])
    const alturas = []
    const tocar = async (l) => { await l.scrollIntoViewIfNeeded(); const b = await l.boundingBox(); alturas.push(Math.round(b.y + b.height / 2)); await l.tap() }
    const quero = {
      0: async () => { await tocar(t(p, 'sim')); return ['sim', ''] },
      1: async () => { await t(p, 'escrever').fill('recado 1'); await tocar(t(p, 'nao')); return ['nao', 'recado 1'] },
      2: async () => { await t(p, 'escrever').fill(fala); await tocar(t(p, 'enviar-texto')); return ['texto', fala] },
      3: async () => { await t(p, 'opcao').filter({ hasText: 'Coral' }).first().tap(); if (await t(p, 'enviar-escolha').count()) await tocar(t(p, 'enviar-escolha')); return ['escolha', '', ['Coral']] },
      4: async () => { await tocar(t(p, 'sim')); await espera(500); await tocar(t(p, 'confirmar')); return ['sim', ''] },
      5: async () => { for (const n of ['Item 12', 'Item 3']) await t(p, 'opcao').filter({ hasText: new RegExp(`^\\W*(\\d+\\W+)?${n}\\b`) }).first().tap(); await tocar(t(p, 'enviar-escolha')); return ['escolha', '', ['Item 3', 'Item 12']] },
      6: async () => {
        const c = t(p, 'texto-revisar').first()
        if (!(await c.evaluate((e) => e.matches('textarea')))) await c.tap()
        await p.locator('textarea[data-teste="texto-revisar"]:visible').fill('Oi! Tudo certo por aí?')
        await tocar(t(p, 'sim')); return ['sim', '', undefined, 'Oi! Tudo certo por aí?']
      },
      7: async () => { await tocar(t(p, 'nao')); return ['nao', ''] },
      8: async () => { await tocar(t(p, 'sim')); return ['sim', ''] },
      9: async () => { await tocar(t(p, 'nao')); return ['nao', ''] },
    }
    const inicio = Date.now()
    const vou = {}
    await linha(p, 'Pergunta número').tap()
    for (let n = 0; n < 10; n++) {
      await pronta(p)
      const id = await t(p, 'ficha').getAttribute('data-id')
      const i = dez.findIndex((_, k) => criadas[k].id === id)
      vou[id] = await quero[i]()
      await ate(async () => (await t(p, 'ficha').count()) === 0 || (await t(p, 'ficha').getAttribute('data-id').catch(() => id)) !== id, `ir para a próxima depois da ${i}`)
    }
    certo(alturas.every((y) => y > 844 * 0.55), 'todas as respostas na faixa do polegar', alturas.join())
    const seg = Math.round((Date.now() - inicio) / 1000)
    await espera(6500)
    const cedo = await rodar(['esperar', criadas[0].id, '-prazo', '2s'])
    certo(cedo.codigo === 3, 'nada sai antes de ele mandar entregar', JSON.stringify([cedo.codigo, cedo.saida, cedo.erro]))
    if (!(await t(p, 'entregar').count())) await p.goto(base)
    await t(p, 'entregar').first().tap()
    await p.locator('dialog [data-teste="entregar"]').tap()
    const r = await espero
    const veio = r.linhas()
    certo(r.codigo === 0 && new Set(veio.map((v) => v.resposta)).size === 10 && veio.length === 10, `mandou entregar, e o agente recebeu as dez, uma vez cada (${seg} s respondendo)`, r.erro + veio.length)
    for (const v of veio) {
      const [tipo, palavras, escolhidas, final] = vou[v.pergunta]
      if (v.decisao !== tipo || v.palavras !== palavras || String(v.escolhidas ?? []) !== String(escolhidas ?? []) || (v.texto_final ?? '') !== (final ?? '')) throw new Error('FALHOU: veio trocada ' + JSON.stringify([v, vou[v.pergunta]]))
    }
    certo(true, 'cada resposta certa: palavras, opções e texto corrigido')

    // sem internet
    const [a, b] = await perguntar([base10(21), base10(22)])
    await p.goto(base)
    await linha(p, 'número 22').waitFor()
    await linha(p, 'número 21').waitFor()
    await cel.setOffline(true)
    await linha(p, 'número 21').tap()
    await pronta(p)
    await t(p, 'escrever').fill('escrevi sem rede')
    await t(p, 'sim').tap()
    await naTela(p, 'número 22')
    await t(p, 'nao').tap()
    await espera(300)
    certo((await buscar()).length === 0, 'sem internet nada saiu')
    await rodar(['atualizar', b.id, '-'], JSON.stringify({ contexto: 'O contexto mudou enquanto ele estava sem rede.' }))
    await cel.setOffline(false)
    const chegou = await ate(async () => (await buscar(a.id))[0], 'a resposta sair quando a rede volta', 25000)
    certo(chegou.palavras === 'escrevi sem rede', 'a resposta escrita sem internet chegou quando a rede voltou')
    await p.goto(base + '/p/' + b.id)
    await pronta(p)
    await t(p, 'mudou').waitFor()
    certo((await t(p, 'sim').count()) === 0, 'a resposta para o texto antigo não valeu, e ele precisa ver o que mudou')
    await t(p, 'entendi').tap()
    await t(p, 'nao').tap()
    await t(p, 'desfazer').first().tap()
    await naTela(p, 'número 22')
    await espera(6500)
    certo((await buscar(b.id)).length === 0, 'desfazer segurou a resposta')

    // desfazer devolve o que ele tinha escrito, marcado e corrigido
    const [volta] = await perguntar([base10(1, { ...opcoes('Azul', 'Verde', 'Preto'), tipo: 'varias', titulo: 'Quais cores voltam depois de desfazer?', texto: 'Texto original do agente.' })])
    await p.goto(base + '/p/' + volta.id)
    await naTela(p, 'Quais cores voltam')
    await t(p, 'opcao').nth(0).tap()
    await t(p, 'opcao').nth(2).tap()
    await t(p, 'texto-revisar').fill('Texto que ele corrigiu.')
    await t(p, 'escrever').fill('Só depois do Natal, com o link.')
    await t(p, 'enviar-escolha').tap()
    await t(p, 'desfazer').first().tap()
    await naTela(p, 'Quais cores voltam')
    certo((await t(p, 'escrever').inputValue()) === 'Só depois do Natal, com o link.', 'desfazer devolve o comentário')
    certo((await t(p, 'texto-revisar').inputValue()) === 'Texto que ele corrigiu.', 'desfazer devolve o texto corrigido')
    certo((await p.locator('[data-teste="opcao"][aria-pressed="true"]').count()) === 2, 'desfazer devolve as opções marcadas')
    await t(p, 'enviar-escolha').tap()
    await ate(async () => (await buscar(volta.id)).length === 1, 'reenviar o que voltou')
  }

  // ---- o que faria ele aprovar sem ler ----
  if (faz('cuidado')) {
    const png = join(pasta, 'foto.png')
    await p.screenshot({ path: png })
    const [d1, d2] = await perguntar([base10(41, { imagens: [png] }), base10(42)])
    await p.goto(base + '/p/' + d1.id)
    await pronta(p)
    await t(p, 'ficha').locator('img').first().tap()
    await p.locator('dialog[open]').waitFor()
    await p.goBack()
    await p.locator('dialog[open]').waitFor({ state: 'detached' })
    certo(p.url().endsWith(d1.id), 'voltar fecha a imagem e continua na pergunta')
    await rodar(['atualizar', d1.id, '-'], JSON.stringify({ se_sim: 'Cobro R$ 900 do cliente.' }))
    await t(p, 'mudou').waitFor()
    await rodar(['atualizar', d1.id, '-'], JSON.stringify({ contexto: 'Uma bobagem.' }))
    await ate(async () => (await t(p, 'mudou').innerText().catch(() => '')).includes('bobagem'), 'mostrar a segunda mudança')
    await p.evaluate(() => Object.keys(localStorage).filter((x) => x !== 'guardado:selo').forEach((x) => localStorage.removeItem(x)))
    await p.reload()
    await t(p, 'mudou').waitFor()
    const m = await t(p, 'mudou').innerText()
    certo(m.includes('Sigo com a opção 41.') && m.includes('R$ 900') && (await t(p, 'perigo').count()) > 0, 'mudou durante a leitura: mostra o antes, o depois e o perigo, mesmo recarregando')
    certo((await t(p, 'sim').count()) === 0, 'só dá para responder depois de dizer que viu a mudança')
    await p.goto(base + '/p/' + d2.id)
    await pronta(p)
    const alvo = await t(p, 'sim').boundingBox()
    for (const ms of [0, 250, 200]) { await espera(ms); await p.touchscreen.tap(alvo.x + alvo.width / 2, alvo.y + alvo.height / 2) }
    await espera(7500)
    const duplo = await buscar(d1.id, d2.id)
    certo(duplo.length === 1 && duplo[0].pergunta === d2.id, 'tocar três vezes em Sim responde só a que ele leu')
    // opção perigosa numa escolha
    const [e] = await perguntar([base10(43, { tipo: 'escolha', se_sim: undefined, se_nao: undefined, recomenda: undefined, opcoes: ['Guardar', { nome: 'Limpar tudo', explica: 'Apago os 24 arquivos.' }, 'Outra'] })])
    await p.goto(base + '/p/' + e.id)
    await pronta(p)
    await t(p, 'opcao').filter({ hasText: 'Limpar tudo' }).first().tap()
    if (await t(p, 'enviar-escolha').count()) await t(p, 'enviar-escolha').tap()
    await t(p, 'confirmar').waitFor()
    certo((await buscar(e.id)).length === 0, 'escolher a opção que apaga pede confirmação')
    await t(p, 'cancelar-confirmar').tap()
    await t(p, 'escrever').waitFor()
    certo(true, 'e dá para voltar atrás')
  }

  // ---- mudar, desfazer, jogar fora, restaurar, frentes e conexão ----
  if (faz('historico')) {
    const pc = await nav.newContext({ viewport: { width: 1366, height: 650 }, storageState: await cel.storageState(), locale: 'pt-BR' })
    const h = await pc.newPage()
    olhar(h)
    const [h1, h2, h3] = await perguntar([51, 52, 53].map((i) => base10(i, { frente: 'Loja de Velas', assunto: 'h' + i })))
    for (const [q, como] of [[h1, 'sim'], [h2, 'nao'], [h3, 'dispensar']]) {
      await h.goto(base + '/p/' + q.id)
      await pronta(h)
      await t(h, como).click()
      await ate(async () => (await t(h, 'ficha').getAttribute('data-id').catch(() => '')) !== q.id, 'sair da pergunta respondida')
    }
    const linhaH = (n) => h.locator('article').filter({ hasText: 'número ' + n })
    const filtro = (n) => h.locator('.segmentos button').filter({ hasText: n })
    await h.goto(base + '/historico')
    await linhaH(53).waitFor()
    const bate = async (n, tem, nao) => { // o número do botão é o de linhas que ele mostra
      await filtro(n).click()
      await linhaH(nao).waitFor({ state: 'detached' })
      await linhaH(tem).waitFor()
      return Number(/\d+/.exec(await filtro(n).innerText())?.[0]) === await h.locator('article').count()
    }
    certo(await bate('Aceitas', 51, 52) && await bate('Dispensadas', 53, 51) && await bate('Recusadas', 52, 53), 'filtros separam aceitas, recusadas e dispensadas, com a conta certa')
    // mudar de ideia
    await linhaH(52).locator('button.linha').click()
    await h.getByRole('link', { name: 'Mudar resposta' }).click()
    await pronta(h)
    await t(h, 'escrever').fill('pensei melhor')
    await t(h, 'sim').click()
    await espera(6500)
    await h.goto(base + '/historico')
    await linhaH(52).filter({ hasText: 'Aceita' }).waitFor()
    // jogar fora e trazer de volta
    await linhaH(51).locator('button.linha').click()
    await h.getByRole('button', { name: 'Mover para a lixeira' }).click()
    await linhaH(51).waitFor({ state: 'detached' })
    certo(!(await buscar(h1.id)).length, 'o que está na lixeira não vai para o agente')
    await filtro('Lixeira').click()
    await linhaH(51).locator('button.linha').click()
    await h.getByRole('button', { name: 'Restaurar' }).click()
    await linhaH(51).waitFor({ state: 'detached' })
    await filtro('Todas').click()
    await linhaH(51).waitFor()
    certo(true, 'jogou fora e restaurou')
    // desfazer
    await linhaH(51).locator('button.linha').click()
    await h.locator('.detalhe [data-teste="desfazer"]').click()
    await ate(async () => (await rodar(['respostas', h1.id])).linhas()[0].respostas.length === 0, 'desfazer pelo histórico')
    await h.goto(base)
    await linha(h, 'número 51').waitFor()
    certo(true, 'desfazer pelo histórico devolve a pergunta para a fila')
    const r = await buscar(h2.id)
    certo(r.length === 1 && r[0].decisao === 'sim' && r[0].palavras === 'pensei melhor', 'o agente recebe só a resposta nova', JSON.stringify(r))
    // frentes
    await h.goto(base + '/frentes')
    await h.getByRole('button', { name: 'Editar Loja de Velas' }).click()
    await h.getByLabel('Nome').fill('Loja Nova')
    await h.getByRole('button', { name: 'Salvar alterações' }).click()
    await h.getByRole('button', { name: 'Editar Loja Nova' }).waitFor()
    const [q] = await perguntar([base10(54, { frente: 'Loja de Velas', assunto: 'h54' })])
    await h.goto(base + '/p/' + q.id)
    await pronta(h)
    certo((await t(h, 'ficha').innerText()).includes('Loja Nova'), 'renomeou a frente, e o agente que usa o nome antigo cai nela')
    await rodar(['retirar', q.id, 'teste'])
    await rodar(['retirar', h1.id, 'teste'])
    await h.goto(base + '/frentes')
    await h.getByRole('button', { name: 'Editar Loja Nova' }).click()
    await h.getByRole('button', { name: /Arquivar\s+frente/ }).click()
    await h.getByRole('button', { name: 'Editar Loja Nova' }).waitFor({ state: 'detached' })
    await filtro('Arquivadas').click()
    await h.getByRole('button', { name: 'Editar Loja Nova' }).click()
    await h.getByRole('button', { name: /Restaurar\s+frente/ }).click()
    await filtro('Ativas').click()
    await h.getByRole('button', { name: 'Editar Loja Nova' }).waitFor()
    certo(true, 'arquivou e restaurou a frente')
    // o comando que a tela mostra funciona de verdade ("outro", para não mexer no Claude Code de ninguém)
    await h.goto(base + '/conexoes')
    await h.getByRole('button', { name: 'Outro' }).click()
    await h.getByLabel('Nome da conexão').fill('Robô')
    await h.getByRole('button', { name: 'Gerar comando' }).click()
    const comando = await h.locator('code').innerText()
    const saiu = await new Promise((ok) => {
      const c = process.platform === 'win32' ? spawn('powershell', ['-NoProfile', '-Command', comando], { env }) : spawn('sh', ['-c', comando], { env })
      let tudo = ''
      c.stdout.on('data', (d) => (tudo += d)); c.stderr.on('data', (d) => (tudo += d))
      c.on('close', (codigo) => ok({ codigo, tudo }))
    })
    certo(saiu.codigo === 0, 'o comando copiado da tela conecta', comando + ' ' + saiu.tudo)
    await h.getByText('Robô · Conectado').waitFor({ timeout: 15000 })
    certo(true, 'a tela percebe sozinha que conectou')
  }

  // ---- só com o teclado ----
  if (faz('teclado')) {
    const pc = await nav.newContext({ viewport: { width: 1366, height: 650 }, storageState: await cel.storageState(), locale: 'pt-BR' })
    const k = await pc.newPage()
    olhar(k)
    const seis = await perguntar([31, 32, 33, 34, 35, 36].map((i) => base10(i, { frente: 'Teclado', ...(i === 33 && { sem_volta: 'enviar' }), ...(i === 36 && { tipo: 'escolha', ...opcoes('Azul', 'Verde', 'Coral') }) })))
    await k.goto(base)
    await linha(k, 'número 31').waitFor()
    await linha(k, 'número 31').click() // as partes de antes deixam perguntas na fila
    await naTela(k, 'número 31')
    const [urgente] = await perguntar([base10(39, { frente: 'Teclado', urgencia: 'agora' })])
    await linha(k, 'número 39').waitFor()
    await espera(400)
    certo((await t(k, 'titulo').innerText()).includes('número 31'), 'uma urgente que chega não toma o lugar da que ele lê')
    await rodar(['retirar', urgente.id, 'era só teste'])
    await t(k, 'linha').filter({ hasText: 'número 39' }).waitFor({ state: 'detached' })
    await k.keyboard.press('j'); await naTela(k, 'número 32')
    await k.keyboard.press('k'); await naTela(k, 'número 31')
    await k.keyboard.press('s'); await naTela(k, 'número 32')
    await k.keyboard.press('n'); await naTela(k, 'número 33')
    await k.keyboard.press('s'); await t(k, 'confirmar').waitFor()
    await k.keyboard.press('Enter'); await espera(100)
    certo(await t(k, 'confirmar').isVisible(), 'Enter rápido demais não confirma ação sem volta')
    await espera(500)
    await k.keyboard.press('Enter'); await naTela(k, 'número 34')
    await k.keyboard.press('t'); await k.keyboard.type('sn 12 é só texto'); await k.keyboard.press('Control+Enter'); await naTela(k, 'número 35')
    await k.keyboard.press('e'); await naTela(k, 'número 36')
    await k.keyboard.press('2')
    await k.keyboard.press('Control+Enter')
    await ate(async () => (await t(k, 'ficha').getAttribute('data-id').catch(() => '')) !== seis[5].id, 'enviar a escolha')
    await espera(10500)
    const r = await buscar(...seis.map((c) => c.id))
    certo(seis.map((c) => r.find((x) => x.pergunta === c.id)?.decisao).join() === 'sim,nao,sim,texto,explica,escolha' && String(r.find((x) => x.decisao === 'escolha').escolhidas) === 'Verde' && r.find((x) => x.decisao === 'texto').palavras === 'sn 12 é só texto', 'seis respostas só com o teclado', JSON.stringify(r.map((x) => [x.decisao, x.escolhidas])))
    await k.goto(base + '/ajustes')
    await k.getByRole('button', { name: /^Sair/ }).click()
    if (await t(k, 'confirmar').count()) await t(k, 'confirmar').click()
    await k.waitForURL(/entrar/)
    await p.waitForURL(/entrar/, { timeout: 12000 })
    certo(await p.evaluate(() => Object.keys(localStorage).filter((x) => x.startsWith('guardado:')).length === 0), 'sair fecha a tela e apaga o que estava guardado no celular')
  }
  certo(!erros.length, 'nenhum erro no navegador', erros.join(' | '))
  certo(!/level=ERROR/.test(quebrou), 'nenhum erro no servidor', quebrou)
  console.log(`\n${feitos} passos certos`)
} catch (e) {
  console.log('\n' + e.message, '\nerros do navegador:', erros.join(' | '), '\nservidor:', quebrou.slice(-600))
  for (const c of nav.contexts()) for (const [i, x] of c.pages().entries()) await x.screenshot({ path: join(pasta, `falha-${i}-${x.viewportSize().width}.png`) }).then(() => console.log(join(pasta, `falha-${i}-${x.viewportSize().width}.png`)))
  process.exitCode = 1
} finally {
  await nav.close()
  for (const f of filhos) f.kill()
  servidor.kill()
}
