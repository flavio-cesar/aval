import { createApp } from 'vue'
import App from './App.vue'
import { guardarInstalador, registrarAjudante } from './base/ajudante'
import { molasNoCSS } from './base/mola'
import { adiantarTelas, rotas } from './rotas'
import './base/base.css'

molasNoCSS()
guardarInstalador()
registrarAjudante((url) => void rotas.push(url))
createApp(App).use(rotas).mount('#app')
adiantarTelas()
import './interface.css'
