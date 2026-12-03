<template>
  <div
    ref="containerRef"
    class="seg-control"
    :class="[`size-${size}`, { 'is-block': block }]"
    role="radiogroup"
  >
    <div class="seg-glider" :style="gliderStyle" aria-hidden="true"></div>
    <button
      v-for="(opt, idx) in options"
      :key="opt.value"
      :ref="(el) => setBtnRef(el, idx)"
      type="button"
      role="radio"
      :aria-checked="modelValue === opt.value"
      :disabled="opt.disabled"
      class="seg-btn"
      :class="{ active: modelValue === opt.value }"
      @click="select(opt)"
    >
      <span class="seg-label">{{ opt.label }}</span>
      <span v-if="opt.badge !== undefined && opt.badge !== ''" class="seg-badge">{{ opt.badge }}</span>
    </button>
  </div>
</template>

<script setup lang="ts">
import { ref, watch, nextTick, onMounted, onUnmounted, type ComponentPublicInstance } from 'vue'

export interface SegmentedOption {
  value: string
  label: string
  badge?: string | number
  disabled?: boolean
}

const props = withDefaults(
  defineProps<{
    modelValue: string
    options: SegmentedOption[]
    size?: 'sm' | 'md'
    block?: boolean
  }>(),
  {
    size: 'md',
    block: false
  }
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
}>()

const containerRef = ref<HTMLElement | null>(null)
const btnRefs = ref<Array<HTMLButtonElement | null>>([])
const gliderStyle = ref<Record<string, string>>({
  opacity: '0',
  width: '0px',
  transform: 'translateX(0px)'
})

let resizeObserver: ResizeObserver | null = null

function setBtnRef(el: Element | ComponentPublicInstance | null, idx: number) {
  btnRefs.value[idx] = el instanceof HTMLButtonElement ? el : null
}

function updateGlider() {
  const activeIdx = props.options.findIndex((o) => o.value === props.modelValue)
  const target = activeIdx >= 0 ? btnRefs.value[activeIdx] : null
  if (!target) {
    gliderStyle.value = { opacity: '0', width: '0px', transform: 'translateX(0px)' }
    return
  }
  gliderStyle.value = {
    opacity: '1',
    width: `${target.offsetWidth}px`,
    transform: `translateX(${target.offsetLeft}px)`
  }
}

function select(opt: SegmentedOption) {
  if (opt.disabled || opt.value === props.modelValue) return
  emit('update:modelValue', opt.value)
}

watch(
  () => [props.modelValue, props.options.map((o) => `${o.value}:${o.label}:${o.badge ?? ''}`).join('|')],
  async () => {
    await nextTick()
    updateGlider()
  },
  { flush: 'post' }
)

onMounted(async () => {
  await nextTick()
  updateGlider()
  if (typeof ResizeObserver !== 'undefined' && containerRef.value) {
    resizeObserver = new ResizeObserver(() => {
      updateGlider()
    })
    resizeObserver.observe(containerRef.value)
  }
})

onUnmounted(() => {
  resizeObserver?.disconnect()
  resizeObserver = null
})
</script>

<style scoped>
.seg-control {
  position: relative;
  display: inline-flex;
  align-items: stretch;
  background: var(--surface-subtle, #f4f4f0);
  border: var(--border-2, 2px solid #000);
  box-shadow: var(--shadow-sm, 2px 2px 0 #000);
  padding: 2px;
  overflow: hidden;
  user-select: none;
  max-width: 100%;
}

.seg-control.is-block {
  display: flex;
  width: 100%;
}

.seg-glider {
  position: absolute;
  top: 2px;
  left: 0;
  bottom: 2px;
  background: var(--acid-lime, #ccff00);
  border: 2px solid var(--ink-primary, #000);
  z-index: 1;
  pointer-events: none;
  transition:
    transform var(--dur-ui, 220ms) var(--ease-out-strong),
    width var(--dur-ui, 220ms) var(--ease-out-strong),
    opacity var(--dur-hover, 150ms) var(--ease-out);
}

.seg-btn {
  position: relative;
  z-index: 2;
  background: transparent;
  border: none;
  color: var(--ink-secondary, #383838);
  font-family: var(--font-mono);
  font-weight: 800;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  white-space: nowrap;
  transition: color var(--dur-hover, 150ms) var(--ease-out);
}

.seg-control.is-block .seg-btn {
  flex: 1;
}

.size-sm .seg-btn {
  padding: 5px 10px;
  font-size: 11px;
}

.size-md .seg-btn {
  padding: 7px 14px;
  font-size: 12px;
}

.seg-btn.active {
  color: var(--ink-primary, #000);
}

.seg-btn:hover:not(:disabled):not(.active) {
  color: var(--ink-primary, #000);
}

.seg-btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.seg-badge {
  font-size: 10px;
  padding: 0 5px;
  background: var(--ink-primary, #000);
  color: var(--pure-white, #fff);
  line-height: 1.5;
}

.seg-btn.active .seg-badge {
  background: var(--ink-primary, #000);
  color: var(--acid-lime, #ccff00);
}
</style>
