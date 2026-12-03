<template>
  <div
    class="files-page"
    @dragenter.prevent="onDragEnter"
    @dragover.prevent="onDragOver"
    @dragleave.prevent="onDragLeave"
    @drop.prevent="onDrop"
  >
    <!-- Drag & Drop Overlay -->
    <Transition name="brutal-modal">
      <div v-if="isDraggingOver" class="drag-overlay">
        <div class="drag-overlay-box">
          <span class="brutal-badge dark">DROP_UPLOAD_READY</span>
          <div class="drag-overlay-title">释放文件即可上传至当前目录</div>
          <div class="drag-overlay-path mono">
            /{{ breadcrumbs.map((b) => b.name).join('/') || 'ROOT' }}
          </div>
        </div>
      </div>
    </Transition>

    <!-- Hidden File Input -->
    <input
      ref="fileInputRef"
      type="file"
      multiple
      style="display: none"
      @change="handleFileSelected"
    />

    <!-- Unified Command Bar -->
    <section class="brutal-card command-bar">
      <div class="command-top">
        <div class="breadcrumb-strip">
          <button
            type="button"
            class="crumb-btn"
            :class="{ active: breadcrumbs.length === 0 }"
            @click="navigateTo('')"
          >
            根目录
          </button>
          <template v-for="(crumb, idx) in breadcrumbs" :key="crumb.id || idx">
            <span class="crumb-sep mono">/</span>
            <button
              type="button"
              class="crumb-btn"
              :class="{ active: idx === breadcrumbs.length - 1 }"
              @click="navigateTo(crumb.id)"
            >
              {{ crumb.name }}
            </button>
          </template>
          <button
            v-if="breadcrumbs.length > 0"
            type="button"
            class="brutal-btn sm ghost"
            data-tip="返回上一级目录"
            @click="navigateUp"
          >
            ↑ 上级
          </button>
        </div>

        <div class="primary-ops">
          <button type="button" class="brutal-btn sm lime" @click="triggerUpload">
            + 上传文件
          </button>
          <button type="button" class="brutal-btn sm ghost" @click="openMkdirModal">
            新建目录
          </button>
          <button
            type="button"
            class="brutal-btn sm subtle"
            :disabled="loading"
            data-tip="刷新当前目录"
            @click="loadFiles"
          >
            {{ loading ? '加载中...' : '刷新' }}
          </button>
        </div>
      </div>

      <div class="command-bottom">
        <div class="search-wrap">
          <input
            v-model="searchKeyword"
            type="text"
            class="brutal-input search-input"
            placeholder="在当前目录检索文件名..."
          />
          <button
            v-if="searchKeyword"
            type="button"
            class="search-clear"
            aria-label="清空搜索"
            @click="searchKeyword = ''"
          >
            ×
          </button>
        </div>

        <div class="view-sort-group">
          <div class="sort-pills">
            <button
              v-for="opt in sortOptions"
              :key="opt.key"
              type="button"
              class="sort-pill mono"
              :class="{ active: sortBy === opt.key }"
              @click="handleSort(opt.key)"
            >
              <span>{{ opt.label }}</span>
              <span v-if="sortBy === opt.key" class="sort-arrow">{{ sortOrder === 'asc' ? '↑' : '↓' }}</span>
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
    </section>

    <!-- Contextual Selection & Clipboard Dock -->
    <Transition name="brutal-modal">
      <section v-if="selectedFiles.length > 0 || clipboardItems.length > 0" class="selection-dock">
        <div class="dock-left">
          <span v-if="selectedFiles.length > 0" class="brutal-badge lime">
            已选 {{ selectedFiles.length }} 项
          </span>
          <span v-if="clipboardItems.length > 0" class="brutal-badge cyan">
            剪贴板 {{ clipboardMode === 'copy' ? '复制' : '剪切' }} {{ clipboardItems.length }} 项
          </span>
        </div>

        <div class="dock-actions">
          <template v-if="selectedFiles.length > 0">
            <button type="button" class="brutal-btn sm lime" @click="openBatchShareDialog">
              批量分享
            </button>
            <button type="button" class="brutal-btn sm ghost" @click="prepareClipboard('copy')">
              复制
            </button>
            <button type="button" class="brutal-btn sm ghost" @click="prepareClipboard('move')">
              剪切
            </button>
            <button
              v-if="selectedFiles.length === 1"
              type="button"
              class="brutal-btn sm cyan"
              @click="openRenameModal(selectedFiles[0]!)"
            >
              重命名
            </button>
            <button type="button" class="brutal-btn sm danger" @click="openDeleteModal(selectedFiles)">
              删除
            </button>
            <button type="button" class="brutal-btn sm subtle" @click="selectedFiles = []">
              取消选择
            </button>
          </template>

          <template v-if="clipboardItems.length > 0">
            <button type="button" class="brutal-btn sm amber" @click="pasteClipboard">
              粘贴到当前目录 ({{ clipboardItems.length }})
            </button>
            <button type="button" class="brutal-btn sm subtle" @click="clipboardItems = []">
              清空剪贴板
            </button>
          </template>
        </div>
      </section>
    </Transition>

    <!-- Loading Skeleton -->
    <div v-if="loading && files.length === 0" class="brutal-card loading-panel">
      <div class="dot-matrix-loader">
        <span></span><span></span><span></span>
        <span></span><span></span><span></span>
        <span></span><span></span><span></span>
      </div>
      <span class="mono">SYNCING_DIRECTORY_INDEX...</span>
    </div>

    <!-- Empty State -->
    <div v-else-if="filteredFiles.length === 0" class="brutal-empty">
      <span class="brutal-empty-code">{{ searchKeyword ? 'NO_MATCH' : 'EMPTY_DIRECTORY' }}</span>
      <div class="brutal-empty-title">
        {{ searchKeyword ? `未找到匹配「${searchKeyword}」的文件` : '当前目录为空' }}
      </div>
      <div class="brutal-empty-desc">
        {{ searchKeyword ? '可清空检索词，或切换到其他子目录查看。' : '支持直接将本地文件拖拽到此窗口，或点击下方按钮上传 / 新建文件夹。' }}
      </div>
      <div class="empty-actions">
        <button v-if="searchKeyword" type="button" class="brutal-btn sm ghost" @click="searchKeyword = ''">
          清空筛选
        </button>
        <template v-else>
          <button type="button" class="brutal-btn sm lime" @click="triggerUpload">上传文件</button>
          <button type="button" class="brutal-btn sm ghost" @click="openMkdirModal">新建目录</button>
        </template>
      </div>
    </div>

    <!-- LIST VIEW -->
    <div v-else-if="viewMode === 'list'" class="brutal-table-wrap">
      <table class="brutal-table files-table">
        <thead>
          <tr>
            <th style="width: 42px;">
              <input
                type="checkbox"
                class="brutal-checkbox"
                :checked="isAllSelected"
                aria-label="全选当前目录"
                @change="toggleSelectAll"
              />
            </th>
            <th>文件名 ({{ filteredFiles.length }})</th>
            <th class="hide-mobile" style="width: 112px;">大小</th>
            <th class="hide-mobile" style="width: 168px;">修改时间</th>
            <th class="col-actions" style="width: 248px;">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="file in filteredFiles"
            :key="file.id"
            :class="{ 'is-selected': isFileSelected(file) }"
          >
            <td>
              <input
                type="checkbox"
                class="brutal-checkbox"
                :checked="isFileSelected(file)"
                :aria-label="`选择 ${file.name}`"
                @change="toggleSelect(file)"
              />
            </td>
            <td>
              <div class="file-name-cell" @click="handleItemPrimaryClick(file)">
                <FileStamp :name="file.name" :is-dir="file.is_dir" size="sm" />
                <div class="file-title-stack">
                  <span class="file-title-text" :title="file.name">{{ file.name }}</span>
                  <span class="mobile-meta mono">
                    {{ file.is_dir ? 'DIR' : formatFileSize(file.size) }} · {{ formatDateShort(file.mod_time) }}
                  </span>
                </div>
              </div>
            </td>
            <td class="hide-mobile mono">
              <span v-if="file.is_dir" class="brutal-badge amber">&lt;DIR&gt;</span>
              <span v-else>{{ formatFileSize(file.size) }}</span>
            </td>
            <td class="hide-mobile mono muted-col">
              {{ formatDate(file.mod_time) }}
            </td>
            <td class="col-actions">
              <div class="row-actions">
                <button
                  type="button"
                  class="brutal-btn sm lime"
                  data-tip="创建分享链接"
                  @click="openShareDialog(file)"
                >
                  分享
                </button>
                <button
                  v-if="!file.is_dir"
                  type="button"
                  class="brutal-btn icon-only cyan"
                  data-tip="一键生成 /f/ 图床直连"
                  :disabled="directBusyId === file.id"
                  aria-label="一键直连"
                  @click="createDirectForFile(file)"
                >
                  <svg viewBox="0 0 20 20" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2.2">
                    <path d="M8.5 11.5l3-3M6.5 13.5l-1.8 1.8a2.5 2.5 0 01-3.5-3.5L3 10m10.5-3.5l1.8-1.8a2.5 2.5 0 013.5 3.5L17 10" />
                  </svg>
                </button>
                <button
                  v-if="!file.is_dir && canPreviewFile(file.name)"
                  type="button"
                  class="brutal-btn icon-only ghost"
                  data-tip="在线预览"
                  aria-label="预览"
                  @click="openPreview(file)"
                >
                  <svg viewBox="0 0 20 20" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2">
                    <path d="M2 10s3-5 8-5 8 5 8 5-3 5-8 5-8-5-8-5z" />
                    <circle cx="10" cy="10" r="2.2" />
                  </svg>
                </button>
                <button
                  v-if="!file.is_dir"
                  type="button"
                  class="brutal-btn icon-only ghost"
                  data-tip="下载文件"
                  aria-label="下载"
                  @click="downloadFile(file)"
                >
                  <svg viewBox="0 0 20 20" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2.2">
                    <path d="M10 3v10m0 0l-3.5-3.5M10 13l3.5-3.5M3 16.5h14" />
                  </svg>
                </button>
                <button
                  type="button"
                  class="brutal-btn icon-only subtle hide-xs"
                  data-tip="重命名"
                  aria-label="重命名"
                  @click="openRenameModal(file)"
                >
                  <svg viewBox="0 0 20 20" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2">
                    <path d="M13.5 3.5l3 3L7 16H4v-3l9.5-9.5z" />
                  </svg>
                </button>
                <button
                  type="button"
                  class="brutal-btn icon-only danger hide-xs"
                  data-tip="删除"
                  aria-label="删除"
                  @click="openDeleteModal([file], $event)"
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

    <!-- ZERO-RADIUS NEO-BRUTALIST GRID VIEW -->
    <div v-else class="grid-view-v2">
      <div
        v-for="file in filteredFiles"
        :key="file.id"
        class="grid-card"
        :class="{ selected: isFileSelected(file) }"
      >
        <div class="grid-card-stage" @click="handleItemPrimaryClick(file)">
          <input
            type="checkbox"
            class="brutal-checkbox grid-check"
            :checked="isFileSelected(file)"
            :aria-label="`选择 ${file.name}`"
            @click.stop
            @change="toggleSelect(file)"
          />
          <span class="brutal-badge dark grid-ext">
            {{ file.is_dir ? 'DIR' : (getFileExt(file.name).toUpperCase() || 'FILE') }}
          </span>
          <FileStamp :name="file.name" :is-dir="file.is_dir" size="lg" />
        </div>

        <div class="grid-card-body">
          <div class="grid-card-name" :title="file.name" @click="handleItemPrimaryClick(file)">
            {{ file.name }}
          </div>
          <div class="grid-card-meta mono">
            <span>{{ file.is_dir ? '文件夹' : formatFileSize(file.size) }}</span>
            <span>{{ formatDateShort(file.mod_time) }}</span>
          </div>
          <div class="grid-card-actions">
            <button type="button" class="brutal-btn sm lime" @click="openShareDialog(file)">
              分享
            </button>
            <button
              v-if="!file.is_dir"
              type="button"
              class="brutal-btn sm cyan"
              :disabled="directBusyId === file.id"
              @click="createDirectForFile(file)"
            >
              直连
            </button>
            <button
              v-if="!file.is_dir && canPreviewFile(file.name)"
              type="button"
              class="brutal-btn sm ghost"
              @click="openPreview(file)"
            >
              预览
            </button>
            <button
              v-else-if="!file.is_dir"
              type="button"
              class="brutal-btn sm ghost"
              @click="downloadFile(file)"
            >
              下载
            </button>
            <button
              type="button"
              class="brutal-btn icon-only danger"
              data-tip="删除"
              aria-label="删除"
              @click="openDeleteModal([file], $event)"
            >
              ×
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- 1. MKDIR MODAL -->
    <Teleport to="body">
      <Transition name="brutal-modal">
        <div v-if="mkdirDialogVisible" class="brutal-modal-backdrop" @click.self="mkdirDialogVisible = false">
          <div class="brutal-modal-panel" style="width: min(440px, 100%);" role="dialog" aria-modal="true" aria-label="新建文件夹">
            <div class="window-header">
              <div class="window-header-left">
                <span class="window-dot-led"></span>
                <span>新建目录 // MKDIR</span>
              </div>
              <button type="button" class="win-ctrl-btn close" @click="mkdirDialogVisible = false">X</button>
            </div>
            <div class="brutal-modal-body">
              <label class="brutal-label" for="mkdir-name-input">&gt; 文件夹名称</label>
              <input
                id="mkdir-name-input"
                v-model="mkdirName"
                type="text"
                class="brutal-input"
                placeholder="输入新目录名称..."
                @keyup.enter="handleMkdir"
              />
            </div>
            <div class="brutal-modal-footer">
              <button type="button" class="brutal-btn ghost" @click="mkdirDialogVisible = false">取消</button>
              <button type="button" class="brutal-btn lime" :disabled="mkdirLoading" @click="handleMkdir">
                {{ mkdirLoading ? '创建中...' : '确认创建' }}
              </button>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- 2. RENAME MODAL -->
    <Teleport to="body">
      <Transition name="brutal-modal">
        <div v-if="renameDialogVisible" class="brutal-modal-backdrop" @click.self="renameDialogVisible = false">
          <div class="brutal-modal-panel" style="width: min(460px, 100%);" role="dialog" aria-modal="true" aria-label="重命名">
            <div class="window-header">
              <div class="window-header-left">
                <span class="window-dot-led cyan"></span>
                <span>重命名 // RENAME</span>
              </div>
              <button type="button" class="win-ctrl-btn close" @click="renameDialogVisible = false">X</button>
            </div>
            <div class="brutal-modal-body">
              <label class="brutal-label" for="rename-input">&gt; 新名称</label>
              <input
                id="rename-input"
                v-model="renameValue"
                type="text"
                class="brutal-input"
                placeholder="输入新文件名..."
                @keyup.enter="submitRename"
              />
            </div>
            <div class="brutal-modal-footer">
              <button type="button" class="brutal-btn ghost" @click="renameDialogVisible = false">取消</button>
              <button type="button" class="brutal-btn lime" :disabled="renaming" @click="submitRename">
                {{ renaming ? '保存中...' : '保存新名称' }}
              </button>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- 3. DELETE CONFIRM MODAL (#014 Shards) -->
    <Teleport to="body">
      <Transition name="brutal-modal">
        <div v-if="deleteDialogVisible" class="brutal-modal-backdrop" @click.self="deleteDialogVisible = false">
          <div class="brutal-modal-panel" style="width: min(460px, 100%);" role="dialog" aria-modal="true" aria-label="删除确认">
            <div class="window-header danger">
              <div class="window-header-left">
                <span class="window-dot-led"></span>
                <span>高危操作 // DELETE_CONFIRM</span>
              </div>
              <button type="button" class="win-ctrl-btn close" @click="deleteDialogVisible = false">X</button>
            </div>
            <div class="hazard-stripe red"></div>
            <div class="brutal-modal-body">
              <p class="confirm-text">
                确定删除选中的 <strong>{{ deleteTargets.length }}</strong> 个项目吗？文件夹及其内部文件将被一并删除。
              </p>
              <div class="delete-list mono">
                <div v-for="t in deleteTargets.slice(0, 5)" :key="t.id" class="delete-item">
                  <span>{{ t.is_dir ? '[DIR]' : '[FILE]' }}</span>
                  <span class="truncate">{{ t.name }}</span>
                </div>
                <div v-if="deleteTargets.length > 5" class="delete-more">
                  ... 以及其余 {{ deleteTargets.length - 5 }} 项
                </div>
              </div>
            </div>
            <div class="brutal-modal-footer">
              <button type="button" class="brutal-btn ghost" :disabled="deleting" @click="deleteDialogVisible = false">
                取消
              </button>
              <button
                ref="confirmDeleteBtnRef"
                type="button"
                class="brutal-btn danger"
                :disabled="deleting"
                @click="confirmDelete"
              >
                {{ deleting ? '正在删除...' : '确认删除' }}
              </button>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- 4. UPLOAD QUEUE MODAL -->
    <Teleport to="body">
      <Transition name="brutal-modal">
        <div v-if="uploadDialogVisible" class="brutal-modal-backdrop" @click.self="!uploading && closeUploadDialog()">
          <div class="brutal-modal-panel" style="width: min(560px, 100%);" role="dialog" aria-modal="true" aria-label="上传队列">
            <div class="window-header">
              <div class="window-header-left">
                <span class="window-dot-led"></span>
                <span>传输队列 // UPLOAD_PIPELINE</span>
              </div>
              <button
                v-if="!uploading"
                type="button"
                class="win-ctrl-btn close"
                @click="closeUploadDialog"
              >
                X
              </button>
            </div>
            <div class="brutal-modal-body upload-queue">
              <div v-for="(item, idx) in uploadList" :key="idx" class="upload-row">
                <div class="upload-row-top">
                  <span class="upload-file-name" :title="item.name">{{ item.name }}</span>
                  <span
                    class="brutal-badge"
                    :class="item.status === 'success' ? 'lime' : item.status === 'failed' ? 'red' : 'cyan'"
                  >
                    {{
                      item.status === 'success'
                        ? '100% 完成'
                        : item.status === 'failed'
                          ? '失败'
                          : item.progress >= 95
                            ? `${item.progress}% 同步云盘`
                            : `${item.progress}% 传输中`
                    }}
                  </span>
                </div>

                <div class="striped-progress">
                  <div
                    class="striped-progress-fill"
                    :class="{
                      red: item.status === 'failed',
                      done: item.status === 'success',
                      cyan: item.status === 'uploading' && item.progress >= 95
                    }"
                    :style="{ width: `${item.progress}%` }"
                  ></div>
                </div>

                <div v-if="item.status === 'success' && item.file" class="upload-row-foot">
                  <button
                    type="button"
                    class="brutal-btn sm cyan"
                    @click="createDirectFromUpload(item.file)"
                  >
                    一键生成 /f/ 直连并复制
                  </button>
                </div>
              </div>
            </div>
            <div class="brutal-modal-footer">
              <button
                type="button"
                class="brutal-btn"
                :disabled="uploading"
                @click="closeUploadDialog"
              >
                {{ uploading ? '正在上传，请勿关闭...' : '完成并关闭' }}
              </button>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- 5. CREATE SHARE MODAL -->
    <Teleport to="body">
      <Transition name="brutal-modal">
        <div v-if="shareDialogVisible" class="brutal-modal-backdrop" @click.self="shareDialogVisible = false">
          <div class="brutal-modal-panel" style="width: min(560px, 100%);" role="dialog" aria-modal="true" aria-label="创建分享">
            <div class="window-header">
              <div class="window-header-left">
                <span class="window-dot-led"></span>
                <span>创建分享 // SHARE_FACTORY</span>
              </div>
              <button type="button" class="win-ctrl-btn close" @click="shareDialogVisible = false">X</button>
            </div>

            <div class="brutal-modal-body form-stack">
              <div class="target-banner">
                <FileStamp
                  :name="shareForm.target_name"
                  :is-dir="shareForm.target_type === 'folder'"
                  size="sm"
                />
                <span class="target-banner-name">{{ shareForm.target_name }}</span>
              </div>

              <!-- Dual Mode Cards for Files -->
              <div v-if="shareForm.target_type === 'file'">
                <span class="brutal-label">&gt; 分发模式 MODE</span>
                <div class="mode-cards">
                  <button
                    type="button"
                    class="mode-card"
                    :class="{ active: !shareForm.is_direct }"
                    @click="shareForm.is_direct = false"
                  >
                    <div class="mode-card-top">
                      <strong>常规分享页</strong>
                      <span class="brutal-badge cyan">/s/</span>
                    </div>
                    <p>支持提取码、预览页与次数配额控制。</p>
                  </button>
                  <button
                    type="button"
                    class="mode-card"
                    :class="{ active: shareForm.is_direct }"
                    @click="shareForm.is_direct = true"
                  >
                    <div class="mode-card-top">
                      <strong>图床 / 外链直连</strong>
                      <span class="brutal-badge lime">/f/</span>
                    </div>
                    <p>302 直出原文件，适配 Markdown / HTML 嵌入。</p>
                  </button>
                </div>
              </div>

              <div>
                <label class="brutal-label" for="share-code-input">&gt; 自定义短链（留空自动生成）</label>
                <div class="prefix-input">
                  <span class="input-prefix mono">{{ shareForm.is_direct ? '/f/' : '/s/' }}</span>
                  <input
                    id="share-code-input"
                    v-model="shareForm.share_code"
                    type="text"
                    class="brutal-input"
                    placeholder="3-64位字母/数字/_/-"
                  />
                </div>
              </div>

              <div class="two-col-fields">
                <div>
                  <label class="brutal-label" for="share-pwd-input">&gt; 访问提取码</label>
                  <input
                    id="share-pwd-input"
                    v-model="shareForm.password"
                    type="text"
                    class="brutal-input"
                    :disabled="shareForm.is_direct"
                    :placeholder="shareForm.is_direct ? '直连模式不支持密码' : '留空则公开访问'"
                  />
                </div>

                <div>
                  <label class="brutal-label" for="share-max-dl">&gt; 最大下载次数 (0=不限)</label>
                  <input
                    id="share-max-dl"
                    v-model.number="shareForm.max_downloads"
                    type="number"
                    min="0"
                    max="99999"
                    class="brutal-input"
                  />
                </div>
              </div>

              <div>
                <span class="brutal-label">&gt; 过期时间 EXPIRY</span>
                <div class="preset-pills">
                  <button
                    v-for="p in expirePresets"
                    :key="p.key"
                    type="button"
                    class="preset-pill mono"
                    :class="{ active: shareExpirePreset === p.key }"
                    @click="applyShareExpirePreset(p.key)"
                  >
                    {{ p.label }}
                  </button>
                </div>
                <div v-if="shareExpirePreset === 'custom'" style="margin-top: 8px;">
                  <el-date-picker
                    v-model="shareForm.expire_at"
                    type="datetime"
                    placeholder="选择自定义过期时间"
                    style="width: 100%;"
                  />
                </div>
              </div>

              <div>
                <label class="brutal-label" for="share-desc-input">&gt; 备注说明（可选）</label>
                <textarea
                  id="share-desc-input"
                  v-model="shareForm.description"
                  rows="2"
                  class="brutal-textarea"
                  placeholder="在分享页向访问者展示的说明..."
                ></textarea>
              </div>
            </div>

            <div class="brutal-modal-footer">
              <button type="button" class="brutal-btn ghost" @click="shareDialogVisible = false">取消</button>
              <button type="button" class="brutal-btn lime" :disabled="creating" @click="createShare">
                {{ creating ? '生成中...' : '生成分享链接' }}
              </button>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- 6. SHARE RECEIPT MODAL (#018 Holo Tilt + #028 Zero-Shift Copy) -->
    <Teleport to="body">
      <Transition name="brutal-modal">
        <div v-if="shareResultVisible" class="brutal-modal-backdrop" @click.self="closeShareResult">
          <div v-holo-tilt class="brutal-modal-panel receipt-panel" role="dialog" aria-modal="true" aria-label="分享链接凭证">
            <div class="window-header lime">
              <div class="window-header-left">
                <span class="window-dot-led"></span>
                <span>链接凭证 // SHARE_RECEIPT_V2</span>
              </div>
              <button type="button" class="win-ctrl-btn close" @click="closeShareResult">X</button>
            </div>

            <div class="brutal-modal-body receipt-body">
              <div class="receipt-banner">
                <span class="brutal-badge dark">{{ shareResult.is_direct ? 'DIRECT /f/' : 'SHARE /s/' }}</span>
                <strong>{{ shareResult.name }}</strong>
              </div>

              <div>
                <span class="brutal-label">&gt; 公开访问地址</span>
                <div class="receipt-url-box mono">{{ shareResult.url }}</div>
              </div>

              <div class="receipt-grid">
                <div class="receipt-cell">
                  <span class="mono">有效期</span>
                  <strong>{{ shareResult.expire ? formatDateSimple(shareResult.expire) : '永久有效' }}</strong>
                </div>
                <div class="receipt-cell">
                  <span class="mono">提取码</span>
                  <strong class="mono">{{ shareResult.password || '公开访问' }}</strong>
                </div>
              </div>

              <div v-if="shareResult.is_direct" class="receipt-actions">
                <button
                  type="button"
                  class="shortlink-pill receipt-copy-btn"
                  :class="{ 'is-copied': copiedKey === 'rcpt-url' }"
                  @click="copyReceiptText('rcpt-url', shareResult.url, '直连地址')"
                >
                  <span class="copy-idle">复制直连 URL</span>
                  <span class="copy-done">✓ 已复制 URL</span>
                </button>
                <button
                  type="button"
                  class="shortlink-pill receipt-copy-btn"
                  :class="{ 'is-copied': copiedKey === 'rcpt-md' }"
                  @click="copyDirectMarkdown"
                >
                  <span class="copy-idle">复制 Markdown</span>
                  <span class="copy-done">✓ 已复制 MD</span>
                </button>
                <button
                  type="button"
                  class="shortlink-pill receipt-copy-btn"
                  :class="{ 'is-copied': copiedKey === 'rcpt-html' }"
                  @click="copyDirectHtml"
                >
                  <span class="copy-idle">复制 HTML</span>
                  <span class="copy-done">✓ 已复制 HTML</span>
                </button>
              </div>

              <div v-else class="receipt-actions">
                <button
                  type="button"
                  class="shortlink-pill receipt-copy-btn"
                  :class="{ 'is-copied': copiedKey === 'rcpt-share' }"
                  @click="copyReceiptText('rcpt-share', shareResult.url, '分享链接')"
                >
                  <span class="copy-idle">复制分享链接</span>
                  <span class="copy-done">✓ 已复制到剪贴板</span>
                </button>
                <button type="button" class="brutal-btn cyan" @click="openInNewTab(shareResult.url)">
                  直接打开 ↗
                </button>
              </div>

              <div class="receipt-foot mono">// ISSUED AT {{ shareResult.createdAt }}</div>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- 7. BATCH SHARE MODAL -->
    <Teleport to="body">
      <Transition name="brutal-modal">
        <div v-if="batchShareDialogVisible" class="brutal-modal-backdrop" @click.self="batchShareDialogVisible = false">
          <div class="brutal-modal-panel" style="width: min(500px, 100%);" role="dialog" aria-modal="true" aria-label="批量创建分享">
            <div class="window-header">
              <div class="window-header-left">
                <span class="window-dot-led"></span>
                <span>批量分享 // {{ selectedFiles.length }} 项</span>
              </div>
              <button type="button" class="win-ctrl-btn close" @click="batchShareDialogVisible = false">X</button>
            </div>
            <div class="brutal-modal-body form-stack">
              <div>
                <label class="brutal-label" for="batch-pwd">&gt; 统一提取码（可选）</label>
                <input
                  id="batch-pwd"
                  v-model="batchShareForm.password"
                  type="text"
                  class="brutal-input"
                  placeholder="留空则公开访问"
                />
              </div>
              <div>
                <label class="brutal-label" for="batch-max-dl">&gt; 单项最大下载次数 (0=不限)</label>
                <input
                  id="batch-max-dl"
                  v-model.number="batchShareForm.max_downloads"
                  type="number"
                  min="0"
                  max="99999"
                  class="brutal-input"
                />
              </div>
              <div>
                <span class="brutal-label">&gt; 过期时间</span>
                <div class="preset-pills">
                  <button
                    v-for="p in expirePresets"
                    :key="`b-${p.key}`"
                    type="button"
                    class="preset-pill mono"
                    :class="{ active: batchExpirePreset === p.key }"
                    @click="applyBatchExpirePreset(p.key)"
                  >
                    {{ p.label }}
                  </button>
                </div>
                <div v-if="batchExpirePreset === 'custom'" style="margin-top: 8px;">
                  <el-date-picker
                    v-model="batchShareForm.expire_at"
                    type="datetime"
                    placeholder="选择过期时间"
                    style="width: 100%;"
                  />
                </div>
              </div>
            </div>
            <div class="brutal-modal-footer">
              <button type="button" class="brutal-btn ghost" @click="batchShareDialogVisible = false">取消</button>
              <button type="button" class="brutal-btn lime" :disabled="batchCreating" @click="createBatchShare">
                {{ batchCreating ? '批量生成中...' : `创建 ${selectedFiles.length} 个分享` }}
              </button>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- 8. BATCH RESULT MODAL -->
    <Teleport to="body">
      <Transition name="brutal-modal">
        <div v-if="batchResultDialogVisible" class="brutal-modal-backdrop" @click.self="batchResultDialogVisible = false">
          <div class="brutal-modal-panel" style="width: min(600px, 100%);" role="dialog" aria-modal="true" aria-label="批量分享结果">
            <div class="window-header lime">
              <div class="window-header-left">
                <span class="window-dot-led"></span>
                <span>批量分享完成 // {{ batchResults.length }} 条链接</span>
              </div>
              <button type="button" class="win-ctrl-btn close" @click="batchResultDialogVisible = false">X</button>
            </div>
            <div class="brutal-modal-body batch-results-list">
              <div v-for="item in batchResults" :key="item.share_code" class="batch-result-row">
                <div class="batch-result-info">
                  <strong>{{ item.target_name }}</strong>
                  <span class="mono">{{ getShareUrl(item.share_code) }}</span>
                </div>
                <button
                  type="button"
                  class="shortlink-pill"
                  :class="{ 'is-copied': copiedKey === `batch-${item.share_code}` }"
                  @click="copyReceiptText(`batch-${item.share_code}`, getShareUrl(item.share_code), '分享链接')"
                >
                  <span class="copy-idle">复制</span>
                  <span class="copy-done">✓ COPIED</span>
                </button>
              </div>
            </div>
            <div class="brutal-modal-footer">
              <button type="button" class="brutal-btn ghost" @click="batchResultDialogVisible = false">关闭</button>
              <button type="button" class="brutal-btn lime" @click="copyAllLinks">
                复制全部链接
              </button>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>

    <!-- 9. SHARED MULTIMEDIA PREVIEW MODAL -->
    <PreviewModal
      :visible="previewVisible"
      :type="previewType"
      :file-name="previewFileName"
      :file-size="previewFileItem?.size || 0"
      :url="previewUrl"
      :loading="previewLoading"
      :error="previewError"
      :text-content="textContent"
      :text-truncated="textTruncated"
      :text-original-length="textOriginalLength"
      :has-prev="previewIndex > 0"
      :has-next="previewIndex >= 0 && previewIndex < previewableFiles.length - 1"
      @close="closePreview"
      @download="previewFileItem && downloadFile(previewFileItem)"
      @prev="stepPreview(-1)"
      @next="stepPreview(1)"
    />
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { ElMessage } from 'element-plus'
import FileStamp from '../../components/FileStamp.vue'
import BrutalSegmented from '../../components/BrutalSegmented.vue'
import PreviewModal from '../../components/PreviewModal.vue'
import { fileApi, shareApi, isRequestCanceled } from '../../api'
import { useUIStore } from '../../stores/ui'
import { copyToClipboard } from '../../utils/clipboard'
import {
  escapeHtmlAttr,
  escapeMarkdownAlt,
  escapeMarkdownUrl,
  isSafeExternalUrl,
  isValidShareCode
} from '../../utils/escape'
import {
  type PreviewType,
  canPreviewFile,
  detectPreviewType,
  formatFileSize,
  getFileExt
} from '../../utils/fileTypes'
import { decodeTextContent, truncatePreviewText } from '../../utils/textPreview'
import { spawnBrutalShards, useZeroShiftCopy, vHoloTilt } from '../../utils/motion'

interface FileInfo {
  id: string
  fid: string
  name: string
  size: number
  is_dir: boolean
  mod_time: string
  parent_id: string
}

type ExpirePreset = 'never' | '1d' | '7d' | '30d' | 'custom'

const expirePresets: Array<{ key: ExpirePreset; label: string }> = [
  { key: 'never', label: '永久有效' },
  { key: '1d', label: '1 天' },
  { key: '7d', label: '7 天' },
  { key: '30d', label: '30 天' },
  { key: 'custom', label: '自定义' }
]

const sortOptions: Array<{ key: 'time' | 'name' | 'size'; label: string }> = [
  { key: 'time', label: '时间' },
  { key: 'name', label: '名称' },
  { key: 'size', label: '大小' }
]

const uiStore = useUIStore()
const { copiedKey, triggerCopy } = useZeroShiftCopy()

const loading = ref(false)
const files = ref<FileInfo[]>([])
const currentDirId = ref('')
const breadcrumbs = ref<{ id: string; name: string }[]>([])
const selectedFiles = ref<FileInfo[]>([])
const clipboardItems = ref<FileInfo[]>([])
const clipboardMode = ref<'copy' | 'move'>('copy')
const searchKeyword = ref('')
const viewMode = ref('list')
const sortBy = ref<'name' | 'size' | 'time'>('time')
const sortOrder = ref<'asc' | 'desc'>('desc')
const directBusyId = ref<string | null>(null)

// Drag & Drop
const dragCounter = ref(0)
const isDraggingOver = computed(() => dragCounter.value > 0)

function onDragEnter(e: DragEvent) {
  if (e.dataTransfer?.types?.includes('Files')) {
    dragCounter.value++
  }
}

function onDragOver(e: DragEvent) {
  if (e.dataTransfer) {
    e.dataTransfer.dropEffect = 'copy'
  }
}

function onDragLeave() {
  dragCounter.value = Math.max(0, dragCounter.value - 1)
}

function onDrop(e: DragEvent) {
  dragCounter.value = 0
  const dropped = e.dataTransfer?.files
  if (dropped && dropped.length > 0) {
    startUploadBatch(Array.from(dropped))
  }
}

// Concurrency & Abort controllers
let isUnmounted = false
let uploadAbortCtrl: AbortController | null = null
let filesReqSeq = 0
let filesAbortCtrl: AbortController | null = null
let previewReqSeq = 0
let previewAbortCtrl: AbortController | null = null

// Upload state
const fileInputRef = ref<HTMLInputElement | null>(null)
const uploading = ref(false)
const uploadDialogVisible = ref(false)
const uploadList = ref<
  Array<{
    name: string
    progress: number
    status: 'uploading' | 'success' | 'failed'
    file?: FileInfo
  }>
>([])

function triggerUpload() {
  fileInputRef.value?.click()
}

function closeUploadDialog() {
  uploadDialogVisible.value = false
  uploadList.value = []
}

function waitAbortable(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    if (signal.aborted) {
      resolve()
      return
    }
    const timer = setTimeout(() => {
      signal.removeEventListener('abort', onAbort)
      resolve()
    }, ms)
    const onAbort = () => {
      clearTimeout(timer)
      resolve()
    }
    signal.addEventListener('abort', onAbort, { once: true })
  })
}

