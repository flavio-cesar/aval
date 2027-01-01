<script setup lang="ts">
import { PhCheckCircle, PhWarningCircle } from '@phosphor-icons/vue'
import { recados, tirarRecado } from '@/base/estado'
defineProps<{ emLinha?: boolean }>()
</script>
<template>
  <div class="recados" :class="{ solto: emLinha }" role="status" aria-live="polite">
    <TransitionGroup name="r">
      <div v-for="r in recados" :key="r.id" class="recado" data-teste="recado">
        <component
          :is="r.tipo === 'erro' ? PhWarningCircle : PhCheckCircle"
          :size="24"
          weight="fill"
          :class="r.tipo"
          aria-hidden="true"
        />
        <span
          ><b>{{ r.texto }}</b
          ><small v-if="r.sobre">{{ r.sobre }}</small></span
        >
        <button
          v-if="r.acao"
          type="button"
          :data-acao="r.acao.nome"
          :data-teste="r.acao.nome === 'Desfazer' ? 'desfazer' : undefined"
          @click="(r.acao.fazer(), tirarRecado(r.id))"
        >
          {{ r.acao.nome }}
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>
<style scoped>
.recados {
  position: fixed;
  z-index: 40;
  inset: calc(10px + env(safe-area-inset-top)) 12px auto;
  display: grid;
  justify-items: center;
  pointer-events: none;
}
.recado {
  display: flex;
  align-items: center;
  gap: 10px;
  max-width: min(520px, 100%);
  min-height: 56px;
  padding: 6px 6px 6px 14px;
  border-radius: 16px;
  background: var(--tinta);
  color: #fff;
  font-weight: 600;
  line-height: 1.25;
  box-shadow: 0 18px 40px -14px rgb(19 33 46 / 60%);
  pointer-events: auto;
}
b {
  font-weight: 700;
}
small {
  display: block;
  overflow: hidden;
  color: #cfdae3;
  font-size: 0.875rem;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.recado > span {
  flex: 1;
  min-width: 0;
  padding-block: 6px;
  padding-right: 10px;
}
.certo {
  color: #7fe0b2;
}
.erro {
  color: var(--alerta);
}
button {
  flex: none;
  min-height: 46px;
  padding: 0 16px;
  border-radius: 12px;
  background: #fff;
  color: var(--tinta);
  font-weight: 700;
}
.recado :focus-visible {
  outline-color: var(--alerta);
}
.r-enter-active {
  transition:
    transform var(--t-rapida) var(--mola-rapida),
    opacity 0.15s;
}
.r-leave-active {
  position: absolute;
  transition: opacity 0.12s;
}
.r-enter-from {
  transform: translateY(-24px);
  opacity: 0;
}
.r-leave-to {
  opacity: 0;
}
/* No celular com a pergunta aberta, o recado ganha linha própria: não cobre nada. */
@media (max-width: 999.98px) {
  .recados {
    grid-template-columns: minmax(0, 1fr);
  }
  .recados:not(.solto) {
    inset: auto 10px calc(72px + env(safe-area-inset-bottom));
  }
  .solto {
    position: static;
    padding: 0 10px;
  }
  .solto .recado {
    width: 100%;
    max-width: none;
    margin-top: 5px;
    min-height: 50px;
    padding: 3px 4px 3px 10px;
    font-size: 15px;
    box-shadow: none;
  }
  .certo + span b {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    overflow: hidden;
  }
}
/* No computador ele fica no pé da fila, longe da pergunta. */
@media (min-width: 1000px) {
  .recados {
    inset: auto auto 24px var(--margem);
    width: calc(var(--fila) - 30px);
    justify-items: stretch;
  }
  .r-enter-from {
    transform: translateY(24px);
  }
}
</style>
