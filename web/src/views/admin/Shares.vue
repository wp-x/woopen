<template>
  <div class="shares-page">
    <!-- Top Filter & Search Bar -->
    <section class="brutal-card filter-bar">
      <div class="filter-top">
        <div class="filter-pills">
          <button
            v-for="tab in filterTabs"
            :key="tab.key"
            type="button"
            class="filter-pill mono"
            :class="{ active: activeFilter === tab.key }"
            @click="activeFilter = tab.key"
          >
            <span>{{ tab.label }}</span>
            <span class="pill-count">{{ tab.count }}</span>
          </button>
        </div>

        <div class="filter-right">
          <div class="search-box">
            <input
              v-model="searchKeyword"
              type="text"
              class="brutal-input search-input"
              placeholder="检索文件名 / 短码 / 备注..."
            />
            <button
              v-if="searchKeyword"
              type="button"
              class="search-clear"
              aria-label="清空"
              @click="searchKeyword = ''"
            >
              ×
            </button>
          </div>
          <button
            type="button"
            class="brutal-btn sm subtle"
            :disabled="loading"
            @click="loadShares"
          >
            {{ loading ? '加载中...' : '刷新' }}
          </button>
        </div>
      </div>
    </section>

    <!-- Loading -->
    <div v-if="loading && shares.length === 0" class="brutal-card loading-box">
      <div class="dot-matrix-loader">
        <span></span><span></span><span></span>
        <span></span><span></span><span></span>
        <span></span><span></span><span></span>
      </div>
      <span class="mono">LOADING_SHARE_REGISTRY...</span>
    </div>

    <!-- Empty -->
    <div v-else-if="filteredShares.length === 0" class="brutal-empty">
      <span class="brutal-empty-code">{{ shares.length === 0 ? 'EMPTY_REGISTRY' : 'NO_FILTER_MATCH' }}</span>
      <div class="brutal-empty-title">
        {{ shares.length === 0 ? '还没有任何分享记录' : '没有符合筛选条件的分享' }}
      </div>
      <div class="brutal-empty-desc">
        {{ shares.length === 0 ? '在「文件浏览」中点击任意文件或文件夹的「分享」即可创建短链接。' : '尝试切换上方分类筛选或清空搜索关键词。' }}
      </div>
      <button
        v-if="shares.length > 0"
        type="button"
        class="brutal-btn sm ghost"
        @click="resetFilters"
      >
        重置筛选
      </button>
    </div>

    <!-- Shares Brutalist Table -->
    <div v-else class="brutal-table-wrap">
      <table class="brutal-table shares-table">
        <thead>
          <tr>
            <th>目标名称</th>
            <th style="width: 210px;">短链接（点击复制）</th>
            <th class="hide-mobile" style="width: 150px;">状态与权限</th>
            <th class="hide-mobile" style="width: 170px;">访问 / 过期</th>
            <th class="col-actions" style="width: 224px;">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in filteredShares" :key="row.id">
            <td>
              <div class="share-target">
                <FileStamp :name="row.target_name" :is-dir="row.target_type === 'folder'" size="sm" />
                <div class="share-target-meta">
                  <div class="share-title-line">
                    <span class="share-name-text" :title="row.target_name">{{ row.target_name }}</span>
                    <span
                      class="brutal-badge"
                      :class="isDirectFile(row) ? 'lime' : row.target_type === 'folder' ? 'amber' : 'cyan'"
                    >
                      {{ isDirectFile(row) ? '直连 /f/' : row.target_type === 'folder' ? '目录' : '分享 /s/' }}
                    </span>
                  </div>
                  <div v-if="row.description" class="share-desc" :title="row.description">
                    {{ row.description }}
                  </div>
                  <div class="mobile-sub mono">
                    {{ getShareStatus(row).label }} ·
                    <template v-if="isDirectFile(row)">引用 {{ row.download_count }}</template>
                    <template v-else>{{ row.view_count }}/{{ row.download_count }}</template>
                  </div>
                </div>
              </div>
            </td>

            <td>
              <div class="shortlink-cell">
                <button
                  type="button"
                  class="shortlink-pill"
                  :class="{ 'is-copied': copiedKey === `link-${row.id}` }"
                  data-tip="点击复制完整链接"
                  @click="copyLink(row)"
                >
                  <span class="copy-idle">{{ isDirectFile(row) ? '/f/' : '/s/' }}{{ row.share_code }}</span>
                  <span class="copy-done">✓ COPIED</span>
                </button>
                <button
                  type="button"
                  class="brutal-btn icon-only ghost"
                  data-tip="新标签页打开"
                  aria-label="打开链接"
                  @click="openLink(row.share_code, isDirectFile(row))"
                >
                  ↗
                </button>
              </div>
            </td>

            <td class="hide-mobile">
              <div class="status-stack">
                <span class="brutal-badge" :class="getShareStatus(row).tone">
                  {{ getShareStatus(row).label }}
                </span>
                <span v-if="row.password" class="brutal-badge amber">需提取码</span>
                <span v-else class="brutal-badge muted">公开</span>
              </div>
            </td>

            <td class="hide-mobile mono stats-cell">
              <div class="stats-main">
                <template v-if="isDirectFile(row)">引用 {{ row.download_count }}</template>
                <template v-else>{{ row.view_count }} 访 / {{ row.download_count }} 下</template>
              </div>
              <div v-if="row.max_downloads > 0" class="stats-sub">
                限额 {{ row.download_count }}/{{ row.max_downloads }}
              </div>
              <div class="stats-sub">
                {{ row.expire_at ? formatDateShort(row.expire_at) : '永不过期' }}
              </div>
            </td>

            <td class="col-actions">
              <div class="row-actions">
                <button
                  v-if="isDirectFile(row)"
                  type="button"
                  class="brutal-btn icon-only cyan"
                  data-tip="获取 Markdown/HTML 嵌入代码"
                  aria-label="嵌入代码"
                  @click="showEmbed(row)"
                >
                  &lt;/&gt;
                </button>
                <button
                  type="button"
                  class="brutal-btn icon-only ghost"
                  data-tip="查看分享二维码"
                  aria-label="二维码"
                  @click="showQRCode(row)"
                >
                  <svg viewBox="0 0 20 20" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2">
                    <rect x="2.5" y="2.5" width="5.5" height="5.5" />
                    <rect x="12" y="2.5" width="5.5" height="5.5" />
                    <rect x="2.5" y="12" width="5.5" height="5.5" />
                    <path d="M12 12h2.5v2.5H12zM15 15h2.5v2.5H15z" fill="currentColor" stroke="none" />
                  </svg>
                </button>
                <button
                  type="button"
                  class="brutal-btn sm ghost"
                  @click="openEditDialog(row)"
                >
                  编辑
                </button>
                <button
                  type="button"
                  class="brutal-btn icon-only danger"
                  data-tip="删除此分享"
                  aria-label="删除"
                  @click="openDeleteModal(row, $event)"
                >
                  <svg viewBox="0 0 20 20" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2">
                    <path d="M4 5.5h12M8 5.5V3.5h4v2M6 5.5l.8 11h6.4l.8-11" />
                  </svg>
                </button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Pagination -->
    <div v-if="total > pageSize" class="pagination-bar">
      <span class="mono page-info">共 {{ total }} 条 · 第 {{ page }} / {{ totalPages }} 页</span>
      <div class="page-btns">
        <button
          type="button"
          class="brutal-btn sm ghost"
          :disabled="page <= 1"
          @click="goToPage(page - 1)"
        >
          ← 上一页
        </button>
        <button
          type="button"
          class="brutal-btn sm ghost"
          :disabled="page >= totalPages"
          @click="goToPage(page + 1)"
        >
          下一页 →
        </button>
      </div>
    </div>

    <!-- 1. EDIT SHARE MODAL -->
    <Teleport to="body">
      <Transition name="brutal-modal">
        <div v-if="editDialogVisible" class="brutal-modal-backdrop" @click.self="editDialogVisible = false">
          <div class="brutal-modal-panel" style="width: min(540px, 100%);" role="dialog" aria-modal="true" aria-label="编辑分享">
            <div class="window-header">
              <div class="window-header-left">
                <span class="window-dot-led"></span>
                <span>编辑分享 // EDIT_SHARE</span>
              </div>
              <button type="button" class="win-ctrl-btn close" @click="editDialogVisible = false">X</button>
            </div>

            <div class="brutal-modal-body form-stack">
              <div>
                <label class="brutal-label" for="edit-code">&gt; 短链接</label>
                <div class="prefix-input">
                  <span class="input-prefix mono">{{ editForm.is_direct ? '/f/' : '/s/' }}</span>
                  <input id="edit-code" v-model="editForm.share_code" type="text" class="brutal-input" />
                </div>
              </div>

              <div v-if="editForm.target_type === 'file'" class="toggle-row">
                <div>
                  <div class="brutal-label" style="margin-bottom: 2px;">&gt; 直连模式 (/f/)</div>
                  <div class="brutal-field-tip" style="margin-top: 0;">图床/外链直接返回文件流，不支持提取码。</div>
                </div>
                <div class="brutal-toggle" @click="editForm.is_direct = !editForm.is_direct">
                  <div class="brutal-toggle-track" :class="{ on: editForm.is_direct }">
                    <div class="brutal-toggle-thumb"></div>
                  </div>
                </div>
              </div>
              <div v-else class="brutal-badge amber">文件夹固定使用 /s/ 目录树分享</div>

              <div class="two-col-fields">
                <div>
                  <label class="brutal-label" for="edit-pwd">&gt; 访问密码</label>
                  <input
                    id="edit-pwd"
                    v-model="editForm.password"
                    type="text"
                    class="brutal-input"
                    :disabled="editForm.is_direct"
                    :placeholder="editForm.is_direct ? '直连模式不可设置密码' : '留空则无需密码'"
                  />
                </div>
                <div>
                  <label class="brutal-label" for="edit-max-dl">&gt; 下载次数上限 (0=不限)</label>
                  <input
                    id="edit-max-dl"
                    v-model.number="editForm.max_downloads"
                    type="number"
                    min="0"
                    max="99999"
                    class="brutal-input"
                  />
                </div>
              </div>

              <div>
                <span class="brutal-label">&gt; 过期时间</span>
                <div class="preset-pills">
                  <button
                    v-for="p in editPresets"
                    :key="p.key"
                    type="button"
                    class="preset-pill mono"
                    :class="{ active: editExpirePreset === p.key }"
                    @click="applyEditExpirePreset(p.key)"
                  >
                    {{ p.label }}
                  </button>
                </div>
                <div v-if="editExpirePreset === 'custom'" style="margin-top: 8px;">
                  <el-date-picker
                    v-model="editForm.expire_at"
                    type="datetime"
                    placeholder="选择自定义过期时间"
                    style="width: 100%;"
                  />
                </div>
              </div>

              <div>
                <label class="brutal-label" for="edit-desc">&gt; 备注</label>
                <textarea id="edit-desc" v-model="editForm.description" rows="2" class="brutal-textarea"></textarea>
              </div>

              <div class="toggle-row">
                <div>
                  <div class="brutal-label" style="margin-bottom: 2px;">&gt; 启用状态</div>
                  <div class="brutal-field-tip" style="margin-top: 0;">停用后链接将暂时无法访问，保留统计数据。</div>
                </div>
                <div class="brutal-toggle" @click="editForm.is_active = !editForm.is_active">
                  <div class="brutal-toggle-track" :class="{ on: editForm.is_active }">
                    <div class="brutal-toggle-thumb"></div>
                  </div>
                </div>
              </div>
            </div>

            <div class="brutal-modal-footer">
              <button type="button" class="brutal-btn ghost" @click="editDialogVisible = false">取消</button>
              <button type="button" class="brutal-btn lime" :disabled="updating" @click="updateShare">
                {{ updating ? '保存中...' : '保存修改' }}
              </button>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- 2. EMBED CODE MODAL -->
    <Teleport to="body">
      <Transition name="brutal-modal">
        <div v-if="embedDialogVisible" class="brutal-modal-backdrop" @click.self="embedDialogVisible = false">
          <div class="brutal-modal-panel" style="width: min(580px, 100%);" role="dialog" aria-modal="true" aria-label="嵌入代码">
            <div class="window-header">
              <div class="window-header-left">
                <span class="window-dot-led cyan"></span>
                <span>外链嵌入代码 // EMBED_SNIPPETS</span>
              </div>
              <button type="button" class="win-ctrl-btn close" @click="embedDialogVisible = false">X</button>
            </div>
            <div class="brutal-modal-body embed-list">
              <div v-for="(item, idx) in embedSnippets" :key="item.label" class="embed-item">
                <div class="brutal-label">{{ item.label }}</div>
                <div class="embed-row">
                  <input :value="item.code" readonly class="brutal-input embed-input" />
                  <button
                    type="button"
                    class="shortlink-pill"
                    :class="{ 'is-copied': copiedKey === `embed-${idx}` }"
                    @click="copySnippet(`embed-${idx}`, item.code, item.label)"
                  >
                    <span class="copy-idle">复制</span>
                    <span class="copy-done">✓ COPIED</span>
                  </button>
                </div>
              </div>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- 3. QR TICKET MODAL (#018 Holo Tilt) -->
    <Teleport to="body">
      <Transition name="brutal-modal">
        <div v-if="qrcodeDialogVisible" class="brutal-modal-backdrop" @click.self="qrcodeDialogVisible = false">
          <div v-holo-tilt class="brutal-modal-panel" style="width: min(400px, 100%);" role="dialog" aria-modal="true" aria-label="分享二维码">
            <div class="window-header lime">
              <div class="window-header-left">
                <span class="window-dot-led"></span>
                <span>访问票券 // QR_TICKET</span>
              </div>
              <button type="button" class="win-ctrl-btn close" @click="qrcodeDialogVisible = false">X</button>
            </div>

            <div class="brutal-modal-body qr-body">
              <div v-if="loadingQRCode" class="qr-loader">
                <div class="dot-matrix-loader">
                  <span></span><span></span><span></span>
                  <span></span><span></span><span></span>
                  <span></span><span></span><span></span>
                </div>
                <span class="mono">GENERATING_QR_MATRIX...</span>
              </div>
              <template v-else>
                <div class="qr-frame">
                  <img
                    v-if="qrcodeData && qrcodeData.startsWith('data:image/')"
                    :src="qrcodeData"
                    alt="QR Code"
                    class="qrcode-image"
                  />
                </div>
                <div class="qr-url mono">{{ qrcodeUrl }}</div>
                <div class="qr-actions">
                  <button
                    type="button"
                    class="shortlink-pill qr-copy"
                    :class="{ 'is-copied': copiedKey === 'qr-url' }"
                    @click="copySnippet('qr-url', qrcodeUrl || getShareUrl(currentShareCode, currentShareIsDirect), '分享链接')"
                  >
                    <span class="copy-idle">复制链接</span>
                    <span class="copy-done">✓ 已复制</span>
                  </button>
                  <button type="button" class="brutal-btn cyan" :disabled="!qrcodeData" @click="downloadQRCode">
                    下载 PNG
                  </button>
                </div>
              </template>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- 4. DELETE CONFIRM MODAL (#014 Shards) -->
    <Teleport to="body">
      <Transition name="brutal-modal">
        <div v-if="deleteTarget" class="brutal-modal-backdrop" @click.self="deleteTarget = null">
          <div class="brutal-modal-panel" style="width: min(440px, 100%);" role="dialog" aria-modal="true" aria-label="删除分享确认">
            <div class="window-header danger">
              <div class="window-header-left">
                <span class="window-dot-led"></span>
                <span>删除分享 // REVOKE_SHARE</span>
              </div>
              <button type="button" class="win-ctrl-btn close" @click="deleteTarget = null">X</button>
            </div>
            <div class="hazard-stripe red"></div>
            <div class="brutal-modal-body">
              <p class="delete-copy">
                确定永久撤销 <strong>{{ deleteTarget.target_name }}</strong> 的分享链接（<code>{{ isDirectFile(deleteTarget) ? '/f/' : '/s/' }}{{ deleteTarget.share_code }}</code>）吗？网盘原文件不会被删除。
              </p>
            </div>
            <div class="brutal-modal-footer">
              <button type="button" class="brutal-btn ghost" :disabled="deleting" @click="deleteTarget = null">
                取消
              </button>
              <button
                ref="confirmDeleteBtnRef"
                type="button"
                class="brutal-btn danger"
                :disabled="deleting"
                @click="confirmDeleteShare"
              >
                {{ deleting ? '删除中...' : '确认删除' }}
              </button>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import FileStamp from '../../components/FileStamp.vue'
import { shareApi } from '../../api'
import { useUIStore } from '../../stores/ui'
import {
  escapeHtmlAttr,
  escapeMarkdownAlt,
  escapeMarkdownUrl,
  isSafeExternalUrl,
  isValidShareCode
} from '../../utils/escape'
import { spawnBrutalShards, useZeroShiftCopy, vHoloTilt } from '../../utils/motion'

interface Share {
  id: number
  share_code: string
  target_type: string
  target_id: string
  target_name: string
  password: string
  expire_at: string | null
  description: string
  is_active: boolean
  view_count: number
  download_count: number
  max_downloads: number
  is_direct: boolean
  created_at: string
}

type FilterKey = 'all' | 'share' | 'folder' | 'direct' | 'inactive'
type EditExpirePreset = 'never' | '1d' | '7d' | '30d' | 'custom'

const editPresets: Array<{ key: EditExpirePreset; label: string }> = [
  { key: 'never', label: '永不过期' },
  { key: '1d', label: '+1 天' },
  { key: '7d', label: '+7 天' },
  { key: '30d', label: '+30 天' },
  { key: 'custom', label: '自定义' }
]

const uiStore = useUIStore()
const { copiedKey, triggerCopy } = useZeroShiftCopy()

const loading = ref(false)
const shares = ref<Share[]>([])
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)

const activeFilter = ref<FilterKey>('all')
const searchKeyword = ref('')

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)))

