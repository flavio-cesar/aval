<script setup lang="ts">
import { PhBooks, PhChatCircleDots, PhCode, PhCoins, PhCube, PhFilmSlate, PhFolder, PhGlobe, PhHardDrives, PhLightning, PhMicrophone, PhShieldCheck, PhStorefront, PhTextAlignLeft } from '@phosphor-icons/vue'
import type { Component } from 'vue'
defineProps<{ nome: string; tamanho?: number }>()
const mapa: Record<string, Component> = { video: PhFilmSlate, som: PhMicrophone, cubo: PhCube, loja: PhStorefront, dinheiro: PhCoins, conversa: PhChatCircleDots, texto: PhTextAlignLeft, globo: PhGlobe, codigo: PhCode, servidor: PhHardDrives, escudo: PhShieldCheck, raio: PhLightning, estudo: PhBooks, pasta: PhFolder }
</script>
<template><component :is="mapa[nome] ?? PhFolder" :size="tamanho ?? 20" weight="fill" aria-hidden="true" /></template>
