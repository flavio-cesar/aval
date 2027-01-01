<script setup lang="ts">
import {
  PhArchive,
  PhCaretDown,
  PhCaretRight,
  PhCheck,
  PhX,
  PhChatText,
  PhListChecks,
  PhQuestion,
  PhProhibit,
  PhTrash,
  PhMagnifyingGlass,
  PhPencilSimple,
  PhArrowCounterClockwise,
} from '@phosphor-icons/vue'
import { computed, ref, watch, onBeforeUnmount } from 'vue'
import { largo } from '@/base/largura'
import { pedir } from '@/base/api'
import { agora, frentes, frenteDe, painel, desfazer, lixeira, avisar } from '@/base/estado'
import type { Detalhe, Historico, Pergunta, Resposta } from '@/base/tipos'
import { quando, NOME_TIPO } from '@/base/formato'
import IconeFrente from '@/componentes/IconeFrente.vue'
const filtros = {
  todas: 'Todas',
  sim: 'Aceitas',
  nao: 'Recusadas',
  escolha: 'Escolhidas',
  texto: 'Escritas',
  explica: 'Explicações',
  dispensa: 'Dispensadas',
  lixeira: 'Lixeira',
}
const categorias = {
  sim: 'Aceita',
  nao: 'Recusada',
  escolha: 'Escolhida',
  texto: 'Escrita',
  explica: 'Explicação',
  dispensa: 'Dispensada',
}
const icones = {
  sim: PhCheck,
  nao: PhX,
  texto: PhChatText,
  escolha: PhListChecks,
  explica: PhQuestion,
  dispensa: PhProhibit,
}
const status = {
  valendo: 'Em vigor',
  desfeita: 'Desfeita',
  vencida: 'Pergunta alterada',
  corrigida: 'Corrigida',
  encerrada: 'Encerrada',
}
const busca = ref(''),
  frente = ref(0),
  tipo = ref<keyof typeof filtros>('todas')
const dados = ref<Historico>({ itens: [], contas: {}, mais: false })
const detalhe = ref<Detalhe>()
const aberto = ref('')
const erro = ref('')
const carregando = ref(true)
const ocupado = ref(false)
const resumo = (r: Resposta) => [r.escolhidas?.join(', '), r.texto].filter(Boolean).join(' · ')
const entrega = (r: Resposta) =>
  r.entregueEm ? 'Lida ' + quando(r.entregueEm, agora.value) : r.liberadaEm ? 'Liberada' : 'Pronta para entregar'
let vez = 0,
  tempo = 0
