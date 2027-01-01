<script setup lang="ts">
import { PhBell, PhDownloadSimple, PhDeviceMobile, PhKey, PhPaperPlaneTilt, PhPlus, PhSignOut, PhTrash } from '@phosphor-icons/vue'
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { aparelho, desligarNotificacoes, inscricaoAtual, instalador, instalar, ligarNotificacoes } from '@/base/ajudante'
import { Falha, pedir } from '@/base/api'
import { agora, avisar, avisarErro, esquecer, painel, carregar } from '@/base/estado'
import { ha } from '@/base/formato'
import type { Eu } from '@/base/tipos'
import Folha from '@/componentes/Folha.vue'
import LigarCelular from '@/componentes/LigarCelular.vue'
const ir = useRouter()
const eu = ref<Eu | null>(null)
const ligado = ref(false)
const folha = ref<'' | 'entrega' | 'senha' | 'instalar' | 'celular'>('')
const dev = import.meta.env.DEV
const falhou = ref(false)
const senha = ref({ atual: '', nova: '' })
const erro = ref('')

async function trazer() {
  try {
    eu.value = await pedir<Eu>('GET', '/eu')
    falhou.value = false
    ligado.value = !!(await inscricaoAtual().catch(() => null))
  } catch (e) {
    falhou.value = true
    avisarErro(e)
  }
}
void trazer()
const tentar = async (f: () => Promise<unknown>) => {
  erro.value = ''
  try {
    await f()
    await trazer()
    return true
  } catch (e) {
    if (e instanceof Falha && folha.value) erro.value = e.message
    else avisarErro(e)
    return false
  }
}
async function mudarEntrega() {
  const sim = !eu.value?.acumular
  if (await tentar(() => pedir('PUT', '/eu/acumular', { sim }))) {
    await carregar()
    fechar()
    avisar(sim ? 'Respostas ficam guardadas' : 'Entrega direta ativada')
  }
}
function fechar() {
  folha.value = ''
  erro.value = ''
  senha.value = { atual: '', nova: '' }
}
async function avisos() {
  if (ligado.value) return void tentar(async () => void (await desligarNotificacoes()))
  await tentar(async () => {
    if ((await ligarNotificacoes(eu.value!.chavePush)) === 'negou')
      avisar('O navegador está bloqueando os avisos deste site.', 'erro')
  })
}
const testar = () =>
  tentar(
    async () => (
      await pedir('POST', '/aparelhos/testar', { endereco: (await inscricaoAtual())?.endpoint ?? '' }),
      avisar('Aviso enviado')
    ),
  )
const testarCelular = (id: number) =>
  tentar(async () => (await pedir('POST', `/celulares/${id}/testar`), avisar('Aviso enviado')))
const trocar = async () =>
  (await tentar(() => pedir('POST', '/eu/senha', senha.value))) && (fechar(), avisar('Senha trocada'))
