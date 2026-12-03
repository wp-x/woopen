<template>
  <div class="share-page-wrapper">
    <!-- 1. PASSWORD GATE WINDOW -->
    <div v-if="needPassword && !verified" class="window-frame gate-window">
      <div class="window-header danger">
        <div class="window-header-left">
          <span class="window-dot-led"></span>
          <span>访问受限 // ENCRYPTED_SHARE</span>
        </div>
        <span class="brutal-badge dark">LOCKED</span>
      </div>
      <div class="hazard-stripe"></div>

      <div class="gate-body">
        <div v-if="shareInfo?.target_name" class="gate-target-box">
          <FileStamp
            :name="shareInfo.target_name"
            :is-dir="shareInfo.target_type === 'folder'"
            size="md"
          />
          <div class="gate-target-meta">
            <span class="brutal-badge amber">
              {{ shareInfo.target_type === 'folder' ? '加密目录' : '加密文件' }}
            </span>
            <strong class="gate-target-name">{{ shareInfo.target_name }}</strong>
          </div>
        </div>

        <div class="gate-heading">
          <h1>需要访问提取码</h1>
          <p class="mono">验证通过后将通过安全 HttpOnly 会话解锁下载与在线预览</p>
        </div>

        <div class="gate-input-group">
          <label class="brutal-label" for="share-extract-pwd">&gt; 提取码 PASSCODE</label>
          <div class="pwd-row">
            <input
              id="share-extract-pwd"
              ref="pwdInputRef"
              v-model="password"
              :type="showPassword ? 'text' : 'password'"
              placeholder="输入分享提取码..."
              class="brutal-input pwd-input"
              :disabled="verifying"
              @input="verifyError = ''"
              @keyup.enter="verifyPassword"
            />
            <button
              type="button"
              class="pwd-eye-btn"
              :aria-label="showPassword ? '隐藏提取码' : '显示提取码'"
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

        <div v-if="verifyError" :key="verifyErrorKey" class="gate-error shake-error" role="alert">
          <span class="brutal-badge red">DENIED</span>
          <span>{{ verifyError }}</span>
        </div>

        <button
          type="button"
          class="brutal-btn lg block danger"
          :disabled="verifying"
          @click="verifyPassword"
        >
          {{ verifying ? '正在验证提取码...' : '验证并解锁档案' }}
        </button>
      </div>

      <div class="share-window-footer mono">
        {{ siteConfig.share_footer }}
      </div>
    </div>

    <!-- 2. SHARE CONTENT WINDOW -->
    <div
      v-else-if="shareInfo"
      class="window-frame"
      :class="shareInfo.target_type === 'folder' ? 'folder-window' : 'single-window'"
    >
      <div class="window-header">
        <div class="window-header-left">
          <span class="window-dot-led"></span>
          <span>数据传输节点 // {{ shareInfo.target_type === 'folder' ? 'DIRECTORY_TREE' : 'FILE_NODE' }}</span>
        </div>
        <div class="window-controls">
          <button
            type="button"
            class="win-ctrl-btn"
            :class="{ active: copiedKey === 'page-url' }"
            @click="copySharePageUrl('page-url')"
          >
            {{ copiedKey === 'page-url' ? '✓ 已复制' : '复制链接' }}
          </button>
        </div>
      </div>

      <div class="share-content-body">
        <!-- Target Header Card -->
        <div class="target-header-card">
          <FileStamp
            :name="shareInfo.target_name"
            :is-dir="shareInfo.target_type === 'folder'"
            size="lg"
          />
          <div class="target-header-info">
            <div class="target-badges">
              <span class="brutal-badge" :class="shareInfo.target_type === 'folder' ? 'amber' : 'lime'">
                {{ shareInfo.target_type === 'folder' ? '目录分享' : `${singleExtLabel} 文件` }}
              </span>
              <span class="brutal-badge cyan">ONLINE</span>
              <span v-if="shareInfo.expire_at" class="brutal-badge">
                有效期至 {{ formatDateShort(shareInfo.expire_at) }}
              </span>
            </div>
            <h1 class="target-title">{{ shareInfo.target_name }}</h1>
            <p v-if="shareInfo.description" class="target-desc">{{ shareInfo.description }}</p>
          </div>
        </div>

        <!-- Download Quota Progress Bar (if max_downloads > 0) -->
        <div v-if="shareInfo.max_downloads && shareInfo.max_downloads > 0" class="quota-box">
          <div class="quota-top mono">
            <span v-if="!shareInfo.download_exhausted">
              下载配额 // 剩余 <strong>{{ shareInfo.remaining_downloads }}</strong> / {{ shareInfo.max_downloads }} 次
            </span>
            <span v-else class="quota-exhausted">
              下载配额已耗尽 (0 / {{ shareInfo.max_downloads }})
            </span>
            <span>{{ quotaRemainPercent }}%</span>
          </div>
          <div class="striped-progress">
            <div
              class="striped-progress-fill done"
              :class="{ red: shareInfo.download_exhausted, cyan: !shareInfo.download_exhausted }"
              :style="{ width: `${quotaRemainPercent}%` }"
            ></div>
          </div>
        </div>

        <!-- FOLDER TREE CONTENT -->
        <div v-if="shareInfo.target_type === 'folder'" class="folder-section">
          <div class="folder-toolbar">
            <div class="nav-breadcrumbs">
              <button
                type="button"
                class="crumb-btn"
                :class="{ active: folderBreadcrumbs.length === 0 }"
                @click="navigateFolder('')"
              >
                根目录
              </button>
              <template v-for="(item, index) in folderBreadcrumbs" :key="item.id || index">
                <span class="crumb-sep mono">/</span>
                <button
                  type="button"
                  class="crumb-btn"
                  :class="{ active: index === folderBreadcrumbs.length - 1 }"
                  @click="navigateFolder(item.id)"
                >
                  {{ item.name }}
                </button>
              </template>
            </div>

            <div class="toolbar-controls">
              <div class="search-wrap">
                <input
                  v-model="searchKeyword"
                  type="text"
                  placeholder="检索当前目录..."
                  class="brutal-input mini-search"
                />
                <button
                  v-if="searchKeyword"
                  type="button"
                  class="mini-clear"
                  aria-label="清空"
                  @click="searchKeyword = ''"
                >
                  ×
                </button>
              </div>

              <div class="sort-pills">
                <button
                  v-for="opt in sortOptions"
                  :key="opt.key"
                  type="button"
                  class="sort-pill mono"
                  :class="{ active: sortBy === opt.key }"
                  @click="toggleSort(opt.key)"
                >
                  <span>{{ opt.label }}</span>
                  <span v-if="sortBy === opt.key">{{ sortOrder === 'asc' ? '↑' : '↓' }}</span>
                </button>
              </div>

              <BrutalSegmented
                v-model="viewMode"
                size="sm"
                :options="[
                  { value: 'list', label: '列表' },
                  { value: 'grid', label: '网格' }
                ]"
              />
            </div>
          </div>

          <!-- Folder Loading -->
          <div v-if="loadingFiles" class="folder-loading">
            <div class="dot-matrix-loader">
              <span></span><span></span><span></span>
              <span></span><span></span><span></span>
              <span></span><span></span><span></span>
            </div>
            <span class="mono">FETCHING_DIRECTORY_NODES...</span>
          </div>

          <!-- Folder Empty -->
          <div v-else-if="filteredFiles.length === 0" class="brutal-empty">
            <span class="brutal-empty-code">{{ searchKeyword ? 'NO_MATCH' : 'EMPTY_FOLDER' }}</span>
            <div class="brutal-empty-title">
              {{ searchKeyword ? `未找到匹配「${searchKeyword}」的文件` : '此目录暂无文件' }}
            </div>
            <button v-if="searchKeyword" type="button" class="brutal-btn sm ghost" @click="searchKeyword = ''">
              清空检索词
            </button>
          </div>

          <!-- Folder List View -->
          <div v-else-if="viewMode === 'list'" class="brutal-table-wrap">
            <table class="brutal-table share-files-table">
              <thead>
                <tr>
                  <th>名称</th>
                  <th class="hide-mobile" style="width: 112px;">大小</th>
                  <th class="hide-mobile" style="width: 150px;">修改时间</th>
                  <th class="col-actions" style="width: 158px;">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="file in filteredFiles" :key="file.id">
                  <td>
                    <div class="share-file-cell" @click="handleFileClick(file)">
                      <FileStamp :name="file.name" :is-dir="file.is_dir" size="sm" />
                      <div class="share-file-stack">
                        <span class="share-file-name" :title="file.name">{{ file.name }}</span>
                        <span class="mobile-file-meta mono">
                          {{ file.is_dir ? '<DIR>' : formatFileSize(file.size) }}
                          <template v-if="file.mod_time"> · {{ formatDateShort(file.mod_time) }}</template>
                        </span>
                      </div>
                    </div>
                  </td>
                  <td class="hide-mobile mono">
                    <span v-if="file.is_dir" class="brutal-badge amber">&lt;DIR&gt;</span>
                    <span v-else>{{ formatFileSize(file.size) }}</span>
                  </td>
                  <td class="hide-mobile mono muted-text">
                    {{ file.mod_time ? formatDateShort(file.mod_time) : '-' }}
                  </td>
                  <td class="col-actions">
                    <div class="row-actions">
                      <button
                        v-if="file.is_dir"
                        type="button"
                        class="brutal-btn sm amber"
                        @click="handleFileClick(file)"
                      >
                        进入
                      </button>
                      <template v-else>
                        <button
                          v-if="canPreviewFile(file.name)"
                          type="button"
                          class="brutal-btn sm cyan"
                          @click.stop="previewFolderFile(file)"
                        >
                          预览
                        </button>
                        <button
                          type="button"
                          class="brutal-btn sm lime"
                          :disabled="shareInfo?.download_exhausted"
                          @click.stop="downloadFolderFile(file)"
                        >
                          {{ shareInfo?.download_exhausted ? '已关闭' : '下载' }}
                        </button>
                      </template>
                    </div>
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <!-- Folder Grid View -->
          <div v-else class="folder-grid-v2">
            <div
              v-for="file in filteredFiles"
              :key="file.id"
              class="folder-grid-card"
              @click="handleFileClick(file)"
            >
              <div class="grid-stage">
                <FileStamp :name="file.name" :is-dir="file.is_dir" size="lg" />
              </div>
              <div class="grid-info">
                <div class="grid-name" :title="file.name">{{ file.name }}</div>
                <div class="grid-size mono">{{ file.is_dir ? '<DIR>' : formatFileSize(file.size) }}</div>
                <div v-if="!file.is_dir" class="grid-actions" @click.stop>
                  <button
                    v-if="canPreviewFile(file.name)"
                    type="button"
                    class="brutal-btn sm cyan"
                    @click="previewFolderFile(file)"
                  >
                    预览
                  </button>
                  <button
                    type="button"
                    class="brutal-btn sm lime"
                    :disabled="shareInfo?.download_exhausted"
                    @click="downloadFolderFile(file)"
                  >
                    {{ shareInfo?.download_exhausted ? '已关闭' : '下载' }}
                  </button>
                </div>
              </div>
            </div>
          </div>

          <div class="folder-summary mono">
            <span>共 {{ filteredFiles.length }} 项</span>
            <span>当前目录文件总计 {{ formatFileSize(folderTotalBytes) }}</span>
          </div>
        </div>

        <!-- SINGLE FILE ACTIONS -->
        <div v-else class="single-file-actions">
          <div class="single-cta-row">
            <button
              type="button"
              class="brutal-btn lg lime"
              :disabled="shareInfo.download_exhausted"
              @click="downloadFile"
            >
              {{ shareInfo.download_exhausted ? '下载次数已耗尽' : '立即下载文件' }}
            </button>
            <button
              v-if="previewType !== 'none'"
              type="button"
              class="brutal-btn lg cyan"
              @click="openSingleFilePreview"
            >
              在线预览
            </button>
          </div>

          <div class="single-secondary-row">
            <button
              type="button"
              class="shortlink-pill"
              :class="{ 'is-copied': copiedKey === 'single-url' }"
              @click="copySharePageUrl('single-url')"
            >
              <span class="copy-idle">复制当前分享链接</span>
              <span class="copy-done">✓ 已复制到剪贴板</span>
            </button>
          </div>
        </div>
      </div>

      <div class="share-window-footer mono">
        {{ siteConfig.share_footer }}
      </div>
    </div>

    <!-- 3. ERROR DIAGNOSTICS WINDOW -->
    <div v-else-if="error" class="window-frame gate-window">
      <div class="window-header danger">
        <div class="window-header-left">
          <span class="window-dot-led"></span>
          <span>访问异常 // SHARE_ERROR</span>
        </div>
        <span class="brutal-badge dark">ERR</span>
      </div>
      <div class="hazard-stripe red"></div>

      <div class="gate-body centered">
        <div class="err-code-stamp mono">ERR</div>
        <h2 class="err-heading">{{ error }}</h2>
        <p class="err-desc mono">该分享可能已过期、被管理员撤销、或链接拼写有误。</p>
        <div class="err-actions">
          <button type="button" class="brutal-btn cyan" @click="loadShare">重试连接</button>
          <button type="button" class="brutal-btn ghost" @click="$router.push('/')">返回首页</button>
        </div>
      </div>

      <div class="share-window-footer mono">
        {{ siteConfig.share_footer }}
      </div>
    </div>

    <!-- 4. CONNECTING LOADER -->
    <div v-else class="window-frame connecting-window">
      <div class="window-header">
        <div class="window-header-left">
          <span class="window-dot-led"></span>
          <span>建立连接 // HANDSHAKE</span>
        </div>
      </div>
      <div class="connecting-body">
        <div class="dot-matrix-loader">
          <span></span><span></span><span></span>
          <span></span><span></span><span></span>
          <span></span><span></span><span></span>
        </div>
        <span class="mono">正在连接加密传输节点...</span>
      </div>
    </div>

    <!-- SHARED MULTIMEDIA PREVIEW MODAL -->
    <PreviewModal
      :visible="showPreview"
      :type="previewType"
      :file-name="previewFileName"
      :file-size="previewingFile?.size || 0"
      :url="previewUrl"
      :loading="textLoading"
      :error="previewError"
      :text-content="textContent"
      :text-truncated="textTruncated"
      :text-original-length="textOriginalLength"
      :download-disabled="Boolean(shareInfo?.download_exhausted)"
      :download-label="shareInfo?.download_exhausted ? '下载已关闭' : ''"
      :has-prev="folderPreviewIndex > 0"
      :has-next="folderPreviewIndex >= 0 && folderPreviewIndex < folderPreviewableFiles.length - 1"
      @close="closePreview"
      @download="downloadCurrentPreview"
      @prev="stepFolderPreview(-1)"
      @next="stepFolderPreview(1)"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, watch, onUnmounted } from 'vue'
