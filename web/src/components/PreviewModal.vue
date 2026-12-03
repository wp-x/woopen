<template>
  <Teleport to="body">
    <Transition name="brutal-modal">
      <div
        v-if="visible"
        class="brutal-modal-backdrop preview-backdrop"
        @click.self="emit('close')"
      >
        <!-- IMAGE VIEWER -->
        <div
          v-if="type === 'image'"
          class="window-frame preview-window preview-image-window"
          role="dialog"
          aria-modal="true"
          :aria-label="fileName"
        >
          <div class="window-header">
            <div class="window-header-left">
              <span class="window-dot-led"></span>
              <span class="preview-title">图像查看器 // {{ extLabel }} — {{ fileName }}</span>
            </div>
            <div class="window-controls">
              <button
                type="button"
                class="win-ctrl-btn"
                :class="{ active: imgStage === 'checker' }"
                data-tip="切换棋盘格/深色底"
                @click="imgStage = imgStage === 'checker' ? 'dark' : 'checker'"
              >
                {{ imgStage === 'checker' ? '棋盘格' : '深色底' }}
              </button>
              <button type="button" class="win-ctrl-btn close" aria-label="关闭预览" @click="emit('close')">
                X
              </button>
            </div>
          </div>

          <div class="image-stage" :class="`stage-${imgStage}`">
            <button
              v-if="hasPrev"
              type="button"
              class="stage-nav-btn prev"
              data-tip="上一个 (←)"
              aria-label="上一个文件"
              @click="emit('prev')"
            >
              &lt;
            </button>

            <div v-if="loading || (!imgLoaded && !imgError && !error)" class="stage-loader">
              <div class="dot-matrix-loader">
                <span></span><span></span><span></span>
                <span></span><span></span><span></span>
                <span></span><span></span><span></span>
              </div>
              <span>DECODING_IMAGE_STREAM...</span>
            </div>

            <div v-if="error || imgError" class="stage-error">
              <div class="brutal-badge red">LOAD_ERROR</div>
              <p>无法加载图像预览，请尝试下载原文件查看。</p>
            </div>

            <img
              v-if="safeUrl && !error && !imgError"
              :key="safeUrl"
              :src="safeUrl"
              :alt="fileName"
              referrerpolicy="no-referrer"
              class="preview-img"
              :class="{ 'is-loaded': imgLoaded, 'is-zoomed': imgZoom !== 1 }"
              :style="imgTransformStyle"
              @load="onImgLoad"
              @error="imgError = true"
            />

            <button
              v-if="hasNext"
              type="button"
              class="stage-nav-btn next"
              data-tip="下一个 (→)"
              aria-label="下一个文件"
              @click="emit('next')"
            >
              &gt;
            </button>
          </div>

          <div class="preview-telemetry-bar">
            <div class="telemetry-cells">
              <div class="tele-item"><span>格式</span><strong>{{ extLabel }}</strong></div>
              <div class="tele-item"><span>分辨率</span><strong>{{ imgResolution }}</strong></div>
              <div v-if="fileSize && fileSize > 0" class="tele-item">
                <span>大小</span><strong>{{ formatFileSize(fileSize) }}</strong>
              </div>
            </div>

            <div class="zoom-toolbar">
              <button type="button" class="brutal-btn sm ghost" data-tip="缩小" @click="adjustZoom(-0.25)">-</button>
              <button type="button" class="brutal-btn sm subtle mono" data-tip="重置为适应窗口" @click="imgZoom = 1">
                {{ Math.round(imgZoom * 100) }}%
              </button>
              <button type="button" class="brutal-btn sm ghost" data-tip="放大" @click="adjustZoom(0.25)">+</button>
            </div>
          </div>

          <div class="preview-footer-bar">
            <button
              v-if="url && isSafeExternalUrl(url)"
              type="button"
              class="brutal-btn ghost"
              @click="openInNewTab"
            >
              新窗口打开
            </button>
            <button
              type="button"
              class="brutal-btn lime"
              :disabled="downloadDisabled"
              @click="emit('download')"
            >
              {{ downloadLabel || (downloadDisabled ? '下载已关闭' : '下载原图') }}
            </button>
          </div>
        </div>

        <!-- VIDEO VIEWER -->
        <div
          v-else-if="type === 'video'"
          class="window-frame preview-window preview-video-window"
          role="dialog"
          aria-modal="true"
          :aria-label="fileName"
        >
          <div class="window-header">
            <div class="window-header-left">
              <span class="window-dot-led magenta"></span>
              <span class="preview-title">媒体播放器 // {{ extLabel }} — {{ fileName }}</span>
            </div>
            <div class="window-controls">
              <button
                type="button"
                class="win-ctrl-btn"
                :class="{ active: showVideoHud }"
                @click="showVideoHud = !showVideoHud"
              >
                REC HUD
              </button>
              <button type="button" class="win-ctrl-btn close" aria-label="关闭预览" @click="emit('close')">
                X
              </button>
            </div>
          </div>

          <div class="video-stage">
            <div v-if="showVideoHud" class="rec-overlay" aria-hidden="true">
              <span class="rec-dot"></span>
              <span class="rec-text">REC // {{ videoTimeCode }}</span>
            </div>

            <div v-if="loading" class="stage-loader">
              <div class="dot-matrix-loader">
                <span></span><span></span><span></span>
                <span></span><span></span><span></span>
                <span></span><span></span><span></span>
              </div>
              <span>BUFFERING_VIDEO...</span>
            </div>
            <div v-else-if="error" class="stage-error">
              <div class="brutal-badge red">STREAM_ERROR</div>
              <p>视频流加载失败，请下载原片观看。</p>
            </div>
            <video
              v-else-if="safeUrl"
              :src="safeUrl"
              controls
              autoplay
              referrerpolicy="no-referrer"
              class="brutal-video"
            >
              您的浏览器不支持视频播放。
            </video>
          </div>

          <div class="preview-footer-bar space-between">
            <div class="mono video-meta">
              <span class="brutal-badge dark">{{ videoTimeCode }}</span>
              <span v-if="fileSize && fileSize > 0" class="brutal-badge">{{ formatFileSize(fileSize) }}</span>
            </div>
            <button
              type="button"
              class="brutal-btn lime"
              :disabled="downloadDisabled"
              @click="emit('download')"
            >
              {{ downloadLabel || (downloadDisabled ? '下载已关闭' : '下载原片') }}
            </button>
          </div>
        </div>

        <!-- AUDIO CASSETTE / EQUALIZER DECK -->
        <div
          v-else-if="type === 'audio'"
          class="window-frame preview-window preview-audio-window"
          role="dialog"
          aria-modal="true"
          :aria-label="fileName"
        >
          <div class="window-header">
            <div class="window-header-left">
              <span class="window-dot-led cyan"></span>
              <span class="preview-title">音频甲板 // AUDIO_DECK_{{ extLabel }}</span>
            </div>
            <div class="window-controls">
              <button type="button" class="win-ctrl-btn close" aria-label="关闭预览" @click="emit('close')">
                X
              </button>
            </div>
          </div>

          <div class="audio-deck-body">
            <audio
              v-if="safeUrl && !error"
              ref="audioRef"
              :src="safeUrl"
              preload="metadata"
              @loadedmetadata="onAudioMeta"
              @timeupdate="onAudioTime"
              @play="audioPlaying = true"
              @pause="audioPlaying = false"
              @ended="audioPlaying = false"
              @error="audioLoadError = true"
            />

            <div class="cassette-screen">
              <div class="cassette-top">
                <span class="brutal-badge lime">{{ audioPlaying ? 'PLAYING' : 'STANDBY' }}</span>
                <span class="mono cassette-clock">{{ formatClock(audioCurrent) }} / {{ formatClock(audioDuration) }}</span>
              </div>

              <div class="eq-bars" :class="{ playing: audioPlaying }" aria-hidden="true">
                <span
                  v-for="n in 16"
                  :key="n"
                  class="eq-bar"
                  :style="{ '--bar-delay': `${(n % 6) * 85}ms`, '--bar-h': `${28 + ((n * 19) % 68)}%` }"
                ></span>
              </div>

              <div class="cassette-track-name" :title="fileName">{{ fileName }}</div>
            </div>

            <div v-if="loading" class="audio-loading">
              <div class="dot-matrix-loader">
                <span></span><span></span><span></span>
                <span></span><span></span><span></span>
                <span></span><span></span><span></span>
              </div>
              <span>LOADING_AUDIO_TRACK...</span>
            </div>

            <div v-else-if="error || audioLoadError" class="stage-error compact">
              <div class="brutal-badge red">AUDIO_DECODE_FAILED</div>
              <p>音频流加载失败，请下载后本地播放。</p>
            </div>

            <template v-else>
              <div
                class="audio-scrub-track"
                role="slider"
                :aria-valuemin="0"
                :aria-valuemax="Math.round(audioDuration)"
                :aria-valuenow="Math.round(audioCurrent)"
                tabindex="0"
                @click="seekAudio"
              >
                <div class="audio-scrub-fill" :style="{ width: `${audioPercent}%` }"></div>
              </div>

              <div class="audio-controls-row">
                <button type="button" class="brutal-btn lime" @click="toggleAudioPlay">
                  {{ audioPlaying ? '暂停 PAUSE' : '播放 PLAY' }}
                </button>
                <button type="button" class="brutal-btn ghost sm" @click="toggleAudioMute">
                  {{ audioMuted ? '已静音 MUTE' : '声音 ON' }}
                </button>
                <button type="button" class="brutal-btn subtle sm mono" @click="cycleAudioRate">
                  {{ audioRate.toFixed(2).replace(/\.00$/, '.0') }}x
                </button>
                <button
                  type="button"
                  class="brutal-btn sm"
                  style="margin-left: auto;"
                  :disabled="downloadDisabled"
                  @click="emit('download')"
                >
                  {{ downloadLabel || (downloadDisabled ? '下载已关闭' : '下载音频') }}
                </button>
              </div>
            </template>
          </div>
        </div>

        <!-- TEXT / CODE / MARKDOWN READER -->
        <div
          v-else-if="type === 'text'"
          class="window-frame preview-window preview-doc-window"
          role="dialog"
          aria-modal="true"
          :aria-label="fileName"
        >
          <div class="window-header">
            <div class="window-header-left">
              <span class="window-dot-led"></span>
              <span class="preview-title">文档阅读器 // {{ extLabel }} — {{ fileName }}</span>
            </div>
            <div class="window-controls">
              <button type="button" class="win-ctrl-btn close" aria-label="关闭预览" @click="emit('close')">
                X
              </button>
            </div>
          </div>

          <div class="doc-toolbar">
            <BrutalSegmented
              v-if="isMarkdown"
              v-model="mdViewMode"
              size="sm"
              :options="[
                { value: 'rendered', label: '渲染视图' },
                { value: 'raw', label: '源码 RAW' }
              ]"
            />
            <span v-else class="brutal-badge dark">PLAIN / CODE</span>

            <div class="doc-toolbar-actions">
              <button
                v-if="!loading && !error && textContent"
                type="button"
                class="shortlink-pill"
                :class="{ 'is-copied': copiedKey === 'doc-raw' }"
                @click="copyDocContent"
              >
                <span class="copy-idle">复制全文</span>
                <span class="copy-done">✓ 已复制</span>
              </button>
              <button
                type="button"
                class="brutal-btn sm lime"
                :disabled="downloadDisabled"
                @click="emit('download')"
              >
                {{ downloadLabel || (downloadDisabled ? '下载已关闭' : '下载文件') }}
              </button>
            </div>
          </div>

          <div class="doc-body">
            <div v-if="textTruncated" class="truncation-banner">
              文件内容较大（共 {{ (textOriginalLength || 0).toLocaleString() }} 字符），已截断仅展示前 {{ Math.floor(MAX_RENDER_TEXT_CHARS / 1024) }} KB，请下载查看完整文件。
            </div>

            <div v-if="loading" class="stage-loader light">
              <div class="dot-matrix-loader">
                <span></span><span></span><span></span>
                <span></span><span></span><span></span>
                <span></span><span></span><span></span>
              </div>
              <span>DECODING_TEXT_STREAM...</span>
            </div>

            <div v-else-if="error" class="stage-error light">
              <div class="brutal-badge red">READ_ERROR</div>
              <p>文本内容加载失败，请尝试下载文件。</p>
            </div>

            <article
              v-else-if="isMarkdown && mdViewMode === 'rendered'"
              class="markdown-preview"
              v-html="renderedMarkdown"
            ></article>

            <pre v-else class="raw-code-block">{{ textContent }}</pre>
          </div>
        </div>

        <!-- PDF / FALLBACK VIEWER -->
        <div
          v-else
          class="window-frame preview-window preview-doc-window"
          role="dialog"
          aria-modal="true"
          :aria-label="fileName"
        >
          <div class="window-header">
            <div class="window-header-left">
              <span class="window-dot-led red"></span>
              <span class="preview-title">文件预览 // {{ extLabel }} — {{ fileName }}</span>
            </div>
            <div class="window-controls">
              <button type="button" class="win-ctrl-btn close" aria-label="关闭预览" @click="emit('close')">
                X
              </button>
            </div>
          </div>

          <div class="pdf-body">
            <div v-if="loading" class="stage-loader light">
              <div class="dot-matrix-loader">
                <span></span><span></span><span></span>
                <span></span><span></span><span></span>
                <span></span><span></span><span></span>
              </div>
              <span>LOADING_DOCUMENT...</span>
            </div>
            <iframe
              v-else-if="type === 'pdf' && safeUrl && !error"
              :src="safeUrl"
              class="pdf-frame"
              title="PDF 预览"
            ></iframe>
            <div v-else class="stage-error light">
              <div class="brutal-badge amber">{{ error ? 'PREVIEW_FAILED' : 'UNSUPPORTED_FORMAT' }}</div>
              <p>{{ error ? '文件预览加载失败，请直接下载到本地查看。' : '当前文件类型暂不支持在线预览，请下载查看。' }}</p>
              <button
                type="button"
                class="brutal-btn lime"
                :disabled="downloadDisabled"
                @click="emit('download')"
              >
                {{ downloadLabel || (downloadDisabled ? '下载已关闭' : '立即下载') }}
              </button>
            </div>
          </div>

          <div v-if="type === 'pdf'" class="preview-footer-bar">
            <button
              v-if="url && isSafeExternalUrl(url)"
              type="button"
              class="brutal-btn ghost"
              @click="openInNewTab"
            >
              新窗口查看
            </button>
            <button
              type="button"
              class="brutal-btn lime"
              :disabled="downloadDisabled"
              @click="emit('download')"
            >
              {{ downloadLabel || (downloadDisabled ? '下载已关闭' : '下载 PDF') }}
            </button>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import BrutalSegmented from './BrutalSegmented.vue'