function isDirectFile(share: Share): boolean {
  return share.target_type === 'file' && Boolean(share.is_direct)
}

function isExpired(share: Share): boolean {
  if (!share.expire_at) return false
  const t = new Date(share.expire_at).getTime()
  return !Number.isNaN(t) && t <= Date.now()
}

function isExhausted(share: Share): boolean {
  return share.max_downloads > 0 && share.download_count >= share.max_downloads
}

function getShareStatus(share: Share): { label: string; tone: string; inactive: boolean } {
  if (!share.is_active) return { label: '已停用', tone: 'muted', inactive: true }
  if (isExpired(share)) return { label: '已过期', tone: 'red', inactive: true }
  if (isExhausted(share)) return { label: '次数耗尽', tone: 'red', inactive: true }
  return { label: '生效中', tone: 'green', inactive: false }
}

const filterTabs = computed(() => {
  const all = shares.value
  return [
    { key: 'all' as FilterKey, label: '全部', count: all.length },
    { key: 'share' as FilterKey, label: '常规 /s/', count: all.filter((s) => s.target_type === 'file' && !s.is_direct).length },
    { key: 'folder' as FilterKey, label: '目录', count: all.filter((s) => s.target_type === 'folder').length },
    { key: 'direct' as FilterKey, label: '直连 /f/', count: all.filter((s) => isDirectFile(s)).length },
    { key: 'inactive' as FilterKey, label: '停用/受限', count: all.filter((s) => getShareStatus(s).inactive).length }
  ]
})