function handleFileSelected(e: Event) {
  const input = e.target as HTMLInputElement
  if (!input.files || input.files.length === 0) return
  const fileList = Array.from(input.files)
  input.value = ''
  startUploadBatch(fileList)
}

async function startUploadBatch(fileList: File[]) {
  if (fileList.length === 0) return

  // 快照目标目录，避免上传期间切换目录导致后续文件传错位置
  const targetDirId = currentDirId.value || '0'

  uploadAbortCtrl?.abort()
  const batchController = new AbortController()
  uploadAbortCtrl = batchController
  const signal = batchController.signal

  uploadList.value = fileList.map((file) => ({
    name: file.name,
    progress: 0,
    status: 'uploading' as const
  }))
  uploadDialogVisible.value = true
  uploading.value = true

  let success = 0
  let fail = 0

  for (let i = 0; i < fileList.length; i++) {
    if (isUnmounted || signal.aborted) break

    const file = fileList[i]
    const uploadItem = uploadList.value[i]
    if (!file || !uploadItem) continue

    let stopPolling = false
    let pollPromise: Promise<void> | null = null

    try {
      const uploadId =
        typeof crypto !== 'undefined' && 'randomUUID' in crypto
          ? crypto.randomUUID()
          : `u_${Date.now()}_${Math.random().toString(16).slice(2)}`

      let serverSeen = false

      const pollProgress = async () => {
        while (!stopPolling && !isUnmounted && !signal.aborted) {
          try {
            const resp = await fileApi.uploadProgress(uploadId, signal)
            if (isUnmounted || signal.aborted) break
            const data = resp?.data
            if (data?.found) {
              serverSeen = true
              const item = uploadList.value[i]
              if (item && typeof data.percent === 'number') {
                item.progress = Math.max(0, Math.min(100, data.percent))
              }
              if (data.status === 'success' || data.status === 'failed') {
                break
              }
            }
          } catch {
            if (isUnmounted || signal.aborted) break
          }
          await waitAbortable(400, signal)
        }
      }

      pollPromise = pollProgress()
      const uploadResp = await fileApi.upload(
        file,
        targetDirId,
        (percent) => {
          if (serverSeen || isUnmounted) return
          const item = uploadList.value[i]
          if (item) item.progress = Math.max(item.progress, Math.min(95, percent))
        },
        uploadId,
        signal
      )
      stopPolling = true
      await pollPromise

      if (isUnmounted || signal.aborted) break

      uploadItem.status = 'success'
      uploadItem.progress = 100
      uploadItem.file = uploadResp?.data
      success++
    } catch (error) {
      stopPolling = true
      if (pollPromise) {
        try {
          await pollPromise
        } catch {
          // ignore
        }
      }
      if (isUnmounted || signal.aborted || isRequestCanceled(error)) {
        break
      }
      uploadItem.status = 'failed'
      fail++
    }
  }

  if (uploadAbortCtrl === batchController) {
    uploadAbortCtrl = null
  }
  if (isUnmounted) return

  uploading.value = false

  if (fail === 0 && success > 0) {
    uiStore.showToast('success', '上传完成', `成功上传 ${success} 个文件`)
  } else if (fail > 0) {
    uiStore.showToast('warning', '上传部分失败', `成功 ${success} 个，失败 ${fail} 个`)
  }

  if ((currentDirId.value || '0') === targetDirId) {
    loadFiles()
  }
}