import { useUIStore } from '../stores/ui'
import { isSafeExternalUrl } from '../utils/escape'
import { type PreviewType, formatFileSize, getFileExt, isMarkdownFile } from '../utils/fileTypes'
import { MAX_RENDER_TEXT_CHARS, renderMarkdown } from '../utils/textPreview'
import { useZeroShiftCopy } from '../utils/motion'

const props = withDefaults(
  defineProps<{
    visible: boolean
    type: PreviewType
    fileName: string
    fileSize?: number
    url: string
    loading?: boolean
    error?: boolean
    textContent?: string
    textTruncated?: boolean
    textOriginalLength?: number
    downloadDisabled?: boolean
    downloadLabel?: string
    hasPrev?: boolean
    hasNext?: boolean
  }>(),
  {
    fileSize: 0,
    loading: false,
    error: false,
    textContent: '',
    textTruncated: false,
    textOriginalLength: 0,
    downloadDisabled: false,
    downloadLabel: '',
    hasPrev: false,
    hasNext: false
  }
)

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'download'): void
  (e: 'prev'): void
  (e: 'next'): void
}>()

const uiStore = useUIStore()
const { copiedKey, triggerCopy } = useZeroShiftCopy()

const extLabel = computed(() => getFileExt(props.fileName).toUpperCase() || 'FILE')
const safeUrl = computed(() => (props.url && isSafeExternalUrl(props.url) ? props.url : ''))
const isMarkdown = computed(() => isMarkdownFile(props.fileName))
const renderedMarkdown = computed(() => (isMarkdown.value ? renderMarkdown(props.textContent || '') : ''))

