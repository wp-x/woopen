export type PreviewType = 'image' | 'video' | 'audio' | 'text' | 'pdf' | 'none'

const IMAGE_EXTS = new Set(['jpg', 'jpeg', 'png', 'gif', 'webp', 'svg', 'ico', 'bmp', 'avif'])
const VIDEO_EXTS = new Set(['mp4', 'webm', 'm4v', 'ogv', 'mov'])
const VIDEO_ICON_EXTS = new Set(['mp4', 'webm', 'm4v', 'ogv', 'mov', 'avi', 'mkv', 'flv', 'wmv'])
const AUDIO_EXTS = new Set(['mp3', 'wav', 'ogg', 'flac', 'm4a', 'aac', 'opus'])
const TEXT_EXTS = new Set([
  'txt', 'md', 'markdown', 'json', 'xml', 'yaml', 'yml', 'toml', 'ini', 'conf', 'cfg',
  'csv', 'tsv', 'log', 'css', 'scss', 'less', 'js', 'mjs', 'cjs', 'ts', 'tsx', 'jsx',
  'vue', 'html', 'htm', 'sql', 'sh', 'bash', 'zsh', 'go', 'py', 'java', 'c', 'h',
  'cpp', 'hpp', 'rs', 'rb', 'php', 'swift', 'kt'
])
const PDF_EXTS = new Set(['pdf'])

const SIZE_UNITS = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'] as const

export function getFileExt(fileName: string): string {
  if (!fileName) return ''
  const trimmed = fileName.trim()
  const lastSlash = Math.max(trimmed.lastIndexOf('/'), trimmed.lastIndexOf('\\'))
  const base = lastSlash >= 0 ? trimmed.slice(lastSlash + 1) : trimmed
  const lastDot = base.lastIndexOf('.')
  if (lastDot <= 0 || lastDot === base.length - 1) return ''
  return base.slice(lastDot + 1).toLowerCase()
}

export function isMarkdownFile(fileName: string): boolean {
  const ext = getFileExt(fileName)
  return ext === 'md' || ext === 'markdown'
}

export function detectPreviewType(fileName: string): PreviewType {
  const ext = getFileExt(fileName)
  if (!ext) return 'none'
  if (IMAGE_EXTS.has(ext)) return 'image'
  if (VIDEO_EXTS.has(ext)) return 'video'
  if (AUDIO_EXTS.has(ext)) return 'audio'
  if (TEXT_EXTS.has(ext)) return 'text'
  if (PDF_EXTS.has(ext)) return 'pdf'
  return 'none'
}

export function canPreviewFile(fileName: string): boolean {
  return detectPreviewType(fileName) !== 'none'
}

export function getFileMediaKind(fileName: string): 'image' | 'video' | 'audio' | 'document' {
  const ext = getFileExt(fileName)
  if (!ext) return 'document'
  if (IMAGE_EXTS.has(ext)) return 'image'
  if (VIDEO_ICON_EXTS.has(ext)) return 'video'
  if (AUDIO_EXTS.has(ext)) return 'audio'
  return 'document'
}

export function formatFileSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B'
  const k = 1024
  const rawIndex = Math.floor(Math.log(bytes) / Math.log(k))
  const index = Math.max(0, Math.min(rawIndex, SIZE_UNITS.length - 1))
  const value = bytes / Math.pow(k, index)
  return `${parseFloat(value.toFixed(2))} ${SIZE_UNITS[index]}`
}