const filteredShares = computed(() => {
  const kw = searchKeyword.value.trim().toLowerCase()
  return shares.value.filter((s) => {
    if (activeFilter.value === 'share' && !(s.target_type === 'file' && !s.is_direct)) return false
    if (activeFilter.value === 'folder' && s.target_type !== 'folder') return false
    if (activeFilter.value === 'direct' && !isDirectFile(s)) return false
    if (activeFilter.value === 'inactive' && !getShareStatus(s).inactive) return false

    if (kw) {
      const hay = `${s.target_name} ${s.share_code} ${s.description || ''}`.toLowerCase()
      return hay.includes(kw)
    }
    return true
  })
})

function resetFilters() {
  activeFilter.value = 'all'
  searchKeyword.value = ''
}

async function loadShares() {
  loading.value = true
  try {
    const res = await shareApi.list(page.value, pageSize.value)
    shares.value = res.data.shares || []
    total.value = res.data.total || 0
  } catch {
    // handled
  } finally {
    loading.value = false
  }
}

function goToPage(next: number) {
  page.value = Math.max(1, Math.min(totalPages.value, next))
  loadShares()
}

function getShareUrl(code: string, isDirect = false): string {
  return `${window.location.origin}/${isDirect ? 'f' : 's'}/${encodeURIComponent(code)}`
}

