// A malformed poll is recoverable. Never turn a transport error into an
// upstream terminal failure (which authorizes a new generation on retry).
export function videoPhase(status: unknown): 'pending' | 'processing' | 'done' | 'failed' | undefined {
  if (typeof status !== 'string') return
  switch (status.trim().toLowerCase()) {
    case 'done': case 'succeeded': case 'succeed': case 'completed': case 'success':
      return 'done'
    case 'failed': case 'failure': case 'error': case 'expired': case 'cancelled': case 'canceled':
    case 'aborted': case 'rejected': case 'denied': case 'blocked': case 'moderated':
      return 'failed'
    case 'processing': case 'running': case 'generating': case 'in_progress': case 'rendering': case 'settling':
      return 'processing'
    case 'pending': case 'submitted': case 'queued': case 'waiting': case 'created': case 'accepted': case 'submission_unknown':
      return 'pending'
  }
}

export const maxVideoBytes = 128 * 1024 * 1024

export async function mediaHeader(blob: Blob) {
  const head = blob.slice(0, 16)
  if (typeof head.arrayBuffer === 'function') return new Uint8Array(await head.arrayBuffer())
  return new Promise<Uint8Array>((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(new Uint8Array(reader.result as ArrayBuffer))
    reader.onerror = () => reject(reader.error)
    reader.readAsArrayBuffer(head)
  })
}

// Only inspect the header, not a second copy of a large download. Be strict
// even when a relay labels a JSON error "video/mp4".
export async function verifiedVideo(blob: Blob, headers?: Headers): Promise<Blob | null> {
  if (blob.size < 16 || blob.size > maxVideoBytes) return null
  const length = headers?.get('Content-Length')
  if (length != null && !headers?.get('Content-Encoding') && Number(length) !== blob.size) return null
  const head = await mediaHeader(blob)
  const kind = new DataView(head.buffer).getUint32(0)
  const mime = (headers?.get('Content-Type') || blob.type || '').split(';')[0].trim().toLowerCase()
  const generic = !mime || mime === 'application/octet-stream'
  if (kind === 0x1a45dfa3) {
    if (!generic && mime !== 'video/webm') return null
    return blob.type === 'video/webm' ? blob : blob.slice(0, blob.size, 'video/webm')
  }
  if (!generic && !['video/mp4', 'video/quicktime', 'video/x-m4v'].includes(mime)) return null
  if (kind < 16 || kind > Math.min(blob.size, 1024 * 1024) || kind % 4 !== 0) return null
  if (String.fromCharCode(...head.slice(4, 8)) !== 'ftyp') return null
  if (['heic', 'heix', 'hevc', 'mif1', 'msf1', 'avif', 'avis', 'M4A ', 'M4B '].includes(String.fromCharCode(...head.slice(8, 12)))) return null
  return blob.type === 'video/mp4' ? blob : blob.slice(0, blob.size, 'video/mp4')
}