// Image controls
const imgLoaded = ref(false)
const imgError = ref(false)
const imgResolution = ref('ANALYZING...')
const imgZoom = ref(1)
const imgStage = ref<'checker' | 'dark'>('checker')

const imgTransformStyle = computed(() => ({
  transform: `scale(${imgZoom.value})`
}))

function adjustZoom(delta: number) {
  imgZoom.value = Math.max(0.5, Math.min(2.5, Number((imgZoom.value + delta).toFixed(2))))
}

function onImgLoad(e: Event) {
  const img = e.target as HTMLImageElement
  imgLoaded.value = true
  imgError.value = false
  imgResolution.value = `${img.naturalWidth} × ${img.naturalHeight}`
}

// Video HUD
const showVideoHud = ref(true)
const videoTimeCode = ref('00:00:00:00')
let videoTimer: ReturnType<typeof setInterval> | null = null

function startVideoTimer() {
  stopVideoTimer()
  videoTimer = setInterval(() => {
    const now = new Date()
    const cs = String(Math.floor(now.getMilliseconds() / 10)).padStart(2, '0')
    const base = now.toTimeString().split(' ')[0] || '00:00:00'
    videoTimeCode.value = `${base}:${cs}`
  }, 50)
}

function stopVideoTimer() {
  if (videoTimer !== null) {
    clearInterval(videoTimer)
    videoTimer = null
  }
}