function openLink(code: string, isDirect = false) {
  const url = getShareUrl(code, isDirect)
  if (!isSafeExternalUrl(url)) return
  window.open(url, '_blank', 'noopener,noreferrer')
}

async function copyLink(share: Share) {
  const url = getShareUrl(share.share_code, isDirectFile(share))
  await triggerCopy(
    `link-${share.id}`,
    url,
    () => uiStore.showToast('success', '链接已复制', url),
    () => uiStore.showToast('error', '复制失败', '当前环境不支持自动复制')
  )
}

async function copySnippet(key: string, text: string, label: string) {
  await triggerCopy(
    key,
    text,
    () => uiStore.showToast('success', '已复制', `${label}已复制到剪贴板`),
    () => uiStore.showToast('error', '复制失败', '当前环境不支持自动复制')
  )
}

// Edit Modal
const editDialogVisible = ref(false)
const updating = ref(false)
const editExpirePreset = ref<EditExpirePreset>('never')
const editForm = ref({
  id: 0,
  target_type: 'file',
  share_code: '',
  password: '',
  expire_at: null as Date | null,
  description: '',
  is_active: true,
  max_downloads: 0,
  is_direct: false
})

function applyEditExpirePreset(preset: EditExpirePreset) {
  editExpirePreset.value = preset
  const now = Date.now()
  if (preset === 'never') editForm.value.expire_at = null
  else if (preset === '1d') editForm.value.expire_at = new Date(now + 86400_000)
  else if (preset === '7d') editForm.value.expire_at = new Date(now + 7 * 86400_000)
  else if (preset === '30d') editForm.value.expire_at = new Date(now + 30 * 86400_000)
}

