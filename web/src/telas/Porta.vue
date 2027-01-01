<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Falha, guardarSelo, pedir } from '@/base/api'
import { MARCA } from '@/base/estado'
import Simbolo from '@/componentes/Simbolo.vue'
const rota = useRoute()
const ir = useRouter()
const comecando = rota.path === '/comecar'
const v = ref({ codigo: comecando ? location.hash.slice(1) : '', nome: '', email: '', senha: '' })
if (location.hash) history.replaceState(history.state, '', location.pathname)
const veioCodigo = !!v.value.codigo
const erro = ref<Falha | null>(null)
const indo = ref(false)
const exemplo = ref<{ email: string; senha: string } | null>(null)
void pedir<{ pronto: boolean; exemplo?: { email: string; senha: string } }>('GET', '/estado').then(
  (e) => {
    exemplo.value = e.exemplo ?? null
    if (!e.pronto && !comecando) void ir.replace('/comecar')
    if (e.pronto && comecando) void ir.replace('/entrar')
  },
  () => {},
)
async function entrar(dados: object) {
  indo.value = true
  erro.value = null
  try {
    guardarSelo((await pedir<{ selo: string }>('POST', comecando ? '/comecar' : '/entrar', dados)).selo)
    const volta = String(rota.query.volta ?? '/')
    await ir.replace(comecando ? '/conexoes?primeiro=1' : volta.startsWith('/') && !volta.startsWith('//') ? volta : '/')
  } catch (e) {
    erro.value = e instanceof Falha ? e : new Falha(-1, 'Deu erro. Tente de novo.')
  } finally {
    indo.value = false
  }
}
</script>
<template>
  <main class="porta">
    <form @submit.prevent="entrar(v)">
      <p class="marca">
        <Simbolo :tamanho="52" /><b>{{ MARCA }}</b>
      </p>
      <h1>{{ comecando ? 'Crie a sua entrada' : 'Seus agentes perguntam, você decide' }}</h1>
      <template v-if="comecando">
        <label v-if="!veioCodigo" class="campo"
          ><span>Código</span
          ><input v-model="v.codigo" autocomplete="off" required placeholder="Está na janela que ligou o painel"
        /></label>
        <label class="campo"><span>Seu nome</span><input v-model="v.nome" autocomplete="name" required /></label>
      </template>
      <label class="campo"
        ><span>E-mail</span><input v-model="v.email" type="email" autocomplete="username" required
      /></label>
      <label class="campo"
        ><span>Senha</span
        ><input
          v-model="v.senha"
          type="password"
          :autocomplete="comecando ? 'new-password' : 'current-password'"
          required
          minlength="8"
      /></label>
      <p v-if="erro" class="erro" role="alert">{{ erro.message }}</p>
      <button class="botao" :disabled="indo">{{ comecando ? 'Criar e entrar' : 'Entrar' }}</button>
      <button v-if="exemplo" type="button" class="botao claro" :disabled="indo" @click="entrar(exemplo)">
        Ver o exemplo
      </button>
    </form>
  </main>
</template>
<style scoped>
.porta {
  display: grid;
  place-items: center;
  min-height: 100svh;
  padding: 24px 20px;
}
form {
  display: grid;
  gap: 16px;
  width: min(420px, 100%);
}
.marca {
  display: flex;
  align-items: center;
  gap: 12px;
  font: 850 1.75rem/1 var(--titulo);
}
h1 {
  margin-bottom: 8px;
}
.botao {
  min-height: 56px;
}
</style>