// Audio deck
const audioRef = ref<HTMLAudioElement | null>(null)
const audioPlaying = ref(false)
const audioMuted = ref(false)
const audioLoadError = ref(false)
const audioCurrent = ref(0)
const audioDuration = ref(0)
const audioRates = [1, 1.25, 1.5, 2]
const audioRateIdx = ref(0)
const audioRate = computed(() => audioRates[audioRateIdx.value] ?? 1)
const audioPercent = computed(() => {
  if (!audioDuration.value || !Number.isFinite(audioDuration.value)) return 0
  return Math.max(0, Math.min(100, (audioCurrent.value / audioDuration.value) * 100))
})

function onAudioMeta() {
  if (!audioRef.value) return
  audioDuration.value = Number.isFinite(audioRef.value.duration) ? audioRef.value.duration : 0
}

function onAudioTime() {
  if (!audioRef.value) return
  audioCurrent.value = audioRef.value.currentTime || 0
}

function toggleAudioPlay() {
  const el = audioRef.value
  if (!el) return
  if (el.paused) {
    el.play().catch(() => {})
  } else {
    el.pause()
  }
}

function toggleAudioMute() {
  const el = audioRef.value
  if (!el) return
  el.muted = !el.muted
  audioMuted.value = el.muted
}

function cycleAudioRate() {
  audioRateIdx.value = (audioRateIdx.value + 1) % audioRates.length
  if (audioRef.value) {
    audioRef.value.playbackRate = audioRate.value
  }
}

