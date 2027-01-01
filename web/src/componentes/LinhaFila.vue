<script setup lang="ts">
import { PhStack, PhWarning, PhPencilSimple } from '@phosphor-icons/vue'
import { computed } from 'vue'
import { agora, devolvidas, frenteDe, rascunhos, recusadas } from '@/base/estado'
import { ha, quando } from '@/base/formato'
import type { Pergunta } from '@/base/tipos'
import IconeFrente from './IconeFrente.vue'
const props = defineProps<{ p: Pergunta; atual: boolean }>()
const f = computed(() => frenteDe(props.p.frente))
</script>
<template>
  <button data-teste="linha" :data-id="p.id" class="linha" :class="['f' + f.cor, { atual }]" :aria-current="atual">
    <span class="selo"><IconeFrente :nome="f.icone" /></span>
    <span class="miolo">
      <span class="nome"
        >{{ f.nome }}
        <PhStack v-if="p.grupo" :size="16" weight="bold" aria-label="Mesmo assunto" />
        <PhWarning
          v-if="p.conteudo.sem_volta || p.conteudo.opcoes?.some((o) => o.sem_volta)"
          :size="16"
          class="risco"
          weight="fill"
          aria-label="Sem volta"
        />
        <PhPencilSimple v-if="rascunhos[p.id] || devolvidas[p.id]?.texto" :size="16" aria-label="Rascunho" />
        <time :title="quando(p.mudouEm, agora)">{{ ha(p.mudouEm, agora) }}</time>
      </span>
      <strong>{{ p.conteudo.titulo }}</strong>
      <small v-if="recusadas[p.id]">Resposta pendente de revisão</small>
      <small v-else-if="p.lida || p.antes">Pergunta alterada</small>
      <small v-else-if="p.voltaEm">Volta {{ quando(p.voltaEm, agora) }}</small>
    </span>
  </button>
</template>
<style scoped>
.linha {
  width: 100%;
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 12px;
  padding: 14px;
  border-radius: 14px;
  position: relative;
  text-align: left;
  line-height: 1.3;
  border: 1px solid transparent;
}
.miolo {
  display: grid;
  gap: 4px;
  min-width: 0;
}
.nome {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--cor);
  font-size: 14px;
  font-weight: 650;
}
time {
  margin-left: auto;
  color: var(--tinta-2);
  font-size: 13px;
  font-weight: 490;
}
strong {
  font-size: 16px;
  font-weight: 630;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  overflow: hidden;
}
small,
.risco {
  color: var(--ocre);
}
.linha:hover {
  background: #ffffffb3;
}
.atual,
.atual:hover {
  background: white;
  border-color: #accfc2;
  box-shadow:
    inset 4px 0 var(--sim),
    0 2px 6px #163e3010;
}
@media (max-width: 999.98px) {
  .linha {
    padding: 13px 0;
    gap: 10px;
  }
  .nome {
    font-size: 14px;
  }
  strong {
    font-size: 16px;
  }
}
</style>