import { useRoute } from 'vue-router'
import FileStamp from '../../components/FileStamp.vue'
import BrutalSegmented from '../../components/BrutalSegmented.vue'
import PreviewModal from '../../components/PreviewModal.vue'
import { publicApi, isRequestCanceled } from '../../api'
import { useUIStore } from '../../stores/ui'
import { isSafeExternalUrl } from '../../utils/escape'
import {
  type PreviewType,
  canPreviewFile,
  detectPreviewType as detectFilePreviewType,
  formatFileSize,
  getFileExt
} from '../../utils/fileTypes'
import { decodeTextContent, truncatePreviewText } from '../../utils/textPreview'
import { useZeroShiftCopy } from '../../utils/motion'

interface ShareInfo {
  share_code: string
  target_type: string
  target_name: string
  target_id?: string
  description?: string
  expire_at?: string | null
  max_downloads?: number
  download_count?: number
  remaining_downloads?: number
  download_exhausted?: boolean
}

interface FolderFile {
  id: string
  fid?: string
  name: string
  size: number
  is_dir: boolean
  mod_time?: string
}

const sortOptions: Array<{ key: 'name' | 'size' | 'time'; label: string }> = [
  { key: 'name', label: '名称' },
  { key: 'size', label: '大小' },
  { key: 'time', label: '时间' }
]

