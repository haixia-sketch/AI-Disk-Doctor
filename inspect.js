'use strict'

// The static demo only reads slices of the user's File. Mirror internal/refs
// without uploading the file, decoding pixels or resolving paths in metadata.
async function inspect(file, status = {}) {
  const limit = 8 << 20
  const names = new Map()
  let pending = new Map()
  status.partial = false
  status.required = []
  status.disabled = []
  status.declared = []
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
  // Directory hints are labels only. Never pass one to a filesystem API.
  const loaders = new Map(
    Object.entries({
      CheckpointLoaderSimple: 'checkpoints',
      CheckpointLoader: 'checkpoints',
      LoraLoader: 'loras',
      LoraLoaderModelOnly: 'loras',
      'Power Lora Loader (rgthree)': 'loras',
      UnetLoaderGGUF: 'diffusion_models',
      UnetLoaderGGUFAdvanced: 'diffusion_models',
      CLIPLoaderGGUF: 'text_encoders',
      DualCLIPLoaderGGUF: 'text_encoders',
      TripleCLIPLoaderGGUF: 'text_encoders',
      QuadrupleCLIPLoaderGGUF: 'text_encoders',
      VAELoader: 'vae',
      ControlNetLoader: 'controlnet',
      UNETLoader: 'diffusion_models',
      CLIPLoader: 'text_encoders',
      DualCLIPLoader: 'text_encoders',
      TripleCLIPLoader: 'text_encoders',
      CLIPVisionLoader: 'clip_vision',
      UpscaleModelLoader: 'upscale_models',
    }),
  )
  function safeLink(raw) {
    if (
      typeof raw !== 'string' ||
      raw.length > 2048 ||
      !/^[\x21-\x7e]+$/.test(raw) ||
      !/^https:\/\/(huggingface\.co|civitai\.com)\//i.test(raw) ||
      raw.includes('\\')
    )
      return ''
    try {
      const u = new URL(raw)
      if (
        u.protocol !== 'https:' ||
        u.username ||
        u.password ||
        u.port ||
        !['huggingface.co', 'civitai.com'].includes(u.hostname)
      )
        return ''
      return u.href
    } catch {
      return ''
    }
  }
  function hint(raw, off, dir = '', url = '', declared = false) {
    if (
      typeof raw !== 'string' ||
      !model.test(raw) ||
      raw.includes('://') ||
      /[\x00-\x1f\x7f\u202a-\u202e\u2066-\u2069]/.test(raw)
    )
      return
    const name = raw.slice(Math.max(raw.lastIndexOf('/'), raw.lastIndexOf('\\')) + 1)
    if (name.lastIndexOf('.') < 1 || name.length > 1024) return
    within(++candidates <= 16384)
    const key = name.toLowerCase()
    const directory = typeof dir === 'string' && /^[a-zA-Z0-9_-]{1,64}$/.test(dir) ? dir : ''
    const prior = pending.get(key)
    if (prior && !prior.off && off) return
    if (prior && prior.off === off) {
      prior.url ||= safeLink(url)
      if ((declared || !prior.directory) && directory) prior.directory = directory
      return
    }
    pending.set(key, { name, off, directory, url: safeLink(url) })
  }
  function visit(value, depth = 0, collect = false, disabled = false, folder = '') {
    within(depth < 128)
    if (typeof value === 'string' && collect) hint(value, disabled, folder)
    else if (Array.isArray(value)) {
      for (const item of value) visit(item, depth + 1, collect, disabled, folder)
    } else if (value && typeof value === 'object') {
      const off =
        disabled ||
        value.mode === 2 ||
        value.mode === 4 ||
        value.on === false ||
        value.enabled === false ||
        value.disabled === true
      const api = typeof value.class_type === 'string' && value.class_type
      const ui = typeof value.type === 'string' && value.type
      const dir = loaders.get(api || ui) || folder
      const declarations = value.properties?.models
      const scoped = Array.isArray(declarations) && (api || ui)
      const outer = pending
      if (scoped) pending = new Map()
      for (const key of Object.keys(value)) {
        let include =
          collect &&
          !ignored.has(key) &&
          !['type', 'class_type', 'url', 'directory', 'properties'].includes(key)
        if (key === 'inputs') include = !!api
        if (key === 'widgets_values') include = ui && !['Note', 'MarkdownNote', 'CLIPTextEncode'].includes(ui)
        visit(value[key], depth + 1, include, off, dir)
      }
      if (scoped) {
        const selected = pending.size > 0
        for (const m of declarations) {
          if (!m || typeof m.name !== 'string') continue
          const key = m.name.split(/[\\/]/).pop().toLowerCase()
          if (selected && !pending.has(key)) continue
          hint(
            m.name,
            off || !!pending.get(key)?.off || m.on === false || m.enabled === false || m.disabled === true,
            m.directory || dir,
            m.url,
            true,
          )
          if (!selected && pending.has(key)) pending.get(key).declared = true
        }
        const children = pending
        pending = outer
        for (const [key, child] of children) merge(pending, key, child)
      }
    }
  }
  function merge(map, key, item) {
    const prev = map.get(key)
    if (prev && item.declared && !prev.declared) return
    if (prev?.declared && !item.declared) {
      map.set(key, item)
      return
    }
    if (!prev || (prev.off && !item.off)) map.set(key, item)
    else if (prev.off === item.off) {
      prev.url ||= item.url
      if (item.directory) prev.directory = item.directory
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
    for (const [key, item] of pending) merge(names, key, item)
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
  for (const item of [...names.values()].sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0))) {
    if (item.declared) status.declared.push(item)
    else if (item.off) status.disabled.push(item)
    else status.required.push(item)
  }
  return status.required.map((m) => m.name)
}