function seekAudio(e: MouseEvent) {
  const el = audioRef.value
  const track = e.currentTarget as HTMLElement | null
  if (!el || !track || !audioDuration.value) return
  const rect = track.getBoundingClientRect()
  if (!rect.width) return
  const ratio = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width))
  el.currentTime = ratio * audioDuration.value
  audioCurrent.value = el.currentTime
}

function formatClock(sec: number): string {
  if (!Number.isFinite(sec) || sec <= 0) return '00:00'
  const total = Math.floor(sec)
  const mins = Math.floor(total / 60)
  const rem = total % 60
  return `${String(mins).padStart(2, '0')}:${String(rem).padStart(2, '0')}`
}

// Markdown / Text
const mdViewMode = ref('rendered')

async function copyDocContent() {
  await triggerCopy(
    'doc-raw',
    props.textContent || '',
    () => uiStore.showToast('success', '复制成功', '文档文本已复制到剪贴板'),
    () => uiStore.showToast('error', '复制失败', '当前环境不支持自动复制')
  )
}

function openInNewTab() {
  if (!props.url || !isSafeExternalUrl(props.url)) return
  window.open(props.url, '_blank', 'noopener,noreferrer')
}

function resetMediaState() {
  imgLoaded.value = false
  imgError.value = false
  imgResolution.value = 'ANALYZING...'
  imgZoom.value = 1
  audioPlaying.value = false
  audioMuted.value = false
  audioLoadError.value = false
  audioCurrent.value = 0
  audioDuration.value = 0
  audioRateIdx.value = 0
  mdViewMode.value = 'rendered'
}

