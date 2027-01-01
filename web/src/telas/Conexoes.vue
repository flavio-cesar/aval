<script setup lang="ts">
import {
  PhTerminalWindow,
  PhPlugsConnected,
  PhTrash,
  PhCopy,
  PhCheck,
  PhPlus,
  PhArrowClockwise,
  PhCode,
  PhAsterisk,
  PhCube,
} from '@phosphor-icons/vue'
import { computed, onBeforeUnmount, ref } from 'vue'
import { largo } from '@/base/largura'
import { pedir } from '@/base/api'
import { agora, avisar } from '@/base/estado'
import { quando } from '@/base/formato'
import type { Agente, Eu } from '@/base/tipos'
import Folha from '@/componentes/Folha.vue'
const programas = { claude: 'Claude Code', codex: 'Codex', outro: 'Outro' }
const icones = { claude: PhAsterisk, codex: PhCube, outro: PhCode }
const eu = ref<Eu>()
const lista = ref<Agente[]>([])
const programa = ref<Agente['programa']>('claude')
const nome = ref('')
const sugestao = computed(() => {
  const base = programas[programa.value]
  let n = 1,
    livre: string = base
  while (lista.value.some((a) => a.nome.toLowerCase() === livre.toLowerCase())) livre = base + ' ' + ++n
  return livre
})
const criando = ref(false)
const novo = ref<{ agente: Agente; codigo: string }>()
const tirar = ref<Agente>()
const erro = ref('')
const ocupado = ref(false)
const copiado = ref(false)
const conectado = computed(() => lista.value.find((a) => a.id === novo.value?.agente.id)?.vistoEm)
const windows = computed(() => eu.value?.sistema === 'windows')
const comando = computed(() => {
  const path = eu.value?.programa
  const exe = !path
    ? 'painel'
    : windows.value
      ? "& '" + path.replaceAll("'", "''") + "'"
      : "'" + path.replaceAll("'", "'\\''") + "'"
  const em = programa.value === 'outro' ? '' : ' -em ' + programa.value
  // Na prévia, o Vite encaminha só /api. O comando usa o servidor de exemplo.
  const origem = import.meta.env.DEV ? 'http://127.0.0.1:4798' : location.origin
  return exe + ' conectar ' + novo.value?.codigo + em + ' -endereco ' + origem
})
function falha(e: unknown) {
  erro.value = e instanceof Error ? e.message : 'Não foi possível concluir.'
}
async function atualizar() {
  try {
    if (!eu.value) eu.value = await pedir<Eu>('GET', '/eu')
    lista.value = (await pedir<Agente[]>('GET', '/agentes')) ?? []
    erro.value = ''
  } catch (e) {
    falha(e)
  }
}
void atualizar()
const relogio = setInterval(() => {
  if (!document.hidden && lista.value.some((a) => !a.vistoEm) && !erro.value) void atualizar()
}, 5000)
onBeforeUnmount(() => clearInterval(relogio))
async function criar() {
  if (ocupado.value) return
  if (programa.value === 'outro' && !nome.value.trim()) {
    erro.value = 'Dê um nome à conexão.'
    return
  }
  ocupado.value = true
  try {
    const { agente, codigo } = await pedir<{ agente: Agente; codigo: string }>('POST', '/agentes', {
      nome: nome.value.trim() || sugestao.value,
      programa: programa.value,
    })
    novo.value = { agente, codigo }
    await atualizar()
  } catch (e) {
    falha(e)
  } finally {
    ocupado.value = false
  }
}
async function remover(a: Agente) {
  ocupado.value = true
  try {
    await pedir('DELETE', '/agentes/' + a.id)
    if (novo.value?.agente.id === a.id) novo.value = undefined
    tirar.value = undefined
    await atualizar()
  } catch (e) {
    falha(e)
  } finally {
    ocupado.value = false
  }
}
async function copiar() {
  try {
    await navigator.clipboard.writeText(comando.value)
    copiado.value = true
    setTimeout(() => (copiado.value = false), 2100)
  } catch {
    avisar('Selecione o comando e copie manualmente.', 'erro')
  }
}
</script>
<template>
  <main class="pagina entra">
    <h1>Conexões MCP</h1>
    <div v-if="erro && !tirar" class="aviso">{{ erro }}<button class="link" @click="atualizar">Tentar de novo</button></div>
    <div class="colunas">
      <button v-if="!largo" class="botao" @click="criando = true">
        <PhPlus :size="20" />{{ novo ? 'Ver comando' : 'Nova conexão' }}
      </button>
      <component
        :is="largo ? 'section' : Folha"
        v-if="largo || criando"
        v-bind="largo ? { class: 'bloco pilha' } : { titulo: 'Nova conexão' }"
        @fechar="criando = false"
      >
        <p v-if="!largo && erro" class="erro">{{ erro }}</p>
        <h2 v-if="largo" class="em-linha"><PhTerminalWindow :size="24" weight="duotone" />Nova conexão</h2>
        <form v-if="!novo" class="pilha" @submit.prevent="criar">
          <div class="programas">
            <button
              v-for="(label, k) in programas"
              :key="k"
              type="button"
              :aria-pressed="k === programa"
              :disabled="ocupado"
              @click="(programa = k, nome = '')"
            >
              <component :is="icones[k]" :size="27" weight="bold" />{{ label }}
            </button>
          </div>
          <label class="campo"
            ><span>Nome da conexão</span
            ><input
              v-model="nome"
              maxlength="40"
              :placeholder="programa === 'outro' ? 'Ex. Gemini' : sugestao"
              :required="programa === 'outro'"
          /></label>
          <button class="botao" :disabled="ocupado || !eu"><PhPlus :size="19" weight="bold" />Gerar comando</button>
        </form>
        <div v-else class="pilha">
          <b>{{ novo.agente.nome }} · {{ conectado ? 'Conectado' : 'Aguardando conexão' }}</b>
          <template v-if="!conectado">
            <p>
              Execute no {{ windows && eu?.programa ? 'PowerShell' : 'terminal' }}. O código vale uma vez, por 10 minutos.
            </p>
            <code>{{ comando }}</code>
            <button class="botao" @click="copiar">
              <component :is="copiado ? PhCheck : PhCopy" :size="20" />{{ copiado ? 'Copiado' : 'Copiar comando' }}
            </button>
            <p class="menor fraco">
              {{
                programa === 'outro'
                  ? 'Use a configuração exibida no terminal para registrar o MCP.'
                  : 'Abra uma conversa nova e peça uma pergunta pelo painel.'
              }}
            </p>
          </template>
          <button
            class="link"
            @click="(novo = undefined, nome = '')"
          >
            Preparar outra conexão
          </button>
        </div>
      </component>
      <section class="bloco pilha">
        <div class="entre">
          <h2 class="em-linha"><PhPlugsConnected :size="24" weight="duotone" />Conexões salvas</h2>
          <button class="icone" aria-label="Atualizar conexões" @click="atualizar"><PhArrowClockwise :size="20" /></button>
        </div>
        <div v-if="!eu" class="osso" />
        <p v-else-if="!lista.length" class="fraco">Nenhuma conexão criada.</p>
        <ul>
          <li v-for="a in lista" :key="a.id">
            <span class="selo" :class="'f' + (a.programa === 'claude' ? 1 : a.programa === 'codex' ? 2 : 5)"
              ><component :is="icones[a.programa] || PhCode" :size="21" weight="bold"
            /></span>
            <div>
              <b>{{ a.nome }}</b
              ><small
                ><i :class="{ ok: a.vistoEm }" />{{
                  a.vistoEm ? 'Conectado · ' + quando(a.vistoEm, agora) : 'Aguardando conexão'
                }}</small
              >
            </div>
            <button class="icone" :aria-label="'Desconectar ' + a.nome" @click="tirar = a"><PhTrash :size="21" /></button>
          </li>
        </ul>
      </section>
    </div>
    <Folha v-if="tirar" :titulo="'Desconectar ' + tirar.nome + '?'" @fechar="tirar = undefined">
      <p>Para voltar a usar este MCP, gere um novo comando.</p>
      <p v-if="erro" class="erro">{{ erro }}</p>
      <button class="botao perigo" :disabled="ocupado" @click="remover(tirar)">Desconectar</button>
    </Folha>
  </main>