// Filtering & Sorting
const filteredFiles = computed(() => {
  const kw = searchKeyword.value.trim().toLowerCase()
  const result = kw
    ? files.value.filter((f) => f.name.toLowerCase().includes(kw))
    : [...files.value]

  result.sort((a, b) => {
    if (a.is_dir && !b.is_dir) return -1
    if (!a.is_dir && b.is_dir) return 1

    let cmp = 0
    switch (sortBy.value) {
      case 'name':
        cmp = a.name.localeCompare(b.name, 'zh-CN')
        break
      case 'size':
        cmp = (a.size || 0) - (b.size || 0)
        break
      case 'time':
        cmp = new Date(a.mod_time || 0).getTime() - new Date(b.mod_time || 0).getTime()
        break
    }
    return sortOrder.value === 'asc' ? cmp : -cmp
  })
  return result
})

const previewableFiles = computed(() =>
  filteredFiles.value.filter((f) => !f.is_dir && canPreviewFile(f.name))
)

function handleSort(key: 'time' | 'name' | 'size') {
  if (sortBy.value === key) {
    sortOrder.value = sortOrder.value === 'asc' ? 'desc' : 'asc'
  } else {
    sortBy.value = key
    sortOrder.value = key === 'name' ? 'asc' : 'desc'
  }
}

