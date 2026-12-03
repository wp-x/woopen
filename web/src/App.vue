<template>
  <div class="noise-bg" aria-hidden="true"></div>
  <div class="cyber-grid" aria-hidden="true"></div>
  <router-view />
  <GlobalToast />
</template>

<script setup lang="ts">
import { watchEffect, onMounted, onUnmounted } from 'vue'
import GlobalToast from './components/GlobalToast.vue'
import { useUIStore } from './stores/ui'
import { mountWarmTooltips } from './utils/motion'

const uiStore = useUIStore()
let cleanupTooltips: (() => void) | null = null

watchEffect(() => {
  if (typeof document === 'undefined') return
  document.body.classList.toggle('bg-minimal', uiStore.gridMinimal)
  document.body.classList.toggle('reduce-motion', uiStore.reduceMotion)
})

onMounted(() => {
  cleanupTooltips = mountWarmTooltips()
})

onUnmounted(() => {
  cleanupTooltips?.()
  cleanupTooltips = null
})
</script>
