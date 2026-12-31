'use strict'

// The static demo only reads slices of the user's File. Mirror internal/refs
// without uploading the file, decoding pixels or resolving paths in metadata.
async function inspect(file, status) {
  // The original single-argument reader lists filename hints across chunks.
  // The dashboard always requests the detailed, prompt-aware inspection.
  const namesOnly = status === undefined
  status ??= {}
  const limit = 8 << 20
  const names = new Map()
  const promptNames = new Map()
  let hasPrompt = false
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
  // A definition is a template. Resolve widgets separately for each instance,
  // without editing the saved nodes or following any path in the document.
  const definitions = new Map()
  const stack = new Set()
  const list = (v) => (Array.isArray(v) ? v : [])
  const identifier = (v) => (typeof v === 'string' || typeof v === 'number' ? String(v) : '')
  const widget = (i) =>
    i?.widget ||
    i?.widgetId != null ||
    ['COMBO', 'INT', 'FLOAT', 'STRING', 'BOOLEAN'].includes(i?.type) ||
    (typeof i?.name === 'string' && /_name\d*(?:_\d+)?$/.test(i.name))
  let work = 1 << 20
  function spend(n = 1) {
    work -= n
    within(work >= 0)
  }
  // Resolve both modern link objects and older tuple links. Some workflows
  // retain only the linkIds at the boundary and the link on the inner input.
  const validSlot = (n) => Number.isInteger(n) && n >= 0 && n <= 16384
  function routes(def) {
    const slots = list(def.inputs)
    const byLink = new Map()
    const targets = new Map()
    const add = (slot, node, index) => {
      if (!node || !validSlot(index)) return
      if (!targets.has(slot)) targets.set(slot, [])
      targets.get(slot).push([node, index])
    }
    slots.forEach((slot, i) => {
      spend(1 + list(slot?.linkIds).length)
      for (const id of list(slot?.linkIds)) if (identifier(id)) byLink.set(identifier(id), i)
    })
    const nodes = new Map()
    for (const n of list(def.nodes)) {
      spend()
      if (identifier(n?.id)) nodes.set(identifier(n.id), n)
    }
    const boundary = identifier(def.inputNode?.id) || '-10'
    const wired = new Set()
    for (const l of list(def.links)) {
      spend()
      const [id, from, out, to, input] = Array.isArray(l)
        ? l
        : [l?.id, l?.origin_id, l?.origin_slot, l?.target_id, l?.target_slot]
      const slot = byLink.get(identifier(id)) ?? (identifier(from) === boundary ? out : undefined)
      const node = nodes.get(identifier(to))
      if (!validSlot(slot) || !node || !validSlot(input)) continue
      add(slot, node, input)
      wired.add(identifier(id))
    }
    for (const n of list(def.nodes)) {
      spend(list(n?.inputs).length)
      list(n?.inputs).forEach((i, index) => {
        if (i?.link == null || wired.has(identifier(i.link))) return
        const slot = byLink.get(identifier(i.link))
        if (slot != null) add(slot, n, index)
      })
    }
    return targets
  }
  // Different from an override whose value is explicitly blank or unresolved.
  const useInnerValue = Symbol('unconnected boundary with no saved value')
  function bind(node, def, incoming) {
    const values = node.widgets_values
    const inputs = list(node.inputs)
    if (!def && !inputs.length && !incoming?.size) return { selected: values == null ? [] : [values] }
    const ports = list(def?.inputs)
    const targets = def ? routes(def) : new Map()
    // Older instances store [node ID, widget name] pairs in display order.
    // A source ID of -1 names an input on the host, not a child node.
    const entries = def ? list(node.properties?.proxyWidgets) : []
    const proxies = new Map()
    entries.forEach((entry, idx) => {
      spend()
      if (!Array.isArray(entry) || !identifier(entry[0]) || typeof entry[1] !== 'string' || !entry[1]) return
      const key = identifier(entry[0])
      if (!proxies.has(key)) proxies.set(key, new Map())
      proxies.get(key).set(entry[1], idx)
    })
    const byName = new Map(inputs.filter((i) => i?.name).map((i) => [i.name, i]))
    const portNames = new Set(ports.map((i) => i?.name).filter(Boolean))
    const outgoing = new Map()
    const selected = []
    const used = new Set()
    let index = 0,
      overridden = false
    let count = Math.max(inputs.length, ports.length)
    for (const slot of incoming?.keys() || []) count = Math.max(count, slot + 1)
    for (const slot of targets.keys()) count = Math.max(count, slot + 1)
    spend(count + inputs.length + (values && typeof values === 'object' ? Object.keys(values).length : 0))
    for (let i = 0; i < count; i++) {
      const port = ports[i]
      const input = byName.get(port?.name) ?? (portNames.has(inputs[i]?.name) ? null : inputs[i])
      const to = targets.get(i) || []
      if (!incoming?.has(i) && !widget(input) && !widget(port) && !to.some(([n, k]) => widget(n.inputs?.[k])))
        continue
      // Plain sockets (MODEL, CLIP, CONDITIONING, ...) do not take positions
      // in widgets_values. Linked widgets still occupy a serialized slot.
      let proxyIndex = proxies.get('-1')?.get(port?.name || input?.name)
      if (proxyIndex == null && proxies.size)
        for (const [target, slot] of to) {
          const socket = target.inputs?.[slot]
          proxyIndex = proxies.get(identifier(target.id))?.get(socket?.widget?.name || socket?.name)
          if (proxyIndex != null) break
        }
      // An unlisted port must not consume another proxy's saved value.
      const position = proxyIndex ?? (proxies.size && index < entries.length ? undefined : index)
      const key = Array.isArray(values)
        ? position?.toString()
        : [input?.widget?.name, input?.name, port?.name].find(
            (k) => typeof k === 'string' && k && values && Object.hasOwn(values, k),
          )
      index++
      if (key != null) used.add(key)
      const source = incoming?.get(i)
      const linked = (incoming?.has(i) || input?.link != null) && source !== useInnerValue
      const v = linked ? source : key != null ? values?.[key] : undefined
      overridden ||= linked || to.length > 0
      if (!to.length) selected.push(v)
      for (const [target, slot] of to) {
        if (!outgoing.has(target)) outgoing.set(target, new Map())
        // Only delegate along a known boundary route. An external link with
        // no resolved value must still suppress the saved loader default.
        outgoing.get(target).set(slot, !linked && v === undefined ? useInnerValue : v)
      }
    }
    if (values && typeof values === 'object') {
      // Preserve switches on object-style widgets such as rgthree LoRAs.
      const rest = Array.isArray(values) ? [] : Object.create(null)
      for (const key of Object.keys(values))
        if (!used.has(key)) {
          if (Array.isArray(rest)) rest.push(values[key])
          else rest[key] = values[key]
        }
      selected.push(rest)
    } else if (!index) selected.push(values)
    return { selected, outgoing, overridden }
  }
  function visit(value, depth = 0, collect = false, disabled = false, folder = '', incoming, isNode = false) {
    within(depth < 128)
    spend()
    if (typeof value === 'string' && collect) {
      spend(value.length >>> 8)
      hint(value, disabled, folder)
    } else if (Array.isArray(value)) {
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
      const groups = list(value.definitions?.subgraphs)
      spend(groups.length)
      const restore = []
      for (const group of groups) {
        const id = identifier(group?.id)
        if (!id) continue
        restore.push([id, definitions.get(id)])
        definitions.set(id, group)
      }
      const def = isNode && ui && definitions.get(ui)
      const binding = ui && bind(value, def, incoming)
      const dir = loaders.get(api || ui) || folder
      const declarations = value.properties?.models
      const scoped = Array.isArray(declarations) && (api || ui)
      const outer = pending
      if (scoped) pending = new Map()
      for (const key of Object.keys(value)) {
        if (key === 'nodes' && Array.isArray(value.nodes)) {
          for (const child of value.nodes) visit(child, depth + 1, false, off, dir, undefined, true)
          continue
        }
        if (['definitions', 'widgets_values', 'properties'].includes(key) || (key === 'inputs' && !api))
          continue
        if (Array.isArray(value.nodes) && ['extra', 'links', 'config', 'groups'].includes(key)) continue
        let include =
          collect && !ignored.has(key) && !['type', 'class_type', 'url', 'directory'].includes(key)
        if (key === 'inputs') include = !!api
        visit(value[key], depth + 1, include, off, dir)
      }
      if (ui && !['Note', 'MarkdownNote', 'CLIPTextEncode'].includes(ui))
        for (const item of binding.selected) visit(item, depth + 1, true, off, dir)
      if (def && !stack.has(def)) {
        stack.add(def)
        for (const child of list(def.nodes))
          visit(child, depth + 1, false, off, dir, binding.outgoing.get(child), true)
        stack.delete(def)
      }
      // Legacy inline groups have no ID and cannot be instantiated by type.
      for (const group of groups) if (!identifier(group?.id)) visit(group, depth + 1, false, off, dir)
      for (const [id, prior] of restore.reverse()) {
        if (prior) definitions.set(id, prior)
        else definitions.delete(id)
      }
      if (scoped) {
        const selected = pending.size > 0
        spend(declarations.length + pending.size)
        for (const m of declarations) {
          if (!m || typeof m.name !== 'string') continue
          spend(m.name.length >>> 8)
          const key = m.name.split(/[\\/]/).pop().toLowerCase()
          if ((selected || binding?.overridden) && !pending.has(key)) continue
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
      nesting = 0,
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
      // Check ignored templates too, before constructing an arbitrarily deep tree.
      if (c === '[' || c === '{') within(++nesting <= 128)
      if (c === ']' || c === '}') nesting--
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

  async function parse(data, compressed = false, latinFallback = false, prompt = false) {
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
    const doc = JSON.parse(normalizeNumbers(text))
    if (prompt) check(doc && typeof doc === 'object' && !Array.isArray(doc))
    pending = new Map()
    definitions.clear()
    stack.clear()
    visit(doc)
    if (prompt) hasPrompt = true
    for (const [key, item] of pending) merge(prompt && !namesOnly ? promptNames : names, key, item)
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
        await parse(data, compressed, kind !== 'iTXt', k === 'prompt'.length)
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
  // Use the execution graph even when it requires zero files. Workflow
  // metadata may annotate a matched name but must not add a requirement.
  if (hasPrompt && !namesOnly) {
    for (const [key, item] of names) {
      const actual = promptNames.get(key)
      if (actual) {
        actual.url ||= item.url
        actual.directory ||= item.directory
      } else if (item.off && !item.declared) promptNames.set(key, item)
    }
  }
  const results = hasPrompt && !namesOnly ? promptNames : names
  for (const item of [...results.values()].sort((a, b) => (a.name < b.name ? -1 : a.name > b.name ? 1 : 0))) {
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

// Inspect one file at a time. Keep references only, never retain input buffers
// or prompt text. The caller can cancel between files by returning false.
inspect.batchLimit = 50
inspect.batch = async function (files, progress = () => true) {
  if (!files.length || files.length > inspect.batchLimit) throw new RangeError('batch size')
  const sources = []
  let remaining = 10000
  let chars = 2 << 20
  for (const file of files) {
    if (progress(sources.length, files.length) === false) return null
    const source = { filename: file.name }
    try {
      await inspect(file, source)
    } catch {
      sources.push({ filename: file.name, error: 'unreadable' })
      continue
    }
    const entries = [...source.required, ...source.disabled, ...source.declared]
    const size = entries.reduce((n, m) => n + m.name.length + (m.url || '').length, 0)
    if (entries.length > remaining || size > chars) {
      sources.push({ filename: file.name, error: 'limit' })
      continue
    }
    remaining -= entries.length
    chars -= size
    sources.push(source)
  }
  const models = new Map()
  for (const [index, source] of sources.entries()) {
    if (source.error) continue
    for (const field of ['required', 'disabled', 'declared']) {
      for (const m of source[field]) {
        const key = m.name.toLowerCase()
        if (!models.has(key)) models.set(key, { inactive: m, field, uses: [], folders: new Set() })
        const row = models.get(key)
        if (field === 'required') {
          if (!row.uses.length) row.name = m.name
          row.uses.push(index)
          if (m.directory) row.folders.add(m.directory)
        } else if (field === 'disabled') {
          row.field = field
          row.inactive = m
        }
      }
    }
  }
  const all = { required: [], disabled: [], declared: [] }
  for (const row of models.values()) {
    if (!row.uses.length) {
      all[row.field].push({ name: row.inactive.name })
      continue
    }
    // Resolve different folder hints conservatively. Links are per-file
    // metadata, so the combined list never endorses a URL from one source.
    const folders = [...row.folders].sort()
    all.required.push({
      name: row.name, uses: row.uses, folders,
      directory: folders.length === 1 ? folders[0] : '',
    })
  }
  all.required.sort((a, b) => b.uses.length - a.uses.length || a.name.localeCompare(b.name))
  return { sources, all }
}

// Portable manifest deliberately excludes source paths, URLs, prompts,
// inventory hits and all raw metadata.
inspect.manifest = function ({ sources }) {
  const names = (rows) => rows.map((m) => m.name)
  return {
    format: 'AI-Disk-Doctor/batch-1',
    sources: sources.map((s) => {
      const file = s.filename.split(/[\\/]/).pop()
      if (s.error) return { file, error: s.error }
      return {
        file, partial: s.partial,
        required: s.required.map((m) => ({ name: m.name, directory: m.directory || '' })),
        disabled: names(s.disabled), declared: names(s.declared),
      }
    }),
  }
}

if (typeof module !== 'undefined') module.exports = inspect