function openEditDialog(share: Share) {
  editForm.value = {
    id: share.id,
    target_type: share.target_type,
    share_code: share.share_code,
    password: share.password,
    expire_at: share.expire_at ? new Date(share.expire_at) : null,
    description: share.description,
    is_active: share.is_active,
    max_downloads: share.max_downloads || 0,
    is_direct: isDirectFile(share)
  }
  editExpirePreset.value = share.expire_at ? 'custom' : 'never'
  editDialogVisible.value = true
}

async function updateShare() {
  const trimmedCode = editForm.value.share_code.trim()
  if (!trimmedCode || !isValidShareCode(trimmedCode)) {
    ElMessage.warning('短链接仅支持 3-64 位字母、数字、下划线或连字符')
    return
  }

  updating.value = true
  try {
    const data: Record<string, any> = {
      share_code: trimmedCode,
      password: editForm.value.is_direct ? '' : editForm.value.password,
      description: editForm.value.description,
      is_active: editForm.value.is_active,
      max_downloads: editForm.value.max_downloads > 0 ? editForm.value.max_downloads : 0,
      is_direct: editForm.value.target_type === 'file' && editForm.value.is_direct,
      expire_at: editForm.value.expire_at ? editForm.value.expire_at.toISOString() : ''
    }
    await shareApi.update(editForm.value.id, data)
    uiStore.showToast('success', '更新成功', `分享 /${data.is_direct ? 'f' : 's'}/${trimmedCode} 已保存`)
    editDialogVisible.value = false
    loadShares()
  } catch {
    // handled
  } finally {
    updating.value = false
  }
}