const uiStore = useUIStore()
const route = useRoute()
const { copiedKey, triggerCopy } = useZeroShiftCopy()

const code = computed(() => String(route.params.code || ''))

const shareInfo = ref<ShareInfo | null>(null)
const needPassword = ref(false)
const verified = ref(false)
const password = ref('')
const showPassword = ref(false)
const verifying = ref(false)
const verifyError = ref('')
const verifyErrorKey = ref(0)
const pwdInputRef = ref<HTMLInputElement | null>(null)
const error = ref('')

const siteConfig = ref({
  share_footer: 'Powered by WOOPEN_OS // BRUTAL_EDITION'
})

const singleExtLabel = computed(() =>
  getFileExt(shareInfo.value?.target_name || '').toUpperCase() || 'FILE'
)

const quotaRemainPercent = computed(() => {
  const max = shareInfo.value?.max_downloads || 0
  if (max <= 0) return 100
  if (shareInfo.value?.download_exhausted) return 0
  const remain = Math.max(0, shareInfo.value?.remaining_downloads ?? max)
  return Math.min(100, Math.round((remain / max) * 100))
})

async function loadSiteConfig() {
  try {
    const res = await publicApi.getSiteConfig()
    if (res.code === 0 && res.data) {
      siteConfig.value = {
        share_footer: res.data.share_footer || 'Powered by WOOPEN_OS // BRUTAL_EDITION'
      }
    }
  } catch {
    // fallback defaults
  }
}

