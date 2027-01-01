<script setup lang="ts">
import { PhImageBroken } from '@phosphor-icons/vue'
import { onBeforeUnmount, ref, watch } from 'vue'
import { pedirImagem } from '@/base/api'
const p = defineProps<{ id: string; alt: string; largura?: number; altura?: number }>()
const url = ref('')
const falhou = ref(false)
let vez = 0
const soltar = () => (url.value && URL.revokeObjectURL(url.value), (url.value = ''))
watch(
  () => p.id,
  async (id) => {
    const minha = ++vez
    soltar()
    falhou.value = false
    try {
      const u = await pedirImagem(id)
      if (minha === vez) url.value = u
      else URL.revokeObjectURL(u)
    } catch {
      if (minha === vez) falhou.value = true
    }
  },
  { immediate: true },
)
onBeforeUnmount(() => (vez++, soltar()))
</script>
<template>
  <span v-if="falhou" class="falhou"><PhImageBroken :size="32" aria-hidden="true" />A imagem não abriu</span>
  <img v-else-if="url" :src="url" :alt="alt" :width="largura" :height="altura" />
  <span v-else class="espera" :style="{ aspectRatio: largura && altura ? `${largura}/${altura}` : '4/3' }" />
</template>
<style scoped>
.falhou,
.espera {
  display: grid;
  place-content: center;
  justify-items: center;
  gap: 6px;
  width: 100%;
  max-height: 440px;
  min-height: 120px;
  color: var(--tinta-2);
}
</style>