// Embed Modal
const embedDialogVisible = ref(false)
const embedSnippets = ref<{ label: string; code: string }[]>([])

function showEmbed(share: Share) {
  const url = getShareUrl(share.share_code, true)
  const rawName = share.target_name || 'file'
  const safeHtmlUrl = escapeHtmlAttr(url)
  const safeHtmlAlt = escapeHtmlAttr(rawName)
  const safeMdAlt = escapeMarkdownAlt(rawName)
  const safeMdUrl = escapeMarkdownUrl(url)
  embedSnippets.value = [
    { label: '直链 URL', code: url },
    { label: 'HTML 图片（含 no-referrer）', code: `<img src="${safeHtmlUrl}" alt="${safeHtmlAlt}" referrerpolicy="no-referrer">` },
    { label: 'Markdown', code: `![${safeMdAlt}](${safeMdUrl})` },
    { label: 'HTML 视频', code: `<video src="${safeHtmlUrl}" controls></video>` },
    { label: 'BBCode', code: `[img]${url}[/img]` }
  ]
  embedDialogVisible.value = true
}

// QR Code Modal
const qrcodeDialogVisible = ref(false)
const loadingQRCode = ref(false)
const qrcodeData = ref('')
const qrcodeUrl = ref('')
const currentShareCode = ref('')
const currentShareIsDirect = ref(false)