// A same-name file on another drive is a lead only. Never open, copy or
// download anything. Snapshot names map back to the actual observed blob.
inspect.match = function (required, inventory) {
  // Names from ComfyUI folder_paths.py, also accepting the legacy labels.
  const aliases = new Map([
    ['unet', 'diffusion_models'],
    ['clip', 'text_encoders'],
    ['t2i_adapter', 'controlnet'],
  ])
  const canonical = (name) => aliases.get(name) || name
  const byName = new Map(
    required.map((m) => [
      m.name.toLowerCase(),
      { ...m, state: inventory ? 'missing' : 'list', hits: [], count: 0 },
    ]),
  )
  for (const model of inventory || []) {
    const seen = new Set()
    const add = (name, path, snapshot = false) => {
      const key = name.split(/[\\/]/).pop().toLowerCase()
      const result = byName.get(key)
      const ref = key + '\0' + path
      if (!result || seen.has(ref)) return
      seen.add(ref)
      const parts = path.replace(/\\/g, '/').toLowerCase().split('/')
      const dir = (result.directory || '').toLowerCase()
      const ready =
        !snapshot &&
        parts.some(
          (s, i) =>
            /^comfyui(?:$|[-_])/.test(s) &&
            parts[i + 1] === 'models' &&
            !!parts[i + 2] &&
            (!dir || canonical(parts[i + 2]) === canonical(dir)) &&
            i + 3 < parts.length,
        )
      if (ready && !dir) result.checkDirectory = true
      if (ready || result.state !== 'ready') result.state = ready ? 'ready' : 'elsewhere'
      result.count++
      if (ready) result.hits.unshift({ id: model.id, path, ready })
      else if (result.hits.length < 12) result.hits.push({ id: model.id, path, ready })
      if (result.hits.length > 12) result.hits.pop()
    }
    for (const p of [model.path, ...(model.aliases || [])]) add(p, p)
    for (const snapshot of model.snapshotNames || []) add(snapshot, model.path, true)
  }
  return [...byName.values()]
}

if (typeof module !== 'undefined') module.exports = inspect
