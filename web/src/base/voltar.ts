import { onBeforeUnmount, onMounted } from 'vue'

/** O voltar do celular fecha o que está por cima, em vez de sair da pergunta. */
export function fecharNoVoltar(fechar: () => void) {
  let nosso = false
  const voltou = () => {
    nosso = false
    fechar()
  }
  onMounted(() => {
    // O estado do roteador vai junto: para ele, a página é a mesma.
    history.pushState({ ...history.state, porCima: true }, '')
    nosso = true
    addEventListener('popstate', voltou)
  })
  onBeforeUnmount(() => {
    removeEventListener('popstate', voltou)
    if (nosso && history.state?.porCima) history.back()
  })
}