// Preview
const showPreview = ref(false)
const previewType = ref<PreviewType>('none')
const previewFileName = ref('')
const previewingFile = ref<FolderFile | null>(null)
const previewUrl = ref('')
const previewError = ref(false)
const textContent = ref('')
const textTruncated = ref(false)
const textOriginalLength = ref(0)
const textLoading = ref(false)

// Concurrency & Abort controllers
let shareReqSeq = 0
let shareAbortCtrl: AbortController | null = null
let folderReqSeq = 0
let folderAbortCtrl: AbortController | null = null
let textReqSeq = 0
let textAbortCtrl: AbortController | null = null

// Folder State
const loadingFiles = ref(false)
const folderFiles = ref<FolderFile[]>([])
const folderBreadcrumbs = ref<{ id: string; name: string }[]>([])
const currentFolderId = ref('')
const viewMode = ref('list')
const searchKeyword = ref('')
const sortBy = ref<'name' | 'size' | 'time'>('name')
const sortOrder = ref<'asc' | 'desc'>('asc')

function toggleSort(key: 'name' | 'size' | 'time') {
  if (sortBy.value === key) {
    sortOrder.value = sortOrder.value === 'asc' ? 'desc' : 'asc'
  } else {
    sortBy.value = key
    sortOrder.value = key === 'name' ? 'asc' : 'desc'
  }
}

