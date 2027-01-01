// Junta fotos lado a lado para olhar de uma vez: node folha.mjs saida.png largura a.png b.png
import { chromium } from 'playwright-core'
import { resolve } from 'node:path'
import { readFile } from 'node:fs/promises'
const [saida, larg, ...fotos] = process.argv.slice(2)
const nav = await chromium.launch({ channel: 'chrome', args: ['--disable-gpu'] })
const p = await nav.newPage({ viewport: { width: Math.min(2400, +larg * fotos.length + 16 * (fotos.length + 1)), height: 400 } })
const im = await Promise.all(fotos.map(async (f) => `<img style="width:${larg}px" src="data:image/png;base64,${(await readFile(resolve(f))).toString('base64')}">`))
await p.setContent(`<body style="margin:0;background:#888;display:flex;flex-wrap:wrap;gap:16px;padding:16px;align-items:flex-start">${im.join('')}`)
await p.screenshot({ path: resolve(saida), fullPage: true })
await nav.close()
