import { ref, watch, onUnmounted, type ObjectDirective, type Ref } from 'vue'
import { copyToClipboard } from './clipboard'

const SHARD_COLORS = ['#000000', '#ccff00', '#ff2a2a', '#00f0ff']

export function isMotionReduced(): boolean {
  if (typeof window === 'undefined' || typeof document === 'undefined') return true
  if (document.body.classList.contains('reduce-motion')) return true
  return window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false
}

/**
 * #014 Tactile pixel-shard burst on delete/destructive actions
 */
export function spawnBrutalShards(
  source?: HTMLElement | EventTarget | DOMRect | null,
  count = 10
): void {
  if (typeof document === 'undefined' || isMotionReduced()) return

  let cx = window.innerWidth / 2
  let cy = window.innerHeight / 2

  if (source) {
    if (typeof DOMRect !== 'undefined' && source instanceof DOMRect) {
      cx = source.left + source.width / 2
      cy = source.top + source.height / 2
    } else if (source instanceof HTMLElement) {
      const rect = source.getBoundingClientRect()
      if (rect.width > 0 || rect.height > 0) {
        cx = rect.left + rect.width / 2
        cy = rect.top + rect.height / 2
      }
    }
  }

  for (let i = 0; i < count; i++) {
    const shard = document.createElement('span')
    shard.className = 'brutal-shard'
    const angle = (Math.PI * 2 * i) / count + (Math.random() - 0.5) * 0.45
    const dist = 26 + Math.random() * 44
    const sx = Math.round(Math.cos(angle) * dist)
    const sy = Math.round(Math.sin(angle) * dist - 10)
    const sr = Math.round((Math.random() - 0.5) * 240)
    const size = 6 + Math.floor(Math.random() * 5)

    shard.style.left = `${cx - size / 2}px`
    shard.style.top = `${cy - size / 2}px`
    shard.style.width = `${size}px`
    shard.style.height = `${size}px`
    shard.style.background = SHARD_COLORS[i % SHARD_COLORS.length] || '#000'
    shard.style.setProperty('--sx', `${sx}px`)
    shard.style.setProperty('--sy', `${sy}px`)
    shard.style.setProperty('--sr', `${sr}deg`)

    document.body.appendChild(shard)
    const cleanup = () => shard.remove()
    shard.addEventListener('animationend', cleanup, { once: true })
    setTimeout(cleanup, 480)
  }
}

/**
 * #018 Restrained <= 6deg 3D Etched Foil Tilt Directive
 * Usage in <script setup>: import { vHoloTilt } from '../../utils/motion' -> <div v-holo-tilt>
 */
interface HoloTiltState {
  glare: HTMLDivElement
  onMove: (e: PointerEvent) => void
  onLeave: () => void
}

const holoMap = new WeakMap<HTMLElement, HoloTiltState>()

export const vHoloTilt: ObjectDirective<HTMLElement> = {
  mounted(el) {
    if (typeof window === 'undefined') return
    el.classList.add('holo-tilt')

    const glare = document.createElement('div')
    glare.className = 'holo-glare'
    glare.setAttribute('aria-hidden', 'true')
    el.appendChild(glare)

    const onMove = (e: PointerEvent) => {
      if (e.pointerType === 'touch' || isMotionReduced()) return
      const rect = el.getBoundingClientRect()
      if (!rect.width || !rect.height) return
      const px = (e.clientX - rect.left) / rect.width
      const py = (e.clientY - rect.top) / rect.height
      const rx = (0.5 - py) * 10 // max +/- 5deg
      const ry = (px - 0.5) * 10 // max +/- 5deg
      el.classList.add('is-tilting')
      el.style.transform = `perspective(820px) rotateX(${rx.toFixed(2)}deg) rotateY(${ry.toFixed(2)}deg)`
      el.style.setProperty('--hx', `${(px * 100).toFixed(1)}%`)
      el.style.setProperty('--hy', `${(py * 100).toFixed(1)}%`)
    }

    const onLeave = () => {
      el.classList.remove('is-tilting')
      el.style.transform = ''
    }

    el.addEventListener('pointermove', onMove)
    el.addEventListener('pointerleave', onLeave)
    holoMap.set(el, { glare, onMove, onLeave })
  },
  unmounted(el) {
    const state = holoMap.get(el)
    if (!state) return
    el.removeEventListener('pointermove', state.onMove)
    el.removeEventListener('pointerleave', state.onLeave)
    state.glare.remove()
    el.style.transform = ''
    holoMap.delete(el)
  }
}

/**
 * #025 Global Warm-Start Group Tooltip Controller
 * 320ms cold hover delay -> 0ms instant glide across [data-tip] targets -> 400ms cooldown
 */