const filteredFiles = computed(() => {
  let files = [...folderFiles.value]
  const kw = searchKeyword.value.trim().toLowerCase()
  if (kw) {
    files = files.filter((f) => f.name.toLowerCase().includes(kw))
  }
  files.sort((a, b) => {
    if (a.is_dir && !b.is_dir) return -1
    if (!a.is_dir && b.is_dir) return 1

    let cmp = 0
    if (sortBy.value === 'size') {
      cmp = (a.size || 0) - (b.size || 0)
    } else if (sortBy.value === 'time') {
      cmp = new Date(a.mod_time || 0).getTime() - new Date(b.mod_time || 0).getTime()
    } else {
      cmp = a.name.localeCompare(b.name, 'zh-CN')
    }
    return sortOrder.value === 'asc' ? cmp : -cmp
  })
  return files
})

const folderTotalBytes = computed(() =>
  filteredFiles.value.reduce((acc, f) => acc + (f.is_dir ? 0 : f.size || 0), 0)
)

const folderPreviewableFiles = computed(() =>
  filteredFiles.value.filter((f) => !f.is_dir && canPreviewFile(f.name))
)

const folderPreviewIndex = computed(() => {
  if (!previewingFile.value) return -1
  return folderPreviewableFiles.value.findIndex((f) => f.id === previewingFile.value?.id)
})

function stepFolderPreview(delta: number) {
  const next = folderPreviewableFiles.value[folderPreviewIndex.value + delta]
  if (next) previewFolderFile(next)
}

function closePreview() {
  showPreview.value = false
  previewingFile.value = null
  previewUrl.value = ''
  textContent.value = ''
  textTruncated.value = false
  textOriginalLength.value = 0
  textLoading.value = false
  previewError.value = false
  textReqSeq++
  textAbortCtrl?.abort()
  textAbortCtrl = null
}

function resetShareState() {
  closePreview()
  shareAbortCtrl?.abort()
  shareAbortCtrl = null
  folderAbortCtrl?.abort()
  folderAbortCtrl = null
  folderReqSeq++

  shareInfo.value = null
  needPassword.value = false
  verified.value = false
  password.value = ''
  showPassword.value = false
  verifying.value = false
  verifyError.value = ''
  error.value = ''
  previewType.value = 'none'
  previewFileName.value = ''
  folderFiles.value = []
  folderBreadcrumbs.value = []
  currentFolderId.value = ''
  searchKeyword.value = ''
  loadingFiles.value = false
}

async function loadShare() {
  const currentCode = code.value
  if (!currentCode) {
    error.value = '分享链接无效'
    return
  }

  error.value = ''
  const seq = ++shareReqSeq
  shareAbortCtrl?.abort()
  const controller = new AbortController()
  shareAbortCtrl = controller

  try {
    const res = await publicApi.access(currentCode, controller.signal)
    if (seq !== shareReqSeq) return

    if (res.code === 0) {
      shareInfo.value = res.data
      needPassword.value = Boolean(res.data.need_password)
      document.title = res.data.target_name ? `${res.data.target_name} - WoOpen` : 'WoOpen'

      if (!needPassword.value) {
        verified.value = true
        updateSingleFilePreviewType()
        if (res.data.target_type === 'folder') {
          loadFolderFiles()
        }
      }
    } else {
      error.value = res.message || '链接失效或不存在'
    }
  } catch (err: any) {
    if (seq !== shareReqSeq || isRequestCanceled(err)) return
    error.value = err?.response?.data?.message || '连接失败'
  }
}

async function verifyPassword() {
  if (verifying.value) return
  if (!password.value) {
    verifyError.value = '请输入提取码后再解锁'
    verifyErrorKey.value++
    uiStore.showToast('error', '验证失败', '请输入提取码')
    pwdInputRef.value?.focus()
    return
  }

  verifying.value = true
  verifyError.value = ''
  try {
    const res = await publicApi.verify(code.value, password.value)
    if (res.code === 0) {
      if (shareInfo.value) {
        shareInfo.value = {
          ...shareInfo.value,
          target_id: res.data.target_id
        }
      }
      verified.value = true
      updateSingleFilePreviewType()
      if (shareInfo.value?.target_type === 'folder') {
        loadFolderFiles()
      }
      uiStore.showToast('success', '解锁成功', '安全访问凭证已建立')
    } else {
      const msg = res.message || '提取码错误'
      verifyError.value = msg
      verifyErrorKey.value++
      uiStore.showToast('error', '验证失败', msg)
    }
  } catch (err: any) {
    const msg = err?.response?.data?.message || '提取码错误或请求频率受限'
    verifyError.value = msg
    verifyErrorKey.value++
    uiStore.showToast('error', '验证失败', msg)
  } finally {
    verifying.value = false
  }
}

function updateSingleFilePreviewType() {
  if (!shareInfo.value || shareInfo.value.target_type === 'folder') {
    previewType.value = 'none'
    return
  }
  previewType.value = detectFilePreviewType(shareInfo.value.target_name)
}

function triggerDownload(url: string) {
  if (!isSafeExternalUrl(url)) return
  const link = document.createElement('a')
  link.href = url
  link.target = '_self'
  link.rel = 'noreferrer'
  link.referrerPolicy = 'no-referrer'
  link.style.display = 'none'
  document.body.appendChild(link)
  link.click()
  link.remove()
}

