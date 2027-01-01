<script setup lang="ts">
import {
  PhCaretUp,
  PhDotsThree,
  PhCaretDown,
  PhCheck,
  PhX,
  PhArrowUp,
  PhClock,
  PhQuestion,
  PhWarning,
  PhArrowSquareOut,
  PhLightbulb,
  PhClockCounterClockwise,
  PhStack,
  PhStar,
  PhPencilSimple,
  PhProhibit,
  PhArrowCounterClockwise,
  PhMagnifyingGlassPlus,
} from '@phosphor-icons/vue'
import { computed, ref, nextTick, watch, onMounted, onBeforeUnmount } from 'vue'
import { agora, desfazer, esperando, frenteDe, adiar, recusadas } from '@/base/estado'
import { ha, dominio, quando, NOME_SEM_VOLTA, NOME_TIPO } from '@/base/formato'
import type { Pergunta } from '@/base/tipos'
import { largo } from '@/base/largura'
import { decisao, riscos } from './decidir'
import IconeFrente from './IconeFrente.vue'
import Folha from './Folha.vue'
import Imagem from './Imagem.vue'
import Visor from './Visor.vue'
import Mudancas from './Mudancas.vue'
import Trecho from './Trecho.vue'
const props = defineProps<{ p: Pergunta; lugar: number; total: number; irma: boolean }>()
const emit = defineEmits<{ vizinha: [n: number]; resumo: [ativo: boolean] }>()
const {
  campo,
  texto,
  revisao,
  escolhas,
  travada,
  bloqueada,
  mudou,
  similar,
  reutilizavel,
  adiando,
  confirmacao,
  liberou,
  binaria,
  corrigindo,
  enviando,
  mandar,
  escolher,
  confirmar,
  depois,
  reconhecer,
} = decisao(props, (n) => emit('vizinha', n))
const c = props.p.conteudo
const f = computed(() => frenteDe(props.p.frente))
const irmas = computed(() =>
  props.p.grupo ? esperando.value.filter((x) => x.grupo === props.p.grupo && x.id !== props.p.id) : [],
)
const anteriores = computed(() => props.p.lida ?? props.p.antes?.conteudo)
const perigo = computed(() => riscos(c, escolhas.value.length || !binaria ? 'escolha' : 'sim', escolhas.value))
const visor = ref<{ ids: string[]; i: number }>()
const mais = ref(false)
function atualizarResumo() {
  if (largo.value || !titulo.value || !rolagem.value) return
  emit('resumo', titulo.value.getBoundingClientRect().top < rolagem.value.getBoundingClientRect().top)
}
onBeforeUnmount(() => emit('resumo', false))
watch([mudou, largo], () => (mais.value = false))