export function mountWarmTooltips(): () => void {
  if (typeof document === 'undefined') return () => {}

  const tipEl = document.createElement('div')
  tipEl.className = 'vdt-tooltip'
  tipEl.setAttribute('role', 'tooltip')
  document.body.appendChild(tipEl)

  let activeTarget: HTMLElement | null = null
  let warm = false
  let showTimer: ReturnType<typeof setTimeout> | null = null
  let cooldownTimer: ReturnType<typeof setTimeout> | null = null

  const clearShowTimer = () => {
    if (showTimer !== null) {
      clearTimeout(showTimer)
      showTimer = null
    }
  }

  const clearCooldownTimer = () => {
    if (cooldownTimer !== null) {
      clearTimeout(cooldownTimer)
      cooldownTimer = null
    }
  }

  const positionTooltip = (target: HTMLElement) => {
    const rect = target.getBoundingClientRect()
    const tipRect = tipEl.getBoundingClientRect()
    const gap = 8
    let tx = rect.left + rect.width / 2 - tipRect.width / 2
    let ty = rect.top - tipRect.height - gap

    if (ty < 8) {
      ty = rect.bottom + gap
    }
    tx = Math.max(8, Math.min(window.innerWidth - tipRect.width - 8, tx))

    tipEl.style.setProperty('--tx', `${Math.round(tx)}px`)
    tipEl.style.setProperty('--ty', `${Math.round(ty)}px`)
  }

  const reveal = (target: HTMLElement) => {
    const text = target.getAttribute('data-tip')
    if (!text) return
    tipEl.textContent = text
    positionTooltip(target)
    tipEl.classList.add('visible')
    warm = true
  }

  const hide = (startCooldown = true) => {
    clearShowTimer()
    activeTarget = null
    tipEl.classList.remove('visible')
    clearCooldownTimer()
    if (startCooldown && warm) {
      cooldownTimer = setTimeout(() => {
        warm = false
        cooldownTimer = null
      }, 400)
    }
  }

  const onPointerOver = (e: PointerEvent) => {
    if (e.pointerType === 'touch') return
    const target = (e.target as HTMLElement | null)?.closest?.('[data-tip]') as HTMLElement | null
    if (!target || target === activeTarget) return
    const text = target.getAttribute('data-tip')
    if (!text) return

    activeTarget = target
    clearShowTimer()
    clearCooldownTimer()

    if (warm) {
      reveal(target)
    } else {
      showTimer = setTimeout(() => {
        showTimer = null
        if (activeTarget === target && document.contains(target)) {
          reveal(target)
        }
      }, 320)
    }
  }

  const onPointerOut = (e: PointerEvent) => {
    if (!activeTarget) return
    const related = e.relatedTarget as HTMLElement | null
    if (related && activeTarget.contains(related)) return
    const nextTipTarget = related?.closest?.('[data-tip]') as HTMLElement | null
    if (nextTipTarget && nextTipTarget !== activeTarget) {
      return
    }
    hide(true)
  }

  const onDismiss = () => hide(false)

  document.addEventListener('pointerover', onPointerOver, true)
  document.addEventListener('pointerout', onPointerOut, true)
  window.addEventListener('scroll', onDismiss, true)
  window.addEventListener('mousedown', onDismiss, true)
  window.addEventListener('keydown', onDismiss, true)

  return () => {
    clearShowTimer()
    clearCooldownTimer()
    document.removeEventListener('pointerover', onPointerOver, true)
    document.removeEventListener('pointerout', onPointerOut, true)
    window.removeEventListener('scroll', onDismiss, true)
    window.removeEventListener('mousedown', onDismiss, true)
    window.removeEventListener('keydown', onDismiss, true)
    tipEl.remove()
  }
}

/**
 * #028 Smooth Tabular Count-Up for KPI metrics
 */
export function useCountUp(getter: () => number, durationMs = 420): Ref<number> {
  const display = ref(Math.max(0, Math.round(getter() || 0)))
  let rafId: number | null = null

  const stop = () => {
    if (rafId !== null) {
      cancelAnimationFrame(rafId)
      rafId = null
    }
  }

  watch(
    getter,
    (nextVal) => {
      const target = Math.max(0, Math.round(Number(nextVal) || 0))
      stop()
      if (isMotionReduced() || durationMs <= 0) {
        display.value = target
        return
      }
      const from = display.value
      if (from === target) return
      const start = performance.now()
      const step = (now: number) => {
        const t = Math.min(1, (now - start) / durationMs)
        const eased = 1 - Math.pow(1 - t, 3)
        display.value = Math.round(from + (target - from) * eased)
        if (t < 1) {
          rafId = requestAnimationFrame(step)
        } else {
          display.value = target
          rafId = null
        }
      }
      rafId = requestAnimationFrame(step)
    },
    { immediate: true }
  )

  onUnmounted(stop)
  return display
}

/**
 * #028 Zero-layout-shift copy feedback tracker
 */
export function useZeroShiftCopy(resetMs = 1800) {
  const copiedKey = ref<string | null>(null)
  let timer: ReturnType<typeof setTimeout> | null = null

  const clear = () => {
    if (timer !== null) {
      clearTimeout(timer)
      timer = null
    }
  }

  async function triggerCopy(
    key: string,
    text: string,
    onSuccess?: () => void,
    onFail?: () => void
  ): Promise<boolean> {
    const ok = await copyToClipboard(text)
    if (ok) {
      clear()
      copiedKey.value = key
      timer = setTimeout(() => {
        copiedKey.value = null
        timer = null
      }, resetMs)
      onSuccess?.()
    } else {
      onFail?.()
    }
    return ok
  }

  onUnmounted(clear)
  return {
    copiedKey,
    triggerCopy
  }
}