function downloadFile() {
  if (shareInfo.value?.download_exhausted) {
    uiStore.showToast('error', '无法下载', '下载次数已耗尽')
    return
  }
  uiStore.showToast('success', '下载已开始', '数据传输请求已发送...')
  const url = publicApi.getDownloadUrl(code.value)
  triggerDownload(url)
}

function downloadFolderFile(file: FolderFile) {
  if (shareInfo.value?.download_exhausted) {
    uiStore.showToast('error', '无法下载', '下载次数已耗尽')
    return
  }
  const fileId = file.fid || file.id
  uiStore.showToast('success', '下载已开始', `正在获取 [${file.name}]...`)
  const url = publicApi.getDownloadUrl(code.value, fileId)
  triggerDownload(url)
}

function downloadCurrentPreview() {
  if (shareInfo.value?.download_exhausted) {
    uiStore.showToast('error', '无法下载', '下载次数已耗尽')
    return
  }
  if (shareInfo.value?.target_type === 'folder') {
    if (previewingFile.value) downloadFolderFile(previewingFile.value)
  } else {
    downloadFile()
  }
}

async function copySharePageUrl(key = 'page-url') {
  const url = window.location.href
  await triggerCopy(
    key,
    url,
    () => uiStore.showToast('success', '已复制链接', url),
    () => uiStore.showToast('error', '复制失败', '当前环境不支持自动复制')
  )
}

async function loadFolderFiles(dirId?: string) {
  const seq = ++folderReqSeq
  folderAbortCtrl?.abort()
  const controller = new AbortController()
  folderAbortCtrl = controller

  loadingFiles.value = true
  try {
    const res = await publicApi.getFiles(code.value, dirId, controller.signal)
    if (seq !== folderReqSeq) return

    if (res.code === 0) {
      folderFiles.value = res.data.files || []
      currentFolderId.value = res.data.current_id ?? (dirId || '')
      if (shareInfo.value) {
        shareInfo.value.max_downloads = res.data.max_downloads
        shareInfo.value.download_count = res.data.download_count
        shareInfo.value.remaining_downloads = res.data.remaining_downloads
        shareInfo.value.download_exhausted = res.data.download_exhausted
      }
    } else {
      uiStore.showToast('error', '加载失败', res.message || '无法加载目录内容')
    }
  } catch (err: any) {
    if (seq !== folderReqSeq || isRequestCanceled(err)) return
    if (err?.response?.status === 401) {
      closePreview()
      verified.value = false
      needPassword.value = true
      uiStore.showToast('error', '访问凭证已失效', '请重新输入提取码验证')
      return
    }
    uiStore.showToast('error', '加载失败', err?.response?.data?.message || '目录请求失败')
  } finally {
    if (seq === folderReqSeq) {
      loadingFiles.value = false
    }
  }
}

function navigateFolder(dirId: string) {
  searchKeyword.value = ''
  if (dirId === '') {
    if (folderBreadcrumbs.value.length === 0 && currentFolderId.value === '') {
      loadFolderFiles()
      return
    }
    folderBreadcrumbs.value = []
    currentFolderId.value = ''
    loadFolderFiles()
  } else {
    if (currentFolderId.value === dirId) return
    const index = folderBreadcrumbs.value.findIndex((b) => b.id === dirId)
    if (index >= 0) {
      folderBreadcrumbs.value = folderBreadcrumbs.value.slice(0, index + 1)
    }
    currentFolderId.value = dirId
    loadFolderFiles(dirId)
  }
}

function handleFileClick(file: FolderFile) {
  if (file.is_dir) {
    if (currentFolderId.value === file.id) return
    const lastCrumb = folderBreadcrumbs.value[folderBreadcrumbs.value.length - 1]
    if (!lastCrumb || lastCrumb.id !== file.id) {
      folderBreadcrumbs.value.push({ id: file.id, name: file.name })
    }
    currentFolderId.value = file.id
    loadFolderFiles(file.id)
    return
  }

  if (canPreviewFile(file.name)) {
    previewFolderFile(file)
  } else {
    downloadFolderFile(file)
  }
}

function openSingleFilePreview() {
  if (!shareInfo.value || previewType.value === 'none') return
  previewingFile.value = null
  previewFileName.value = shareInfo.value.target_name || ''
  previewUrl.value = publicApi.getPreviewUrl(code.value)
  previewError.value = false
  textContent.value = ''
  textTruncated.value = false
  textOriginalLength.value = 0
  showPreview.value = true

  if (previewType.value === 'text') {
    loadTextContent()
  }
}

