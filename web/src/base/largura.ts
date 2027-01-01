import { ref } from 'vue'
const m = matchMedia('(min-width: 1000px)')
/** Cabe a fila e a pergunta lado a lado. */
export const largo = ref(m.matches)
m.addEventListener('change', (e) => (largo.value = e.matches))
