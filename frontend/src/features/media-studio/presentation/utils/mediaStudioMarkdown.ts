import DOMPurify from 'dompurify'
import { marked, Renderer } from 'marked'

function escapeHtml(text: string): string {
  return text
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

const chatRenderer = new Renderer()

chatRenderer.code = ({ text, lang }) => {
  const language = (lang || '').trim().replace(/[^a-zA-Z0-9_+-]/g, '')
  const label = language || 'code'
  return `<div class="ms-code-block"><div class="ms-code-header"><span class="ms-code-lang">${escapeHtml(label)}</span><button type="button" class="ms-code-copy" data-copy-code="1">Copy</button></div><pre><code>${escapeHtml(text)}</code></pre></div>`
}

chatRenderer.link = ({ href, title, tokens }) => {
  const safeHref = typeof href === 'string' && /^(https?:|mailto:)/i.test(href.trim()) ? href.trim() : ''
  const label = chatRenderer.parser.parseInline(tokens)
  if (!safeHref) return label
  const titleAttr = title ? ` title="${escapeHtml(title)}"` : ''
  return `<a href="${escapeHtml(safeHref)}"${titleAttr} target="_blank" rel="noopener noreferrer">${label}</a>`
}

export function renderMediaStudioMarkdown(markdown: string): string {
  const source = markdown || ''
  if (!source.trim()) return ''
  const rawHtml = marked.parse(source, {
    async: false,
    gfm: true,
    breaks: true,
    renderer: chatRenderer,
  }) as string

  return DOMPurify.sanitize(rawHtml, {
    USE_PROFILES: { html: true },
    ADD_ATTR: ['target', 'rel', 'data-copy-code'],
    FORBID_TAGS: ['style', 'script', 'iframe', 'object', 'embed', 'form', 'input', 'textarea', 'select'],
  })
}
