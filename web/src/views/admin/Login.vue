<template>
  <div class="login-wrapper">
    <div id="view-login" class="window-frame login-window">
      <div class="window-header">
        <div class="window-header-left">
          <span class="window-dot-led"></span>
          <span class="header-title">{{ siteConfig.login_title }}</span>
        </div>
        <div class="window-controls">
          <button
            type="button"
            class="win-ctrl-btn"
            :class="{ active: uiStore.sfxEnabled }"
            data-tip="切换机械终端按键音效"
            @click="uiStore.toggleSfx()"
          >
            SFX: {{ uiStore.sfxEnabled ? 'ON' : 'OFF' }}
          </button>
          <button
            type="button"
            class="win-ctrl-btn"
            :class="{ active: uiStore.gridMinimal }"
            data-tip="切换静态极简背景网格"
            @click="uiStore.toggleGridMinimal()"
          >
            GRID
          </button>
        </div>
      </div>

      <div class="login-grid">
        <!-- Left: Etched Foil Operator ID Card (#018) -->
        <div v-holo-tilt class="id-card-section">
          <span class="reg-mark tl" aria-hidden="true">+</span>
          <span class="reg-mark tr" aria-hidden="true">+</span>
          <span class="reg-mark bl" aria-hidden="true">+</span>
          <span class="reg-mark br" aria-hidden="true">+</span>
          <div class="big-bg-text" aria-hidden="true">AUTH</div>

          <div class="id-card-inner">
            <div class="avatar-row">
              <div class="avatar-frame">
                <img
                  v-if="isAvatarUrl"
                  :src="siteConfig.login_avatar"
                  alt="Avatar"
                  referrerpolicy="no-referrer"
                  class="avatar-img"
                />
                <span v-else class="avatar-glyph">{{ siteConfig.login_avatar }}</span>
              </div>
              <div class="id-serial mono">
                <span class="brutal-badge dark">NODE // SECURE</span>
                <span class="serial-sub">PROTO: JWT-HS256</span>
              </div>
            </div>

            <div class="tags-container">
              <span class="brutal-badge cyan">{{ siteConfig.login_role_tag }}</span>
              <span class="brutal-badge magenta">{{ siteConfig.login_level_tag }}</span>
            </div>

            <div class="user-title">{{ formattedSystemName }}</div>

            <div class="terminal-box mono">
              <div>&gt; STATUS: <span class="term-ok">READY</span></div>
              <div>&gt; CHANNEL: ENCRYPTED_SESSION</div>
              <div>&gt; GUARD: RATE_LIMIT_ACTIVE</div>
            </div>
          </div>
        </div>

        <!-- Right: Authentication Form -->
        <div class="login-form-section">
          <div class="form-eyebrow mono">ACCESS_CONTROL // V2.0</div>
          <h1 class="form-title">身份验证终端</h1>

          <div class="field-group">
            <label class="brutal-label" for="login-operator">&gt; 操作员 OPERATOR</label>
            <input
              id="login-operator"
              type="text"
              :value="siteConfig.login_username"
              readonly
              class="brutal-input readonly"
            />
          </div>

          <div class="field-group">
            <span class="brutal-label">&gt; 会话有效期 SESSION_TTL</span>
            <BrutalSegmented
              :model-value="expire"
              :options="expireOptions"
              block
              @update:model-value="selectExpire"
            />
          </div>

          <div class="field-group">
            <label class="brutal-label" for="login-password">&gt; 访问密码 PASSKEY</label>
            <div class="password-field">
              <input
                id="login-password"
                ref="passwordInput"
                v-model="password"
                :type="showPassword ? 'text' : 'password'"
                placeholder="输入管理员密码..."
                autocomplete="current-password"
                class="brutal-input password-input"
                :disabled="loading"
                @keyup.enter="handleLogin"
                @input="handleInput"
              />
              <button
                type="button"
                class="pwd-eye-btn"
                :aria-label="showPassword ? '隐藏密码' : '显示密码'"
                :data-tip="showPassword ? '隐藏密码' : '显示密码'"
                @click="showPassword = !showPassword"
              >
                <svg v-if="showPassword" viewBox="0 0 20 20" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2">
                  <path d="M2.5 10s2.8-5 7.5-5 7.5 5 7.5 5-2.8 5-7.5 5-7.5-5-7.5-5z" />
                  <circle cx="10" cy="10" r="2.2" />
                </svg>
                <svg v-else viewBox="0 0 20 20" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2">
                  <path d="M3 3l14 14M6.2 6.6C4 8 2.5 10 2.5 10s2.8 5 7.5 5c1.5 0 2.8-.4 3.9-1.1M9.1 5.1c.3-.1.6-.1.9-.1 4.7 0 7.5 5 7.5 5s-.9 1.6-2.4 3" />
                </svg>
              </button>
            </div>
          </div>

          <div
            v-if="errorMessage"
            :key="errorShakeKey"
            class="login-error-box shake-error"
            role="alert"
          >
            <span class="err-tag">DENIED</span>
            <span>{{ errorMessage }}</span>
          </div>

          <button
            type="button"
            class="brutal-btn lg block submit-btn"
            :class="btnStateClass"
            :disabled="loading"
            @click="handleLogin"
            @mousedown="uiStore.playSfx('click')"
          >
            <span v-if="loading" class="dot-matrix-loader" aria-hidden="true">
              <span></span><span></span><span></span>
              <span></span><span></span><span></span>
              <span></span><span></span><span></span>
            </span>
            <span>{{ btnLabel }}</span>
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useRouter } from 'vue-router'
import BrutalSegmented from '../../components/BrutalSegmented.vue'
import { authApi, publicApi } from '../../api'
import { useAuthStore } from '../../stores/auth'
import { useUIStore } from '../../stores/ui'
import { isSafeExternalUrl } from '../../utils/escape'
import { vHoloTilt } from '../../utils/motion'