watch(
  () => [props.visible, props.type, props.url, props.fileName] as const,
  ([vis, type]) => {
    resetMediaState()
    if (vis && type === 'video') {
      startVideoTimer()
    } else {
      stopVideoTimer()
    }
  }
)

function onKeydown(e: KeyboardEvent) {
  if (!props.visible) return
  if (e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement) return
  if (e.key === 'Escape') {
    emit('close')
  } else if (e.key === 'ArrowLeft' && props.hasPrev) {
    emit('prev')
  } else if (e.key === 'ArrowRight' && props.hasNext) {
    emit('next')
  }
}

onMounted(() => {
  window.addEventListener('keydown', onKeydown)
})

onUnmounted(() => {
  window.removeEventListener('keydown', onKeydown)
  stopVideoTimer()
})
</script>

<style scoped>
.preview-backdrop {
  z-index: 3000;
}

.preview-window {
  max-height: calc(100dvh - 32px);
  overflow: hidden;
}

.preview-image-window {
  width: min(920px, 95vw);
}

.preview-video-window {
  width: min(880px, 95vw);
}

.preview-audio-window {
  width: min(560px, 95vw);
}

.preview-doc-window {
  width: min(900px, 95vw);
  height: min(84dvh, 760px);
}

.preview-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* Image Stage */
.image-stage {
  position: relative;
  min-height: 360px;
  max-height: 62dvh;
  overflow: auto;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
  border-bottom: var(--border-3);
}