const folhaMais = ref<InstanceType<typeof Folha>>()
const titulo = ref<HTMLElement>()
const rolagem = ref<HTMLElement>()
const somenteLeitura = computed(() => !!props.p.lixeiraEm || props.p.estado === 'retirada')
const abrirAmanha = () => {
  const d = new Date()
  d.setDate(d.getDate() + 1)
  d.setHours(9, 0, 0, 0)
  return d.getTime()
}
const linkSeguro = (url: string) => /^https?:\/\//i.test(url) && !!dominio(url)
const aberto = c.tipo === 'aberta'
// No celular, a situação vem à vista. Só encolhe, mostrando o começo, quando é
// comprida e empurraria as opções ou o texto para fora da tela.
const contextoAberto = !(c.opcoes?.length || c.texto) || (c.contexto?.length ?? 0) <= 150
function ajustar() {
  const t = campo.value
  if (!t) return
  t.style.height = 'auto'
  t.style.height = t.scrollHeight + (largo.value ? 0 : t.offsetHeight - t.clientHeight) + 'px'
}
// O foco só chega ao botão quando ele já aceita: Enter rápido não faz nada.
const botaoConfirmar = ref<HTMLButtonElement>()
watch(liberou, (sim) => sim && nextTick(() => botaoConfirmar.value?.focus()))
watch(texto, () => nextTick(ajustar))
watch(campo, () => nextTick(ajustar))
onMounted(() => {
  ajustar()
  if (!(document.activeElement instanceof HTMLInputElement)) titulo.value?.focus({ preventScroll: true })
})
function aceitarMudanca() {
  reconhecer()
  rolagem.value?.scrollTo({ top: 0, behavior: 'smooth' })
}
</script>
<template>
  <article class="ficha" data-teste="ficha" :data-id="p.id" :data-travada="travada ? 'sim' : 'nao'">
    <header v-if="largo" class="cabeca">
      <span class="selo" :class="'f' + f.cor"><IconeFrente :nome="f.icone" :tamanho="21" /></span>
      <div class="origem">
        <b>{{ f.nome }}</b
        ><span>{{ p.agente }} · {{ ha(p.mudouEm, agora) }}</span>
      </div>
      <div v-if="lugar >= 0" class="passos">
        <span>{{ lugar + 1 }} de {{ total }}</span>
        <button class="icone" aria-label="Pergunta anterior" :disabled="lugar === 0" @click="emit('vizinha', -1)">
          <PhCaretUp :size="18" /><kbd>K</kbd>
        </button>
        <button class="icone" aria-label="Próxima pergunta" :disabled="lugar + 1 >= total" @click="emit('vizinha', 1)">
          <PhCaretDown :size="18" /><kbd>J</kbd>
        </button>
      </div>
    </header>
    <div ref="rolagem" class="rolagem" @scroll="atualizarResumo">
      <div class="conteudo entra" :class="{ dividido: !anteriores && (c.opcoes?.length || c.imagens?.length || c.texto) }">
        <div class="principal">
          <div v-if="corrigindo && p.resposta" class="registro">
            <span
              ><b
                >{{ p.resposta.entregueEm ? 'Corrigir resposta já lida' : 'Editar resposta' }} ·
                {{ NOME_TIPO[p.resposta.tipo] }}</b
              >
              {{ p.resposta.escolhidas?.join(', ') }} {{ p.resposta.texto }}</span
            >
            <button
              v-if="!p.resposta.entregueEm && !somenteLeitura"
              class="link"
              data-teste="desfazer"
              @click="desfazer(p.resposta.id, p.id)"
            >
              Desfazer
            </button>
          </div>
          <div v-if="p.voltaEm" class="registro">
            Adiada até {{ quando(p.voltaEm, agora)
            }}<button class="link" :disabled="bloqueada" @click="adiar(p, 0)">Voltar à fila</button>
          </div>
          <p v-if="p.estado === 'explicando'" class="registro">Aguardando explicação · {{ p.resposta?.texto }}</p>
          <div class="enunciado">
            <h1 ref="titulo" tabindex="-1" data-teste="titulo">{{ c.titulo }}</h1>
            <Trecho v-if="c.decisao" class="decisao" :texto="c.decisao" />
          </div>
          <Mudancas v-if="anteriores" :antes="anteriores" :agora="c" :motivo="p.oQueMudou" />
          <template v-if="!mudou">
            <details v-if="!largo && c.contexto" class="contexto-movel" :open="contextoAberto">
              <summary>
                Contexto <PhCaretDown :size="16" weight="bold" /><time>{{ ha(p.mudouEm, agora) }}</time>
                <span class="previa">{{ c.contexto }}</span>
              </summary>
              <p class="contexto entra">{{ c.contexto }}</p>
            </details>
            <Trecho v-else-if="c.contexto" :texto="c.contexto" class="contexto" :limite="240" />
            <div v-if="c.recomendacao || c.recomenda" class="sugestao">
              <PhLightbulb :size="23" weight="duotone" />
              <div>
                <b>Sugestão de {{ p.agente }}</b
                ><Trecho :texto="c.recomendacao || NOME_TIPO[c.recomenda!]" :limite="175" />
              </div>
            </div>
          </template>
          <div v-if="!mudou && binaria && (c.se_sim || c.se_nao)" class="efeitos">
            <!-- Na mesma ordem dos botões: cada consequência em cima do seu. -->
            <div v-if="c.se_nao" class="se-nao">
              <b><PhX :size="16" weight="bold" />Se não</b><Trecho :texto="c.se_nao" :limite="145" />
            </div>
            <div v-if="c.se_sim" class="se-sim">
              <b><PhCheck :size="17" weight="bold" />Se sim</b><Trecho :texto="c.se_sim" :limite="145" />
            </div>
          </div>
          <div v-if="similar" class="registro anterior">
            <PhClockCounterClockwise :size="21" />
            <div>
              <small>{{ similar.origem }}</small
              ><Trecho
                :texto="
                  [NOME_TIPO[similar.dito.tipo], similar.dito.escolhidas?.join(', '), similar.dito.texto]
                    .filter(Boolean)
                    .join(' · ')
                "
                :limite="130"
              />
              <Trecho v-if="recusadas[p.id]?.textoFinal" :texto="recusadas[p.id]!.textoFinal" />
            </div>
            <button
              v-if="reutilizavel && !mudou && !somenteLeitura"
              class="link"
              data-teste="mesma"
              :disabled="bloqueada"
              @click="mandar(similar.dito.tipo, true)"
            >
              Usar a mesma
            </button>
          </div>
          <details v-if="irmas.length" class="irmas">
            <summary><PhStack :size="19" />{{ irmas.length + 1 }} perguntas sobre o mesmo assunto <PhCaretDown /></summary>
            <RouterLink v-for="x in irmas" :key="x.id" :to="'/p/' + x.id" replace
              >{{ x.agente }} · {{ x.conteudo.titulo }}</RouterLink
            >
          </details>
        </div>
        <div v-if="c.opcoes?.length || c.imagens?.length || c.texto || c.links?.length" class="material">
          <div v-if="c.opcoes?.length" class="alternativas">
            <p class="entre">
              <b>{{ c.tipo === 'varias' ? 'Marque uma ou mais' : binaria ? 'Respostas rápidas' : 'Escolha uma opção' }}</b
              ><span class="menor fraco"
                >{{ c.tipo === 'varias' ? escolhas.length + ' de ' : '' }}{{ c.opcoes.length
                }}{{ c.tipo !== 'varias' ? ' opções' : '' }}</span
              >
            </p>
            <div class="grade">
              <div v-for="(o, i) in c.opcoes" :key="o.nome" class="opcao" :class="{ marcada: escolhas.includes(o.nome) }">
                <button
                  class="selecionar"
                  data-teste="opcao"
                  :aria-pressed="escolhas.includes(o.nome)"
                  :disabled="bloqueada"
                  @click="escolher(i)"
                >
                  <span class="radio" :class="{ quadrado: c.tipo === 'varias' }"
                    ><PhCheck v-if="escolhas.includes(o.nome)" :size="14" weight="bold"
                  /></span>
                  <span class="descricao"
                    ><b>{{ o.nome }} <PhStar v-if="o.recomendada" :size="15" weight="fill" aria-label="Recomendada" /></b>
                    <span v-if="o.explica">{{ o.explica }}</span>
                    <strong v-if="o.sem_volta" class="erro" data-teste="perigo"
                      >{{ NOME_SEM_VOLTA[o.sem_volta].verbo }} · Sem volta</strong
                    >
                  </span>
                  <kbd v-if="i < 9">{{ i + 1 }}</kbd>
                </button>
                <button
                  v-if="o.imagem"
                  class="foto"
                  :aria-label="'Ampliar ' + o.nome"
                  @click="visor = { ids: [o.imagem], i: 0 }"
                >
                  <Imagem :id="o.imagem" :alt="o.nome" />
                </button>
              </div>
            </div>
          </div>
          <div v-if="c.imagens?.length" class="imagens">
            <button
              v-for="(id, i) in c.imagens"
              :key="id"
              :aria-label="'Ampliar imagem ' + (i + 1)"
              @click="visor = { ids: c.imagens!, i }"
            >
              <Imagem :id="id" :alt="'Imagem ' + (i + 1)" /><PhMagnifyingGlassPlus :size="25" weight="bold" />
            </button>
          </div>
          <template v-for="l in c.links" :key="l.url"
            ><a v-if="linkSeguro(l.url)" class="externo" :href="l.url" target="_blank" rel="noopener noreferrer nofollow"
              ><PhArrowSquareOut :size="21" /><span
                >{{ l.nome }} <bdi>{{ dominio(l.url) }}</bdi></span
              ></a
            ></template
          >
          <div v-if="c.texto" class="revisar">
            <div class="entre">
              <label for="revisao" class="em-linha"><PhPencilSimple :size="19" />Texto para revisar</label
              ><button v-if="revisao !== c.texto" class="link" @click="revisao = c.texto">
                <PhArrowCounterClockwise />Original
              </button>
            </div>
            <textarea
              id="revisao"
              v-model="revisao"
              data-teste="texto-revisar"
              :disabled="mudou || somenteLeitura"
              maxlength="20000"
              :rows="c.texto.length > 150 ? 6 : 4"
            />
          </div>
        </div>
        <div v-if="aberto && !mudou && (largo || somenteLeitura)" class="livre">
          <label for="resposta">Sua resposta</label>
          <textarea
            id="resposta"
            ref="campo"
            v-model="texto"
            :disabled="somenteLeitura"
            data-teste="escrever"
            rows="5"
            maxlength="8000"
            placeholder="Escreva aqui…"
            @keydown.esc="campo?.blur()"
          />
          <kbd v-if="!texto">T</kbd>
        </div>
      </div>
    </div>
    <footer v-if="!somenteLeitura">
      <div v-if="perigo.length" class="risco" data-teste="perigo">
        <PhWarning :size="19" weight="fill" />{{
          perigo.map((s) => (binaria && !escolhas.length ? NOME_SEM_VOLTA[s].faixa : NOME_SEM_VOLTA[s].verbo)).join(' · ')
        }}. Não dá para desfazer.
      </div>
      <button v-if="mudou" data-teste="entendi" class="botao entendi" :disabled="travada" @click="aceitarMudanca">
        <PhCheck :size="21" />Entendi o que mudou
      </button>
      <template v-else>
        <div v-if="!largo || !aberto" class="escrever" :class="{ aberta: aberto || !!texto.trim() }">
          <textarea
            ref="campo"
            v-model="texto"
            rows="1"
            data-teste="escrever"
            maxlength="8000"
            :placeholder="aberto ? 'Escreva sua resposta…' : 'Resposta ou comentário…'"
            :aria-label="aberto ? 'Sua resposta' : 'Resposta ou comentário'"
            @keydown.esc="campo?.blur()"
          />
          <kbd v-if="!texto">T</kbd>
          <button
            v-if="!aberto"
            v-show="texto.trim()"
            class="link"
            data-teste="enviar-texto"
            :disabled="bloqueada || !texto.trim()"
            @click="mandar('texto')"
          >
            Só texto <kbd v-if="!escolhas.length">Ctrl + Enter</kbd> <PhArrowUp :size="17" weight="bold" />
          </button>
          <button v-if="!largo" class="mais" data-teste="mais" aria-haspopup="dialog" @click="mais = true">
            <PhDotsThree :size="22" weight="bold" />Mais
          </button>
        </div>
        <div class="acoes">
          <div v-if="largo" class="extras">
            <button data-teste="explica" :disabled="bloqueada" @click="mandar('explica')">
              <PhQuestion />Explica<kbd>E</kbd>
            </button>
            <button
              v-if="!corrigindo && p.estado !== 'explicando'"
              data-teste="depois"
              :disabled="bloqueada"
              @click="adiando = true"
            >
              <PhClock />Depois<kbd>D</kbd>
            </button>
            <button data-teste="dispensar" :disabled="bloqueada" @click="mandar('dispensa')"><PhProhibit />Dispensar</button>
          </div>
          <div class="principais">
            <button class="botao claro" data-teste="nao" :disabled="bloqueada" @click="mandar('nao')">
              <PhX :size="18" weight="bold" />{{ binaria ? 'Não' : aberto ? 'Recusar' : 'Nenhuma dessas' }}<kbd>N</kbd>
            </button>
            <button
              v-if="binaria && !escolhas.length"
              class="botao"
              data-teste="sim"
              :disabled="bloqueada"
              @click="mandar('sim')"
            >
              <PhCheck :size="20" weight="bold" />Sim<kbd>S</kbd>
            </button>
            <button
              v-else-if="aberto"
              class="botao"
              data-teste="enviar-texto"
              :disabled="bloqueada || !texto.trim()"
              @click="mandar('texto')"
            >
              Responder<kbd>Ctrl + Enter</kbd>
            </button>
            <button
              v-else
              class="botao"
              data-teste="enviar-escolha"
              :disabled="bloqueada || !escolhas.length"
              @click="mandar('escolha')"
            >
              <PhCheck :size="19" weight="bold" />Escolher{{
                c.tipo === 'varias' && escolhas.length ? ' (' + escolhas.length + ')' : ''
              }}<kbd>Ctrl + Enter</kbd>
            </button>
          </div>
        </div>
      </template>
    </footer>
    <Folha v-if="confirmacao" titulo="Ação sem volta" @fechar="confirmacao = undefined">
      <div class="alerta">
        <PhWarning :size="29" weight="fill" />
        <div>
          <h2>{{ confirmacao.perigos.map((s) => NOME_SEM_VOLTA[s].verbo).join(' · ') }}</h2>
          <p>Não dá para desfazer.</p>
        </div>
      </div>
      <b>{{ c.titulo }}</b>
      <p v-if="confirmacao.dito.tipo === 'sim'">{{ c.se_sim }}</p>
      <p v-for="nome in confirmacao.dito.escolhidas" :key="nome">
        <b>{{ nome }}</b> {{ c.opcoes?.find((o) => o.nome === nome)?.explica }}
      </p>
      <p v-if="!largo && confirmacao.dito.textoFinal" class="corrigido">{{ confirmacao.dito.textoFinal }}</p>
      <p v-if="confirmacao.dito.texto">{{ confirmacao.dito.texto }}</p>
      <button
        ref="botaoConfirmar"
        class="botao perigo"
        data-teste="confirmar"
        :disabled="!liberou || enviando"
        @click="confirmar"
        @keydown.enter="$event.repeat && $event.preventDefault()"
      >
        {{ confirmacao.perigos.map((s) => NOME_SEM_VOLTA[s].botao).join(' · ') }}
      </button>
      <button class="botao claro" data-teste="cancelar-confirmar" @click="confirmacao = undefined">Cancelar</button>
    </Folha>
    <Folha
      v-if="mais || adiando"
      ref="folhaMais"
      :titulo="adiando ? 'Quando quer rever?' : 'Mais ações'"
      @fechar="(mais = false, adiando = false)"
    >
      <template v-if="adiando">
        <button v-for="h in [1, 3]" :key="h" class="botao claro" @click="depois(Date.now() + h * 3600000)">
          Daqui a {{ h === 1 ? '1 hora' : '3 horas' }}
        </button>
        <button class="botao claro" @click="depois(abrirAmanha())">Amanhã às 9h</button>
      </template>
      <div v-else class="outras">
        <p v-if="texto.trim()">{{ texto }}</p>
        <button data-teste="explica" :disabled="bloqueada" @click="folhaMais?.concluir(() => mandar('explica'))">
          <PhQuestion />Pedir explicação
        </button>
        <button
          v-if="!corrigindo && p.estado !== 'explicando'"
          data-teste="depois"
          :disabled="bloqueada"
          @click="(mais = false, adiando = true)"
        >
          <PhClock />Deixar para depois <PhCaretDown />
        </button>
        <button data-teste="dispensar" :disabled="bloqueada" @click="folhaMais?.concluir(() => mandar('dispensa'))">
          <PhProhibit />Dispensar
        </button>
      </div>
    </Folha>
    <Visor v-if="visor" :ids="visor.ids" :comecar="visor.i" @fechar="visor = undefined" />
  </article>
</template>
<style scoped src="./ficha.css"></style>