type LoginExpire = '24h' | '7d' | '30d'
type ButtonVisualState = 'idle' | 'verifying-a' | 'verifying-b' | 'success' | 'error'

const router = useRouter()
const authStore = useAuthStore()
const uiStore = useUIStore()

const password = ref('')
const showPassword = ref(false)
const expire = ref<LoginExpire>('30d')
const expireOptions = [
  { value: '30d', label: '30 天' },
  { value: '7d', label: '7 天' },
  { value: '24h', label: '24 小时' }
]
const loading = ref(false)
const errorMessage = ref('')
const errorShakeKey = ref(0)
const btnState = ref<ButtonVisualState>('idle')
const passwordInput = ref<HTMLInputElement | null>(null)

let flickerInterval: ReturnType<typeof setInterval> | null = null
let redirectTimeout: ReturnType<typeof setTimeout> | null = null
let resetBtnTimeout: ReturnType<typeof setTimeout> | null = null
let isUnmounted = false

const siteConfig = ref({
  login_username: 'Administrator',
  login_title: 'WoOpen_Auth_v2.exe',
  login_avatar: 'W',
  login_role_tag: 'ROLE: ADMIN',
  login_level_tag: 'LEVEL: 99',
  login_system_name: 'WOOPEN CLOUD SYSTEM'
})

const btnLabel = computed(() => {
  switch (btnState.value) {
    case 'verifying-a':
    case 'verifying-b':
      return '正在验证凭证...'
    case 'success':
      return '权限已确认 // 进入系统'
    case 'error':
      return '访问被拒绝 // ACCESS DENIED'
    default:
      return '启动控制台 // LAUNCH'
  }
})

const btnStateClass = computed(() => ({
  'state-verifying-a': btnState.value === 'verifying-a',
  'state-verifying-b': btnState.value === 'verifying-b',
  'state-success': btnState.value === 'success',
  'state-error': btnState.value === 'error'
}))

const isAvatarUrl = computed(() => {
  const avatar = siteConfig.value.login_avatar
  return Boolean(avatar && isSafeExternalUrl(avatar))
})

const formattedSystemName = computed(() => {
  const name = siteConfig.value.login_system_name || 'WOOPEN CLOUD SYSTEM'
  return name.split(' ').join('\n')
})

