<script setup lang="ts">
import { PhArrowsClockwise } from '@phosphor-icons/vue'
import { computed } from 'vue'
import type { Conteudo } from '@/base/tipos'
import { NOME_SEM_VOLTA, NOME_TIPO } from '@/base/formato'
import Imagem from './Imagem.vue'
const props = defineProps<{ antes: Conteudo; agora: Conteudo; motivo: string }>()
const campos: [string, (c: Conteudo) => string | undefined][] = [
  ['Pergunta', (c) => c.titulo],
  ['Decisão', (c) => c.decisao],
  ['Contexto', (c) => c.contexto],
  ['Sugestão', (c) => c.recomendacao],
  ['Resposta sugerida', (c) => c.recomenda && NOME_TIPO[c.recomenda]],
  ['Se sim', (c) => c.se_sim],
  ['Se não', (c) => c.se_nao],
  ['Risco', (c) => c.sem_volta && NOME_SEM_VOLTA[c.sem_volta].verbo],
  [
    'Tipo',
    (c) => ({ sim_nao: 'Sim ou não', escolha: 'Uma opção', varias: 'Várias opções', aberta: 'Aberta' })[c.tipo ?? 'sim_nao'],
  ],
  [
    'Opções',
    (c) =>
      c.opcoes
        ?.map((o) =>
          [o.nome, o.explica, o.recomendada ? 'Recomendada' : '', o.sem_volta && NOME_SEM_VOLTA[o.sem_volta].verbo]
            .filter(Boolean)
            .join(' · '),
        )
        .join('\n'),
  ],
  ['Links', (c) => c.links?.map((l) => l.nome + ' ' + l.url).join('\n')],
  ['Texto', (c) => c.texto],
]
const dif = computed(() =>
  campos.map(([nome, f]) => ({ nome, antes: f(props.antes), agora: f(props.agora) })).filter((d) => d.antes !== d.agora),
)
const fotos = (c: Conteudo) => [...(c.imagens ?? []), ...(c.opcoes ?? []).map((o) => o.imagem ?? '')]
</script>
<template>
  <section class="mudou" data-teste="mudou">
    <p class="em-linha"><PhArrowsClockwise :size="21" weight="bold" /><b>A pergunta mudou</b></p>
    <p v-if="motivo">{{ motivo }}</p>
    <div class="duas">
      <div v-for="k in ['antes', 'agora'] as const" :key="k">
        <b class="rotulo">{{ k === 'antes' ? 'Antes' : 'Agora' }}</b>
        <p v-for="d in dif" :key="d.nome">
          <strong>{{ d.nome }}</strong
          >{{ d[k] || (d.nome === 'Risco' ? 'Nenhum' : 'Não tinha') }}
        </p>
        <template v-if="fotos(antes).join() !== fotos(agora).join()"
          ><template v-for="(id, i) in fotos(k === 'antes' ? antes : agora)" :key="i"
            ><Imagem v-if="id" :id="id" :alt="'Imagem ' + (i + 1)" /></template
        ></template>
      </div>
    </div>
  </section>
</template>
<style scoped>
.mudou {
  background: var(--alerta-claro);
  padding: 16px;
  border-radius: 14px;
  font-size: 15px;
}
.em-linha {
  color: #834606;
}
.duas {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 14px;
  margin-top: 12px;
}
.duas > div {
  background: #ffffffb8;
  padding: 12px;
  border-radius: 9px;
}
.duas p {
  margin-top: 7px;
  white-space: pre-line;
}
strong {
  display: block;
  font-size: 14px;
}
img {
  max-width: 100%;
  max-height: 140px;
}
@media (max-width: 580px) {
  .duas {
    grid-template-columns: 1fr;
  }
}
</style>