async function sair() {
  await desligarNotificacoes().catch(() => {})
  await pedir('POST', '/sair').catch(() => {})
  esquecer()
  await ir.replace('/entrar')
}
const nomeAparelho = (u: string) => {
  const sis = /iPhone/.test(u)
    ? 'iPhone'
    : /iPad/.test(u)
      ? 'iPad'
      : /Android/.test(u)
        ? 'Android'
        : /Windows/.test(u)
          ? 'Windows'
          : /Mac/.test(u)
            ? 'Mac'
            : /Linux/.test(u)
              ? 'Linux'
              : 'Aparelho'
  const nav = /PainelApp/.test(u)
    ? 'Aplicativo'
    : /Edg/.test(u)
    ? 'Edge'
    : /OPR/.test(u)
      ? 'Opera'
      : /Firefox/.test(u)
        ? 'Firefox'
        : /Chrome/.test(u)
          ? 'Chrome'
          : /Safari/.test(u)
            ? 'Safari'
            : ''
  return nav ? `${nav} no ${sis}` : sis
}
</script>
<template>
  <main class="pagina entra">
    <h1>Ajustes</h1>
    <button v-if="falhou" class="botao claro" @click="trazer">Tentar de novo</button>
    <div v-else-if="!eu" class="osso" />
    <div v-else class="blocos">
      <section>
        <h2><PhPaperPlaneTilt :size="24" weight="duotone" />Entrega</h2>
        <button
          class="chave"
          role="switch"
          :aria-checked="eu.acumular"
          @click="eu.acumular && painel?.prontas ? (folha = 'entrega') : mudarEntrega()"
        >
          <span>Acumular respostas</span><i />
        </button>
        <p class="fraco">
          {{
            eu.acumular
              ? 'Revise antes de entregar ou peça ao agente que busque as respostas no chat.'
              : 'Cada resposta é liberada assim que você decide.'
          }}
        </p>
        <h2><PhDeviceMobile :size="24" weight="duotone" />Aplicativo</h2>
        <template v-if="aparelho.app">
          <p>Este celular está ligado ao seu computador.</p>
          <a class="botao claro" href="painel://trocar">Trocar de computador</a>
        </template>
        <p v-else-if="aparelho.instalado">Instalado neste aparelho</p>
        <button v-else class="botao claro" @click="instalador ? instalar() : (folha = 'instalar')">
          <PhDownloadSimple :size="20" />Instalar neste aparelho
        </button>
        <template v-if="eu.aceitaCelular && !aparelho.app">
          <ul v-if="eu.celulares.length">
            <li v-for="c in eu.celulares" :key="c.id">
              <span
                ><b>{{ c.nome }}</b
                ><small>{{
                  c.agora ? 'Ligado agora' : c.vistoEm ? `Visto há ${ha(c.vistoEm, agora)}`.replace('há agora', 'agora').replace('há ontem', 'ontem') : 'Ainda não abriu'
                }}</small></span
              >
              <button class="icone" :aria-label="'Mandar aviso de teste para ' + c.nome" @click="testarCelular(c.id)">
                <PhBell :size="20" />
              </button>
              <button
                class="icone"
                :aria-label="'Desligar ' + c.nome"
                @click="tentar(() => pedir('DELETE', `/celulares/${c.id}`))"
              >
                <PhTrash :size="20" />
              </button>
            </li>
          </ul>
          <button class="botao" @click="folha = 'celular'"><PhPlus :size="19" weight="bold" />Ligar celular</button>
        </template>
      </section>
      <section>
        <h2><PhBell :size="24" weight="fill" aria-hidden="true" />Avisos</h2>
        <template v-if="aparelho.app">
          <p>Os avisos chegam pelo aplicativo, enquanto o celular alcança o computador.</p>
          <a class="botao claro" href="painel://avisos">Abrir avisos do Android</a>
          <button
            type="button"
            class="chave"
            role="switch"
            :aria-checked="eu.avisoAberto"
            @click="tentar(() => pedir('PUT', '/eu/aviso-aberto', { sim: !eu!.avisoAberto }))"
          >
            <span>Mostrar a pergunta na tela bloqueada</span><i />
          </button>
        </template>
        <p v-else-if="aparelho.ios && !aparelho.instalado">
          No iPhone, toque em Compartilhar e em Adicionar à Tela de Início. Depois abra por lá.
        </p>
        <p v-else-if="!aparelho.temPush">Este navegador não recebe avisos.</p>
        <template v-else>
          <button type="button" class="chave" role="switch" :disabled="dev" :aria-checked="ligado" @click="avisos">
            <span>Avisar neste aparelho</span><i />
          </button>
          <small v-if="dev" class="fraco">Avisos indisponíveis na prévia local.</small
          ><button
            v-if="eu"
            type="button"
            class="chave"
            role="switch"
            :aria-checked="eu.avisoAberto"
            @click="tentar(() => pedir('PUT', '/eu/aviso-aberto', { sim: !eu!.avisoAberto }))"
          >
            <span>Mostrar a pergunta na tela bloqueada</span><i />
          </button>
          <button v-if="ligado" type="button" class="botao claro" @click="testar">Mandar um aviso de teste</button>
        </template>
        <ul v-if="eu.aparelhos?.length">
          <li v-for="a in eu.aparelhos" :key="a.id">
            <span>{{ a.nome }}</span
            ><button
              class="icone"
              :aria-label="'Desligar avisos de ' + a.nome"
              @click="tentar(() => pedir('POST', '/aparelhos/desligar', { id: a.id }))"
            >
              <PhTrash :size="20" />
            </button>
          </li>
        </ul>
      </section>

      <section v-if="eu">
        <h2><PhKey :size="24" weight="fill" aria-hidden="true" />Acesso</h2>
        <p class="quebra">{{ eu.eu.nome }}, {{ eu.eu.email }}</p>
        <h2>Aparelhos</h2>
        <ul>
          <li v-for="s in eu.sessoes" :key="s.id">
            <span
              ><b>{{ nomeAparelho(s.aparelho) }}</b
              ><small>{{
                s.atual
                  ? 'Este aparelho'
                  : `Usado há ${ha(s.usadaEm, agora)}`.replace('há agora', 'agora').replace('há ontem', 'ontem')
              }}</small></span
            >
            <button
              v-if="!s.atual"
              type="button"
              class="icone"
              :aria-label="`Desconectar ${nomeAparelho(s.aparelho)}`"
              @click="tentar(() => pedir('DELETE', `/eu/sessoes/${s.id}`))"
            >
              <PhSignOut :size="22" weight="bold" />
            </button>
          </li>
        </ul>
        <div class="dupla">
          <button type="button" class="botao claro" @click="folha = 'senha'">Trocar senha</button
          ><button type="button" class="botao claro" @click="sair">
            <PhSignOut :size="20" weight="bold" aria-hidden="true" />Sair
          </button>
        </div>
      </section>
    </div>

    <Folha v-if="folha === 'entrega'" titulo="Ativar entrega direta?" @fechar="fechar">
      <p>Isso também libera todas as respostas guardadas agora.</p>
      <p v-if="erro" class="erro">{{ erro }}</p>
      <button class="botao" @click="mudarEntrega">Liberar e ativar</button>
      <button class="botao claro" @click="fechar">Cancelar</button>
    </Folha>
    <LigarCelular v-if="folha === 'celular' && eu" :eu="eu" @fechar="(fechar(), trazer())" />
    <Folha v-if="folha === 'instalar'" titulo="Instalar aplicativo" @fechar="fechar">
      <p>
        {{
          aparelho.ios
            ? 'No Safari, abra Compartilhar e escolha Adicionar à Tela de Início.'
            : 'No menu do navegador, procure Instalar aplicativo ou Adicionar à tela inicial.'
        }}
      </p>
    </Folha>
    <Folha v-if="folha === 'senha'" titulo="Trocar senha" @fechar="fechar">
      <form class="form" @submit.prevent="trocar">
        <label class="campo"
          ><span>Senha atual</span><input v-model="senha.atual" type="password" autocomplete="current-password" required
        /></label>
        <label class="campo"
          ><span>Senha nova</span
          ><input v-model="senha.nova" type="password" autocomplete="new-password" minlength="8" required
        /></label>
        <p v-if="erro" class="erro" role="alert">{{ erro }}</p>
        <button class="botao">Trocar</button>
      </form>
    </Folha>
  </main>
