<script setup lang="ts">
import { PhTray, PhClockCounterClockwise, PhGear, PhSquaresFour, PhPlugsConnected, PhWifiSlash } from '@phosphor-icons/vue'
import { computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { confirmarInscricao, usarVersaoNova, versaoNova } from '@/base/ajudante'
import { largo } from '@/base/largura'
import { saida } from '@/base/api'
import { abrir, avisar, desligar, esperando, esquecer, ligarAoVivo, MARCA, semRede, carregar } from '@/base/estado'
import Recados from '@/componentes/Recados.vue'
import Simbolo from '@/componentes/Simbolo.vue'
import Entrega from '@/componentes/Entrega.vue'
const rota = useRoute()
const ir = useRouter()
const dentro = computed(() => !!rota.name && !rota.meta.fora)
const foco = computed(() => !!rota.params.id)
saida.aoPerder = () => {
  if (rota.meta.fora) return
  desligar()
  esquecer()
  void ir.replace({ path: '/entrar', query: rota.path === '/' ? {} : { volta: rota.path } })
}
abrir.valor = (id) => void ir.push('/p/' + id)
watch(dentro, (v) => (v ? (ligarAoVivo(), void confirmarInscricao()) : desligar()), { immediate: true })
watch(versaoNova, (v) => v && avisar('Tem uma versão nova', 'certo', { nome: 'Atualizar', fazer: usarVersaoNova }))
const itens = [
  { para: '/', nome: 'Fila', icone: PhTray },
  { para: '/frentes', nome: 'Frentes', icone: PhSquaresFour },
  { para: '/historico', nome: 'Histórico', icone: PhClockCounterClockwise },
  { para: '/conexoes', nome: 'Conexões', icone: PhPlugsConnected },
  { para: '/ajustes', nome: 'Ajustes', icone: PhGear },
]
const tituloMovel = computed(() => itens.find((item) => item.para === rota.path)?.nome)
const nesta = (p: string) => (p === '/' ? rota.meta.tela === 'mesa' : rota.path === p)
</script>
<template>
  <div :class="{ dentro, foco, mesa: rota.meta.tela === 'mesa' }">
    <header v-if="dentro && (!foco || largo)" class="topo">
      <div class="miolo">
        <RouterLink v-if="largo || rota.meta.tela === 'mesa'" to="/" class="marca"><Simbolo :tamanho="39" />{{ MARCA }}</RouterLink>
        <h1 v-else class="titulo-movel">
          <RouterLink to="/" aria-label="Fila"><Simbolo :tamanho="34" /></RouterLink>{{ tituloMovel }}
        </h1>
        <nav aria-label="Principal">
          <RouterLink
            v-for="i in itens"
            :key="i.para"
            :to="i.para"
            class="item"
            :class="{ ativa: nesta(i.para) }"
            :aria-current="nesta(i.para) ? 'page' : undefined"
          >
            <component :is="i.icone" :size="22" :weight="nesta(i.para) ? 'fill' : 'regular'" aria-hidden="true" />
            <span>{{ i.nome }}<span v-if="i.para === '/conexoes'" class="pc"> MCP</span></span>
            <b v-if="i.para === '/' && esperando.length">{{ esperando.length }}</b>
          </RouterLink>
        </nav>
        <Entrega />
      </div>
    </header>
    <button v-if="dentro && semRede" class="offline" @click="carregar">
      <PhWifiSlash :size="19" />Sem conexão. Tentar de novo
    </button>
    <Recados :em-linha="foco" />
    <div class="palco">
      <RouterView v-slot="{ Component }"
        ><component :is="Component" :key="String(rota.meta.tela ?? rota.name)"
      /></RouterView>
    </div>
  </div>
</template>
<style scoped>
.dentro {
  padding-top: env(safe-area-inset-top);
}
.mesa {
  display: flex;
  height: 100dvh;
  flex-direction: column;
}
.mesa .palco {
  flex: 1;
  min-height: 0;
}
.topo {
  background: white;
  border-bottom: 1px solid var(--linha);
}
.miolo {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: clamp(66px, 8vh, 80px);
  max-width: var(--largura);
  margin: auto;
  padding: 0 var(--margem);
  gap: 12px;
}
.marca {
  display: flex;
  align-items: center;
  gap: 7px;
  min-height: 44px;
  font: 810 27px var(--titulo);
  letter-spacing: -0.055em;
}
nav,
.item,
.offline {
  display: flex;
  align-items: center;
  justify-content: center;
}
nav {
  height: 100%;
  gap: clamp(8px, 1.7vw, 32px);
}
.item {
  height: 100%;
  gap: 8px;
  font-weight: 620;
  color: var(--tinta-2);
  position: relative;
  padding: 0 5px;
}
.item:hover,
.ativa {
  color: var(--sim);
}
.ativa:after {
  content: '';
  position: absolute;
  bottom: -1px;
  inset-inline: 0;
  height: 3px;
  border-radius: 4px;
  background: currentColor;
  animation: subir 0.22s;
}
.item b {
  padding: 1px 7px;
  border-radius: 12px;
  font-size: 14px;
  color: var(--sim);
  background: var(--sim-claro);
}
.offline {
  min-height: 44px;
  background: var(--alerta-claro);
  gap: 8px;
  width: 100%;
  color: #723d07;
}
@media (max-width: 999.98px) {
  .miolo {
    height: 59px;
    padding: 0 14px;
  }
  .titulo-movel {
    display: flex;
    align-items: center;
    gap: 2px;
    font-size: 23px;
  }
  .titulo-movel a {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    margin-left: -5px;
  }
  .miolo :deep(.entrega) {
    padding-inline: 11px;
    gap: 6px;
    font-size: 14px;
  }
  .miolo :deep(.link) {
    font-size: 14px;
    padding: 0;
  }
  .mesa .item.ativa b {
    display: none;
  }
  .dentro:not(.foco) {
    padding-bottom: calc(64px + env(safe-area-inset-bottom));
  }
  .foco .topo,
  .pc {
    display: none;
  }
  .marca {
    font-size: 24px;
  }
  nav {
    position: fixed;
    z-index: 10;
    inset: auto 0 0;
    height: auto;
    padding-bottom: env(safe-area-inset-bottom);
    background: white;
    border-top: 1px solid var(--linha);
    gap: 0;
  }
  .item {
    height: 64px;
    flex: 1;
    flex-direction: column;
    font-size: 12px;
    padding: 0;
    gap: 3px;
  }
  .ativa:after {
    inset: 0 25% auto;
  }
  .item b {
    position: absolute;
    top: 3px;
    left: 55%;
    font-size: 11px;
    padding: 1px 5px;
    background: var(--sim);
    color: white;
  }
}
</style>