function clearTimers() {
  if (flickerInterval !== null) {
    clearInterval(flickerInterval)
    flickerInterval = null
  }
  if (redirectTimeout !== null) {
    clearTimeout(redirectTimeout)
    redirectTimeout = null
  }
  if (resetBtnTimeout !== null) {
    clearTimeout(resetBtnTimeout)
    resetBtnTimeout = null
  }
}

async function loadSiteConfig() {
  try {
    const res = await publicApi.getSiteConfig()
    if (!isUnmounted && res.code === 0 && res.data) {
      siteConfig.value = {
        login_username: res.data.login_username || 'Administrator',
        login_title: res.data.login_title || 'WoOpen_Auth_v2.exe',
        login_avatar: res.data.login_avatar || 'W',
        login_role_tag: res.data.login_role_tag || 'ROLE: ADMIN',
        login_level_tag: res.data.login_level_tag || 'LEVEL: 99',
        login_system_name: res.data.login_system_name || 'WOOPEN CLOUD SYSTEM'
      }
    }
  } catch {
    // 加载失败使用默认值
  }
}

function selectExpire(val: string) {
  if (loading.value) return
  if (val === '24h' || val === '7d' || val === '30d') {
    expire.value = val
    uiStore.playSfx('click')
  }
}

function handleInput() {
  errorMessage.value = ''
  uiStore.playSfx('type')
}

async function handleLogin() {
  if (loading.value) return

  if (!password.value) {
    errorMessage.value = '请输入访问密码后再启动控制台'
    errorShakeKey.value++
    uiStore.playSfx('error')
    uiStore.showToast('error', '访问拒绝', '请输入访问密码')
    passwordInput.value?.focus()
    return
  }

  loading.value = true
  errorMessage.value = ''
  clearTimers()
  btnState.value = 'verifying-a'

  let tick = 0
  flickerInterval = setInterval(() => {
    tick++
    btnState.value = tick % 2 === 0 ? 'verifying-b' : 'verifying-a'
  }, 140)

  try {
    const res = await authApi.login(password.value, expire.value)
    if (isUnmounted) return

    authStore.setToken(res.data.token)
    clearTimers()
    btnState.value = 'success'
    uiStore.playSfx('success')

    redirectTimeout = setTimeout(() => {
      redirectTimeout = null
      if (!isUnmounted) {
        router.replace('/admin/dashboard')
      }
    }, 420)
  } catch (error: any) {
    if (isUnmounted) return

    clearTimers()
    btnState.value = 'error'
    const msg = error?.response?.data?.message || error?.message || '密码错误或验证失败'
    errorMessage.value = msg
    errorShakeKey.value++
    uiStore.playSfx('error')
    uiStore.showToast('error', '访问被拒绝', msg)

    resetBtnTimeout = setTimeout(() => {
      resetBtnTimeout = null
      if (!isUnmounted) {
        btnState.value = 'idle'
        password.value = ''
        passwordInput.value?.focus()
      }
    }, 1400)
  } finally {
    if (!isUnmounted) {
      loading.value = false
    }
  }
}

onMounted(() => {
  loadSiteConfig()
  passwordInput.value?.focus()
})

onUnmounted(() => {
  isUnmounted = true
  clearTimers()
})
</script>

<style scoped>
.login-wrapper {
  width: 100%;
  min-height: 100vh;
  display: flex;
  justify-content: center;
  align-items: center;
  padding: 24px 16px;
}

.login-window {
  width: min(860px, 100%);
  background: var(--surface-window);
}

.header-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.login-grid {
  display: grid;
  grid-template-columns: 0.96fr 1.15fr;
}

/* Left Etched Foil ID Card */
.id-card-section {
  background: var(--acid-lime);
  border-right: var(--border-4);
  padding: 32px 28px;
  display: flex;
  flex-direction: column;
  justify-content: center;
  position: relative;
  overflow: hidden;
}

.reg-mark {
  position: absolute;
  font-family: var(--font-mono);
  font-size: 13px;
  font-weight: 900;
  color: rgba(0, 0, 0, 0.45);
  pointer-events: none;
  line-height: 1;
}

.reg-mark.tl { top: 10px; left: 12px; }
.reg-mark.tr { top: 10px; right: 12px; }
.reg-mark.bl { bottom: 10px; left: 12px; }
.reg-mark.br { bottom: 10px; right: 12px; }