async function showQRCode(share: Share) {
  currentShareCode.value = share.share_code
  currentShareIsDirect.value = isDirectFile(share)
  qrcodeDialogVisible.value = true
  loadingQRCode.value = true
  qrcodeData.value = ''
  qrcodeUrl.value = ''

  try {
    const res = await shareApi.getQRCode(share.id)
    qrcodeData.value = res.data.qrcode
    qrcodeUrl.value = res.data.share_url
  } catch {
    // handled
  } finally {
    loadingQRCode.value = false
  }
}

function downloadQRCode() {
  if (!qrcodeData.value || !qrcodeData.value.startsWith('data:image/')) return
  const link = document.createElement('a')
  link.href = qrcodeData.value
  link.download = `share-${currentShareCode.value}.png`
  link.click()
}

// Delete Modal with #014 shards
const deleteTarget = ref<Share | null>(null)
const deleteOriginRect = ref<DOMRect | null>(null)
const confirmDeleteBtnRef = ref<HTMLButtonElement | null>(null)
const deleting = ref(false)

function openDeleteModal(share: Share, ev: MouseEvent) {
  deleteTarget.value = share
  deleteOriginRect.value =
    ev.currentTarget instanceof HTMLElement ? ev.currentTarget.getBoundingClientRect() : null
}

async function confirmDeleteShare() {
  if (!deleteTarget.value || deleting.value) return
  deleting.value = true
  try {
    await shareApi.delete(deleteTarget.value.id)
    spawnBrutalShards(confirmDeleteBtnRef.value || deleteOriginRect.value, 12)
    uiStore.playSfx('click')
    uiStore.showToast('success', '分享已撤销', `${deleteTarget.value.target_name} 链接已删除`)
    deleteTarget.value = null
    loadShares()
  } catch {
    // handled
  } finally {
    deleting.value = false
  }
}

function formatDateShort(dateStr: string): string {
  if (!dateStr) return '永不过期'
  const d = new Date(dateStr)
  if (Number.isNaN(d.getTime())) return '-'
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  const hh = String(d.getHours()).padStart(2, '0')
  const mm = String(d.getMinutes()).padStart(2, '0')
  return `${y}-${m}-${day} ${hh}:${mm}`
}

onMounted(() => {
  loadShares()
})
</script>