</template>
<style scoped>
.colunas {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 24px;
  align-items: start;
}
section {
  padding: 26px;
}
h2 {
  justify-content: start;
  gap: 10px;
  min-height: 44px;
}
.pilha {
  gap: 18px;
}
.programas {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 10px;
}
.programas button {
  display: grid;
  justify-items: center;
  align-content: center;
  min-height: 94px;
  gap: 8px;
  border-radius: 13px;
  border: 1px solid #c7d4d0;
  font-weight: 620;
}
.programas button[aria-pressed='true'] {
  background: var(--sim-claro);
  color: var(--sim);
  box-shadow: inset 0 0 0 2px var(--sim);
  border-color: transparent;
}
li {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 15px 0;
}
li + li {
  border-top: 1px solid var(--linha);
}
li div {
  flex: 1;
}
small {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--tinta-2);
  font-size: 14px;
}
i {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #cc8021;
  flex: none;
}
i.ok {
  background: #138763;
}
code {
  padding: 16px;
  border-radius: 12px;
  background: var(--tinta);
  color: #e0ffeb;
  font-size: 14px;
  user-select: all;
}
@media (max-width: 999.98px) {
  .colunas {
    grid-template-columns: 1fr;
    gap: 16px;
  }
  section {
    padding: 16px;
  }
  .programas {
    font-size: 14px;
    gap: 6px;
  }
  .programas button {
    min-height: 80px;
  }
  .pilha {
    gap: 10px;
  }
  li {
    padding: 10px 0;
  }
  .colunas > section {
    padding: 10px 13px;
  }
}
</style>
