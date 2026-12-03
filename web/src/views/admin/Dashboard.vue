<template>
  <div class="dashboard-v2">
    <!-- Row 1: 4 High-Contrast KPI Cards (#028 tabular count-up) -->
    <section class="kpi-grid">
      <div class="kpi-card stagger-item" style="--stagger-i: 0;">
        <div class="kpi-top">
          <span class="kpi-label">总分享数</span>
          <span class="kpi-tag mono">SHARES</span>
        </div>
        <div class="kpi-val tabular">{{ kpiShares.toLocaleString() }}</div>
        <div class="kpi-foot mono">ACTIVE &amp; ARCHIVED</div>
      </div>

      <div class="kpi-card tone-lime stagger-item" style="--stagger-i: 1;">
        <div class="kpi-top">
          <span class="kpi-label">总访问量</span>
          <span class="kpi-tag mono">VIEWS</span>
        </div>
        <div class="kpi-val tabular">{{ kpiViews.toLocaleString() }}</div>
        <div class="kpi-foot mono">ALL-TIME TRAFFIC</div>
      </div>

      <div class="kpi-card tone-cyan stagger-item" style="--stagger-i: 2;">
        <div class="kpi-top">
          <span class="kpi-label">总下载量</span>
          <span class="kpi-tag mono">DOWNLOADS</span>
        </div>
        <div class="kpi-val tabular">{{ kpiDownloads.toLocaleString() }}</div>
        <div class="kpi-foot mono">TRANSFERS &amp; DIRECT</div>
      </div>

      <div class="kpi-card tone-magenta stagger-item" style="--stagger-i: 3;">
        <div class="kpi-top">
          <span class="kpi-label">今日访问</span>
          <span class="kpi-tag mono">TODAY</span>
        </div>
        <div class="kpi-val tabular">{{ kpiToday.toLocaleString() }}</div>
        <div class="kpi-foot mono">LOCAL 24H WINDOW</div>
      </div>
    </section>

    <!-- Row 2: 7-Day Trend Chart + Node Telemetry / Quick Ops -->
    <section class="main-split">
      <!-- Left: 7-Day Access & Download Dual-Bar Chart -->
      <div class="brutal-card stagger-item" style="--stagger-i: 4;">
        <div class="brutal-card-header dark">
          <span>&gt; 近 7 日访问与下载趋势</span>
          <div class="chart-legend mono">
            <span class="legend-item"><i class="swatch lime"></i>访问 {{ weekTotals.views }}</span>
            <span class="legend-item"><i class="swatch cyan"></i>下载 {{ weekTotals.downloads }}</span>
          </div>
        </div>

        <div class="brutal-card-body">
          <div class="trend-chart" role="img" aria-label="近7日访问与下载双柱状趋势图">
            <div
              v-for="day in trendDays"
              :key="day.date"
              class="trend-col"
              :data-tip="`${day.date} · 访问 ${day.views} / 下载 ${day.downloads}`"
            >
              <div class="trend-bars-track">
                <div class="bar-slot">
                  <span v-if="day.views > 0" class="bar-num mono">{{ day.views }}</span>
                  <div
                    class="bar-fill views"
                    :style="{ height: `${calcBarPercent(day.views)}%` }"
                  ></div>
                </div>
                <div class="bar-slot">
                  <span v-if="day.downloads > 0" class="bar-num mono">{{ day.downloads }}</span>
                  <div
                    class="bar-fill downloads"
                    :style="{ height: `${calcBarPercent(day.downloads)}%` }"
                  ></div>
                </div>
              </div>
              <div class="trend-date mono">{{ day.label }}</div>
            </div>
          </div>

          <div class="trend-footer mono">
            <span>DATA_SOURCE: /api/stats/trend</span>
            <span v-if="weekTotals.views === 0 && weekTotals.downloads === 0">近 7 日暂无访问记录</span>
            <span v-else>7D PEAK: {{ maxTrendValue }}</span>
          </div>
        </div>
      </div>

      <!-- Right: Node Health & Quick Launch -->
      <div class="brutal-card stagger-item" style="--stagger-i: 5;">
        <div class="brutal-card-header">
          <span>&gt; 节点遥测与快捷操作</span>
          <button
            type="button"
            class="brutal-btn sm cyan"
            :disabled="checking"
            @click="runHealthCheck"
          >
            {{ checking ? '巡检中...' : '立即巡检' }}
          </button>
        </div>

        <div class="brutal-card-body telemetry-body">
          <div class="node-status-box mono">
            <div class="node-row">
              <span>云盘引擎</span>
              <span class="brutal-badge" :class="initialized ? 'lime' : 'red'">
                {{ initialized ? '已连接 ONLINE' : '未初始化 OFFLINE' }}
              </span>
            </div>
            <div class="node-row">
              <span>令牌健康</span>
              <span class="brutal-badge" :class="!initialized ? 'muted' : tokenValid ? 'green' : 'amber'">
                {{ !initialized ? '未配置' : tokenValid ? 'VALID' : '需要检查' }}
              </span>
            </div>
            <div class="node-row">
              <span>节点名称</span>
              <strong>{{ siteTitle || 'WOOPEN_CORE' }}</strong>
            </div>
            <div class="node-row">
              <span>WebDAV</span>
              <div class="dav-inline">
                <span class="dav-url" :title="webdavUrl">{{ webdavUrl }}</span>
                <button
                  type="button"
                  class="shortlink-pill"
                  :class="{ 'is-copied': copiedKey === 'dash-dav' }"
                  @click="copyWebdav"
                >
                  <span class="copy-idle">复制</span>
                  <span class="copy-done">✓ 已复制</span>
                </button>
              </div>
            </div>
          </div>

          <div v-if="!initialized" class="uninit-alert">
            <span>尚未配置联通云盘 Token，浏览与分享功能将不可用。</span>
            <button type="button" class="brutal-btn sm danger" @click="router.push('/admin/settings')">
              立即配置
            </button>
          </div>

          <div class="quick-tiles">
            <button type="button" class="quick-tile" @click="router.push('/admin/files')">
              <span class="tile-code mono">01</span>
              <span class="tile-name">文件浏览与上传</span>
            </button>
            <button type="button" class="quick-tile" @click="router.push('/admin/shares')">
              <span class="tile-code mono">02</span>
              <span class="tile-name">管理分享与直连</span>
            </button>
            <button type="button" class="quick-tile" @click="router.push('/admin/settings')">
              <span class="tile-code mono">03</span>
              <span class="tile-name">防盗链与通知配置</span>
            </button>
            <button type="button" class="quick-tile" :disabled="loading" @click="loadData">
              <span class="tile-code mono">04</span>
              <span class="tile-name">{{ loading ? '刷新中...' : '刷新仪表盘数据' }}</span>
            </button>
          </div>
        </div>
      </div>
    </section>

    <!-- Row 3: Recent Shares -->
    <section class="brutal-card stagger-item" style="--stagger-i: 6;">
      <div class="brutal-card-header">
        <span>&gt; 最近创建的分享链接</span>
        <button type="button" class="brutal-btn sm ghost" @click="router.push('/admin/shares')">
          查看全部 -&gt;
        </button>
      </div>

      <div v-if="recentShares.length === 0" class="brutal-card-body">
        <div class="brutal-empty">
          <span class="brutal-empty-code">NO_SHARES_YET</span>
          <div class="brutal-empty-title">暂无分享记录</div>
          <div class="brutal-empty-desc">前往「文件浏览」选择任意文件或文件夹，一键生成 /s/ 分享页或 /f/ 图床直连。</div>
          <button type="button" class="brutal-btn lime sm" @click="router.push('/admin/files')">
            前往文件浏览
          </button>
        </div>
      </div>

      <div v-else class="recent-table-wrap">
        <table class="brutal-table">
          <thead>
            <tr>
              <th>目标名称</th>
              <th>短链接（点击复制）</th>
              <th class="hide-mobile">访问 / 下载</th>
              <th class="hide-mobile">状态</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in recentShares" :key="item.id">
              <td>
                <div class="recent-name-cell">
                  <FileStamp
                    :name="item.target_name"
                    :is-dir="item.target_type === 'folder'"
                    size="sm"
                  />
                  <div class="recent-name-meta">
                    <span class="recent-title" :title="item.target_name">{{ item.target_name }}</span>
                    <span class="brutal-badge" :class="isDirect(item) ? 'lime' : item.target_type === 'folder' ? 'amber' : 'cyan'">
                      {{ isDirect(item) ? '/f/ 直连' : item.target_type === 'folder' ? '目录' : '/s/ 分享' }}
                    </span>
                  </div>
                </div>
              </td>
              <td>
                <button
                  type="button"
                  class="shortlink-pill"
                  :class="{ 'is-copied': copiedKey === `share-${item.id}` }"
                  @click="copyShare(item)"
                >
                  <span class="copy-idle">{{ isDirect(item) ? '/f/' : '/s/' }}{{ item.share_code }}</span>
                  <span class="copy-done">✓ COPIED</span>
                </button>
              </td>
              <td class="hide-mobile mono">
                <template v-if="isDirect(item)">引用 {{ item.download_count || 0 }}</template>
                <template v-else>{{ item.view_count || 0 }} / {{ item.download_count || 0 }}</template>
              </td>
              <td class="hide-mobile">
                <span class="brutal-badge" :class="item.is_active ? 'green' : 'muted'">
                  {{ item.is_active ? '生效中' : '已停用' }}
                </span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import FileStamp from '../../components/FileStamp.vue'
import { statsApi, settingsApi, publicApi, monitorApi, shareApi } from '../../api'
import { useUIStore } from '../../stores/ui'
import { isSafeExternalUrl } from '../../utils/escape'
import { useCountUp, useZeroShiftCopy } from '../../utils/motion'

interface TrendEntry {
  date: string
  action: string
  count: number
}

interface RecentShare {
  id: number
  share_code: string
  target_type: string
  target_name: string
  is_direct: boolean
  is_active: boolean
  view_count: number
  download_count: number
}

const router = useRouter()
const uiStore = useUIStore()
const { copiedKey, triggerCopy } = useZeroShiftCopy()

const loading = ref(false)
const checking = ref(false)
const stats = ref({
  total_shares: 0,
  total_views: 0,
  total_downloads: 0,
  today_views: 0
})
const rawTrend = ref<TrendEntry[]>([])
const initialized = ref(false)
const tokenValid = ref(false)
const siteTitle = ref('WOOPEN_CORE')
const webdavUrl = ref(`${window.location.origin}/dav/`)
const recentShares = ref<RecentShare[]>([])

const kpiShares = useCountUp(() => stats.value.total_shares)
const kpiViews = useCountUp(() => stats.value.total_views)
const kpiDownloads = useCountUp(() => stats.value.total_downloads)
const kpiToday = useCountUp(() => stats.value.today_views)

function formatLocalDate(d: Date): string {
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${y}-${m}-${day}`
}

const trendDays = computed(() => {
  const map = new Map<string, { views: number; downloads: number }>()
  for (const row of rawTrend.value) {
    if (!row?.date) continue
    const bucket = map.get(row.date) || { views: 0, downloads: 0 }
    const cnt = Number(row.count) || 0
    if (row.action === 'view') {
      bucket.views += cnt
    } else if (row.action === 'download') {
      bucket.downloads += cnt
    }
    map.set(row.date, bucket)
  }

  const days: Array<{ date: string; label: string; views: number; downloads: number }> = []
  const now = new Date()
  for (let offset = 6; offset >= 0; offset--) {
    const d = new Date(now.getFullYear(), now.getMonth(), now.getDate() - offset)
    const key = formatLocalDate(d)
    const label = `${String(d.getMonth() + 1).padStart(2, '0')}/${String(d.getDate()).padStart(2, '0')}`
    const hit = map.get(key)
    days.push({
      date: key,
      label,
      views: hit?.views || 0,
      downloads: hit?.downloads || 0
    })
  }
  return days
})

const maxTrendValue = computed(() => {
  let maxVal = 0
  for (const d of trendDays.value) {
    maxVal = Math.max(maxVal, d.views, d.downloads)
  }
  return maxVal
})

const weekTotals = computed(() => {
  return trendDays.value.reduce(
    (acc, d) => {
      acc.views += d.views
      acc.downloads += d.downloads
      return acc
    },
    { views: 0, downloads: 0 }
  )
})

function calcBarPercent(value: number): number {
  if (value <= 0 || maxTrendValue.value <= 0) return 4
  return Math.max(10, Math.round((value / maxTrendValue.value) * 100))
}

function isDirect(item: RecentShare): boolean {
  return item.target_type === 'file' && Boolean(item.is_direct)
}

async function copyShare(item: RecentShare) {
  const url = `${window.location.origin}/${isDirect(item) ? 'f' : 's'}/${encodeURIComponent(item.share_code)}`
  await triggerCopy(
    `share-${item.id}`,
    url,
    () => uiStore.showToast('success', '链接已复制', url),
    () => uiStore.showToast('error', '复制失败', '当前环境不支持自动复制')
  )
}

async function copyWebdav() {
  await triggerCopy(
    'dash-dav',
    webdavUrl.value,
    () => uiStore.showToast('success', 'WebDAV 地址已复制', webdavUrl.value),
    () => uiStore.showToast('error', '复制失败', '当前环境不支持自动复制')
  )
}

async function runHealthCheck() {
  if (checking.value) return
  checking.value = true
  try {
    const res = await monitorApi.checkNow()
    const valid = Boolean(res?.data?.token_valid)
    tokenValid.value = valid
    if (valid) {
      uiStore.showToast('success', '巡检通过', '联通云盘连接正常，Token 有效')
    } else {
      uiStore.showToast('warning', '令牌异常', res?.data?.error || '请检查云盘 Token 配置')
    }
  } catch {
    // 错误由拦截器提示
  } finally {
    checking.value = false
  }
}

async function loadData() {
  loading.value = true
  try {
    const [overviewRes, trendRes, settingsRes, siteRes, monitorRes, sharesRes] =
      await Promise.allSettled([
        statsApi.overview(),
        statsApi.trend(),
        settingsApi.get(),
        publicApi.getSiteConfig(),
        monitorApi.getStatus(),
        shareApi.list(1, 5)
      ])

    if (overviewRes.status === 'fulfilled' && overviewRes.value?.data) {
      const d = overviewRes.value.data
      stats.value = {
        total_shares: Number(d.total_shares) || 0,
        total_views: Number(d.total_views) || 0,
        total_downloads: Number(d.total_downloads) || 0,
        today_views: Number(d.today_views) || 0
      }
    }

    if (trendRes.status === 'fulfilled' && Array.isArray(trendRes.value?.data)) {
      rawTrend.value = trendRes.value.data
    }

    if (settingsRes.status === 'fulfilled' && settingsRes.value?.data) {
      initialized.value = Boolean(settingsRes.value.data.initialized)
      siteTitle.value = settingsRes.value.data.site_title || 'WOOPEN_CORE'
    }

    if (siteRes.status === 'fulfilled' && siteRes.value?.data?.webdav_url) {
      const url = siteRes.value.data.webdav_url
      if (typeof url === 'string' && isSafeExternalUrl(url)) {
        webdavUrl.value = url
      }
    }

    if (monitorRes.status === 'fulfilled' && monitorRes.value?.data) {
      tokenValid.value = initialized.value && Boolean(monitorRes.value.data.status?.token_valid ?? true)
    } else {
      tokenValid.value = initialized.value
    }

    if (sharesRes.status === 'fulfilled' && sharesRes.value?.data) {
      recentShares.value = sharesRes.value.data.shares || []
    }
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  loadData()
})
</script>

<style scoped>
.dashboard-v2 {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

/* KPI Row */
.kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
}

.kpi-card {
  background: var(--surface-window);
  border: var(--border-3);
  box-shadow: var(--shadow-card);
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  transition: transform var(--dur-hover) var(--ease-out), box-shadow var(--dur-hover) var(--ease-out);
}

.kpi-card:hover {
  transform: translate(-2px, -2px);
  box-shadow: 7px 7px 0 var(--ink-primary);
}

.kpi-card.tone-lime {
  background: var(--acid-lime);
}

.kpi-card.tone-cyan {
  background: var(--acid-cyan);
}

.kpi-card.tone-magenta {
  background: var(--acid-magenta);
  color: var(--pure-white);
}

.kpi-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.kpi-label {
  background: var(--ink-primary);
  color: var(--pure-white);
  font-size: 11px;
  font-weight: 900;
  padding: 2px 7px;
  letter-spacing: 0.04em;
}

.kpi-tag {
  font-size: 10px;
  font-weight: 800;
  opacity: 0.72;
}

.kpi-val {
  font-size: 34px;
  font-weight: 900;
  line-height: 1.05;
  letter-spacing: -0.02em;
}

.kpi-foot {
  font-size: 10px;
  font-weight: 800;
  opacity: 0.7;
  border-top: 1.5px dashed currentColor;
  padding-top: 6px;
}

/* Main Split */
.main-split {
  display: grid;
  grid-template-columns: 1.35fr 1fr;
  gap: 18px;
  align-items: stretch;
}

.chart-legend {
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: 11px;
  font-weight: 800;
}

.legend-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.swatch {
  display: inline-block;
  width: 10px;
  height: 10px;
  border: 1.5px solid var(--pure-white);
}

.swatch.lime { background: var(--acid-lime); }
.swatch.cyan { background: var(--acid-cyan); }

.trend-chart {
  display: grid;
  grid-template-columns: repeat(7, minmax(0, 1fr));
  gap: 10px;
  height: 210px;
  padding: 14px 10px 6px;
  background: var(--surface-subtle);
  border: 2px solid var(--ink-primary);
  background-image: linear-gradient(to bottom, rgba(0, 0, 0, 0.06) 1px, transparent 1px);
  background-size: 100% 42px;
}

.trend-col {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.trend-bars-track {
  flex: 1;
  width: 100%;
  display: flex;
  align-items: flex-end;
  justify-content: center;
  gap: 5px;
}

.bar-slot {
  flex: 1;
  max-width: 24px;
  height: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: flex-end;
  gap: 3px;
}

.bar-num {
  font-size: 10px;
  font-weight: 900;
  color: var(--ink-secondary);
}

.bar-fill {
  width: 100%;
  min-height: 4px;
  border: 2px solid var(--ink-primary);
  transition: height 420ms var(--ease-out-strong), transform var(--dur-hover) var(--ease-out);
}

.trend-col:hover .bar-fill {
  transform: translateY(-2px);
}

.bar-fill.views {
  background: var(--acid-lime);
}

.bar-fill.downloads {
  background: var(--acid-cyan);
}

.trend-date {
  font-size: 11px;
  font-weight: 800;
  color: var(--ink-secondary);
}

.trend-footer {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-top: 10px;
  font-size: 11px;
  font-weight: 700;
  color: var(--ink-muted);
}

/* Telemetry & Quick Ops */
.telemetry-body {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.node-status-box {
  background: var(--surface-subtle);
  border: 2px solid var(--ink-primary);
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 9px;
  font-size: 12px;
}

.node-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.dav-inline {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.dav-url {
  max-width: 190px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11px;
  font-weight: 700;
}

.uninit-alert {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 10px 12px;
  background: #ffe8e8;
  border: 2px solid var(--signal-red);
  font-size: 12px;
  font-weight: 800;
  color: #9e0000;
}

.quick-tiles {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.quick-tile {
  background: var(--surface-window);
  border: 2px solid var(--ink-primary);
  box-shadow: 3px 3px 0 var(--ink-primary);
  padding: 11px 12px;
  display: flex;
  align-items: center;
  gap: 10px;
  cursor: pointer;
  text-align: left;
  transition: transform var(--dur-hover) var(--ease-out), box-shadow var(--dur-hover) var(--ease-out), background-color var(--dur-hover) var(--ease-out);
}

.quick-tile:hover:not(:disabled) {
  background: var(--acid-lime);
  transform: translate(-2px, -2px);
  box-shadow: 5px 5px 0 var(--ink-primary);
}

.tile-code {
  background: var(--ink-primary);
  color: var(--acid-lime);
  font-size: 11px;
  font-weight: 900;
  padding: 2px 6px;
  flex-shrink: 0;
}

.tile-name {
  font-size: 13px;
  font-weight: 800;
  color: var(--ink-primary);
}

/* Recent Shares */
.recent-table-wrap {
  overflow-x: auto;
}

.recent-name-cell {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.recent-name-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex-wrap: wrap;
}

.recent-title {
  font-weight: 800;
  max-width: 340px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

@media (max-width: 1024px) {
  .main-split {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 768px) {
  .kpi-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }

  .kpi-val {
    font-size: 26px;
  }

  .trend-chart {
    height: 175px;
    gap: 6px;
  }

  .quick-tiles {
    grid-template-columns: 1fr;
  }

  .recent-title {
    max-width: 165px;
  }
}
</style>