.image-stage.stage-checker {
  background-color: #f0f0ec;
  background-image:
    linear-gradient(45deg, #dcdcd6 25%, transparent 25%),
    linear-gradient(-45deg, #dcdcd6 25%, transparent 25%),
    linear-gradient(45deg, transparent 75%, #dcdcd6 75%),
    linear-gradient(-45deg, transparent 75%, #dcdcd6 75%);
  background-size: 20px 20px;
  background-position: 0 0, 0 10px, 10px -10px, -10px 0;
}

.image-stage.stage-dark {
  background: var(--surface-terminal);
}

.preview-img {
  max-width: 100%;
  max-height: 56dvh;
  object-fit: contain;
  border: 2px solid var(--ink-primary);
  background: var(--pure-white);
  opacity: 0;
  filter: blur(8px);
  transition:
    opacity 260ms var(--ease-out-strong),
    filter 280ms var(--ease-out-strong),
    transform var(--dur-ui) var(--ease-out);
  transform-origin: center center;
}

.preview-img.is-loaded {
  opacity: 1;
  filter: blur(0);
}

.stage-nav-btn {
  position: absolute;
  top: 50%;
  transform: translateY(-50%);
  z-index: 5;
  width: 38px;
  height: 48px;
  background: var(--surface-window);
  color: var(--ink-primary);
  border: 3px solid var(--ink-primary);
  box-shadow: 3px 3px 0 var(--ink-primary);
  font-family: var(--font-mono);
  font-size: 18px;
  font-weight: 900;
  cursor: pointer;
}

.stage-nav-btn:hover {
  background: var(--acid-lime);
}

.stage-nav-btn.prev { left: 12px; }
.stage-nav-btn.next { right: 12px; }

.stage-loader,
.stage-error {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  padding: 36px 20px;
  font-family: var(--font-mono);
  font-size: 12px;
  font-weight: 800;
  color: var(--acid-lime);
  text-align: center;
}

.image-stage.stage-checker .stage-loader,
.stage-loader.light,
.stage-error.light {
  color: var(--ink-primary);
}

.stage-error p {
  margin: 0;
  font-size: 13px;
}

.stage-error.compact {
  padding: 20px;
  color: var(--ink-primary);
}

.preview-telemetry-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  padding: 10px 16px;
  background: var(--surface-subtle);
  border-bottom: var(--border-2);
}

.telemetry-cells {
  display: flex;
  align-items: center;
  gap: 16px;
  flex-wrap: wrap;
}

.tele-item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-family: var(--font-mono);
  font-size: 12px;
}

.tele-item span {
  background: var(--ink-primary);
  color: var(--pure-white);
  padding: 1px 6px;
  font-size: 10px;
  font-weight: 800;
}

.zoom-toolbar {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.preview-footer-bar {
  padding: 12px 16px;
  background: var(--surface-window);
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
}

.preview-footer-bar.space-between {
  justify-content: space-between;
  flex-wrap: wrap;
}

/* Video Stage */
.video-stage {
  position: relative;
  background: #000;
  min-height: 320px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-bottom: var(--border-3);
}

.brutal-video {
  width: 100%;
  max-height: 64dvh;
  display: block;
  background: #000;
}

.rec-overlay {
  position: absolute;
  top: 12px;
  left: 12px;
  z-index: 4;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 4px 10px;
  background: rgba(0, 0, 0, 0.8);
  border: 2px solid var(--signal-red);
  color: var(--pure-white);
  font-family: var(--font-mono);
  font-size: 11px;
  font-weight: 900;
  pointer-events: none;
}

.rec-dot {
  width: 8px;
  height: 8px;
  background: var(--signal-red);
  animation: rec-blink 1s steps(2, start) infinite;
}

@keyframes rec-blink {
  50% { opacity: 0.15; }
}

.video-meta {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

/* Audio Deck */
.audio-deck-body {
  padding: 18px;
  background: var(--surface-subtle);
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.cassette-screen {
  background: var(--surface-terminal);
  color: var(--acid-lime);
  border: var(--border-3);
  box-shadow: 4px 4px 0 var(--ink-primary);
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.cassette-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.cassette-clock {
  font-size: 13px;
  font-weight: 800;
  color: var(--acid-cyan);
}

.eq-bars {
  height: 76px;
  display: grid;
  grid-template-columns: repeat(16, 1fr);
  align-items: end;
  gap: 5px;
  padding: 8px;
  border: 2px solid rgba(204, 255, 0, 0.28);
  background: rgba(255, 255, 255, 0.03);
}

.eq-bar {
  display: block;
  width: 100%;
  height: 16%;
  background: var(--acid-lime);
  border-top: 2px solid var(--acid-cyan);
  transition: height 180ms var(--ease-out);
}

.eq-bars.playing .eq-bar {
  animation: eq-bounce 680ms var(--ease-in-out) infinite alternate;
  animation-delay: var(--bar-delay, 0ms);
}

@keyframes eq-bounce {
  0% { height: 14%; }
  100% { height: var(--bar-h, 80%); }
}

.cassette-track-name {
  font-family: var(--font-mono);
  font-size: 13px;
  font-weight: 700;
  color: var(--pure-white);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.audio-loading {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  font-family: var(--font-mono);
  font-size: 12px;
  font-weight: 800;
  padding: 12px;
}

.audio-scrub-track {
  width: 100%;
  height: 18px;
  background: var(--surface-window);
  border: var(--border-2);
  box-shadow: 2px 2px 0 var(--ink-primary);
  cursor: pointer;
  position: relative;
  overflow: hidden;
}

.audio-scrub-fill {
  height: 100%;
  background: var(--acid-cyan);
  border-right: 2px solid var(--ink-primary);
  transition: width 120ms linear;
}

.audio-controls-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

/* Text / Markdown / PDF */
.doc-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  padding: 10px 16px;
  background: var(--surface-subtle);
  border-bottom: var(--border-3);
}

.doc-toolbar-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.doc-body {
  flex: 1;
  overflow: auto;
  padding: 20px;
  background: var(--surface-window);
}

.pdf-body {
  flex: 1;
  overflow: auto;
  background: var(--surface-subtle);
  display: flex;
  flex-direction: column;
}

.pdf-frame {
  width: 100%;
  height: 100%;
  min-height: 420px;
  border: none;
}

.truncation-banner {
  margin-bottom: 14px;
  padding: 10px 14px;
  background: #fff4cc;
  border: 2px solid var(--ink-primary);
  box-shadow: 3px 3px 0 var(--ink-primary);
  font-family: var(--font-mono);
  font-size: 12px;
  font-weight: 800;
}

.raw-code-block {
  margin: 0;
  padding: 16px;
  background: var(--surface-terminal);
  color: #e8ffe0;
  border: var(--border-2);
  font-family: var(--font-mono);
  font-size: 12.5px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
}

.markdown-preview {
  font-size: 14px;
  line-height: 1.75;
  color: var(--ink-primary);
  word-break: break-word;
}

.markdown-preview :deep(h1),
.markdown-preview :deep(h2),
.markdown-preview :deep(h3) {
  border-bottom: 2px solid var(--ink-primary);
  padding-bottom: 6px;
  margin-top: 20px;
  margin-bottom: 10px;
  font-weight: 900;
}

.markdown-preview :deep(pre) {
  background: var(--surface-terminal);
  color: var(--acid-lime);
  padding: 14px;
  border: 2px solid var(--ink-primary);
  overflow-x: auto;
  font-family: var(--font-mono);
  font-size: 12.5px;
}

.markdown-preview :deep(code) {
  background: var(--surface-muted);
  padding: 1px 5px;
  border: 1px solid var(--ink-primary);
  font-family: var(--font-mono);
  font-size: 0.9em;
}

.markdown-preview :deep(pre code) {
  background: transparent;
  border: none;
  padding: 0;
}

.markdown-preview :deep(blockquote) {
  margin: 12px 0;
  padding: 10px 14px;
  background: var(--surface-subtle);
  border-left: 5px solid var(--ink-primary);
}

.markdown-preview :deep(table) {
  width: 100%;
  border-collapse: collapse;
  margin: 12px 0;
}

.markdown-preview :deep(th),
.markdown-preview :deep(td) {
  border: 2px solid var(--ink-primary);
  padding: 6px 10px;
}

.markdown-preview :deep(th) {
  background: var(--acid-lime);
}

.markdown-preview :deep(img) {
  max-width: 100%;
  border: 2px solid var(--ink-primary);
}

@media (max-width: 768px) {
  .preview-doc-window {
    height: 88dvh;
  }

  .image-stage {
    min-height: 240px;
    padding: 12px;
  }

  .preview-footer-bar {
    flex-wrap: wrap;
  }

  .preview-footer-bar .brutal-btn {
    flex: 1;
  }
}
</style>
