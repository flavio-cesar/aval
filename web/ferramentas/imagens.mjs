// Desenha os ícones do app e as duas capas inventadas do exemplo.
import { writeFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright-core'
const raiz = (p) => fileURLToPath(new URL('../' + p, import.meta.url))
const ficha = 'M4 13a7 7 0 0 1 7-7h11.2a7 7 0 0 1 5.6 2.8l2.3 3.1a3 3 0 0 0 2.4 1.2H37a7 7 0 0 1 7 7V35a7 7 0 0 1-7 7H11a7 7 0 0 1-7-7Z'
const visto = 'm15 27.5 6.4 6.3L33.5 21'
const marca = (cor, traco) => `<path fill="${cor}" d="${ficha}"/><path fill="none" stroke="${traco}" stroke-width="5" stroke-linecap="round" stroke-linejoin="round" d="${visto}"/>`
const svg = (dentro, vb = '0 0 48 48') => `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${vb}">${dentro}</svg>`
await writeFile(raiz('public/icones/marca.svg'), svg(marca('#13212E', '#7FE0B2')))
const app = (folga) => svg(`<rect x="${-folga}" y="${-folga}" width="${48 + 2 * folga}" height="${48 + 2 * folga}" fill="#13212E"/>${marca('#7FE0B2', '#13212E')}`, `${-folga} ${-folga} ${48 + 2 * folga} ${48 + 2 * folga}`)
const nav = await chromium.launch({ channel: 'chrome', args: ['--disable-gpu'] })
const p = await nav.newPage()
const foto = async (html, l, a, saida, op = {}) => {
  await p.setViewportSize({ width: l, height: a })
  await p.setContent(`<style>*{margin:0;box-sizing:border-box}body{width:${l}px;height:${a}px;overflow:hidden}svg{display:block}</style>${html}`)
  await p.screenshot({ path: raiz(saida), ...op })
}
for (const [n, l, folga] of [['192', 192, 8], ['512', 512, 8], ['apple-180', 180, 9], ['recortavel-512', 512, 16]]) await foto(app(folga), l, l, `public/icones/${n}.png`)
await foto(svg(marca('#fff', '#000')), 96, 96, 'public/icones/selo-96.png', { omitBackground: true })
const capa = (fundo, tinta, cera, chama) => `<div style="height:1350px;background:${fundo};color:${tinta};font-family:Georgia,serif;position:relative">
<p style="position:absolute;left:84px;top:84px;font-size:150px;line-height:.98;letter-spacing:-5px">Luz de<br>dezembro</p><p style="position:absolute;left:92px;top:420px;font-size:40px">Catálogo de Natal, 12 velas</p>
<svg width="1080" height="1350" style="position:absolute;inset:0">${[[150, 830, 190, 520], [390, 690, 230, 660], [680, 900, 250, 450]].map(([x, y, w, h]) => `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="22" fill="${cera}"/><rect x="${x}" y="${y}" width="${w * 0.28}" height="${h}" rx="22" fill="#fff" opacity=".22"/><rect x="${x + w / 2 - 4}" y="${y - 46}" width="8" height="50" fill="${tinta}"/><path d="M${x + w / 2} ${y - 170}c46 58 52 84 52 104a52 52 0 0 1-104 0c0-20 6-46 52-104Z" fill="${chama}"/>`).join('')}</svg></div>`
await foto(capa('#F3E9DA', '#3A2417', '#C96F4A', '#F0A72B'), 1080, 1350, '../interno/exemplo/imagens/vela-clara.jpg', { type: 'jpeg', quality: 82 })
await foto(capa('#1F2A2B', '#EADFC9', '#8E4B34', '#F5BB4A'), 1080, 1350, '../interno/exemplo/imagens/vela-escura.jpg', { type: 'jpeg', quality: 82 })
await nav.close()
