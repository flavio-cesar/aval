import { createRouter, createWebHistory } from 'vue-router'
import Mesa from './telas/Mesa.vue'
import Porta from './telas/Porta.vue'
import { avisar } from './base/estado'

const depois = {
  frentes: () => import('./telas/Frentes.vue'),
  historico: () => import('./telas/Historico.vue'),
  conexoes: () => import('./telas/Conexoes.vue'),
  ajustes: () => import('./telas/Ajustes.vue'),
}
export const rotas = createRouter({
  history: createWebHistory(),
  scrollBehavior: (_, __, salvo) => salvo ?? { top: 0 },
  routes: [
    // A mesma tela nas duas: abrir uma pergunta não remonta a fila.
    { path: '/', name: 'mesa', component: Mesa, meta: { tela: 'mesa' } },
    { path: '/p/:id', name: 'pergunta', component: Mesa, meta: { tela: 'mesa' } },
    { path: '/frentes', name: 'frentes', component: depois.frentes },
    { path: '/historico', name: 'historico', component: depois.historico },
    { path: '/conexoes', name: 'conexoes', component: depois.conexoes },
    { path: '/ajustes', name: 'ajustes', component: depois.ajustes },
    { path: '/entrar', name: 'entrar', component: Porta, meta: { fora: true } },
    { path: '/comecar', name: 'comecar', component: Porta, meta: { fora: true } },
    { path: '/:resto(.*)*', redirect: '/' },
  ],
})

rotas.beforeEach((to) => {
  if (!to.meta.fora && !localStorage.getItem('guardado:selo')) {
    return { path: '/entrar', query: to.fullPath === '/' ? {} : { volta: to.fullPath } }
  }
})

// O painel foi atualizado com esta tela aberta: os arquivos trocaram de nome.
// Abre a tela pedida do zero, já na versão nova. Uma vez só, para não girar em
// falso quando o que falta é a conexão.
rotas.onError((e, to) => {
  if (!/import|fetch|preload|module/i.test(String(e))) return
  const ultima = Number(sessionStorage.getItem('recarregou') ?? 0)
  if (Date.now() - ultima < 20_000) return avisar('Essa tela abre quando a conexão com o painel voltar.', 'erro')
  sessionStorage.setItem('recarregou', String(Date.now()))
  location.assign(to.fullPath)
})

/** Traz as outras telas com calma, para abrirem mesmo se o painel sair do ar. */
export function adiantarTelas() {
  setTimeout(() => void Promise.allSettled(Object.values(depois).map((f) => f())), 2500)
}