async function buscar(mais = false) {
  const rodada = ++vez
  carregando.value = true
  erro.value = ''
  const params = new URLSearchParams({ busca: busca.value, frente: String(frente.value) })
  if (tipo.value === 'lixeira') params.set('lixeira', '1')
  else if (tipo.value !== 'todas') params.set('tipo', tipo.value)
  if (mais) params.set('antes', String(dados.value.itens.at(-1)?.resposta?.criadaEm))
  try {
    const r = await pedir<Historico>('GET', '/decisoes?' + params)
    if (rodada !== vez) return
    dados.value = { ...r, itens: [...(mais ? dados.value.itens : []), ...(r.itens ?? [])] }
  } catch (e) {
    if (rodada === vez) erro.value = e instanceof Error ? e.message : 'Falha ao buscar.'
  } finally {
    if (rodada === vez) carregando.value = false
  }
}
watch([busca, frente, tipo], () => {
  aberto.value = ''
  vez++
  clearTimeout(tempo)
  tempo = window.setTimeout(() => void buscar(), 160)
})
watch(painel, () => {
  if (!aberto.value && !dados.value.mais && dados.value.itens.length < 40) void buscar()
})
onBeforeUnmount(() => clearTimeout(tempo))
void buscar()
async function abrir(p: Pergunta) {
  if (aberto.value === p.id) {
    aberto.value = ''
    return
  }
  aberto.value = p.id
  detalhe.value = undefined
  try {
    const d = await pedir<Detalhe>('GET', '/perguntas/' + p.id)
    if (aberto.value === p.id) detalhe.value = d
  } catch {
    aberto.value = ''
    avisar('Não foi possível abrir. Tente de novo.', 'erro')
  }
}
async function mover(id: string, por: boolean) {
  ocupado.value = true
  if (await lixeira(id, por)) {
    aberto.value = ''
    await buscar()
    avisar(por ? 'Movida para a lixeira' : 'Decisão restaurada', 'certo', {
      nome: 'Desfazer',
      fazer: () => void lixeira(id, !por).then(() => buscar()),
    })
  }
  ocupado.value = false
}
const dias = computed(() => {
  const grupos = new Map<string, Pergunta[]>()
  for (const p of dados.value.itens) {
    if (!p.resposta) continue
    const data = quando(p.resposta.criadaEm, agora.value).split(',')[0]!
    grupos.set(data, [...(grupos.get(data) ?? []), p])
  }
  return [...grupos]
})
</script>
<template>
  <main class="pagina entra">
    <header>
      <h1>Histórico</h1>
      <div class="pesquisa">
        <label class="busca"
          ><PhMagnifyingGlass :size="20" /><input
            v-model="busca"
            type="search"
            aria-label="Buscar decisões"
            placeholder="Buscar"
            maxlength="100"
        /></label>
        <label class="filtro"
          ><span>{{ frentes.get(frente)?.nome || 'Todas as frentes' }}</span
          ><PhCaretDown /><select v-model="frente" aria-label="Frente">
            <option :value="0">Todas as frentes</option>
            <option v-for="f in frentes.values()" :key="f.id" :value="f.id">{{ f.nome }}</option>
          </select></label
        >
        <label v-if="!largo" class="filtro">
          <span>{{ filtros[tipo] }} · {{ dados.contas[tipo] ?? 0 }}</span>
          <PhCaretDown />
          <select v-model="tipo" aria-label="Tipo de resposta">
            <option v-for="(n, k) in filtros" :key="k" :value="k">{{ n }} ({{ dados.contas[k] ?? 0 }})</option>
          </select>
        </label>
      </div>
    </header>
    <div v-if="largo" class="segmentos">
      <button v-for="(n, k) in filtros" :key="k" :aria-pressed="tipo === k" @click="tipo = k">
        <PhTrash v-if="k === 'lixeira'" :size="17" />{{ n }}<small>{{ dados.contas[k] ?? 0 }}</small>
      </button>
    </div>
    <div v-if="erro" class="aviso">{{ erro }}<button class="link" @click="buscar()">Tentar de novo</button></div>
    <div v-else-if="carregando && !dias.length" class="osso" />
    <div v-else-if="!dias.length" class="vazio bloco"><PhArchive :size="38" />Nenhuma decisão encontrada.</div>
    <section v-for="[dia, itens] in dias" :key="dia">
      <h2>{{ dia }}</h2>
      <div class="bloco">
        <article v-for="p in itens" :key="p.id">
          <button class="linha" :aria-expanded="aberto === p.id" @click="abrir(p)">
            <span class="selo" :class="'f' + frenteDe(p.frente).cor"><IconeFrente :nome="frenteDe(p.frente).icone" /></span>
            <span class="assunto"
              ><small>{{ frenteDe(p.frente).nome }} · {{ p.agente }}</small
              ><b>{{ p.conteudo.titulo }}</b></span
            >
            <span class="resposta" :class="p.resposta!.tipo"
              ><component :is="icones[p.resposta!.tipo]" :size="18" weight="bold" />{{ categorias[p.resposta!.tipo] }}</span
            >
            <span v-if="largo || resumo(p.resposta!)" class="resumo">{{ resumo(p.resposta!) || entrega(p.resposta!) }}</span>
            <time>{{ quando(p.resposta!.criadaEm, agora).split(', ')[1] }}</time>
            <PhCaretRight :size="18" class="seta" />
          </button>
          <div v-if="aberto === p.id" class="detalhe pilha entra">
            <div v-if="!detalhe" class="osso" />
            <template v-else>
              <div class="botoes">
                <button v-if="p.lixeiraEm" class="botao" :disabled="ocupado" @click="mover(p.id, false)">
                  <PhArrowCounterClockwise />Restaurar
                </button>
                <template v-else>
                  <RouterLink v-if="p.estado !== 'retirada'" :to="'/p/' + p.id + '?historico=1'" class="botao"
                    ><PhPencilSimple />Mudar resposta</RouterLink
                  >
                  <button
                    v-if="!p.resposta?.entregueEm"
                    class="botao claro"
                    data-teste="desfazer"
                    @click="desfazer(p.resposta!.id, p.id)"
                  >
                    <PhArrowCounterClockwise />Desfazer
                  </button>
                  <button v-if="p.estado !== 'explicando'" class="link erro" :disabled="ocupado" @click="mover(p.id, true)">
                    <PhTrash />Mover para a lixeira
                  </button>
                </template>
              </div>
              <p v-if="p.conteudo.contexto">{{ p.conteudo.contexto }}</p>
              <h3>Registro de alterações</h3>
              <div v-for="{ conteudo: c, resposta: r } in detalhe.trilha" :key="r.id" class="passo">
                <small
                  >{{ quando(r.criadaEm, agora) }} · {{ status[r.estado] }}
                  <template v-if="r.estado === 'valendo' && !p.lixeiraEm">· {{ entrega(r) }}</template></small
                >
                <p>{{ c.titulo }}</p>
                <b>{{ NOME_TIPO[r.tipo] }} {{ resumo(r) }}</b>
                <p v-if="r.textoFinal">{{ r.textoFinal }}</p>
                <details>
                  <summary>Ver pergunta da época</summary>
                  <p
                    v-for="t in [
                      c.contexto,
                      c.decisao,
                      c.recomendacao,
                      c.se_sim && 'Se sim · ' + c.se_sim,
                      c.se_nao && 'Se não · ' + c.se_nao,
                      c.texto,
                    ].filter(Boolean)"
                    :key="t"
                  >
                    {{ t }}
                  </p>
                  <p v-for="o in c.opcoes" :key="o.nome">{{ o.nome }} · {{ o.explica }}</p>
                </details>
              </div>
            </template>
          </div>
        </article>
      </div>
    </section>
    <button v-if="dados.mais" class="botao claro" :disabled="carregando" @click="buscar(true)">Ver mais antigas</button>
  </main>