<style scoped>
.shares-page {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.filter-bar {
  padding: 12px 14px;
}

.filter-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.filter-pills {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.filter-pill {
  background: var(--surface-window);
  border: 2px solid var(--ink-primary);
  padding: 6px 10px;
  font-size: 11px;
  font-weight: 800;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  transition: background-color var(--dur-hover) var(--ease-out);
}

.filter-pill:hover {
  background: var(--acid-cyan);
}

.filter-pill.active {
  background: var(--acid-lime);
  box-shadow: 2px 2px 0 var(--ink-primary);
}

.pill-count {
  background: var(--ink-primary);
  color: var(--pure-white);
  padding: 0 5px;
  font-size: 10px;
}

.filter-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  justify-content: flex-end;
  min-width: 220px;
}

.search-box {
  position: relative;
  flex: 1;
  max-width: 280px;
}

.search-input {
  padding: 7px 30px 7px 10px;
  font-size: 12px;
}

.search-clear {
  position: absolute;
  right: 6px;
  top: 50%;
  transform: translateY(-50%);
  width: 20px;
  height: 20px;
  border: 1.5px solid var(--ink-primary);
  background: var(--surface-window);
  font-weight: 900;
  cursor: pointer;
}

.loading-box {
  padding: 46px 20px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  font-size: 12px;
  font-weight: 800;
}

.share-target {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  min-width: 0;
}

.share-target-meta {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  flex: 1;
}

.share-title-line {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.share-name-text {
  font-weight: 800;
  word-break: break-all;
}

.share-desc {
  font-size: 11px;
  color: var(--ink-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 340px;
}

.mobile-sub {
  display: none;
  font-size: 11px;
  color: var(--ink-muted);
}

.shortlink-cell {
  display: flex;
  align-items: center;
  gap: 6px;
}

.status-stack {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}

.stats-cell {
  font-size: 12px;
}

.stats-main {
  font-weight: 800;
}

.stats-sub {
  font-size: 11px;
  color: var(--ink-muted);
  margin-top: 2px;
}

.row-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.pagination-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 14px;
  background: var(--surface-window);
  border: var(--border-3);
  box-shadow: var(--shadow-sm);
}

.page-info {
  font-size: 12px;
  font-weight: 800;
}

.page-btns {
  display: flex;
  gap: 8px;
}

/* Modals */
.form-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.prefix-input {
  display: flex;
  align-items: stretch;
}

.input-prefix {
  background: var(--surface-terminal);
  color: var(--acid-lime);
  border: var(--border-2);
  border-right: none;
  padding: 0 12px;
  display: inline-flex;
  align-items: center;
  font-weight: 900;
  font-size: 13px;
}

.two-col-fields {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.toggle-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  background: var(--surface-subtle);
  border: 2px solid var(--ink-primary);
}

.preset-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.preset-pill {
  border: 2px solid var(--ink-primary);
  background: var(--surface-window);
  padding: 5px 10px;
  font-size: 11px;
  font-weight: 800;
  cursor: pointer;
}

.preset-pill.active {
  background: var(--acid-lime);
  box-shadow: 2px 2px 0 var(--ink-primary);
}

/* Embed */
.embed-list {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.embed-row {
  display: flex;
  gap: 8px;
  align-items: stretch;
}

.embed-input {
  flex: 1;
  font-size: 12px;
}

/* QR */
.qr-body {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
  text-align: center;
}

.qr-loader {
  padding: 40px 20px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  font-size: 12px;
  font-weight: 800;
}

.qr-frame {
  padding: 14px;
  background: var(--pure-white);
  border: var(--border-3);
  box-shadow: 5px 5px 0 var(--ink-primary);
}

.qrcode-image {
  display: block;
  width: 210px;
  height: 210px;
}

.qr-url {
  width: 100%;
  padding: 8px 10px;
  background: var(--surface-subtle);
  border: 2px dashed var(--ink-primary);
  font-size: 11px;
  word-break: break-all;
}

.qr-actions {
  display: flex;
  gap: 10px;
  width: 100%;
}

.qr-copy {
  flex: 1;
  padding: 10px 12px;
}

.delete-copy {
  margin: 0;
  font-size: 14px;
  line-height: 1.6;
}

@media (max-width: 768px) {
  .mobile-sub {
    display: block;
  }

  .filter-right {
    width: 100%;
    justify-content: stretch;
  }

  .search-box {
    max-width: none;
  }

  .two-col-fields {
    grid-template-columns: 1fr;
  }
}
</style>
