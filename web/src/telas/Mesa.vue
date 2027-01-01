<script setup lang="ts">
import {
  PhArrowLeft,
  PhCaretDown,
  PhCaretUp,
  PhCheckCircle,
  PhLightning,
  PhSlidersHorizontal,
  PhX,
  PhMagnifyingGlass,
} from '@phosphor-icons/vue'
import { computed, onBeforeUnmount, ref, watch, nextTick, shallowRef } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  acharPergunta,
  adiadas,
  aoDecidir,
  comAgente,
  esperando,
  frentes,
  frenteDe,
  painel,
  pendentes,
  cancelarPendente,
  semRede,
  carregou,
  ultima,
  carregar,
} from '@/base/estado'
import { pedir } from '@/base/api'
import { largo } from '@/base/largura'
import type { Detalhe, Pergunta } from '@/base/tipos'
import Ficha from '@/componentes/Ficha.vue'
import LinhaFila from '@/componentes/LinhaFila.vue'
import Entrega from '@/componentes/Entrega.vue'

const rota = useRoute(),
  ir = useRouter()
const pedida = computed(() => String(rota.params.id ?? ''))
const so = ref(Number(rota.query.frente) || 0)
const busca = ref('')
const filtros = ref(!!so.value)
watch(
  () => rota.query.frente,
  (v) => {
    so.value = Number(v) || 0
    if (so.value) filtros.value = true
  },
)
const listas = computed(() => [
  { nome: 'Agora', itens: esperando.value },
  { nome: 'Depois', itens: adiadas.value },
  { nome: 'Explicação', itens: comAgente.value },
])
const aba = ref(0)
watch(
  pedida,
  (id) => {
    if (!id) return
    const indice = listas.value.findIndex((l) => l.itens.some((p) => p.id === id))
    if (indice >= 0) aba.value = indice
  },
  { immediate: true },
)
const fila = computed(() =>
  listas.value[aba.value]!.itens.filter(
    (p) =>
      (!so.value || p.frente === so.value) &&
      p.conteudo.titulo.toLocaleLowerCase().includes(busca.value.toLocaleLowerCase().trim()),
  ),
)
const chaveFila = computed(() => (so.value ? { frente: String(so.value) } : {}))
const destino = (id = '') => ({ path: id ? '/p/' + id : '/', query: chaveFila.value })
function abrirItem(id: string) {
  if (largo.value || pedida.value) void ir.replace(destino(id))
  else void ir.push(destino(id))
}
function escolher(i: number) {
  aba.value = i
  abrirItem(largo.value ? (fila.value[0]?.id ?? '') : '')
}
function limpar() {
  so.value = 0
  busca.value = ''
  filtros.value = false
  escolher(aba.value)
}
const antiga = shallowRef<Pergunta>()
const erro = ref('')
const aberta = computed(() => acharPergunta(pedida.value) ?? (antiga.value?.id === pedida.value ? antiga.value : undefined))
watch(
  [largo, pedida, () => fila.value[0]?.id],
  ([l, p, id]) => {
    if (l && !p && id) void ir.replace(destino(id))
  },
  { immediate: true },
)
let vez = 0
watch(
  [pedida, carregou, () => acharPergunta(pedida.value)?.id],
  async ([id, pronto, local]) => {
    const pedido = ++vez
    erro.value = ''
    antiga.value = undefined
    if (!id || !pronto || local) return
    try {
      const d = await pedir<Detalhe>('GET', '/perguntas/' + encodeURIComponent(id))
      if (vez === pedido) antiga.value = d.pergunta
    } catch {
      if (vez === pedido) erro.value = 'Não foi possível abrir a pergunta.'
    }
  },
  { immediate: true },
)
const resumida = ref(false)
const lugar = computed(() => fila.value.findIndex((p) => p.id === pedida.value))
const faixas = computed(() => {
  if (aba.value) return [{ nome: '', itens: fila.value }]
  const grupos = ['Sem pressa', 'Hoje', 'Urgentes'].map((nome) => ({ nome, itens: [] as Pergunta[] }))
  let anterior = '',
    i = 0
  for (const p of fila.value) {
    if (!p.grupo || p.grupo !== anterior) i = p.urgencia - 1
    anterior = p.grupo
    grupos[i]!.itens.push(p)
  }
  return grupos.reverse().filter((g) => g.itens.length)
})
const lista = ref<HTMLElement>()
watch(
  [pedida, largo, () => aberta.value?.id],
  async () => {
    await nextTick()
    if (largo.value) lista.value?.querySelector('.atual')?.scrollIntoView({ block: 'nearest' })
  },
  { immediate: true },
)
// O servidor desfaz o grupo quando só resta uma pergunta.
const irmas = ref<string[]>([])
let ordem: Pergunta[] = []
watch(
  fila,
  (l) => {
    if (!pedida.value || l.some((p) => p.id === pedida.value)) ordem = l
  },
  { immediate: true },
)
function proxima(id: string) {
  if (id !== pedida.value) return
  if (rota.query.historico) {
    void ir.replace('/historico')
    return
  }
  const i = ordem.findIndex((x) => x.id === id)
  const grupo = ordem[i]?.grupo
  irmas.value =
    grupo && ultima.value?.id === id ? ordem.filter((x) => x.grupo === grupo && x.id !== id).map((x) => x.id) : []
  const vivas = new Set(fila.value.map((x) => x.id))
  const outra = [...ordem.slice(i + 1), ...ordem.slice(0, Math.max(0, i))].find((x) => x.id !== id && vivas.has(x.id))
  void ir.replace(destino(outra?.id))
}
aoDecidir.valor = proxima
onBeforeUnmount(() => {
  aoDecidir.valor = null
})
function vizinha(n: number) {
  const x = fila.value[lugar.value + n]
  if (x) abrirItem(x.id)
}
</script>
<template>
  <div class="area" :class="{ abriu: pedida }">
    <section v-show="largo || !pedida" class="fila" aria-label="Fila">
      <header class="entre">
        <h1>Para decidir</h1>
        <button
          class="icone"
          :aria-expanded="filtros"
          aria-label="Filtrar perguntas"
          @click="filtros ? limpar() : (filtros = true)"
        >
          <component :is="filtros ? PhX : PhSlidersHorizontal" :size="23" />
        </button>
      </header>
      <div v-if="filtros" class="filtros entra">
        <label class="busca"
          ><PhMagnifyingGlass :size="18" /><input
            v-model="busca"
            type="search"
            aria-label="Buscar na fila"
            placeholder="Buscar pergunta"
            @input="escolher(aba)"
        /></label>
        <label class="filtro"
          ><span>{{ frentes.get(so)?.nome || 'Frentes' }}</span
          ><PhCaretDown /><select v-model="so" aria-label="Frente" @change="escolher(aba)">
            <option :value="0">Todas as frentes</option>
            <option v-for="f in frentes.values()" :key="f.id" :value="f.id">{{ f.nome }}</option>
          </select></label
        >
      </div>
      <div class="abas">
        <button v-for="(l, i) in listas" :key="i" :aria-pressed="i === aba" @click="escolher(i)">
          {{ l.nome }} <b>{{ l.itens.length }}</b>
        </button>
      </div>
      <div ref="lista" class="rolagem">
        <div v-if="!painel" class="pilha">
          <p v-if="semRede">Sem conexão com o painel. O que já foi baixado continua aqui.</p>
          <template v-else
            ><div v-for="i in 4" :key="i" class="osso" />
            <button class="link" @click="carregar">Tentar de novo</button></template
          >
        </div>
        <template v-for="g in faixas" :key="g.nome">
          <h2 v-if="g.nome" class="rotulo" :class="{ urgente: g.nome === 'Urgentes' }">
            <PhLightning v-if="g.nome === 'Urgentes'" :size="15" weight="fill" />{{ g.nome }}
          </h2>
          <LinhaFila v-for="p in g.itens" :key="p.id" :p="p" :atual="largo && p.id === pedida" @click="abrirItem(p.id)" />
        </template>
        <div v-if="painel && !fila.length" class="vazio">
          <PhCheckCircle :size="38" />{{
            filtros
              ? 'Nenhuma pergunta com esse filtro.'
              : ['Tudo em dia', 'Nenhuma pergunta adiada', 'Nenhuma explicação pendente'][aba]
          }}<button v-if="filtros" class="link" @click="limpar">Limpar filtros</button>
        </div>
        <div v-for="x in pendentes" :key="x.id" class="aviso">
          <div>Sai quando conectar · {{ x.titulo }}</div>
          <button class="link" @click="cancelarPendente(x.id)">Cancelar</button>
        </div>
      </div>
    </section>
    <section v-if="largo || pedida" class="leitura bloco" aria-label="Pergunta">
      <nav v-if="!largo" class="voltar">
        <button class="icone" aria-label="Voltar" @click="ir.replace(rota.query.historico ? '/historico' : destino())">
          <PhArrowLeft :size="22" />
        </button>
        <div class="origem">
          <template v-if="aberta">
            <b v-if="resumida" class="resumo">{{ aberta.conteudo.titulo }}</b>
            <template v-else>
              <b :class="'f' + frenteDe(aberta.frente).cor">{{ frenteDe(aberta.frente).nome }}</b>
              <span><template v-if="lugar >= 0">{{ lugar + 1 }} de {{ fila.length }} · </template>{{ aberta.agente }}</span>
            </template>
          </template>
        </div>
        <Entrega compacta />
        <button class="icone" :disabled="lugar <= 0" aria-label="Anterior" @click="vizinha(-1)">
          <PhCaretUp :size="20" />
        </button>
        <button class="icone" :disabled="lugar < 0 || lugar + 1 >= fila.length" aria-label="Próxima" @click="vizinha(1)">
          <PhCaretDown :size="20" />
        </button>
      </nav>
      <Ficha
        v-if="aberta"
        :key="[aberta.id, aberta.versao, aberta.estado, aberta.resposta?.id].join(':')"
        :p="aberta"
        :lugar="lugar"
        :total="fila.length"
        :irma="irmas.includes(aberta.id)"
        @vizinha="vizinha"
        @resumo="resumida = $event"
      />
      <div v-else-if="erro || (!pedida && painel)" class="vazio">
        <PhCheckCircle :size="52" />
        <h2>{{ erro || 'Fila em dia' }}</h2>
        <RouterLink class="link" to="/historico">Ver histórico</RouterLink>
      </div>
      <div v-else class="vazio">{{ semRede ? 'Sem conexão' : 'Abrindo pergunta…' }}</div>
    </section>
  </div>
