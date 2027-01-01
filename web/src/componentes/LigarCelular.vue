<script setup lang="ts">
// Liga o aplicativo do celular a este computador: QR Code, código para colar ou
// código curto para digitar. Os três são o mesmo convite.
import { PhAndroidLogo, PhCheck, PhCheckCircle, PhCopy } from '@phosphor-icons/vue'
import { computed, onBeforeUnmount, ref } from 'vue'
import { pedir } from '@/base/api'
import { agora, avisar } from '@/base/estado'
import type { Eu } from '@/base/tipos'
import Folha from './Folha.vue'
interface Convite {
  convite: { texto: string; endereco: string; codigo: string; ate: number; pelaPonte: boolean }
  lado: number
  desenho: string
}
const props = defineProps<{ eu: Eu }>()
const emit = defineEmits<{ fechar: [] }>()
const convite = ref<Convite>()
const erro = ref('')
const copiado = ref(false)
const ligou = ref('')
const antes = new Set(props.eu.celulares.map((c) => c.id))
const venceu = computed(() => !!convite.value && convite.value.convite.ate < agora.value)
async function gerar() {
  erro.value = ''
  convite.value = undefined
  try {
    convite.value = await pedir<Convite>('POST', '/celulares/ligar')
  } catch (e) {
    erro.value = e instanceof Error ? e.message : 'Não deu para gerar o código.'
  }
}
void gerar()
const relogio = setInterval(() => {
  if (document.hidden || ligou.value || !convite.value) return
  pedir<Eu>('GET', '/eu')
    .then((e) => (ligou.value = e.celulares.find((c) => !antes.has(c.id))?.nome ?? ''))
    .catch(() => {})
}, 2000)
onBeforeUnmount(() => clearInterval(relogio))
async function copiar() {
  try {
    await navigator.clipboard.writeText(convite.value!.convite.texto)
    copiado.value = true
    setTimeout(() => (copiado.value = false), 2100)
  } catch {
    avisar('Selecione o código e copie manualmente.', 'erro')
  }
}
</script>
<template>
  <Folha :titulo="ligou ? 'Celular ligado' : 'Ligar celular'" @fechar="emit('fechar')">
    <div v-if="ligou" class="pronto">
      <PhCheckCircle :size="64" weight="duotone" />
      <p>
        <b>{{ ligou }}</b> já fala com este computador. No celular, entre com seu e-mail e sua senha.
      </p>
      <button class="botao" @click="emit('fechar')">Concluir</button>
    </div>
    <template v-else>
      <a v-if="eu.temApk" class="botao claro" href="/aplicativo.apk" download
        ><PhAndroidLogo :size="22" weight="duotone" />Baixar o aplicativo (APK)</a
      >
      <p v-if="erro" class="erro" role="alert">{{ erro }}</p>
      <button v-if="erro || venceu" class="botao" @click="gerar">Gerar outro código</button>
      <template v-if="!erro && !venceu">
        <p>Abra o aplicativo no celular e leia este código.<template v-if="convite && !convite.convite.pelaPonte"> Os dois precisam estar no mesmo Wi-Fi.</template></p>
        <div class="qr" :class="{ osso: !convite }">
          <svg
            v-if="convite"
            :viewBox="`-3 -3 ${convite.lado + 6} ${convite.lado + 6}`"
            role="img"
            aria-label="QR Code para ligar o celular"
            shape-rendering="crispEdges"
          >
            <path :d="convite.desenho" />
          </svg>
        </div>
        <template v-if="convite">
          <button class="botao claro" @click="copiar">
            <component :is="copiado ? PhCheck : PhCopy" :size="20" />{{ copiado ? 'Copiado' : 'Copiar o código' }}
          </button>
          <dl v-if="convite.convite.endereco">
            <dt>Para digitar no celular, no mesmo Wi-Fi</dt>
            <dd class="numero">{{ convite.convite.endereco }}</dd>
            <dd class="numero">{{ convite.convite.codigo }}</dd>
          </dl>
          <p class="fraco">Vale por 10 minutos e liga um celular só.</p>
        </template>
      </template>
    </template>
  </Folha>
</template>
<style scoped>
.qr {
  justify-self: center;
  width: min(272px, 72vw);
  aspect-ratio: 1;
  border-radius: 18px;
  background: #fff;
  border: 1px solid var(--linha);
  overflow: hidden;
}
.qr svg {
  display: block;
  width: 100%;
}
.qr path {
  fill: #13212e;
}
dl {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 4px 12px;
  margin: 0;
  padding: 12px 16px;
  border-radius: 12px;
  background: #f4f7f6;
}
dt {
  grid-column: 1 / -1;
  color: var(--tinta-2);
  font-size: 14px;
}
dd {
  margin: 0;
  font-weight: 700;
  font-size: 17px;
}
dd + dd {
  text-align: right;
}
.pronto {
  display: grid;
  justify-items: center;
  gap: 16px;
  text-align: center;
}
.pronto svg {
  color: var(--sim);
}
.pronto .botao {
  width: 100%;
}
</style>
