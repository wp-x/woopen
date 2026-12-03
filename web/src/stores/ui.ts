import { defineStore } from 'pinia'
import { ref } from 'vue'

export type ToastType = 'success' | 'warning' | 'error'

export interface ToastOptions {
  duration?: number
  actionLabel?: string
  onAction?: () => void
}

interface UIPrefs {
  gridMinimal: boolean
  reduceMotion: boolean
  sfxEnabled: boolean
}

const PREFS_KEY = 'woopen_ui_prefs'

function loadPrefs(): UIPrefs {
  try {
    const raw = localStorage.getItem(PREFS_KEY)
    if (raw) {
      const parsed = JSON.parse(raw) as Partial<UIPrefs>
      return {
        gridMinimal: Boolean(parsed.gridMinimal),
        reduceMotion: Boolean(parsed.reduceMotion),
        sfxEnabled: parsed.sfxEnabled !== undefined ? Boolean(parsed.sfxEnabled) : true
      }
    }
  } catch {
    // 忽略隐私模式或存储受限
  }
  return {
    gridMinimal: false,
    reduceMotion: false,
    sfxEnabled: true
  }
}

function savePrefs(prefs: UIPrefs) {
  try {
    localStorage.setItem(PREFS_KEY, JSON.stringify(prefs))
  } catch {
    // 忽略存储写入受限
  }
}

export const useUIStore = defineStore('ui', () => {
  const initialPrefs = loadPrefs()

  const gridMinimal = ref<boolean>(initialPrefs.gridMinimal)
  const reduceMotion = ref<boolean>(initialPrefs.reduceMotion)
  const sfxEnabled = ref<boolean>(initialPrefs.sfxEnabled)

  const toast = ref({
    show: false,
    id: 0,
    type: 'success' as ToastType,
    title: '',
    message: '',
    duration: 3200,
    paused: false,
    remainingMs: 3200,
    actionLabel: '',
    onAction: null as (() => void) | null
  })

  let resetTimeout: ReturnType<typeof setTimeout> | null = null
  let toastTimeout: ReturnType<typeof setTimeout> | null = null
  let startedAt = 0
  let audioCtx: AudioContext | null = null

  function clearTimers() {
    if (resetTimeout !== null) {
      clearTimeout(resetTimeout)
      resetTimeout = null
    }
    if (toastTimeout !== null) {
      clearTimeout(toastTimeout)
      toastTimeout = null
    }
  }

  function scheduleClose(ms: number) {
    if (toastTimeout !== null) {
      clearTimeout(toastTimeout)
      toastTimeout = null
    }
    startedAt = Date.now()
    toastTimeout = setTimeout(() => {
      toastTimeout = null
      toast.value.show = false
      toast.value.paused = false
    }, Math.max(120, ms))
  }

  function hideToast() {
    clearTimers()
    toast.value.show = false
    toast.value.paused = false
    toast.value.onAction = null
  }

  function showToast(type: ToastType, title: string, message: string, options?: ToastOptions) {
    clearTimers()
    const duration = options?.duration ?? 3200
    toast.value.show = false

    resetTimeout = setTimeout(() => {
      resetTimeout = null
      toast.value = {
        show: true,
        id: toast.value.id + 1,
        type,
        title,
        message,
        duration,
        paused: false,
        remainingMs: duration,
        actionLabel: options?.actionLabel || '',
        onAction: options?.onAction || null
      }
      scheduleClose(duration)
    }, 16)
  }

  function pauseToast() {
    if (!toast.value.show || toast.value.paused) return
    if (toastTimeout !== null) {
      clearTimeout(toastTimeout)
      toastTimeout = null
    }
    const elapsed = Date.now() - startedAt
    toast.value.remainingMs = Math.max(150, toast.value.remainingMs - elapsed)
    toast.value.paused = true
  }

  function resumeToast() {
    if (!toast.value.show || !toast.value.paused) return
    toast.value.paused = false
    scheduleClose(toast.value.remainingMs)
  }

  function triggerToastAction() {
    const fn = toast.value.onAction
    hideToast()
    if (fn) fn()
  }

  function persistPrefs() {
    savePrefs({
      gridMinimal: gridMinimal.value,
      reduceMotion: reduceMotion.value,
      sfxEnabled: sfxEnabled.value
    })
  }

  function toggleGridMinimal() {
    gridMinimal.value = !gridMinimal.value
    persistPrefs()
  }

  function toggleReduceMotion() {
    reduceMotion.value = !reduceMotion.value
    persistPrefs()
  }

  function toggleSfx() {
    sfxEnabled.value = !sfxEnabled.value
    persistPrefs()
  }

  function playSfx(kind: 'click' | 'type' | 'success' | 'error') {
    if (!sfxEnabled.value || reduceMotion.value) return
    try {
      if (typeof window === 'undefined') return
      const Ctor =
        window.AudioContext ||
        (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext
      if (!Ctor) return
      if (!audioCtx || audioCtx.state === 'closed') {
        audioCtx = new Ctor()
      }
      if (audioCtx.state === 'suspended') {
        audioCtx.resume().catch(() => {})
      }

      const osc = audioCtx.createOscillator()
      const gain = audioCtx.createGain()
      osc.connect(gain)
      gain.connect(audioCtx.destination)

      const now = audioCtx.currentTime
      if (kind === 'click') {
        osc.type = 'square'
        osc.frequency.setValueAtTime(160, now)
        osc.frequency.exponentialRampToValueAtTime(48, now + 0.07)
        gain.gain.setValueAtTime(0.14, now)
        gain.gain.linearRampToValueAtTime(0, now + 0.07)
        osc.start(now)
        osc.stop(now + 0.07)
      } else if (kind === 'type') {
        osc.type = 'sawtooth'
        osc.frequency.setValueAtTime(760, now)
        gain.gain.setValueAtTime(0.03, now)
        gain.gain.linearRampToValueAtTime(0, now + 0.035)
        osc.start(now)
        osc.stop(now + 0.035)
      } else if (kind === 'success') {
        osc.type = 'triangle'
        osc.frequency.setValueAtTime(440, now)
        osc.frequency.setValueAtTime(660, now + 0.06)
        gain.gain.setValueAtTime(0.12, now)
        gain.gain.linearRampToValueAtTime(0, now + 0.16)
        osc.start(now)
        osc.stop(now + 0.16)
      } else {
        osc.type = 'sawtooth'
        osc.frequency.setValueAtTime(190, now)
        osc.frequency.linearRampToValueAtTime(95, now + 0.14)
        gain.gain.setValueAtTime(0.14, now)
        gain.gain.linearRampToValueAtTime(0, now + 0.14)
        osc.start(now)
        osc.stop(now + 0.14)
      }
    } catch {
      // 忽略自动播放限制或不支持 WebAudio 的环境
    }
  }

  return {
    toast,
    gridMinimal,
    reduceMotion,
    sfxEnabled,
    showToast,
    hideToast,
    pauseToast,
    resumeToast,
    triggerToastAction,
    toggleGridMinimal,
    toggleReduceMotion,
    toggleSfx,
    playSfx
  }
})