</template>
<style scoped>
.blocos {
  display: grid;
  gap: 34px;
}
section,
.form {
  display: grid;
  align-content: start;
  gap: 14px;
}
h2 {
  display: flex;
  align-items: center;
  gap: 10px;
}
ul {
  border-radius: var(--raio);
  background: var(--papel);
}
li {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 64px;
  padding: 8px 8px 8px 16px;
}
li + li {
  border-top: 1px solid var(--linha);
}
li > span {
  display: grid;
  flex: 1;
}
li small {
  color: var(--tinta-2);
}
.icone {
  display: grid;
  place-items: center;
  width: 48px;
  height: 48px;
  border-radius: 12px;
  color: var(--tinta-2);
}
.chave {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  min-height: 56px;
  padding: 8px 16px;
  border-radius: 16px;
  background: var(--papel);
  font-weight: 600;
}
.chave i {
  position: relative;
  flex: none;
  width: 54px;
  height: 32px;
  border-radius: 16px;
  background: var(--tinta-3);
  transition: background 0.15s;
}
.chave i::after {
  content: '';
  position: absolute;
  inset: 4px auto 4px 4px;
  width: 24px;
  border-radius: 12px;
  background: #fff;
  transition: transform var(--t-rapida) var(--mola-rapida);
}
.chave[aria-checked='true'] i {
  background: var(--sim);
}
.chave[aria-checked='true'] i::after {
  transform: translateX(22px);
}
.dupla {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
}
section {
  padding: 22px;
  border-radius: var(--raio);
  border: 1px solid var(--linha);
  background: white;
  box-shadow: var(--sombra);
}
h2:not(:first-child) {
  margin-top: 15px;
}
h2 svg {
  color: var(--sim);
}
.chave,
ul {
  background: #f4f7f6;
  border-radius: 12px;
}
.chave i {
  width: 46px;
  height: 26px;
}
.chave i:after {
  inset: 3px;
  width: 20px;
  height: 20px;
}
.chave[aria-checked='true'] i:after {
  transform: translateX(20px);
}
.blocos {
  align-items: start;
  gap: 18px;
}
@media (min-width: 1000px) {
  .blocos {
    grid-template-columns: repeat(3, 1fr);
  }
}
@media (max-width: 1150px) {
  section {
    padding: 16px;
  }
  .dupla {
    grid-template-columns: 1fr;
  }
}
@media (max-width: 999.98px) {
  .blocos {
    gap: 12px;
  }
  section {
    gap: 10px;
    padding: 15px;
    font-size: 15px;
  }
  .chave {
    min-height: 48px;
    padding: 8px 12px;
    font-size: 16px;
  }
  h2:not(:first-child) {
    border-top: 1px solid var(--linha);
    padding-top: 14px;
    margin-top: 4px;
  }
  .dupla {
    grid-template-columns: 1.4fr 1fr;
  }
}
</style>
