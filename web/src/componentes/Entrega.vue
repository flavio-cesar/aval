<script setup lang="ts">
import { PhPaperPlaneTilt, PhLightning, PhPencilSimple } from '@phosphor-icons/vue'
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { largo } from '@/base/largura'
import { painel, entregar, avisar, frenteDe } from '@/base/estado'
import { plural, NOME_TIPO } from '@/base/formato'
import Folha from './Folha.vue'
defineProps<{ compacta?: boolean }>()
const ir = useRouter()
const aberto = ref(false)
const folha = ref<InstanceType<typeof Folha>>()
const ocupado = ref(false)
const prontas = computed(
  () =>
    painel.value?.perguntas.filter(
      (p) => p.resposta && !p.resposta.liberadaEm && !p.resposta.entregueEm && p.resposta.estado === 'valendo',
    ) ?? [],
)
async function enviar() {
  ocupado.value = true
  const ok = await entregar()
  ocupado.value = false
  aberto.value = false
  if (ok) avisar('Respostas liberadas')
}
function editar(id: string) {
  aberto.value = false
  setTimeout(() => void ir.push('/p/' + id), 100)
}
</script>
<template>
  <template v-if="painel">
    <button
      v-if="painel.acumular"
      :data-teste="aberto ? undefined : 'entregar'"
      class="botao entrega"
      :class="{ nenhuma: !painel.prontas, compacta }"
      :aria-label="compacta ? 'Entregar ' + painel.prontas : undefined"
      :disabled="!painel.prontas"
      @click="aberto = true"
    >
      <PhPaperPlaneTilt :size="19" weight="bold" /><template v-if="!compacta">Entregar </template><b>{{ painel.prontas }}</b>
    </button>
    <RouterLink v-else class="link" to="/ajustes" :aria-label="compacta ? 'Entrega direta' : undefined"><PhLightning weight="fill" :size="18" /><template v-if="!compacta">Entrega direta</template></RouterLink>
    <Folha v-if="aberto" ref="folha" :titulo="plural(painel.prontas, 'resposta pronta', 'respostas prontas')" @fechar="aberto = false">
      <p class="fraco">
        Entregue para liberar as respostas agora. Você também pode pedir que cada agente busque as dele no chat.
      </p>
      <div class="lista">
        <button v-for="p in prontas" :key="p.id" @click="editar(p.id)">
          <span
            ><small>{{ frenteDe(p.frente).nome }}</small
            >{{ p.conteudo.titulo
            }}<small v-if="p.resposta">{{
              [NOME_TIPO[p.resposta.tipo], p.resposta.escolhidas?.join(', '), p.resposta.texto].filter(Boolean).join(' · ')
            }}</small></span
          ><PhPencilSimple :size="20" />
        </button>
      </div>
      <button data-teste="entregar" class="botao" :disabled="ocupado || !painel.prontas" @click="largo ? enviar() : folha?.concluir(enviar)">
        <PhPaperPlaneTilt :size="20" />Entregar {{ painel.prontas }}
      </button>
    </Folha>
  </template>
</template>
<style scoped>
.entrega {
  font-size: 15px;
  padding: 0 14px;
  min-height: 44px;
}
@media (max-width: 999.98px) {
  .nenhuma {
    display: none;
  }
  .compacta {
    gap: 6px;
    padding: 0 10px;
    color: var(--sim);
    background: var(--sim-claro);
  }
  .compacta b {
    padding: 0;
    min-width: 0;
    background: none;
  }
}
b {
  border-radius: 6px;
  min-width: 22px;
  padding: 2px 5px;
  text-align: center;
  background: #ffffff30;
}
.lista {
  max-height: 46dvh;
  overflow: auto;
}
.lista button {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  border-top: 1px solid var(--linha);
  padding: 12px 3px;
  width: 100%;
  font-weight: 650;
}
small {
  display: block;
  font-weight: 510;
  color: var(--tinta-2);
}
</style>
