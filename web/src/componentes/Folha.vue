<script setup lang="ts">
import { PhX } from '@phosphor-icons/vue'
import { onBeforeUnmount, onMounted, useId, useTemplateRef } from 'vue'
import { CURVA } from '@/base/mola'
import { fecharNoVoltar } from '@/base/voltar'
// Sobe de baixo no celular e abre no meio no computador. O <dialog> prende o
// foco, fecha no Esc e devolve o foco para onde estava.
defineProps<{ titulo: string }>()
const emit = defineEmits<{ fechar: [] }>()
const d = useTemplateRef<HTMLDialogElement>('d')
// Ações que mudam de tela só começam depois de consumir a entrada da folha.
let aoSair: (() => void) | undefined
function concluir(acao: () => void) {
  if (aoSair) return
  aoSair = acao
  history.back()
}
defineExpose({ concluir })
fecharNoVoltar(() => {
  emit('fechar')
  aoSair?.()
})
const id = useId()
onMounted(() => {
  d.value!.showModal()
  d.value!.focus()
  document.body.classList.add('preso')
  const largo = matchMedia('(min-width: 700px)').matches
  d.value!.animate([{ transform: largo ? 'translateY(24px)' : 'translateY(100%)', opacity: largo ? 0 : 1 }, { transform: 'none', opacity: 1 }], CURVA.rapida)
})
onBeforeUnmount(() => document.body.classList.remove('preso'))
</script>
<template>
  <Teleport to="body">
    <dialog ref="d" class="folha" tabindex="-1" :aria-labelledby="id" @cancel.prevent="emit('fechar')" @click.self="emit('fechar')">
      <div class="dentro">
        <header>
          <h2 :id="id">{{ titulo }}</h2>
          <button type="button" class="x" aria-label="Fechar" @click="emit('fechar')"><PhX :size="22" weight="bold" /></button>
        </header>
        <slot />
      </div>
    </dialog>
  </Teleport>
</template>
<style scoped>
.folha {
  position: fixed;
  inset: auto 0 0;
  width: 100%;
  max-width: none;
  max-height: calc(100dvh - 24px);
  margin: 0;
  padding: 0;
  border: 0;
  border-radius: 24px 24px 0 0;
  background: var(--papel);
  color: var(--tinta);
  overflow-y: auto;
}
.folha:focus {
  outline: 0;
}
.folha::backdrop {
  background: rgb(19 33 46 / 55%);
}
.dentro {
  display: grid;
  gap: 16px;
  padding: 18px 18px calc(20px + env(safe-area-inset-bottom));
}
header {
  display: flex;
  align-items: center;
  gap: 12px;
}
h2 {
  flex: 1;
  font-size: 1.375rem;
}
.x {
  display: grid;
  place-items: center;
  width: 48px;
  height: 48px;
  margin: -4px -8px -4px 0;
  border-radius: 14px;
  background: var(--suave);
}
@media (min-width: 700px) {
  .folha {
    inset: 0;
    width: min(520px, 100vw - 48px);
    height: fit-content;
    margin: auto;
    border-radius: 24px;
  }
  .dentro {
    padding: 24px;
  }
}
</style>