// Selection
const isAllSelected = computed(
  () => filteredFiles.value.length > 0 && selectedFiles.value.length === filteredFiles.value.length
)

function isFileSelected(file: FileInfo): boolean {
  return selectedFiles.value.some((f) => f.id === file.id)
}

function toggleSelect(file: FileInfo) {
  const idx = selectedFiles.value.findIndex((f) => f.id === file.id)
  if (idx >= 0) {
    selectedFiles.value.splice(idx, 1)
  } else {
    selectedFiles.value.push(file)
  }
}

function toggleSelectAll() {
  if (isAllSelected.value) {
    selectedFiles.value = []
  } else {
    selectedFiles.value = [...filteredFiles.value]
  }
}

// Navigation
async function loadFiles() {
  const seq = ++filesReqSeq
  filesAbortCtrl?.abort()
  const controller = new AbortController()
  filesAbortCtrl = controller

  loading.value = true
  try {
    const res = await fileApi.list(currentDirId.value, 1, 50, controller.signal)
    if (seq !== filesReqSeq || isUnmounted) return
    files.value = res.data.files || []
    selectedFiles.value = []
  } catch (error) {
    if (seq !== filesReqSeq || isRequestCanceled(error)) return
  } finally {
    if (seq === filesReqSeq && !isUnmounted) {
      loading.value = false
    }
  }
}

