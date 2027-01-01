<script setup lang="ts">
import { ref, computed } from 'vue'
const props = defineProps<{ texto: string; limite?: number }>()
const completo = ref(false)
const previa = computed(() => {
  const limite = props.limite ?? 235
  if (props.texto.length <= limite + 25) return props.texto
  const inicio = props.texto.slice(0, limite)
  const fim = inicio.lastIndexOf(' ')
  return (fim > limite * 0.7 ? inicio.slice(0, fim) : inicio).trimEnd() + '…'
})
</script>
<template>
  <div class="trecho">
    {{ completo ? texto : previa
    }}<button v-if="previa !== texto" class="link" :aria-expanded="completo" @click="completo = !completo">
      {{ completo ? 'Recolher' : 'Ler mais' }}
    </button>
  </div>
</template>
<style scoped>
.trecho {
  white-space: pre-line;
  overflow-wrap: anywhere;
}
.link {
  font-size: 15px;
}
</style>
