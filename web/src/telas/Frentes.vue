<script setup lang="ts">
import {
  PhArchive,
  PhCheck,
  PhDotsThree,
  PhArrowRight,
  PhArrowCounterClockwise,
  PhPauseCircle,
  PhCheckCircle,
  PhPulse,
  PhWifiSlash,
  PhCaretDown,
  PhHandPointing,
  PhMinusCircle,
} from '@phosphor-icons/vue'
import { ref, computed } from 'vue'
import { agora, esperando, painel, arquivarFrente, mudarFrente, avisar, recados } from '@/base/estado'
import { ha, quando, plural } from '@/base/formato'
import type { Frente } from '@/base/tipos'
import IconeFrente from '@/componentes/IconeFrente.vue'
import Folha from '@/componentes/Folha.vue'
const icones = 'video som cubo loja dinheiro conversa texto globo codigo servidor escudo raio estudo pasta'.split(' ')
const cores = ['Azul', 'Laranja', 'Verde', 'Rosa', 'Mostarda', 'Violeta', 'Oliva', 'Cinza']
const estados = {
  rodando: ['Rodando', PhPulse],
  parado: ['Parado', PhPauseCircle],
  pronto: ['Pronto', PhCheckCircle],
  sem: ['Sem sinal', PhWifiSlash],
  voce: ['Esperando você', PhHandPointing],
  quieto: ['Sem andamento', PhMinusCircle],
} as const
const arquivo = ref(false)
const filtro = ref('')
const editor = ref<Frente>()
const ocupado = ref(false)
const falha = ref('')
const todas = computed(() =>
  (painel.value?.frentes ?? []).map((f) => {
    const quantas = esperando.value.filter((p) => p.frente === f.id).length
    // Quem nunca contou o andamento não está "sem sinal": ou espera por ele, ou só ficou quieto.
    const situacao: keyof typeof estados = !f.estado
      ? quantas
        ? 'voce'
        : 'quieto'
      : f.estado === 'rodando' && agora.value - Math.max(f.vistoEm ?? 0, f.atualizadaEm) > 10800000
        ? 'sem'
        : f.estado
    return { ...f, quantas, situacao }
  }),
)
const comPendencias = computed(
  () =>
    !!editor.value &&
    painel.value?.perguntas.some(
      (p) => p.frente === editor.value?.id && ['aberta', 'adiada', 'explicando'].includes(p.estado),
    ),
)
const lista = computed(() =>
  todas.value
    .filter((f) => f.arquivada === arquivo.value && (!filtro.value || f.situacao === filtro.value))
    .sort((a, b) => b.quantas - a.quantas || b.atualizadaEm - a.atualizadaEm),
)
async function salvar(arquivar = false) {
  const f = editor.value
  if (!f || ocupado.value) return
  ocupado.value = true
  const ok = arquivar
    ? await arquivarFrente(f.id, !f.arquivada)
    : await mudarFrente(f.id, { nome: f.nome.trim(), icone: f.icone, cor: f.cor })
  ocupado.value = false
  if (!ok) {
    falha.value = recados[0]?.texto || 'Não foi possível salvar.'
    return
  }
  editor.value = undefined
  if (arquivar)
    avisar(f.arquivada ? 'Frente restaurada' : 'Frente arquivada', 'certo', {
      nome: 'Desfazer',
      fazer: () => void arquivarFrente(f.id, f.arquivada),
    })
  else avisar('Frente atualizada')
}
</script>
<template>
  <main class="pagina entra">
    <header>
      <h1>Frentes</h1>
      <label class="filtro"
        ><span>{{ filtro ? estados[filtro as keyof typeof estados][0] : 'Todos os estados' }}</span
        ><PhCaretDown /><select v-model="filtro" aria-label="Estado">
          <option value="">Todos os estados</option>
          <option v-for="([n], k) in estados" :key="k" :value="k">{{ n }}</option>
        </select></label
      >
    </header>
    <div class="segmentos">
      <button
        v-for="a in [false, true]"
        :key="String(a)"
        :aria-pressed="arquivo === a"
        @click="(arquivo = a, filtro = '')"
      >
        <PhArchive v-if="a" />{{ a ? 'Arquivadas' : 'Ativas' }}
        <small>{{ todas.filter((f) => f.arquivada === a).length }}</small>
      </button>
    </div>
    <div v-if="!painel" class="osso" />
    <div v-else-if="!lista.length" class="vazio bloco">
      Nenhuma frente {{ filtro ? 'nesse estado' : arquivo ? 'arquivada' : 'ativa' }}.
    </div>
    <section v-else class="bloco">
      <div class="grade rotulo">
        <span>Projeto</span><span>Estado</span><span>Última atividade</span><span>Atualização</span><span>Para decidir</span>
      </div>
      <article v-for="f in lista" :key="f.id" class="grade">
        <div class="nome">
          <span class="selo" :class="'f' + f.cor"><IconeFrente :nome="f.icone" :tamanho="22" /></span>
          <div>
            <b>{{ f.nome }}</b
            ><small>{{ f.agente }}</small>
          </div>
        </div>
        <span class="status" :class="f.situacao"
          ><component :is="estados[f.situacao][1]" :size="18" weight="bold" />{{ estados[f.situacao][0] }}</span
        >
        <p :class="{ fraco: !f.texto }">{{ f.texto || 'O agente ainda não contou nada' }}</p>
        <time :title="quando(f.atualizadaEm, agora)">{{ ha(f.atualizadaEm, agora) }}</time>
        <RouterLink v-if="f.quantas" class="link" :to="{ path: '/', query: { frente: f.id } }"
          >{{ plural(f.quantas, 'pergunta', 'perguntas') }} <PhArrowRight weight="bold"
        /></RouterLink>
        <span v-else class="nada">Em dia</span>
        <button
          class="icone"
          :aria-label="'Editar ' + f.nome"
          @click="(editor = { ...f }, falha = '')"
        >
          <PhDotsThree :size="25" weight="bold" />
        </button>
      </article>
    </section>
    <Folha v-if="editor" titulo="Editar frente" @fechar="editor = undefined">
      <form class="pilha" @submit.prevent="salvar()">
        <label class="campo"><span>Nome</span><input v-model="editor.nome" required maxlength="60" /></label>
        <b>Ícone</b>
        <div class="opcoes" :class="'f' + editor.cor">
          <button
            v-for="i in icones"
            :key="i"
            type="button"
            class="icone"
            :aria-label="i"
            :aria-pressed="editor.icone === i"
            @click="editor.icone = i"
          >
            <IconeFrente :nome="i" :tamanho="23" />
          </button>
        </div>
        <b>Cor</b>
        <div class="opcoes">
          <button
            v-for="(cor, i) in cores"
            :key="i"
            type="button"
            class="icone"
            :class="'f' + i"
            :aria-label="cor"
            :aria-pressed="editor.cor === i"
            @click="editor.cor = i"
          >
            <i><PhCheck v-if="editor.cor === i" weight="bold" /></i>
          </button>
        </div>
        <p v-if="falha" class="erro">{{ falha }}</p>
        <button class="botao" :disabled="ocupado || !editor.nome.trim()">Salvar alterações</button>
        <p v-if="!editor.arquivada && comPendencias" class="fraco menor">
          Resolva ou dispense as perguntas pendentes para arquivar.
        </p>
        <button type="button" class="link" :disabled="ocupado || (!editor.arquivada && comPendencias)" @click="salvar(true)">
          <component :is="editor.arquivada ? PhArrowCounterClockwise : PhArchive" :size="20" />{{
            editor.arquivada ? 'Restaurar' : 'Arquivar'
          }}
          frente
        </button>
      </form>
    </Folha>
  </main>
