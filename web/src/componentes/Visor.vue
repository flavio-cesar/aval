<script setup lang="ts">
import { PhCaretLeft, PhCaretRight, PhX } from '@phosphor-icons/vue'
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef } from 'vue'
import { fecharNoVoltar } from '@/base/voltar'
import Imagem from './Imagem.vue'
const p = defineProps<{ ids: string[]; comecar: number }>()
const emit = defineEmits<{ fechar: [] }>()
const d = useTemplateRef<HTMLDialogElement>('d')
fecharNoVoltar(() => emit('fechar'))
const i = ref(p.comecar)
const grande = ref(false)
const id = computed(() => p.ids[i.value])
const ir = (n: number) => {
  i.value = (i.value + n + p.ids.length) % p.ids.length
  grande.value = false
}
const tecla = (e: KeyboardEvent) => {
  if (e.key === 'ArrowRight') ir(1)
  if (e.key === 'ArrowLeft') ir(-1)
}
onMounted(() => (d.value!.showModal(), document.body.classList.add('preso')))
onBeforeUnmount(() => document.body.classList.remove('preso'))
</script>
<template>
  <Teleport to="body">
    <dialog ref="d" class="visor" aria-label="Imagem ampliada" @cancel.prevent="emit('fechar')" @keydown="tecla">
      <div class="tela" :class="{ grande }" @click.self="emit('fechar')">
        <Imagem :id="id!" :alt="`Imagem ${i + 1} de ${ids.length}`" @click="grande = !grande" />
      </div>
      <div class="barra">
        <template v-if="ids.length > 1">
          <button type="button" aria-label="Imagem anterior" @click="ir(-1)"><PhCaretLeft :size="24" weight="bold" /></button>
          <span>{{ i + 1 }} de {{ ids.length }}</span>
          <button type="button" aria-label="Próxima imagem" @click="ir(1)"><PhCaretRight :size="24" weight="bold" /></button>
        </template>
        <button type="button" aria-label="Fechar imagem" autofocus @click="emit('fechar')"><PhX :size="24" weight="bold" /></button>
      </div>
    </dialog>
  </Teleport>
</template>
<style scoped>
.visor {
  width: 100vw;
  height: 100dvh;
  max-width: none;
  max-height: none;
  margin: 0;
  padding: 0;
  border: 0;
  background: #0d1620;
  color: #fff;
}
.tela {
  display: grid;
  place-items: center;
  width: 100%;
  height: 100%;
  overflow: auto;
  padding: 12px 12px 92px;
}
.tela > img {
  max-width: 100%;
  max-height: calc(100dvh - 116px);
  border-radius: 6px;
  cursor: zoom-in;
}
.grande {
  display: block;
}
.tela.grande > img {
  max-width: none;
  max-height: none;
  cursor: zoom-out;
}
.barra {
  position: fixed;
  inset: auto 0 calc(16px + env(safe-area-inset-bottom));
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 12px;
  font-weight: 650;
}
.barra button {
  display: grid;
  place-items: center;
  width: 56px;
  height: 56px;
  border-radius: 16px;
  background: #fff;
  color: var(--tinta);
}
</style>
