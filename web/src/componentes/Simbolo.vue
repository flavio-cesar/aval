<script setup lang="ts">
defineProps<{ tamanho?: number }>()
</script>
<template>
  <!-- A ficha com orelha, com o visto recortado nela. -->
  <svg :width="tamanho ?? 36" :height="tamanho ?? 36" viewBox="0 0 48 48" aria-hidden="true">
    <path
      fill="var(--sim)"
      d="M4 13a7 7 0 0 1 7-7h11.2a7 7 0 0 1 5.6 2.8l2.3 3.1a3 3 0 0 0 2.4 1.2H37a7 7 0 0 1 7 7V35a7 7 0 0 1-7 7H11a7 7 0 0 1-7-7Z"
    />
    <path
      fill="none"
      stroke="#c5ffb8"
      stroke-width="5"
      stroke-linecap="round"
      stroke-linejoin="round"
      d="m15 27.5 6.4 6.3L33.5 21"
    />
  </svg>
</template>