</template>
<style scoped>
.pesquisa,
.botoes {
  display: flex;
  gap: 10px;
}
.filtro {
  max-width: 240px;
}
.busca {
  width: 320px;
}
h2 {
  margin: 0 0 12px;
  font-size: 18px;
}
h2::first-letter {
  text-transform: uppercase;
}
.segmentos button {
  font-size: 15px;
  padding-inline: 12px;
}
.segmentos button:last-child {
  margin-left: auto;
}
article + article {
  border-top: 1px solid var(--linha);
}
.linha {
  width: 100%;
  display: grid;
  align-items: center;
  grid-template-columns: auto minmax(0, 1.55fr) 130px minmax(0, 1fr) 54px 20px;
  gap: 14px;
  padding: 17px 22px;
}
.linha:hover,
.linha[aria-expanded='true'] {
  background: #f6faf8;
  border-radius: 14px;
}
small {
  display: block;
  color: var(--tinta-2);
  font-size: 14px;
}
.assunto b {
  font-size: 17px;
}
.resposta {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--tinta-2);
  font-size: 15px;
  font-weight: 650;
}
.sim {
  color: var(--sim);
}
.nao {
  color: var(--perigo);
}
.escolha {
  color: var(--f5);
}
.texto {
  color: var(--f0);
}
time,
.resumo {
  color: var(--tinta-2);
  font-size: 15px;
}
time {
  text-align: right;
}
.resumo {
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}
[aria-expanded='true'] .seta {
  transform: rotate(90deg);
}
.detalhe {
  padding: 20px 30px 25px 75px;
}
.passo {
  border-left: 3px solid #c7e2d7;
  padding-left: 14px;
  white-space: pre-line;
}
summary {
  min-height: 44px;
  padding: 10px 0;
  color: var(--sim);
  cursor: pointer;
}
.botoes {
  flex-wrap: wrap;
}
@media (max-width: 999.98px) {
  header {
    align-items: stretch !important;
    flex-direction: column;
  }
  .pesquisa {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: 7px;
  }
  .busca {
    width: 100%;
    grid-column: 1 / -1;
  }
  .filtro {
    max-width: none;
    padding-inline: 8px;
    font-size: 15px;
  }
  h2 {
    font-size: 16px;
    margin-bottom: 7px;
  }
  .linha {
    grid-template-columns: auto 1fr auto;
    gap: 8px 10px;
    padding: 13px;
    row-gap: 5px;
  }
  .selo {
    align-self: start;
  }
  .assunto {
    grid-column: 2/4;
  }
  .assunto b {
    font-size: 16px;
  }
  .resposta {
    grid-column: 2;
  }
  .resumo {
    grid-column: 2/4;
    font-size: 14px;
  }
  time {
    grid-area: 2/3;
    font-size: 14px;
  }
  .seta {
    display: none;
  }
  .detalhe {
    padding: 16px;
  }
}
@media (max-width: 365px) {
  .filtro {
    font-size: 14px;
  }
}
</style>
