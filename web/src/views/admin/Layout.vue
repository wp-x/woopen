<template>
  <div class="admin-container">
    <div class="window-frame admin-window">
      <!-- Top OS Window Header -->
      <header class="window-header admin-header">
        <div class="window-header-left">
          <span class="window-dot-led"></span>
          <span class="brand-name">{{ siteTitle }}</span>
          <span class="header-sep" aria-hidden="true">//</span>
          <span class="module-pill">{{ activeMenu.code }} {{ activeMenu.label }}</span>
        </div>

        <div class="window-controls">
          <button
            type="button"
            class="win-ctrl-btn hide-xs"
            :class="{ active: uiStore.gridMinimal }"
            data-tip="切换动态透视网格 / 极简静态网格"
            @click="uiStore.toggleGridMinimal()"
          >
            网格
          </button>
          <button
            type="button"
            class="win-ctrl-btn hide-xs"
            :class="{ active: uiStore.reduceMotion }"
            data-tip="切换减弱动效模式"
            @click="uiStore.toggleReduceMotion()"
          >
            {{ uiStore.reduceMotion ? '静默' : '动效' }}
          </button>
          <button
            type="button"
            class="win-ctrl-btn hide-xs"
            :class="{ active: uiStore.sfxEnabled }"
            data-tip="切换终端交互音效"
            @click="uiStore.toggleSfx()"
          >
            音效
          </button>
          <button
            type="button"
            class="win-ctrl-btn close"
            data-tip="断开并退出登录"
            aria-label="退出系统"
            @click="openLogoutModal"
          >
            断开
          </button>
        </div>
      </header>

      <div class="dash-container">
        <!-- Desktop Left Sidebar -->
        <aside class="sidebar" aria-label="主导航">
          <nav class="nav-list">
            <button
              v-for="item in menuItems"
              :key="item.path"
              type="button"
              class="nav-btn"
              :class="{ active: currentRoute === item.path }"
              @click="navigate(item.path)"
            >
              <span class="nav-code mono">{{ item.code }}</span>
              <span class="nav-icon" aria-hidden="true">
                <svg v-if="item.icon === 'dashboard'" viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2">
                  <rect x="2.5" y="2.5" width="6" height="6" />
                  <rect x="11.5" y="2.5" width="6" height="6" />
                  <rect x="2.5" y="11.5" width="6" height="6" />
                  <rect x="11.5" y="11.5" width="6" height="6" />
                </svg>
                <svg v-else-if="item.icon === 'files'" viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2">
                  <path d="M2.5 4.5h6l2 2h7V16h-15V4.5z" />
                </svg>
                <svg v-else-if="item.icon === 'shares'" viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2">
                  <circle cx="14.5" cy="4.5" r="2.2" />
                  <circle cx="5.5" cy="10" r="2.2" />
                  <circle cx="14.5" cy="15.5" r="2.2" />
                  <path d="M7.5 9l5-3.2M7.5 11l5 3.2" />
                </svg>
                <svg v-else viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2">
                  <circle cx="10" cy="10" r="3" />
                  <path d="M10 2.5v2.2M10 15.3v2.2M2.5 10h2.2M15.3 10h2.2M4.7 4.7l1.6 1.6M13.7 13.7l1.6 1.6M15.3 4.7l-1.6 1.6M6.3 13.7l-1.6 1.6" />
                </svg>
              </span>
              <span class="nav-label">{{ item.label }}</span>
            </button>
          </nav>

          <!-- Real Live Node Telemetry -->
          <div class="telemetry-panel mono">
            <div class="tele-title">NODE_TELEMETRY</div>
            <div class="tele-row">
              <span>CLOUD</span>
              <span class="tele-val" :class="telemetry.cloudOnline ? 'ok' : 'warn'">
                {{ telemetry.cloudOnline ? 'ONLINE' : 'OFFLINE' }}
              </span>
            </div>
            <div class="tele-row">
              <span>TOKEN</span>
              <span class="tele-val" :class="!telemetry.cloudOnline ? 'muted' : telemetry.tokenValid ? 'ok' : 'warn'">
                {{ !telemetry.cloudOnline ? 'UNSET' : telemetry.tokenValid ? 'VALID' : 'CHECK' }}
              </span>
            </div>
            <div class="tele-row">
              <span>WEBDAV</span>
              <span class="tele-val" :class="telemetry.webdavEnabled ? 'cyan' : 'muted'">
                {{ telemetry.webdavEnabled ? 'ACTIVE' : 'OFF' }}
              </span>
            </div>
          </div>

          <button type="button" class="nav-btn terminate-btn" @click="openLogoutModal">
            <span class="nav-code mono">99</span>
            <span class="nav-label">退出系统</span>
          </button>
        </aside>

        <!-- Main Scrollable Viewport -->
        <main class="main-dash">
          <router-view v-slot="{ Component }">
            <transition name="fade" mode="out-in">
              <component :is="Component" />
            </transition>
          </router-view>
        </main>
      </div>

      <!-- Desktop Bottom Status Bar -->
      <footer class="os-statusbar mono">
        <div class="status-left">
          <span class="status-pill">WOOPEN_OS v2.0</span>
          <span>PATH: {{ currentRoute }}</span>
        </div>
        <div class="status-right">
          <span>{{ telemetry.cloudOnline ? 'LINK_OK' : 'TOKEN_REQUIRED' }}</span>
          <span class="status-clock">{{ liveClock }}</span>
        </div>
      </footer>
    </div>

    <!-- Mobile Fixed Bottom 4-Tab Dock -->
    <nav class="mobile-bottom-dock" aria-label="移动端主导航">
      <button
        v-for="item in menuItems"
        :key="`mob-${item.path}`"
        type="button"
        class="mob-tab-btn"
        :class="{ active: currentRoute === item.path }"
        @click="navigate(item.path)"
      >
        <span class="mob-tab-code mono">{{ item.code }}</span>
        <span class="mob-tab-label">{{ item.shortLabel }}</span>
      </button>
    </nav>

    <!-- Neo-Brutalist Logout Confirmation Modal -->
    <Teleport to="body">
      <Transition name="brutal-modal">
        <div
          v-if="logoutModalVisible"
          class="brutal-modal-backdrop"
          @click.self="logoutModalVisible = false"
        >
          <div class="brutal-modal-panel" style="width: min(440px, 100%);" role="dialog" aria-modal="true" aria-label="退出登录确认">
            <div class="window-header danger">
              <div class="window-header-left">
                <span class="window-dot-led"></span>
                <span>警告 // 断开控制台连接</span>
              </div>
              <button type="button" class="win-ctrl-btn close" aria-label="关闭" @click="logoutModalVisible = false">
                X
              </button>
            </div>
            <div class="hazard-stripe red"></div>
            <div class="brutal-modal-body">
              <p class="logout-copy">确定要终止当前管理会话并退出登录吗？服务端将同步吊销当前令牌。</p>
            </div>
            <div class="brutal-modal-footer">
              <button type="button" class="brutal-btn ghost" :disabled="loggingOut" @click="logoutModalVisible = false">
                取消
              </button>
              <button type="button" class="brutal-btn danger" :disabled="loggingOut" @click="confirmLogout">
                {{ loggingOut ? '正在断开...' : '立即断开' }}
              </button>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { authApi, settingsApi, monitorApi } from '../../api'