.big-bg-text {
  position: absolute;
  font-size: 132px;
  font-weight: 900;
  color: rgba(0, 0, 0, 0.06);
  transform: rotate(-90deg);
  right: -64px;
  bottom: 24px;
  pointer-events: none;
  line-height: 1;
  user-select: none;
}

.id-card-inner {
  position: relative;
  z-index: 2;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.avatar-row {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
}

.avatar-frame {
  width: 96px;
  height: 96px;
  background: var(--pure-white);
  border: var(--border-4);
  box-shadow: 6px 6px 0 var(--ink-primary);
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  flex-shrink: 0;
}

.avatar-img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.avatar-glyph {
  font-size: 44px;
  font-weight: 900;
  line-height: 1;
}

.id-serial {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 6px;
}

.serial-sub {
  font-size: 10px;
  font-weight: 800;
  color: rgba(0, 0, 0, 0.7);
}

.tags-container {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.user-title {
  font-size: 36px;
  line-height: 0.96;
  font-weight: 900;
  letter-spacing: -0.03em;
  text-transform: uppercase;
  white-space: pre-line;
  word-break: break-word;
}

.terminal-box {
  background: var(--surface-terminal);
  color: var(--pure-white);
  border: var(--border-2);
  box-shadow: 4px 4px 0 rgba(0, 0, 0, 0.35);
  padding: 10px 12px;
  font-size: 11px;
  line-height: 1.65;
}

.term-ok {
  color: var(--acid-lime);
  font-weight: 900;
}

/* Right Auth Form */
.login-form-section {
  padding: 34px 36px;
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 16px;
  background: var(--surface-window);
}

.form-eyebrow {
  font-size: 11px;
  font-weight: 800;
  color: var(--ink-muted);
  letter-spacing: 0.08em;
}

.form-title {
  margin: -8px 0 4px;
  font-size: 28px;
  font-weight: 900;
  letter-spacing: -0.02em;
}

.field-group {
  display: flex;
  flex-direction: column;
}

.password-field {
  display: flex;
  align-items: stretch;
}

.password-input {
  flex: 1;
  border-right: none;
}

.pwd-eye-btn {
  width: 44px;
  border: var(--border-2);
  background: var(--surface-subtle);
  color: var(--ink-primary);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  flex-shrink: 0;
  transition: background-color var(--dur-hover) var(--ease-out);
}

.pwd-eye-btn:hover {
  background: var(--acid-cyan);
}

.login-error-box {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  background: #ffe8e8;
  border: 2px solid var(--signal-red);
  box-shadow: 3px 3px 0 var(--ink-primary);
  color: #9e0000;
  font-family: var(--font-mono);
  font-size: 12px;
  font-weight: 800;
}

.err-tag {
  background: var(--signal-red);
  color: var(--pure-white);
  padding: 2px 6px;
  font-size: 10px;
  flex-shrink: 0;
}

.submit-btn {
  margin-top: 4px;
}

.submit-btn.state-verifying-a {
  background: var(--acid-cyan);
  color: var(--ink-primary);
}

.submit-btn.state-verifying-b {
  background: var(--surface-window);
  color: var(--ink-primary);
}

.submit-btn.state-success {
  background: var(--acid-lime);
  color: var(--ink-primary);
}

.submit-btn.state-error {
  background: var(--signal-red);
  color: var(--pure-white);
}

@media (max-width: 768px) {
  .login-wrapper {
    align-items: flex-start;
    padding: 16px 12px 32px;
  }

  .login-grid {
    grid-template-columns: 1fr;
  }

  .id-card-section {
    border-right: none;
    border-bottom: var(--border-4);
    padding: 22px 18px;
  }

  .big-bg-text {
    display: none;
  }

  .avatar-frame {
    width: 72px;
    height: 72px;
    box-shadow: 4px 4px 0 var(--ink-primary);
  }

  .avatar-glyph {
    font-size: 34px;
  }

  .user-title {
    font-size: 24px;
  }

  .login-form-section {
    padding: 22px 18px;
  }

  .form-title {
    font-size: 22px;
  }
}
</style>
