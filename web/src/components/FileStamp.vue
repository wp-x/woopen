<template>
  <span class="file-stamp" :class="[category.cls, `size-${size}`]" :aria-label="category.label">
    <svg
      v-if="category.kind === 'dir'"
      class="stamp-svg"
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linejoin="miter"
    >
      <path d="M2 4.5h6l2 2.2h8V16H2V4.5z" />
    </svg>
    <svg
      v-else-if="category.kind === 'img'"
      class="stamp-svg"
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
    >
      <rect x="2.5" y="3.5" width="15" height="13" />
      <circle cx="7" cy="8" r="1.4" fill="currentColor" stroke="none" />
      <path d="M3 15l4.2-4.2 3 2.8 2.8-3 4 4.4" />
    </svg>
    <svg
      v-else-if="category.kind === 'vid'"
      class="stamp-svg"
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
    >
      <rect x="2.5" y="4" width="15" height="12" />
      <polygon points="8.2,7.2 13.8,10 8.2,12.8" fill="currentColor" stroke="none" />
    </svg>
    <svg
      v-else-if="category.kind === 'aud'"
      class="stamp-svg"
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
    >
      <path d="M8 14.5V5.5l8-1.5v9" />
      <circle cx="6" cy="14.5" r="2" />
      <circle cx="14" cy="13" r="2" />
    </svg>
    <svg
      v-else-if="category.kind === 'zip'"
      class="stamp-svg"
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
    >
      <rect x="3" y="3" width="14" height="14" />
      <path d="M10 3v14M7.5 6.5h2.5M10 9.5h2.5M7.5 12.5h2.5" />
    </svg>
    <svg
      v-else-if="category.kind === 'code'"
      class="stamp-svg"
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="square"
    >
      <path d="M7 6L3 10l4 4M13 6l4 4-4 4M11 4.5l-2 11" />
    </svg>
    <svg
      v-else
      class="stamp-svg"
      viewBox="0 0 20 20"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
    >
      <path d="M4.5 2.5h7.5l3.5 3.5V17.5h-11V2.5z" />
      <path d="M12 2.5V6h3.5M7 10.5h6M7 13.5h4.5" />
    </svg>

    <span v-if="size !== 'sm'" class="stamp-code">{{ category.label }}</span>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { getFileExt, getFileMediaKind } from '../utils/fileTypes'

const props = withDefaults(
  defineProps<{
    name?: string
    isDir?: boolean
    isDirect?: boolean
    size?: 'sm' | 'md' | 'lg'
  }>(),
  {
    name: '',
    isDir: false,
    isDirect: false,
    size: 'md'
  }
)

const ZIP_EXTS = new Set(['zip', 'rar', '7z', 'tar', 'gz', 'bz2', 'xz', 'tgz'])
const CODE_EXTS = new Set([
  'js', 'mjs', 'cjs', 'ts', 'tsx', 'jsx', 'vue', 'go', 'py', 'rs', 'java', 'c', 'h',
  'cpp', 'hpp', 'rb', 'php', 'swift', 'kt', 'json', 'yaml', 'yml', 'toml', 'xml',
  'html', 'htm', 'css', 'scss', 'less', 'sql', 'sh', 'bash', 'zsh'
])
const DOC_EXTS = new Set(['md', 'markdown', 'txt', 'doc', 'docx', 'csv', 'tsv', 'log', 'ini', 'conf', 'cfg'])

const category = computed(() => {
  if (props.isDir) {
    return { kind: 'dir', label: 'DIR', cls: 'stamp-dir' }
  }
  const ext = getFileExt(props.name || '')
  const media = getFileMediaKind(props.name || '')

  if (media === 'image') {
    return { kind: 'img', label: (ext || 'IMG').slice(0, 4).toUpperCase(), cls: 'stamp-img' }
  }
  if (media === 'video') {
    return { kind: 'vid', label: (ext || 'VID').slice(0, 4).toUpperCase(), cls: 'stamp-vid' }
  }
  if (media === 'audio') {
    return { kind: 'aud', label: (ext || 'AUD').slice(0, 4).toUpperCase(), cls: 'stamp-aud' }
  }
  if (ext === 'pdf') {
    return { kind: 'doc', label: 'PDF', cls: 'stamp-pdf' }
  }
  if (ZIP_EXTS.has(ext)) {
    return { kind: 'zip', label: ext.slice(0, 4).toUpperCase(), cls: 'stamp-zip' }
  }
  if (CODE_EXTS.has(ext)) {
    return { kind: 'code', label: ext.slice(0, 4).toUpperCase(), cls: 'stamp-code-file' }
  }
  if (DOC_EXTS.has(ext)) {
    return { kind: 'doc', label: ext === 'markdown' ? 'MD' : ext.slice(0, 4).toUpperCase(), cls: 'stamp-doc' }
  }
  return { kind: 'doc', label: (ext || 'BIN').slice(0, 4).toUpperCase(), cls: 'stamp-bin' }
})
</script>

<style scoped>
.file-stamp {
  display: inline-flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  border: 2px solid var(--ink-primary, #000);
  box-shadow: 2px 2px 0 var(--ink-primary, #000);
  flex-shrink: 0;
  font-family: var(--font-mono);
  font-weight: 900;
  line-height: 1;
  user-select: none;
}

.size-sm {
  width: 28px;
  height: 28px;
}

.size-sm .stamp-svg {
  width: 15px;
  height: 15px;
}

.size-md {
  width: 38px;
  height: 38px;
  gap: 2px;
}

.size-md .stamp-svg {
  width: 16px;
  height: 16px;
}

.size-md .stamp-code {
  font-size: 8px;
  letter-spacing: 0.02em;
}

.size-lg {
  width: 58px;
  height: 58px;
  border-width: 3px;
  box-shadow: 4px 4px 0 var(--ink-primary, #000);
  gap: 4px;
}

.size-lg .stamp-svg {
  width: 26px;
  height: 26px;
}

.size-lg .stamp-code {
  font-size: 10px;
  letter-spacing: 0.04em;
}

.stamp-dir {
  background: var(--acid-amber, #ffb800);
  color: var(--ink-primary, #000);
}

.stamp-img {
  background: var(--acid-lime, #ccff00);
  color: var(--ink-primary, #000);
}

.stamp-vid {
  background: var(--acid-magenta, #ff00aa);
  color: var(--pure-white, #fff);
}

.stamp-aud {
  background: var(--acid-cyan, #00f0ff);
  color: var(--ink-primary, #000);
}

.stamp-pdf {
  background: var(--signal-red, #ff2a2a);
  color: var(--pure-white, #fff);
}

.stamp-zip {
  background: #ffe08a;
  color: var(--ink-primary, #000);
}

.stamp-code-file {
  background: var(--surface-terminal, #111113);
  color: var(--acid-lime, #ccff00);
}

.stamp-doc {
  background: var(--surface-window, #ffffff);
  color: var(--ink-primary, #000);
}

.stamp-bin {
  background: var(--surface-muted, #e8e8e3);
  color: var(--ink-primary, #000);
}
</style>