function navigateTo(dirId: string, name?: string) {
  if (dirId === currentDirId.value) return
  searchKeyword.value = ''
  if (dirId === '') {
    breadcrumbs.value = []
  } else if (name) {
    const last = breadcrumbs.value[breadcrumbs.value.length - 1]
    if (!last || last.id !== dirId) {
      breadcrumbs.value.push({ id: dirId, name })
    }
  } else {
    const idx = breadcrumbs.value.findIndex((b) => b.id === dirId)
    if (idx >= 0) {
      breadcrumbs.value = breadcrumbs.value.slice(0, idx + 1)
    }
  }
  currentDirId.value = dirId
  loadFiles()
}

function navigateUp() {
  if (breadcrumbs.value.length <= 1) {
    navigateTo('')
  } else {
    const parent = breadcrumbs.value[breadcrumbs.value.length - 2]
    if (parent) navigateTo(parent.id)
  }
}

function handleItemPrimaryClick(file: FileInfo) {
  if (file.is_dir) {
    navigateTo(file.id, file.name)
  } else if (canPreviewFile(file.name)) {
    openPreview(file)
  }
}

// File Operations
function operationID(file: FileInfo): { id: string; is_dir: boolean } {
  return { id: file.id, is_dir: file.is_dir }
}

function prepareClipboard(mode: 'copy' | 'move') {
  clipboardItems.value = [...selectedFiles.value]
  clipboardMode.value = mode
  uiStore.showToast(
    'success',
    mode === 'copy' ? '已加入剪贴板' : '已标记剪切',
    '进入目标目录后点击「粘贴到当前目录」'
  )
}

