const SHARE_CODE_RE = /^[a-zA-Z0-9_-]{3,64}$/

export function escapeHtmlAttr(val: string): string {
  return String(val ?? '')
    .replace(/&/g, '&amp;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
}

export function escapeMarkdownAlt(val: string): string {
  return String(val ?? '')
    .replace(/\\/g, '\\\\')
    .replace(/\[/g, '\\[')
    .replace(/\]/g, '\\]')
    .replace(/[\r\n]+/g, ' ')
}

export function escapeMarkdownUrl(val: string): string {
  return String(val ?? '')
    .replace(/\(/g, '%28')
    .replace(/\)/g, '%29')
    .replace(/ /g, '%20')
}

export function isValidShareCode(code: string): boolean {
  return SHARE_CODE_RE.test(code)
}

export function isSafeExternalUrl(url: string): boolean {
  const trimmed = String(url ?? '').trim()
  if (!trimmed) return false
  // 同源相对路径：拒绝协议相对路径 //evil.com 或 /\evil.com
  if (trimmed.startsWith('/')) {
    return !trimmed.startsWith('//') && !trimmed.startsWith('/\\')
  }
  try {
    const parsed = new URL(trimmed)
    return parsed.protocol === 'http:' || parsed.protocol === 'https:'
  } catch {
    return false
  }
}