import { useAuthStore } from '../../stores/auth'
import { useUIStore } from '../../stores/ui'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const uiStore = useUIStore()

const currentRoute = computed(() => route.path)

const menuItems = [
  { path: '/admin/dashboard', code: '01', label: '概览监控', shortLabel: '概览', icon: 'dashboard' },
  { path: '/admin/files', code: '02', label: '文件浏览', shortLabel: '文件', icon: 'files' },
  { path: '/admin/shares', code: '03', label: '分享管理', shortLabel: '分享', icon: 'shares' },
  { path: '/admin/settings', code: '04', label: '系统设置', shortLabel: '设置', icon: 'settings' }
] as const

const activeMenu = computed(
  () => menuItems.find((item) => item.path === currentRoute.value) || menuItems[0]
)

const siteTitle = ref('WOOPEN_OS')
const telemetry = ref({
  cloudOnline: false,
  tokenValid: false,
  webdavEnabled: false
})

const liveClock = ref(new Date().toTimeString().slice(0, 8))
let clockTimer: ReturnType<typeof setInterval> | null = null
let isUnmounted = false

const logoutModalVisible = ref(false)
const loggingOut = ref(false)

async function refreshTelemetry() {
  const [settingsRes, monitorRes] = await Promise.allSettled([
    settingsApi.get(),
    monitorApi.getStatus()
  ])
  if (isUnmounted) return

  if (settingsRes.status === 'fulfilled' && settingsRes.value?.data) {
    const d = settingsRes.value.data
    siteTitle.value = (d.site_title || 'WOOPEN_OS').toUpperCase()
    telemetry.value.cloudOnline = Boolean(d.initialized)
    telemetry.value.webdavEnabled = Boolean(d.webdav_enabled ?? true)
  }

  if (monitorRes.status === 'fulfilled' && monitorRes.value?.data) {
    const status = monitorRes.value.data.status
    telemetry.value.tokenValid = telemetry.value.cloudOnline && Boolean(status?.token_valid ?? true)
  } else {
    telemetry.value.tokenValid = telemetry.value.cloudOnline
  }
}