async function pasteClipboard() {
  if (clipboardItems.value.length === 0) return
  const items = clipboardItems.value.map(operationID)
  try {
    if (clipboardMode.value === 'copy') {
      await fileApi.copy(items, currentDirId.value || '0')
    } else {
      await fileApi.move(items, currentDirId.value || '0')
      clipboardItems.value = []
    }
    uiStore.showToast('success', clipboardMode.value === 'copy' ? '粘贴成功' : '移动成功', '目录内容已刷新')
    selectedFiles.value = []
    loadFiles()
  } catch {
    // API interceptor handles error
  }
}

// Mkdir
const mkdirDialogVisible = ref(false)
const mkdirName = ref('')
const mkdirLoading = ref(false)

function openMkdirModal() {
  mkdirName.value = ''
  mkdirDialogVisible.value = true
}

async function handleMkdir() {
  const name = mkdirName.value.trim()
  if (!name) {
    uiStore.showToast('warning', '名称为空', '请输入文件夹名称')
    return
  }
  mkdirLoading.value = true
  try {
    await fileApi.mkdir(name, currentDirId.value || '0')
    uiStore.showToast('success', '目录已创建', `文件夹 [${name}] 创建成功`)
    mkdirDialogVisible.value = false
    mkdirName.value = ''
    loadFiles()
  } catch {
    // handled
  } finally {
    mkdirLoading.value = false
  }
}

// Rename
const renameDialogVisible = ref(false)
const renameTarget = ref<FileInfo | null>(null)
const renameValue = ref('')
const renaming = ref(false)

function openRenameModal(file: FileInfo) {
  renameTarget.value = file
  renameValue.value = file.name
  renameDialogVisible.value = true
}

async function submitRename() {
  const file = renameTarget.value
  const nextName = renameValue.value.trim()
  if (!file || !nextName) {
    uiStore.showToast('warning', '名称无效', '文件名不能为空')
    return
  }
  renaming.value = true
  try {
    await fileApi.rename({ ...operationID(file), name: nextName })
    uiStore.showToast('success', '重命名成功', `已更新为 ${nextName}`)
    renameDialogVisible.value = false
    loadFiles()
  } catch {
    // handled
  } finally {
    renaming.value = false
  }
}

// Delete with #014 Shards
const deleteDialogVisible = ref(false)
const deleteTargets = ref<FileInfo[]>([])
const deleteShardSource = ref<DOMRect | null>(null)
const confirmDeleteBtnRef = ref<HTMLButtonElement | null>(null)
const deleting = ref(false)

function openDeleteModal(targets: FileInfo[], ev?: MouseEvent) {
  if (targets.length === 0) return
  deleteTargets.value = [...targets]
  deleteShardSource.value =
    ev?.currentTarget instanceof HTMLElement ? ev.currentTarget.getBoundingClientRect() : null
  deleteDialogVisible.value = true
}

async function confirmDelete() {
  if (deleting.value || deleteTargets.value.length === 0) return
  deleting.value = true
  try {
    await fileApi.delete(deleteTargets.value.map(operationID))
    spawnBrutalShards(confirmDeleteBtnRef.value || deleteShardSource.value, 12)
    uiStore.playSfx('click')
    uiStore.showToast('success', '删除成功', `已移除 ${deleteTargets.value.length} 个项目`)
    deleteDialogVisible.value = false
    selectedFiles.value = []
    loadFiles()
  } catch {
    // handled
  } finally {
    deleting.value = false
  }
}

// Share Creation & Receipt
const shareDialogVisible = ref(false)
const creating = ref(false)
const shareExpirePreset = ref<ExpirePreset>('never')
const shareForm = ref({
  target_type: 'file' as 'file' | 'folder',
  target_id: '',
  target_name: '',
  target_path: '',
  share_code: '',
  password: '',
  expire_at: null as Date | null,
  description: '',
  max_downloads: 0,
  is_direct: false
})

const shareResultVisible = ref(false)
const shareResult = ref({
  url: '',
  code: '',
  password: '',
  expire: '',
  is_direct: false,
  name: '',
  createdAt: ''
})

function buildTargetPath(fileName: string): string {
  const parts = breadcrumbs.value.map((b) => b.name).filter(Boolean)
  parts.push(fileName)
  return '/' + parts.join('/')
}

function presetToDate(preset: ExpirePreset): Date | null {
  const now = Date.now()
  if (preset === '1d') return new Date(now + 24 * 60 * 60 * 1000)
  if (preset === '7d') return new Date(now + 7 * 24 * 60 * 60 * 1000)
  if (preset === '30d') return new Date(now + 30 * 24 * 60 * 60 * 1000)
  return null
}

function applyShareExpirePreset(preset: ExpirePreset) {
  shareExpirePreset.value = preset
  if (preset !== 'custom') {
    shareForm.value.expire_at = presetToDate(preset)
  }
}

function openShareDialog(file: FileInfo) {
  shareExpirePreset.value = 'never'
  shareForm.value = {
    target_type: file.is_dir ? 'folder' : 'file',
    target_id: file.is_dir ? file.id : file.fid || file.id,
    target_name: file.name,
    target_path: buildTargetPath(file.name),
    share_code: '',
    password: '',
    expire_at: null,
    description: '',
    max_downloads: 0,
    is_direct: false
  }
  shareDialogVisible.value = true
}

function closeShareResult() {
  shareResultVisible.value = false
}

async function createShare() {
  if (creating.value) return
  const trimmedCode = shareForm.value.share_code.trim()
  if (trimmedCode && !isValidShareCode(trimmedCode)) {
    ElMessage.warning('自定义短链接仅支持 3-64 位字母、数字、下划线或连字符')
    return
  }

  creating.value = true
  try {
    const data: Record<string, any> = {
      target_type: shareForm.value.target_type,
      target_id: shareForm.value.target_id,
      target_name: shareForm.value.target_name,
      target_path: shareForm.value.target_path
    }
    if (trimmedCode) data.share_code = trimmedCode
    if (shareForm.value.password) data.password = shareForm.value.password
    if (shareForm.value.expire_at) data.expire_at = shareForm.value.expire_at.toISOString()
    if (shareForm.value.description) data.description = shareForm.value.description
    if (typeof shareForm.value.max_downloads === 'number') {
      data.max_downloads = shareForm.value.max_downloads > 0 ? shareForm.value.max_downloads : 0
    }
    data.is_direct = shareForm.value.target_type === 'file' && shareForm.value.is_direct
    if (data.is_direct) {
      data.password = ''
    }

    const res = await shareApi.create(data as any)
    const isDirect = Boolean(res.data.is_direct)
    shareResult.value = {
      url: getShareUrl(res.data.share_code, isDirect),
      code: res.data.share_code,
      password: data.password || '',
      expire: data.expire_at || '',
      is_direct: isDirect,
      name: res.data.target_name || shareForm.value.target_name,
      createdAt: new Date().toLocaleTimeString('zh-CN')
    }

    shareDialogVisible.value = false
    shareResultVisible.value = true
    uiStore.playSfx('success')
  } catch {
    // handled
  } finally {
    creating.value = false
  }
}

async function createDirectForFile(file: FileInfo) {
  if (file.is_dir || directBusyId.value) return
  directBusyId.value = file.id
  try {
    const res = await shareApi.create({
      target_type: 'file',
      target_id: file.fid || file.id,
      target_name: file.name,
      target_path: buildTargetPath(file.name),
      is_direct: true
    })
    const url = getShareUrl(res.data.share_code, true)
    shareResult.value = {
      url,
      code: res.data.share_code,
      password: '',
      expire: '',
      is_direct: true,
      name: res.data.target_name || file.name,
      createdAt: new Date().toLocaleTimeString('zh-CN')
    }
    const ok = await copyToClipboard(url)
    if (ok) {
      uiStore.showToast('success', '直连已创建并复制', url)
    } else {
      shareResultVisible.value = true
    }
  } catch {
    // handled
  } finally {
    directBusyId.value = null
  }
}