</template>
<style scoped>
.area {
  display: grid;
  grid-template-columns: var(--fila) minmax(0, 1fr);
  height: 100%;
  max-width: var(--largura);
  margin: auto;
  padding: clamp(16px, 3vh, 32px) var(--margem);
  gap: clamp(22px, 2.4vw, 46px);
}
.fila,
.leitura {
  display: flex;
  flex-direction: column;
  min-height: 0;
  min-width: 0;
}
.leitura {
  overflow: hidden;
}
.leitura > .vazio {
  flex: 1;
}
.fila header {
  padding-left: 8px;
}
h1 {
  font-size: 26px;
}
.filtros {
  display: grid;
  grid-template-columns: 1.2fr 1fr;
  gap: 8px;
  margin: 10px 4px;
}
.abas {
  display: flex;
  justify-content: space-between;
  border-bottom: 1px solid #d5dfdb;
  margin: 6px 6px 0;
}
.abas button {
  padding: 0 4px;
  display: flex;
  gap: 6px;
  align-items: center;
  min-height: 46px;
  color: var(--tinta-2);
  font-weight: 570;
  font-size: 15px;
  border-bottom: 2px solid transparent;
}
.abas button[aria-pressed='true'] {
  border-color: var(--sim);
  color: var(--sim);
  font-weight: 700;
}
.abas b {
  font-size: 13px;
  border-radius: 7px;
  background: #e4eae7;
  padding: 1px 6px;
}
.abas [aria-pressed='true'] b {
  background: var(--sim);
  color: white;
}
.rolagem {
  flex: 1;
  overflow: auto;
  padding: 6px 5px 20px;
  scrollbar-width: thin;
  scrollbar-color: #c9d3ce transparent;
  scroll-padding: 8px;
}
.rotulo {
  margin: 18px 10px 7px;
  display: flex;
  align-items: center;
  gap: 6px;
  letter-spacing: 0.08em;
}
.urgente {
  color: #a3431b;
}
.linha + .linha:not(.atual) {
  border-top-color: var(--linha);
  border-top-left-radius: 0;
  border-top-right-radius: 0;
}
.atual + .linha:not(.atual) {
  border-top-color: transparent;
}
.voltar {
  display: flex;
  align-items: center;
  gap: 2px;
  font-size: 14px;
  color: var(--tinta-2);
  border-bottom: 1px solid var(--linha);
  padding: 6px 8px;
}
.origem {
  flex: 1;
  line-height: 1.3;
  margin-right: 6px;
}
.origem b,
.origem span {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.origem b {
  font-size: 16px;
  color: var(--cor, var(--tinta));
}
.origem .resumo {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  white-space: normal;
  font-size: 15px;
}
.icone:disabled {
  opacity: 0.4;
}
@media (max-width: 999.98px) {
  .area {
    display: flex;
    flex-direction: column;
    padding: 4px 12px 0;
    max-width: 720px;
  }
  .area.abriu {
    padding: 0;
    max-width: none;
  }
  .fila,
  .leitura {
    flex: 1;
  }
  .leitura {
    border: 0;
    border-radius: 0;
  }
  .rolagem {
    padding-top: 0;
  }
  .rotulo {
    margin-left: 4px;
  }
  .voltar {
    padding: 5px 6px;
  }
  .fila {
    position: relative;
  }
  .fila header {
    position: absolute;
    right: 0;
    top: 1px;
    padding: 0;
  }
  .fila h1 {
    position: absolute;
    clip-path: inset(50%);
    width: 1px;
    height: 1px;
    overflow: hidden;
  }
  .abas {
    order: -1;
    margin: 0 0 0 4px;
    padding-right: 50px;
    gap: 2px;
  }
  .abas button {
    padding-inline: 2px;
    min-width: 44px;
  }
  .rotulo {
    margin-top: 16px;
    margin-bottom: 3px;
  }
  .filtros {
    margin-bottom: 0;
  }
}
@media (max-width: 360px) {
  .abas button {
    font-size: 14px;
    gap: 3px;
  }
  .voltar {
    gap: 0;
    padding: 5px 2px;
  }
}
</style>