function previewFolderFile(file: FolderFile) {
  const detected = detectFilePreviewType(file.name)
  previewingFile.value = file
  previewFileName.value = file.name
  previewType.value = detected
  previewError.value = false
  textContent.value = ''
  textTruncated.value = false
  textOriginalLength.value = 0

  const fileId = file.fid || file.id
  previewUrl.value = publicApi.getPreviewUrl(code.value, fileId)
  showPreview.value = true

  if (detected === 'text') {
    loadTextContent(fileId)
  }
}

async function loadTextContent(fileId?: string) {
  const seq = ++textReqSeq
  textAbortCtrl?.abort()
  const controller = new AbortController()
  textAbortCtrl = controller

  textLoading.value = true
  previewError.value = false
  textTruncated.value = false
  textOriginalLength.value = 0

  try {
    const res = await publicApi.getTextContent(code.value, fileId, controller.signal)
    if (seq !== textReqSeq) return
    const decoded = decodeTextContent(res.data.content_base64)
    const truncatedResult = truncatePreviewText(decoded)
    textContent.value = truncatedResult.text
    textTruncated.value = truncatedResult.truncated
    textOriginalLength.value = truncatedResult.originalLength
  } catch (err: any) {
    if (seq !== textReqSeq || isRequestCanceled(err)) return
    if (err?.response?.status === 401) {
      closePreview()
      verified.value = false
      needPassword.value = true
      uiStore.showToast('error', '访问凭证已失效', '请重新输入提取码验证')
      return
    }
    previewError.value = true
  } finally {
    if (seq === textReqSeq) {
      textLoading.value = false
    }
  }
}

function formatDateShort(dateStr: string): string {
  if (!dateStr || dateStr.startsWith('0001')) return '-'
  const d = new Date(dateStr)
  if (Number.isNaN(d.getTime())) return '-'
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  const hh = String(d.getHours()).padStart(2, '0')
  const mm = String(d.getMinutes()).padStart(2, '0')
  return `${y}-${m}-${day} ${hh}:${mm}`
}

watch(code, (newCode, oldCode) => {
  if (newCode !== oldCode) {
    resetShareState()
    loadShare()
  }
})

onMounted(() => {
  loadSiteConfig()
  loadShare()
})

onUnmounted(() => {
  shareAbortCtrl?.abort()
  folderAbortCtrl?.abort()
  textAbortCtrl?.abort()
})
</script>

<style scoped>
.share-page-wrapper {
  width: 100%;
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px 16px;
}

.gate-window {
  width: min(490px, 100%);
}

.single-window {
  width: min(620px, 100%);
}

.folder-window {
  width: min(1040px, 100%);
}

.connecting-window {
  width: min(380px, 100%);
}

