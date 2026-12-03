<template>
  <div class="toast-container" aria-live="polite">
    <Transition name="brutal-toast">
      <div
        v-if="uiStore.toast.show"
        :key="uiStore.toast.id"
        class="toast-box"
        :class="[uiStore.toast.type, { 'is-paused': uiStore.toast.paused }]"
        @mouseenter="uiStore.pauseToast()"
        @mouseleave="uiStore.resumeToast()"
      >
        <div class="toast-content">
          <div class="toast-stamp" :class="uiStore.toast.type" aria-hidden="true">
            <svg v-if="uiStore.toast.type === 'success'" viewBox="0 0 20 20" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="square">
              <path d="M4 10.5l4 4L16.5 6" />
            </svg>
            <svg v-else-if="uiStore.toast.type === 'warning'" viewBox="0 0 20 20" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="square">
              <path d="M10 3L18 17H2L10 3z" />
              <path d="M10 8.2v3.6" />
              <circle cx="10" cy="14.3" r="0.8" fill="currentColor" />
            </svg>
            <svg v-else viewBox="0 0 20 20" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="square">
              <path d="M5 5l10 10M15 5L5 15" />
            </svg>
          </div>

          <div class="toast-text">
            <div class="toast-title-row">
              <span class="toast-title">{{ uiStore.toast.title }}</span>
              <span v-if="uiStore.toast.paused" class="toast-paused-pill">PAUSED</span>
            </div>
            <div class="toast-desc">{{ uiStore.toast.message }}</div>
          </div>

          <button
            v-if="uiStore.toast.actionLabel"
            type="button"
            class="toast-action-btn"
            @click="uiStore.triggerToastAction()"
          >
            {{ uiStore.toast.actionLabel }}
          </button>

          <button
            type="button"
            class="toast-close-btn"
            aria-label="关闭通知"
            @click="uiStore.hideToast()"
          >
            <svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="square">
              <path d="M3 3l10 10M13 3L3 13" />
            </svg>
          </button>
        </div>

        <div class="toast-progress">
          <div
            class="toast-bar"
            :class="uiStore.toast.type"
            :style="barStyle"
          ></div>
        </div>
      </div>
    </Transition>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useUIStore } from '../stores/ui'

const uiStore = useUIStore()

const barStyle = computed(() => {
  const duration = Math.max(100, uiStore.toast.duration || 3200)
  return {
    animationDuration: `${duration}ms`,
    animationPlayState: uiStore.toast.paused ? 'paused' : 'running'
  }
})
</script>

<style scoped>
.toast-container {
  position: fixed;
  top: 18px;
  left: 50%;
  transform: translateX(-50%);
  z-index: 11000;
  pointer-events: none;
  max-width: calc(100vw - 24px);
}

.toast-box {
  background: var(--surface-window, #ffffff);
  border: var(--border-4, 4px solid #000000);
  box-shadow: 7px 7px 0 var(--ink-primary, #000000);
  min-width: 360px;
  max-width: 520px;
  display: flex;
  flex-direction: column;
  pointer-events: auto;
}

.toast-content {
  padding: 12px 14px;
  display: flex;
  align-items: center;
  gap: 12px;
}

.toast-stamp {
  width: 34px;
  height: 34px;
  border: 2px solid var(--ink-primary, #000);
  box-shadow: 2px 2px 0 var(--ink-primary, #000);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.toast-stamp.success {
  background: var(--acid-lime, #ccff00);
  color: var(--ink-primary, #000);
}

.toast-stamp.warning {
  background: var(--acid-amber, #ffb800);
  color: var(--ink-primary, #000);
}

.toast-stamp.error {
  background: var(--signal-red, #ff2a2a);
  color: var(--pure-white, #fff);
}

.toast-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
  flex: 1;
}

.toast-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.toast-title {
  font-weight: 900;
  font-size: 14px;
  letter-spacing: 0.02em;
  color: var(--ink-primary, #000);
}

.toast-paused-pill {
  font-family: var(--font-mono);
  font-size: 10px;
  font-weight: 900;
  padding: 1px 6px;
  background: var(--ink-primary, #000);
  color: var(--acid-amber, #ffb800);
}

.toast-desc {
  font-family: var(--font-mono);
  font-size: 12px;
  color: var(--ink-secondary, #383838);
  margin-top: 2px;
  word-break: break-word;
}

.toast-action-btn {
  background: var(--acid-cyan, #00f0ff);
  color: var(--ink-primary, #000);
  border: 2px solid var(--ink-primary, #000);
  box-shadow: 2px 2px 0 var(--ink-primary, #000);
  font-family: var(--font-mono);
  font-size: 11px;
  font-weight: 900;
  padding: 5px 10px;
  cursor: pointer;
  white-space: nowrap;
}

.toast-action-btn:hover {
  background: var(--acid-lime, #ccff00);
}

.toast-close-btn {
  background: var(--surface-subtle, #f4f4f0);
  color: var(--ink-primary, #000);
  border: 2px solid var(--ink-primary, #000);
  width: 28px;
  height: 28px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  flex-shrink: 0;
  transition: background-color 120ms var(--ease-out), color 120ms var(--ease-out);
}

.toast-close-btn:hover {
  background: var(--ink-primary, #000);
  color: var(--pure-white, #fff);
}

.toast-progress {
  height: 6px;
  width: 100%;
  background: var(--surface-terminal, #111113);
  border-top: 2px solid var(--ink-primary, #000);
  overflow: hidden;
}

.toast-bar {
  height: 100%;
  width: 100%;
  transform-origin: left center;
  animation-name: toast-countdown;
  animation-timing-function: linear;
  animation-fill-mode: forwards;
}

.toast-bar.success {
  background: var(--acid-lime, #ccff00);
}

.toast-bar.warning {
  background: var(--acid-amber, #ffb800);
}

.toast-bar.error {
  background: var(--signal-red, #ff2a2a);
}

@keyframes toast-countdown {
  from {
    transform: scaleX(1);
  }
  to {
    transform: scaleX(0);
  }
}

/* #016 Blur-clear entrance & snappy ease-in exit */
.brutal-toast-enter-active {
  transition:
    transform var(--dur-panel, 260ms) var(--ease-out-strong),
    opacity var(--dur-panel, 260ms) var(--ease-out-strong),
    filter var(--dur-panel, 260ms) var(--ease-out-strong);
}

.brutal-toast-leave-active {
  transition:
    transform var(--dur-exit, 160ms) var(--ease-in),
    opacity var(--dur-exit, 160ms) var(--ease-in);
}

.brutal-toast-enter-from {
  opacity: 0;
  transform: translateY(-18px) scale(0.96);
  filter: blur(4px);
}

.brutal-toast-leave-to {
  opacity: 0;
  transform: translateY(-12px) scale(0.97);
}

@media (max-width: 768px) {
  .toast-container {
    top: calc(12px + var(--safe-area-top, 0px));
    left: 12px;
    right: 12px;
    transform: none;
    max-width: none;
  }

  .toast-box {
    min-width: 0;
    width: 100%;
    box-shadow: 4px 4px 0 var(--ink-primary, #000);
  }

  .toast-close-btn {
    width: 34px;
    height: 34px;
  }
}
</style>
