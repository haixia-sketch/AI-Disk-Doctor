'use strict'

// The static demo only reads slices of the user's File. Mirror internal/refs
// without uploading the file, decoding pixels or resolving paths in metadata.
async function inspect(file, status = {}) {
  const limit = 8 << 20
  const names = new Map()
  let pending = new Map()
  status.partial = false
  class LimitError extends Error {}
  const model = /\.(safetensors|gguf|ggml|ckpt|pt|pth|bin|onnx|tflite|pb|sft|pkl|pt2|mlmodel)$/i
  const ignored = new Set(['text', 'positive', 'negative', 'caption', 'description'])
  let remaining = limit,
    candidates = 0

  function check(valid) {
    if (!valid) throw new Error('Invalid or unsupported workflow')
  }
  function within(valid) {
    if (!valid) throw new LimitError('Workflow exceeds inspection limits')
  }
  function visit(value, depth = 0, collect = false) {
    within(depth < 128)
    if (
      typeof value === 'string' &&
      collect &&
      model.test(value) &&
      !value.includes('://') &&
      !/[\0\r\n]/.test(value)
    ) {
      const name = value.slice(Math.max(value.lastIndexOf('/'), value.lastIndexOf('\\')) + 1)
      if (name.lastIndexOf('.') < 1 || name.length > 1024) return
      within(++candidates <= 16384)
      if (!pending.has(name.toLowerCase())) pending.set(name.toLowerCase(), name)
    } else if (Array.isArray(value)) {
      for (const item of value) visit(item, depth + 1, collect)
    } else if (value && typeof value === 'object') {
      for (const key of Object.keys(value)) {
        let include = collect && !ignored.has(key)
        if (key === 'inputs') include = typeof value.class_type === 'string' && !!value.class_type
        if (key === 'widgets_values')
          include =
            typeof value.type === 'string' &&
            !['', 'Note', 'MarkdownNote', 'CLIPTextEncode'].includes(value.type)
        visit(value[key], depth + 1, include)
      }
    }
  }

  function normalizeNumbers(text) {
    let quoted = false,
      last = 0,
      result = ''
    for (let i = 0; i < text.length; i++) {
      const c = text[i]
      if (quoted) {
        if (c === '\\') i++
        else if (c === '"') quoted = false
        continue
      }
      if (c === '"') {
        quoted = true
        continue
      }
      const token = c === 'N' ? 'NaN' : c === 'I' ? 'Infinity' : c === '-' ? '-Infinity' : ''
      if (!token || !text.startsWith(token, i)) continue
      const end = i + token.length
      if (i > 0 && !'[:, \r\n\t'.includes(text[i - 1])) continue
      if (end < text.length && !',]} \r\n\t'.includes(text[end])) continue
      result += text.slice(last, i) + 'null'
      last = end
      i = end - 1
    }
    return last ? result + text.slice(last) : text
  }

  async function parse(data, compressed = false, latinFallback = false) {
    if (compressed) {
      const blocks = []
      const before = remaining
      // Small input blocks also bound how much one inflate step can produce.
      let at = 0
      const source = new ReadableStream({
        pull(controller) {
          if (at >= data.length) return controller.close()
          controller.enqueue(data.subarray(at, at + 4096))
          at += 4096
        },
      })
      const reader = source.pipeThrough(new DecompressionStream('deflate')).getReader()
      try {
        while (true) {
          const { value, done } = await reader.read()
          if (done) break
          remaining -= value.length
          within(remaining >= 0)
          blocks.push(value)
        }
        data = new Uint8Array(before - remaining)
        let cursor = 0
        for (const block of blocks) {
          data.set(block, cursor)
          cursor += block.length
        }
      } finally {
        await reader.cancel()
      }
    } else {
      remaining -= data.length
      within(remaining >= 0)
    }
    let text = ''
    try {
      text = new TextDecoder('utf-8', { fatal: true }).decode(data)
    } catch (error) {
      if (!latinFallback) throw error
      // TextDecoder('latin1') aliases Windows-1252 in browsers.
      for (let i = 0; i < data.length; i += 4096) text += String.fromCharCode(...data.subarray(i, i + 4096))
    }
    pending = new Map()
    visit(JSON.parse(normalizeNumbers(text)))
    for (const [key, name] of pending) if (!names.has(key)) names.set(key, name)
  }

  // Only verify the CRC for chunks we consume. Never read IDAT payloads.
  const crcTable = Uint32Array.from({ length: 256 }, (_, n) => {
    for (let i = 0; i < 8; i++) n = (n >>> 1) ^ (n & 1 ? 0xedb88320 : 0)
    return n
  })
  function crc32(data) {
    let crc = -1
    for (const byte of data) crc = (crc >>> 8) ^ crcTable[(crc ^ byte) & 255]
    return ~crc >>> 0
  }
  async function read(start, n) {
    check(start + n <= file.size)
    const data = new Uint8Array(await file.slice(start, start + n).arrayBuffer())
    check(data.length === n)
    return data
  }
  async function png() {
    let valid = false,
      failure = null
    let offset = 8,
      budget = limit
    for (let i = 0; i < 65536; i++) {
      const header = await read(offset, 8)
      const n = new DataView(header.buffer).getUint32(0)
      const kind = String.fromCharCode(...header.subarray(4))
      const start = offset + 8
      offset = start + n + 4
      check(n <= 0x7fffffff && offset <= file.size)
      if (!i) check(kind === 'IHDR' && n === 13)
      if (kind === 'IEND') {
        check(n === 0)
        if (failure && !valid) throw failure
        status.partial = Boolean(failure)
        return
      }
      if (!['tEXt', 'zTXt', 'iTXt'].includes(kind)) continue
      const prefix = await read(start, Math.min(n, 9))
      const k = prefix.indexOf(0)
      if (k < 0 || !['prompt', 'workflow'].includes(String.fromCharCode(...prefix.subarray(0, k)))) continue
      budget -= n
      within(budget >= 0)
      const chunk = await read(start - 4, n + 8)
      try {
        check(crc32(chunk.subarray(0, n + 4)) === new DataView(chunk.buffer).getUint32(n + 4))
        let data = chunk.subarray(4 + k + 1, n + 4),
          compressed = false
        if (kind === 'zTXt') {
          check(data[0] === 0)
          compressed = true
          data = data.subarray(1)
        } else if (kind === 'iTXt') {
          check(data[0] <= 1 && data[1] === 0)
          compressed = data[0] === 1
          data = data.subarray(2)
          for (let field = 0; field < 2; field++) {
            // language and translated keyword
            const end = data.indexOf(0)
            check(end >= 0)
            data = data.subarray(end + 1)
          }
        }
        await parse(data, compressed, kind !== 'iTXt')
        valid = true
      } catch (error) {
        if (error instanceof LimitError) throw error
        failure = error
      }
    }
    throw new Error('Too many PNG chunks')
  }

  const name = file.name || ''
  check(!name || /\.(png|json)$/i.test(name))
  const signature = await read(0, Math.min(8, file.size))
  const isPNG = String.fromCharCode(...signature) === '\x89PNG\r\n\x1a\n'
  if (name) check(isPNG === /\.png$/i.test(name))
  if (isPNG) await png()
  else {
    within(file.size <= limit)
    await parse(await read(0, file.size))
  }
  return [...names.values()].sort()
}

if (typeof module !== 'undefined') module.exports = inspect