/* Password Gate */
.gate-body {
  padding: 24px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.gate-body.centered {
  align-items: center;
  text-align: center;
}

.gate-target-box {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px;
  background: var(--surface-subtle);
  border: 2px solid var(--ink-primary);
}

.gate-target-meta {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  min-width: 0;
}

.gate-target-name {
  font-size: 14px;
  word-break: break-all;
}

.gate-heading h1 {
  margin: 0 0 6px;
  font-size: 24px;
  font-weight: 900;
}

.gate-heading p {
  margin: 0;
  font-size: 11px;
  color: var(--ink-muted);
}

.pwd-row {
  display: flex;
  align-items: stretch;
}

.pwd-input {
  flex: 1;
  border-right: none;
}

.pwd-eye-btn {
  width: 44px;
  border: var(--border-2);
  background: var(--surface-subtle);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
}

.pwd-eye-btn:hover {
  background: var(--acid-cyan);
}

.gate-error {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  background: #ffe8e8;
  border: 2px solid var(--signal-red);
  color: #9e0000;
  font-family: var(--font-mono);
  font-size: 12px;
  font-weight: 800;
}

/* Content Window */
.share-content-body {
  padding: 22px;
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.target-header-card {
  display: flex;
  align-items: flex-start;
  gap: 16px;
  padding: 16px;
  background: var(--surface-subtle);
  border: var(--border-3);
  box-shadow: var(--shadow-sm);
}

.target-header-info {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.target-badges {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.target-title {
  margin: 0;
  font-size: 22px;
  font-weight: 900;
  line-height: 1.25;
  word-break: break-all;
}

.target-desc {
  margin: 2px 0 0;
  padding: 8px 10px;
  background: var(--surface-window);
  border: 2px dashed var(--ink-primary);
  font-size: 13px;
  color: var(--ink-secondary);
}

/* Quota Bar */
.quota-box {
  padding: 12px 14px;
  background: var(--surface-window);
  border: 2px solid var(--ink-primary);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.quota-top {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  font-weight: 800;
}

.quota-exhausted {
  color: var(--signal-red);
}

/* Single File Actions */
.single-file-actions {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.single-cta-row {
  display: flex;
  gap: 12px;
}

.single-cta-row .brutal-btn {
  flex: 1;
}

.single-secondary-row {
  display: flex;
  justify-content: center;
}

/* Folder Toolbar & Browser */
.folder-section {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.folder-toolbar {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  background: var(--surface-subtle);
  border: 2px solid var(--ink-primary);
}

.nav-breadcrumbs {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.crumb-btn {
  background: var(--surface-window);
  border: 2px solid var(--ink-primary);
  padding: 4px 10px;
  font-family: var(--font-mono);
  font-size: 12px;
  font-weight: 800;
  cursor: pointer;
}

.crumb-btn.active {
  background: var(--ink-primary);
  color: var(--acid-lime);
}

.crumb-sep {
  font-weight: 900;
  color: var(--ink-muted);
}

.toolbar-controls {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.search-wrap {
  position: relative;
  flex: 1;
  min-width: 180px;
  max-width: 300px;
}

.mini-search {
  padding: 6px 28px 6px 10px;
  font-size: 12px;
}

.mini-clear {
  position: absolute;
  right: 5px;
  top: 50%;
  transform: translateY(-50%);
  width: 20px;
  height: 20px;
  border: 1.5px solid var(--ink-primary);
  background: var(--surface-window);
  font-weight: 900;
  cursor: pointer;
}

.sort-pills {
  display: inline-flex;
  gap: 4px;
}

.sort-pill {
  border: 2px solid var(--ink-primary);
  background: var(--surface-window);
  padding: 5px 9px;
  font-size: 11px;
  font-weight: 800;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.sort-pill.active {
  background: var(--ink-primary);
  color: var(--acid-lime);
}

.folder-loading {
  padding: 42px 20px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  border: 2px solid var(--ink-primary);
  background: var(--surface-subtle);
  font-size: 12px;
  font-weight: 800;
}

.share-file-cell {
  display: flex;
  align-items: center;
  gap: 10px;
  cursor: pointer;
  min-width: 0;
}

.share-file-stack {
  display: flex;
  flex-direction: column;
  min-width: 0;
  flex: 1;
}

.share-file-name {
  font-weight: 800;
  word-break: break-all;
}

.share-file-cell:hover .share-file-name {
  text-decoration: underline;
  text-decoration-thickness: 2px;
}

.mobile-file-meta {
  display: none;
  font-size: 11px;
  color: var(--ink-muted);
}

.muted-text {
  font-size: 12px;
  color: var(--ink-secondary);
}

.row-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.folder-grid-v2 {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(195px, 1fr));
  gap: 12px;
}

.folder-grid-card {
  background: var(--surface-window);
  border: var(--border-3);
  box-shadow: 4px 4px 0 var(--ink-primary);
  display: flex;
  flex-direction: column;
  cursor: pointer;
  transition: transform var(--dur-hover) var(--ease-out), box-shadow var(--dur-hover) var(--ease-out);
}

.folder-grid-card:hover {
  transform: translate(-2px, -2px);
  box-shadow: 6px 6px 0 var(--ink-primary);
}

.grid-stage {
  height: 110px;
  background: var(--surface-subtle);
  border-bottom: var(--border-2);
  display: flex;
  align-items: center;
  justify-content: center;
}

.grid-info {
  padding: 10px;
  display: flex;
  flex-direction: column;
  gap: 6px;
  flex: 1;
}

.grid-name {
  font-weight: 800;
  font-size: 13px;
  word-break: break-all;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.grid-size {
  font-size: 11px;
  color: var(--ink-muted);
}

.grid-actions {
  margin-top: auto;
  display: flex;
  gap: 6px;
  padding-top: 6px;
  border-top: 1.5px dashed var(--surface-muted);
}

.folder-summary {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  font-weight: 800;
  color: var(--ink-secondary);
  padding: 6px 2px 0;
}

/* Error & Connecting */
.err-code-stamp {
  font-size: 46px;
  font-weight: 900;
  color: var(--signal-red);
  text-shadow: 4px 4px 0 var(--ink-primary);
  line-height: 1;
}

.err-heading {
  margin: 0;
  font-size: 20px;
  font-weight: 900;
}

.err-desc {
  margin: 0;
  font-size: 12px;
  color: var(--ink-muted);
}

.err-actions {
  display: flex;
  gap: 10px;
  width: 100%;
  margin-top: 4px;
}

.err-actions .brutal-btn {
  flex: 1;
}

.connecting-body {
  padding: 36px 24px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
  font-size: 13px;
  font-weight: 800;
}

.share-window-footer {
  padding: 10px 16px;
  background: var(--surface-subtle);
  border-top: var(--border-3);
  font-size: 11px;
  font-weight: 800;
  color: var(--ink-secondary);
  text-align: center;
}

@media (max-width: 768px) {
  .share-page-wrapper {
    align-items: flex-start;
    padding: 14px 10px 28px;
  }

  .share-content-body {
    padding: 14px;
  }

  .target-title {
    font-size: 18px;
  }

  .single-cta-row {
    flex-direction: column;
  }

  .mobile-file-meta {
    display: block;
  }

  .folder-grid-v2 {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }
}
</style>