function navigate(path: string) {
  if (path === currentRoute.value) return
  uiStore.playSfx('click')
  router.push(path)
}

function openLogoutModal() {
  uiStore.playSfx('click')
  logoutModalVisible.value = true
}

async function confirmLogout() {
  if (loggingOut.value) return
  loggingOut.value = true
  try {
    await authApi.logout()
  } catch {
    // 服务端吊销失败时仍确保清理本地登录态
  } finally {
    authStore.logout()
    loggingOut.value = false
    logoutModalVisible.value = false
    uiStore.showToast('success', '连接已断开', '已安全退出管理终端')
    router.replace('/admin/login')
  }
}

watch(
  () => route.path,
  () => {
    refreshTelemetry()
  }
)

onMounted(() => {
  refreshTelemetry()
  clockTimer = setInterval(() => {
    liveClock.value = new Date().toTimeString().slice(0, 8)
  }, 1000)
})

onUnmounted(() => {
  isUnmounted = true
  if (clockTimer !== null) {
    clearInterval(clockTimer)
    clockTimer = null
  }
})
</script>

<style scoped>
.admin-container {
  min-height: 100vh;
  padding: 16px;
  display: flex;
  justify-content: center;
  align-items: center;
}

.admin-window {
  width: min(1380px, 100%);
  height: min(880px, calc(100vh - 32px));
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.brand-name {
  color: var(--acid-lime);
  font-weight: 900;
  white-space: nowrap;
}

.header-sep {
  color: rgba(255, 255, 255, 0.35);
}

.module-pill {
  background: var(--acid-lime);
  color: var(--ink-primary);
  padding: 2px 8px;
  font-size: 12px;
  font-weight: 900;
  white-space: nowrap;
}

.dash-container {
  display: grid;
  grid-template-columns: 236px minmax(0, 1fr);
  flex: 1;
  min-height: 0;
  overflow: hidden;
}

/* Sidebar */
.sidebar {
  background: var(--surface-terminal);
  padding: 16px 14px;
  display: flex;
  flex-direction: column;
  gap: 14px;
  border-right: var(--border-4);
  overflow-y: auto;
}

.nav-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.nav-btn {
  width: 100%;
  background: transparent;
  border: 2px solid #2e2e33;
  color: #b4b4bc;
  padding: 12px 12px;
  display: flex;
  align-items: center;
  gap: 10px;
  font-family: var(--font-display);
  font-weight: 800;
  font-size: 14px;
  cursor: pointer;
  text-align: left;
  transition:
    background-color var(--dur-hover) var(--ease-out),
    border-color var(--dur-hover) var(--ease-out),
    color var(--dur-hover) var(--ease-out),
    transform var(--dur-hover) var(--ease-out),
    box-shadow var(--dur-hover) var(--ease-out);
}

.nav-btn:hover {
  border-color: var(--acid-lime);
  color: var(--pure-white);
  transform: translateX(2px);
}

.nav-btn.active {
  background: var(--acid-lime);
  color: var(--ink-primary);
  border-color: var(--acid-lime);
  box-shadow: 4px 4px 0 var(--pure-white);
  transform: translate(-1px, -1px);
}

.nav-code {
  font-size: 11px;
  padding: 1px 5px;
  border: 1.5px solid currentColor;
  line-height: 1.3;
  flex-shrink: 0;
}

.nav-icon {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
}

.nav-label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.telemetry-panel {
  margin-top: auto;
  border: 2px solid #2f2f35;
  background: #17171b;
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 7px;
  font-size: 11px;
  color: #a6a6b0;
}

.tele-title {
  color: var(--acid-cyan);
  font-weight: 900;
  letter-spacing: 0.06em;
  border-bottom: 1px dashed #35353d;
  padding-bottom: 6px;
  margin-bottom: 2px;
}

.tele-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
}