</template>
<style scoped>
.grade {
  display: grid;
  align-items: center;
  grid-template-columns: minmax(180px, 1.3fr) 158px minmax(180px, 2fr) 116px 137px 44px;
  padding: 17px 18px 17px 25px;
  gap: 15px;
}
.rotulo {
  background: #f9fbfa;
  border-radius: var(--raio) var(--raio) 0 0;
  font-size: 12px;
}
.rotulo span:nth-child(4),
time {
  text-align: right;
  padding-right: 14px;
}
.rotulo span:nth-child(5),
.nada {
  text-align: center;
}
article {
  border-top: 1px solid var(--linha);
}
.nome,
.status {
  display: flex;
  align-items: center;
  gap: 12px;
}
.nome b {
  font-size: 17px;
}
small {
  display: block;
  color: var(--tinta-2);
  font-size: 14px;
}
p,
time,
.nada {
  color: var(--tinta-2);
}
.status {
  gap: 6px;
  white-space: nowrap;
  font-weight: 640;
  font-size: 15px;
  justify-self: start;
}
.rodando {
  color: #08684e;
}
.quieto {
  color: var(--tinta-2);
}
.voce,
.parado {
  color: #904b0d;
}
.sem {
  color: #a33426;
}
.pronto {
  color: #315d9a;
}
article .link {
  background: var(--sim-claro);
  font-size: 15px;
}
article .link:hover {
  background: #cdefe1;
}
.opcoes {
  display: flex;
  gap: 2px;
  flex-wrap: wrap;
}
.opcoes button[aria-pressed='true'] {
  background: var(--suave);
  box-shadow: inset 0 0 0 2px var(--cor);
  color: var(--cor);
}
i {
  display: grid;
  place-items: center;
  width: 27px;
  height: 27px;
  border-radius: 50%;
  background: var(--cor);
  color: #fff;
}
@media (max-width: 999.98px) {
  .pagina {
    grid-template-columns: 1fr auto;
    gap: 12px 6px;
  }
  .pagina header {
    grid-area: 1 / 2;
  }
  .filtro {
    max-width: 43vw;
    padding-inline: 9px;
    font-size: 14px;
  }
  .segmentos {
    flex-wrap: nowrap;
    gap: 2px;
  }
  .segmentos button {
    font-size: 14px;
    padding-inline: 7px;
    gap: 4px;
  }
  .segmentos svg,
  .rotulo {
    display: none;
  }
  .pagina > :is(.bloco, .osso) {
    grid-column: 1 / -1;
  }
  .grade {
    grid-template-columns: minmax(0, 1fr) auto 44px;
    gap: 7px 5px;
    padding: 12px 10px 10px 14px;
  }
  article:first-of-type {
    border: 0;
  }
  .nome {
    gap: 10px;
  }
  .nome b {
    font-size: 16px;
  }
  time {
    grid-area: 1 / 2;
    padding: 0;
    font-size: 14px;
  }
  article > .icone {
    grid-area: 1 / 3;
  }
  p {
    grid-area: 2 / 1 / 3 / -1;
    font-size: 15px;
  }
  .status {
    grid-area: 3 / 1;
    font-size: 14px;
  }
  article .link,
  .nada {
    grid-area: 3 / 2 / 4 / -1;
    justify-self: end;
    font-size: 14px;
    padding-inline: 9px;
  }
}
@media (max-width: 350px) {
  .pagina {
    grid-template-columns: minmax(0, 1fr);
  }
  .pagina header {
    grid-area: auto;
  }
  .filtro {
    max-width: 100%;
    width: 100%;
  }
}
@media (min-width: 1000px) and (max-height: 760px) {
  .pagina {
    gap: 16px;
    padding-top: 20px;
  }
  .grade {
    padding-block: 10px;
  }
  .rotulo {
    padding-block: 12px;
  }
  .nome b {
    font-size: 16px;
  }
}
</style>
