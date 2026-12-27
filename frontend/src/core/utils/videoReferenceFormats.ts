export type MediaFileKind = 'image' | 'video' | 'audio'

export const videoReferenceFormats: Record<MediaFileKind, readonly string[]> = {
  image: ['image/png', 'image/jpeg', 'image/webp', 'image/gif', 'image/avif'],
  video: ['video/mp4', 'video/webm', 'video/quicktime', 'video/ogg'],
  audio: ['audio/mpeg', 'audio/mp3', 'audio/wav', 'audio/x-wav', 'audio/mp4', 'audio/ogg', 'audio/webm', 'audio/aac', 'audio/flac'],
}

function canonicalFormat(type: string): string {
  if (type === 'audio/mp3') return 'audio/mpeg'
  if (type === 'audio/x-wav') return 'audio/wav'
  return type
}

export function acceptsVideoReferenceFormat(type: string, allowed?: readonly string[]): boolean {
  const normalized = type.toLowerCase().trim()
  return Object.values(videoReferenceFormats).some(types => types.includes(normalized)) &&
    (!allowed || allowed.some(value => canonicalFormat(value) === canonicalFormat(normalized)))
}

// Do not load a remote file in the browser. A signed link may have no
// extension, so only known suffixes can rule out a media kind.
const suffixes: Record<string, string> = {
  png: 'image/png', jpg: 'image/jpeg', jpeg: 'image/jpeg', webp: 'image/webp', gif: 'image/gif', avif: 'image/avif',
  mp4: 'video/mp4', mov: 'video/quicktime', ogv: 'video/ogg', mp3: 'audio/mpeg', wav: 'audio/wav',
  flac: 'audio/flac', m4a: 'audio/mp4', aac: 'audio/aac', oga: 'audio/ogg', pdf: 'application/pdf',
  txt: 'text/plain', html: 'text/html', svg: 'image/svg+xml',
}

export function videoLinkFormatAllowed(url: URL, kind: MediaFileKind, allowed?: readonly string[]): boolean {
  let path: string
  try { path = decodeURIComponent(url.pathname) } catch { return false }
  const extension = /\.([a-z0-9]+)$/i.exec(path)?.[1].toLowerCase()
  if (!extension) return true
  let type = Object.prototype.hasOwnProperty.call(suffixes, extension) ? suffixes[extension] : ''
  if (extension === 'webm' || extension === 'ogg') type = kind === 'audio' ? 'audio/' + extension : 'video/' + extension
  return !type || (type.startsWith(kind + '/') && acceptsVideoReferenceFormat(type, allowed))
}
