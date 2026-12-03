import DOMPurify from 'dompurify'
import { marked } from 'marked'

const UTF8_BOM = [0xef, 0xbb, 0xbf] as const
const UTF16_LE_BOM = [0xff, 0xfe] as const
const UTF16_BE_BOM = [0xfe, 0xff] as const

export const MAX_RENDER_TEXT_CHARS = 512 * 1024

export interface TruncatedTextResult {
  text: string
  truncated: boolean
  originalLength: number
}

const PURIFY_CONFIG = {
  FORBID_TAGS: [
    'style',
    'form',
    'input',
    'button',
    'textarea',
    'select',
    'option',
    'iframe',
    'object',
    'embed'
  ],
  FORBID_ATTR: ['style'],
  SANITIZE_NAMED_PROPS: true
}

DOMPurify.addHook('afterSanitizeAttributes', (node) => {
  const tagName = node.tagName?.toUpperCase()
  if (tagName === 'A') {
    node.setAttribute('target', '_blank')
    node.setAttribute('rel', 'noopener noreferrer')
  } else if (tagName === 'IMG') {
    node.setAttribute('referrerpolicy', 'no-referrer')
  }
})

export function truncatePreviewText(
  content: string,
  maxChars: number = MAX_RENDER_TEXT_CHARS
): TruncatedTextResult {
  const originalLength = content.length
  if (originalLength <= maxChars) {
    return { text: content, truncated: false, originalLength }
  }
  return {
    text: content.slice(0, maxChars),
    truncated: true,
    originalLength
  }
}

export function decodeTextContent(contentBase64: string): string {
  const bytes = decodeBase64(contentBase64)
  if (startsWith(bytes, UTF8_BOM)) {
    return new TextDecoder('utf-8').decode(bytes.slice(UTF8_BOM.length))
  }
  if (startsWith(bytes, UTF16_LE_BOM)) {
    return new TextDecoder('utf-16le').decode(bytes.slice(UTF16_LE_BOM.length))
  }
  if (startsWith(bytes, UTF16_BE_BOM)) {
    return new TextDecoder('utf-16be').decode(bytes.slice(UTF16_BE_BOM.length))
  }
  return decodeWithoutBom(bytes)
}

export function renderMarkdown(content: string): string {
  const { text } = truncatePreviewText(content)
  const html = marked.parse(text, { gfm: true, breaks: true, async: false })
  return DOMPurify.sanitize(String(html), PURIFY_CONFIG)
}

function decodeBase64(value: string): Uint8Array {
  const binary = atob(value)
  const length = binary.length
  const bytes = new Uint8Array(length)
  for (let i = 0; i < length; i++) {
    bytes[i] = binary.charCodeAt(i)
  }
  return bytes
}

function decodeWithoutBom(bytes: Uint8Array): string {
  try {
    return new TextDecoder('utf-8', { fatal: true }).decode(bytes)
  } catch {
    try {
      return new TextDecoder('gb18030', { fatal: true }).decode(bytes)
    } catch {
      return new TextDecoder('utf-8', { fatal: false }).decode(bytes)
    }
  }
}

function startsWith(bytes: Uint8Array, prefix: readonly number[]): boolean {
  return bytes.length >= prefix.length && prefix.every((value, index) => bytes[index] === value)
}