async function createDirectFromUpload(file: FileInfo) {
  try {
    const res = await shareApi.create({
      target_type: 'file',
      target_id: file.fid || file.id,
      target_name: file.name,
      target_path: buildTargetPath(file.name),
      is_direct: true
    })
    const url = getShareUrl(res.data.share_code, true)
    const ok = await copyToClipboard(url)
    if (ok) {
      uiStore.showToast('success', '直连已创建', '直连 URL 已复制到剪贴板')
    } else {
      uiStore.showToast('warning', '直连已创建', '自动复制失败，请前往分享管理复制')
    }
  } catch {
    // handled
  }
}

// Batch Share
const batchShareDialogVisible = ref(false)
const batchCreating = ref(false)
const batchExpirePreset = ref<ExpirePreset>('never')
const batchShareForm = ref({
  password: '',
  expire_at: null as Date | null,
  max_downloads: 0
})
const batchResultDialogVisible = ref(false)
const batchResults = ref<any[]>([])

function applyBatchExpirePreset(preset: ExpirePreset) {
  batchExpirePreset.value = preset
  if (preset !== 'custom') {
    batchShareForm.value.expire_at = presetToDate(preset)
  }
}

function openBatchShareDialog() {
  batchExpirePreset.value = 'never'
  batchShareForm.value = {
    password: '',
    expire_at: null,
    max_downloads: 0
  }
  batchShareDialogVisible.value = true
}

async function createBatchShare() {
  if (batchCreating.value) return
  batchCreating.value = true
  try {
    const items = selectedFiles.value.map((file) => ({
      target_type: (file.is_dir ? 'folder' : 'file') as 'file' | 'folder',
      target_id: file.is_dir ? file.id : file.fid || file.id,
      target_name: file.name,
      target_path: buildTargetPath(file.name),
      password: batchShareForm.value.password || undefined,
      expire_at: batchShareForm.value.expire_at?.toISOString(),
      max_downloads: batchShareForm.value.max_downloads > 0 ? batchShareForm.value.max_downloads : 0
    }))

    const res = await shareApi.batchCreate(items)
    batchResults.value = res.data || []
    batchShareDialogVisible.value = false
    batchResultDialogVisible.value = true
    selectedFiles.value = []
    uiStore.showToast('success', '批量分享成功', res.message || `已生成 ${batchResults.value.length} 条链接`)
  } catch {
    // handled
  } finally {
    batchCreating.value = false
  }
}

// Preview Modal state
const previewVisible = ref(false)
const previewLoading = ref(false)
const previewType = ref<PreviewType>('none')
const previewUrl = ref('')
const previewFileName = ref('')
const previewFileItem = ref<FileInfo | null>(null)
const previewError = ref(false)
const textContent = ref('')
const textTruncated = ref(false)
const textOriginalLength = ref(0)

const previewIndex = computed(() => {
  if (!previewFileItem.value) return -1
  return previewableFiles.value.findIndex((f) => f.id === previewFileItem.value?.id)
})

function stepPreview(delta: number) {
  const next = previewableFiles.value[previewIndex.value + delta]
  if (next) openPreview(next)
}

function closePreview() {
  previewVisible.value = false
  previewUrl.value = ''
  textContent.value = ''
  textTruncated.value = false
  textOriginalLength.value = 0
  previewType.value = 'none'
  previewError.value = false
  previewLoading.value = false
  previewReqSeq++
  previewAbortCtrl?.abort()
  previewAbortCtrl = null
}

async function openPreview(file: FileInfo) {
  if (file.is_dir) return

  const seq = ++previewReqSeq
  previewAbortCtrl?.abort()
  const controller = new AbortController()
  previewAbortCtrl = controller

  const detectedType = detectPreviewType(file.name)
  previewFileItem.value = file
  previewFileName.value = file.name
  previewType.value = detectedType
  previewUrl.value = ''
  previewError.value = false
  textContent.value = ''
  textTruncated.value = false
  textOriginalLength.value = 0

  previewVisible.value = true
  previewLoading.value = true

  try {
    const fid = file.fid || file.id
    if (detectedType === 'text') {
      const res = await fileApi.content(fid, controller.signal)
      if (seq !== previewReqSeq || isUnmounted) return
      const decoded = decodeTextContent(res.data.content_base64)
      const truncatedResult = truncatePreviewText(decoded)
      textContent.value = truncatedResult.text
      textTruncated.value = truncatedResult.truncated
      textOriginalLength.value = truncatedResult.originalLength
    } else if (detectedType !== 'none') {
      const res = await fileApi.link(fid, controller.signal)
      if (seq !== previewReqSeq || isUnmounted) return
      previewUrl.value = res.data.url
    }
  } catch (error) {
    if (seq !== previewReqSeq || isRequestCanceled(error) || isUnmounted) return
    previewError.value = true
    uiStore.showToast('error', '预览错误', '无法加载文件预览')
  } finally {
    if (seq === previewReqSeq && !isUnmounted) {
      previewLoading.value = false
    }
  }
}