.tele-val {
  font-weight: 900;
}

.tele-val.ok { color: var(--acid-lime); }
.tele-val.warn { color: var(--acid-amber); }
.tele-val.cyan { color: var(--acid-cyan); }
.tele-val.muted { color: #70707a; }

.terminate-btn {
  color: #ff6b6b;
  border-color: #6b2525;
}

.terminate-btn:hover {
  background: var(--signal-red);
  color: var(--pure-white);
  border-color: var(--signal-red);
  box-shadow: 4px 4px 0 var(--pure-white);
  transform: translate(-1px, -1px);
}

/* Main Content */
.main-dash {
  padding: 20px;
  background: var(--surface-subtle);
  overflow-y: auto;
  overflow-x: hidden;
  min-width: 0;
}

/* Bottom Statusbar */
.os-statusbar {
  background: var(--surface-terminal);
  color: #b8b8c0;
  border-top: var(--border-3);
  padding: 6px 16px;
  font-size: 11px;
  font-weight: 700;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.status-left,
.status-right {
  display: flex;
  align-items: center;
  gap: 12px;
}

.status-pill {
  background: var(--acid-cyan);
  color: var(--ink-primary);
  padding: 1px 6px;
  font-weight: 900;
}

.status-clock {
  color: var(--acid-lime);
  font-weight: 900;
}

.logout-copy {
  margin: 0;
  font-size: 14px;
  font-weight: 700;
  line-height: 1.6;
}

/* Mobile Fixed Bottom Dock (hidden on desktop) */
.mobile-bottom-dock {
  display: none;
}

@media (max-width: 768px) {
  .admin-container {
    padding: 0;
    align-items: stretch;
    min-height: 100dvh;
  }

  .admin-window {
    width: 100%;
    height: auto;
    min-height: 100dvh;
    border: none;
    box-shadow: none;
    overflow: visible;
  }

  .admin-header {
    position: sticky;
    top: 0;
    z-index: 40;
    padding-top: calc(8px + var(--safe-area-top, 0px));
  }

  .hide-xs {
    display: none !important;
  }

  .dash-container {
    display: block;
    overflow: visible;
  }

  .sidebar,
  .os-statusbar {
    display: none;
  }

  .main-dash {
    padding: 14px 12px calc(80px + var(--safe-area-bottom, 0px));
    overflow: visible;
  }

  .mobile-bottom-dock {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    position: fixed;
    left: 0;
    right: 0;
    bottom: 0;
    z-index: 50;
    background: var(--surface-terminal);
    border-top: 3px solid var(--ink-primary);
    padding: 6px 6px calc(6px + var(--safe-area-bottom, 0px));
    gap: 6px;
  }

  .mob-tab-btn {
    background: #1b1b20;
    color: #c2c2ca;
    border: 2px solid #35353d;
    padding: 7px 4px;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 2px;
    cursor: pointer;
    font-weight: 800;
  }

  .mob-tab-btn.active {
    background: var(--acid-lime);
    color: var(--ink-primary);
    border-color: var(--ink-primary);
    box-shadow: 2px 2px 0 var(--pure-white);
  }

  .mob-tab-code {
    font-size: 9px;
    opacity: 0.8;
  }

  .mob-tab-label {
    font-size: 12px;
  }
}
</style>