async function downloadFile(file: FileInfo) {
  if (file.is_dir) return
  uiStore.showToast('success', '下载已开始', `正在请求 [${file.name}]...`)
  try {
    const fid = file.fid || file.id
    const res = await fileApi.link(fid)
    triggerDownload(res.data.url)
  } catch {
    uiStore.showToast('error', '下载失败', '获取云盘下载链接失败')
  }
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

function openInNewTab(url: string) {
  if (!isSafeExternalUrl(url)) return
  window.open(url, '_blank', 'noopener,noreferrer')
}

function getShareUrl(code: string, isDirect = false): string {
  return `${window.location.origin}/${isDirect ? 'f' : 's'}/${encodeURIComponent(code)}`
}

async function copyReceiptText(key: string, text: string, label: string) {
  await triggerCopy(
    key,
    text,
    () => uiStore.showToast('success', '复制成功', `${label}已复制到剪贴板`),
    () => uiStore.showToast('error', '复制失败', '当前环境不支持自动复制')
  )
}

async function copyDirectMarkdown() {
  const alt = escapeMarkdownAlt(shareResult.value.name || 'file')
  const url = escapeMarkdownUrl(shareResult.value.url)
  await copyReceiptText('rcpt-md', `![${alt}](${url})`, 'Markdown')
}

async function copyDirectHtml() {
  const url = escapeHtmlAttr(shareResult.value.url)
  const alt = escapeHtmlAttr(shareResult.value.name || 'file')
  await copyReceiptText(
    'rcpt-html',
    `<img src="${url}" alt="${alt}" referrerpolicy="no-referrer">`,
    'HTML'
  )
}

async function copyAllLinks() {
  const links = batchResults.value.map((r) => getShareUrl(r.share_code)).join('\n')
  const ok = await copyToClipboard(links)
  if (ok) {
    uiStore.showToast('success', '全部复制成功', `已复制 ${batchResults.value.length} 条分享链接`)
  } else {
    uiStore.showToast('error', '复制失败', '当前环境不支持自动复制')
  }
}

function formatDate(dateStr: string): string {
  if (!dateStr || dateStr.startsWith('0001') || dateStr.startsWith('1/1/1')) return '-'
  const date = new Date(dateStr)
  return Number.isNaN(date.getTime()) ? '-' : date.toLocaleString('zh-CN')
}

function formatDateShort(dateStr: string): string {
  if (!dateStr || dateStr.startsWith('0001') || dateStr.startsWith('1/1/1')) return '-'
  const date = new Date(dateStr)
  if (Number.isNaN(date.getTime())) return '-'
  const m = String(date.getMonth() + 1).padStart(2, '0')
  const d = String(date.getDate()).padStart(2, '0')
  const hh = String(date.getHours()).padStart(2, '0')
  const mm = String(date.getMinutes()).padStart(2, '0')
  return `${m}-${d} ${hh}:${mm}`
}

function formatDateSimple(dateStr: string): string {
  if (!dateStr) return '永久有效'
  const date = new Date(dateStr)
  if (Number.isNaN(date.getTime())) return '永久有效'
  const diffTime = date.getTime() - Date.now()
  if (diffTime <= 0) return '已过期'
  const diffDays = Math.ceil(diffTime / (1000 * 60 * 60 * 24))
  if (diffDays > 3650) return '永久有效'
  return `${diffDays} 天后过期`
}

onMounted(() => {
  loadFiles()
})

onUnmounted(() => {
  isUnmounted = true
  uploadAbortCtrl?.abort()
  filesAbortCtrl?.abort()
  previewAbortCtrl?.abort()
})
</script>

<style scoped>
.files-page {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

/* Drag Overlay */
.drag-overlay {
  position: fixed;
  inset: 0;
  z-index: 2600;
  background: rgba(11, 11, 12, 0.82);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
  pointer-events: none;
}

.drag-overlay-box {
  background: var(--acid-lime);
  border: 4px dashed var(--ink-primary);
  box-shadow: 10px 10px 0 var(--ink-primary);
  padding: 40px 48px;
  text-align: center;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
}

.drag-overlay-title {
  font-size: 22px;
  font-weight: 900;
}

.drag-overlay-path {
  font-size: 13px;
  font-weight: 800;
  background: var(--surface-window);
  border: 2px solid var(--ink-primary);
  padding: 4px 12px;
}

/* Command Bar */
.command-bar {
  padding: 12px 14px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.command-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.breadcrumb-strip {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  min-width: 0;
}

.crumb-btn {
  background: var(--surface-subtle);
  border: 2px solid var(--ink-primary);
  padding: 4px 10px;
  font-family: var(--font-mono);
  font-size: 12px;
  font-weight: 800;
  cursor: pointer;
}

.crumb-btn:hover {
  background: var(--acid-cyan);
}

.crumb-btn.active {
  background: var(--ink-primary);
  color: var(--acid-lime);
}

.crumb-sep {
  font-weight: 900;
  color: var(--ink-muted);
}

.primary-ops {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.command-bottom {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  padding-top: 10px;
  border-top: 2px dashed var(--surface-muted);
}

.search-wrap {
  position: relative;
  flex: 1;
  min-width: 200px;
  max-width: 380px;
}

.search-input {
  padding: 7px 32px 7px 10px;
  font-size: 12px;
}

.search-clear {
  position: absolute;
  right: 6px;
  top: 50%;
  transform: translateY(-50%);
  width: 22px;
  height: 22px;
  border: 1.5px solid var(--ink-primary);
  background: var(--surface-window);
  font-weight: 900;
  cursor: pointer;
  line-height: 1;
}

.view-sort-group {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.sort-pills {
  display: inline-flex;
  gap: 4px;
}

.sort-pill {
  border: 2px solid var(--ink-primary);
  background: var(--surface-window);
  padding: 5px 10px;
  font-size: 11px;
  font-weight: 800;
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.sort-pill:hover {
  background: var(--acid-cyan);
}

.sort-pill.active {
  background: var(--ink-primary);
  color: var(--acid-lime);
}

/* Selection & Clipboard Dock */
.selection-dock {
  background: var(--surface-terminal);
  color: var(--pure-white);
  border: var(--border-3);
  box-shadow: var(--shadow-card);
  padding: 10px 14px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.dock-left,
.dock-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

/* Loading & Empty */
.loading-panel {
  padding: 46px 20px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  font-size: 12px;
  font-weight: 800;
}

.empty-actions {
  display: flex;
  gap: 10px;
  margin-top: 6px;
}

/* File Table */
.file-name-cell {
  display: flex;
  align-items: center;
  gap: 10px;
  cursor: pointer;
  min-width: 0;
}

.file-title-stack {
  display: flex;
  flex-direction: column;
  min-width: 0;
  flex: 1;
}

.file-title-text {
  font-weight: 800;
  word-break: break-all;
  line-height: 1.35;
}

.file-name-cell:hover .file-title-text {
  text-decoration: underline;
  text-decoration-thickness: 2px;
}

.mobile-meta {
  display: none;
  font-size: 11px;
  color: var(--ink-muted);
  margin-top: 2px;
}

.muted-col {
  color: var(--ink-secondary);
  font-size: 12px;
}

.row-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: nowrap;
}

/* Grid View */
.grid-view-v2 {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(210px, 1fr));
  gap: 14px;
}

.grid-card {
  background: var(--surface-window);
  border: var(--border-3);
  box-shadow: 4px 4px 0 var(--ink-primary);
  display: flex;
  flex-direction: column;
  transition: transform var(--dur-hover) var(--ease-out), box-shadow var(--dur-hover) var(--ease-out);
}

.grid-card:hover {
  transform: translate(-2px, -2px);
  box-shadow: 6px 6px 0 var(--ink-primary);
}

.grid-card.selected {
  background: #f4ffbf;
  box-shadow: 6px 6px 0 var(--ink-primary);
}

.grid-card-stage {
  position: relative;
  height: 124px;
  border-bottom: var(--border-2);
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  background-color: var(--surface-subtle);
  background-image:
    linear-gradient(45deg, #e7e7e0 25%, transparent 25%),
    linear-gradient(-45deg, #e7e7e0 25%, transparent 25%),
    linear-gradient(45deg, transparent 75%, #e7e7e0 75%),
    linear-gradient(-45deg, transparent 75%, #e7e7e0 75%);
  background-size: 16px 16px;
  background-position: 0 0, 0 8px, 8px -8px, -8px 0;
}

.grid-check {
  position: absolute;
  top: 8px;
  left: 8px;
}

.grid-ext {
  position: absolute;
  top: 8px;
  right: 8px;
  font-size: 10px;
}

.grid-card-body {
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
  flex: 1;
}

.grid-card-name {
  font-weight: 800;
  font-size: 13px;
  line-height: 1.35;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  word-break: break-all;
  cursor: pointer;
}

.grid-card-meta {
  display: flex;
  justify-content: space-between;
  font-size: 11px;
  color: var(--ink-muted);
}

.grid-card-actions {
  margin-top: auto;
  display: flex;
  align-items: center;
  gap: 5px;
  flex-wrap: wrap;
  padding-top: 6px;
  border-top: 1.5px dashed var(--surface-muted);
}

/* Modals shared internals */
.form-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.target-banner {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  background: var(--surface-subtle);
  border: 2px solid var(--ink-primary);
}

.target-banner-name {
  font-weight: 900;
  word-break: break-all;
}

.mode-cards {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.mode-card {
  background: var(--surface-window);
  border: 2px solid var(--ink-primary);
  padding: 10px 12px;
  text-align: left;
  cursor: pointer;
  display: flex;
  flex-direction: column;
  gap: 6px;
  transition: background-color var(--dur-hover) var(--ease-out), box-shadow var(--dur-hover) var(--ease-out);
}

.mode-card p {
  margin: 0;
  font-size: 11px;
  color: var(--ink-secondary);
  line-height: 1.45;
}

.mode-card.active {
  background: #f0ffb3;
  box-shadow: 4px 4px 0 var(--ink-primary);
}

.mode-card-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  font-size: 13px;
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

/* Delete list */
.confirm-text {
  margin: 0 0 12px;
  font-size: 14px;
  line-height: 1.55;
}

.delete-list {
  background: var(--surface-subtle);
  border: 2px solid var(--ink-primary);
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 6px;
  font-size: 12px;
}

.delete-item {
  display: flex;
  gap: 8px;
}

.truncate {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.delete-more {
  color: var(--ink-muted);
  font-size: 11px;
}

/* Upload queue */
.upload-queue {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.upload-row {
  padding: 12px;
  background: var(--surface-subtle);
  border: 2px solid var(--ink-primary);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.upload-row-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.upload-file-name {
  font-weight: 800;
  font-size: 13px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.upload-row-foot {
  display: flex;
  justify-content: flex-end;
}

/* Receipt */
.receipt-panel {
  width: min(520px, 100%);
}

.receipt-body {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.receipt-banner {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  background: var(--surface-subtle);
  border: 2px solid var(--ink-primary);
  word-break: break-all;
}

.receipt-url-box {
  padding: 12px;
  background: var(--surface-terminal);
  color: var(--acid-lime);
  border: 2px dashed var(--ink-primary);
  font-size: 13px;
  font-weight: 800;
  word-break: break-all;
}

.receipt-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.receipt-cell {
  border: 2px solid var(--ink-primary);
  background: var(--surface-subtle);
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.receipt-cell span {
  font-size: 11px;
  color: var(--ink-muted);
}

.receipt-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.receipt-copy-btn {
  flex: 1;
  min-width: 120px;
  padding: 10px 12px;
}

.receipt-foot {
  font-size: 11px;
  color: var(--ink-muted);
  text-align: center;
}

/* Batch results */
.batch-results-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.batch-result-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  border: 2px solid var(--ink-primary);
  background: var(--surface-subtle);
}

.batch-result-info {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.batch-result-info strong,
.batch-result-info span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
}

@media (max-width: 768px) {
  .mobile-meta {
    display: block;
  }

  .hide-xs {
    display: none !important;
  }

  .mode-cards,
  .two-col-fields {
    grid-template-columns: 1fr;
  }

  .grid-view-v2 {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
  }
}
</style>
