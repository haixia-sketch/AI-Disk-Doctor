const test = require('node:test')
const assert = require('node:assert/strict')
const { deflateSync } = require('node:zlib')
const inspect = require('../web/inspect.js')

const ui = JSON.stringify({
  nodes: [
    { type: 'LoraLoader', widgets_values: ['细节/光.sft', 0.8] },
    { type: 'CheckpointLoaderSimple', widgets_values: ['PASTEL.safetensors'] },
    { type: 'Note', widgets_values: ['guess.ckpt'] },
  ],
})
const api = JSON.stringify({
  4: { class_type: 'CheckpointLoaderSimple', inputs: { ckpt_name: 'SDXL\\Pastel.safetensors' } },
  5: { inputs: { text: 'not a real file.pt' }, class_type: 'CLIPTextEncode' },
})
const file = (name, data) => Object.assign(new Blob([data]), { name })

function word(n) {
  const bytes = Buffer.alloc(4)
  bytes.writeUInt32BE(n)
  return bytes
}
function chunk(type, ...parts) {
  const bytes = Buffer.concat([Buffer.from(type), ...parts.map((p) => Buffer.from(p))])
  let crc = -1
  for (const b of bytes) {
    crc ^= b
    for (let i = 0; i < 8; i++) crc = (crc >>> 1) ^ (crc & 1 ? 0xedb88320 : 0)
  }
  return Buffer.concat([word(bytes.length - 4), bytes, word(~crc >>> 0)])
}
// 1x1 grayscale PNG with optional metadata behind the image.
const header = Buffer.concat([
  Buffer.from('89504e470d0a1a0a', 'hex'),
  chunk('IHDR', word(1), word(1), [8, 0, 0, 0, 0]),
])
const pixels = chunk('IDAT', deflateSync(Buffer.from([0, 42])))
const png = (...chunks) => Buffer.concat([header, pixels, ...chunks, chunk('IEND')])

test('batch counts each source once, separates bypassed names and retains the PNG execution graph', async () => {
  const a = file('one.png', png(chunk('tEXt', 'workflow\0', ui), chunk('tEXt', 'prompt\0', api)))
  const b = file('two.json', JSON.stringify({ nodes: [
    { type: 'CheckpointLoaderSimple', widgets_values: ['PASTEL.safetensors', 'PASTEL.safetensors'] },
    { type: 'LoraLoader', widgets_values: ['one-off.pt'] },
    { type: 'LoraLoader', mode: 4, widgets_values: ['off.pt'] },
  ] }))
  const c = file('two.json', JSON.stringify({ nodes: [
    { type: 'LoraLoader', mode: 4, widgets_values: ['one-off.pt'] },
  ] }))
  const result = await inspect.batch([a, b, c])
  assert.deepEqual(result.all.required.map((m) => [m.name, m.uses, m.directory]), [
    ['Pastel.safetensors', [0, 1], 'checkpoints'],
    ['one-off.pt', [1], 'loras'],
  ])
  assert.deepEqual(result.all.disabled.map((m) => m.name), ['off.pt'])
  assert.equal(result.sources[2].disabled[0].name, 'one-off.pt')
  assert.equal(result.sources[0].required.length, 1)
})

test('batch does not silently pick a directory or link, or export prompt or path details', async () => {
  const src = (loader) => file('private/sub/image.json', JSON.stringify({ nodes: [
    { type: loader, widgets_values: ['secret_path/model.pt'],
      properties: { models: [{ name: 'model.pt', url: 'https://huggingface.co/private/path' }] } },
    { type: 'CLIPTextEncode', widgets_values: ['private prompt'] },
  ] }))
  const result = await inspect.batch([src('VAELoader'), src('UNETLoader')])
  const [model] = result.all.required
  assert.deepEqual(model.folders, ['diffusion_models', 'vae'])
  assert.equal(model.directory, '')
  assert.equal(model.url, undefined)
  const payload = inspect.manifest(result)
  assert.equal(payload.sources[0].file, 'image.json')
  assert.deepEqual(payload.sources[1].required, [{name: 'model.pt', directory: 'diffusion_models'}])
  assert.doesNotMatch(JSON.stringify(payload), /private|secret_path|huggingface|prompt/i)
})

test('a broken file is reported and later files are still read, with partial metadata flagged', async () => {
  const result = await inspect.batch([file('bad.json', '{'), file('ok.json', ui),
    file('partial.png', png(chunk('tEXt', 'workflow\0', ui), chunk('tEXt', 'prompt\0{')))])
  assert.equal(result.sources[0].error, 'unreadable')
  assert.equal(result.sources[2].partial, true)
  assert.equal(result.all.required.length, 2)
  assert.deepEqual(result.all.required[0].uses, [1, 2])
  assert.equal(inspect.manifest(result).sources[0].error, 'unreadable')
})

test('batch caps count and retained entries and can cancel between sources', async () => {
  await assert.rejects(inspect.batch([]), RangeError)
  await assert.rejects(inspect.batch(Array(51).fill(file('a.json', ui))), RangeError)
  let reads = 0
  assert.equal(await inspect.batch([file('a.json', ui), file('b.json', ui)], () => ++reads === 1), null)
  assert.equal(reads, 2)
  const big = file('big.json', JSON.stringify({nodes: [
    { type: 'Loader', widgets_values: Array.from({length:10001}, (_, i) => 'item' + i + '.pt') },
  ]}))
  const result = await inspect.batch([big, file('a.json', api)])
  assert.equal(result.sources[0].error, 'limit')
  assert.equal(result.all.required.length, 1)
})

test('node metadata, nested subgraphs, switches and duplicate active references', async () => {
  const nodes = [
    {
      type: 'NewLoader',
      widgets_values: ['declared.safetensors'],
      properties: {
        models: [
          {
            name: 'folder/declared.safetensors',
            directory: 'loras',
            url: 'https://huggingface.co/example/repo',
          },
        ],
        description: 'not-a-model.pt',
      },
    },
    {
      type: 'LoraLoader',
      widgets_values: [
        { on: false, lora: 'off.pt' },
        { on: true, lora: 'on.pt' },
      ],
      properties: { models: [{ name: 'off.pt' }] },
    },
    { type: 'Manual', widgets_values: ['bypassed.pt'], mode: 4 },
    { type: 'Muted', mode: 2, properties: { models: [{ name: 'muted.pt' }] } },
    { type: 'Optional', enabled: false, widgets_values: ['shared.pt'] },
    { type: 'Loader', widgets_values: ['SHARED.pt'] },
    { class_type: 'Foo', inputs: { foo: { lora: 'off2.pt', on: false }, bar: 'active.bin' } },
    { class_type: 'Foo', disabled: true, inputs: { model: 'disabled.bin' } },
    { properties: { models: [{ name: 'unrelated.pt' }] } },
  ]
  const data = JSON.stringify({ definitions: { subgraphs: [{ nodes }] } })
  for (const input of [
    file('s.json', data),
    file('s.png', png(chunk('zTXt', 'workflow\0\0', deflateSync(data)))),
  ]) {
    const status = {}
    assert.deepEqual(await inspect(input, status), [
      'SHARED.pt',
      'active.bin',
      'declared.safetensors',
      'on.pt',
    ])
    assert.deepEqual(
      status.disabled.map((x) => x.name),
      ['bypassed.pt', 'disabled.bin', 'off.pt', 'off2.pt'],
    )
    assert.deepEqual(
      status.declared.map((x) => x.name),
      ['muted.pt'],
    )
    assert.equal(status.required[2].directory, 'loras')
    assert.equal(status.required[2].url, 'https://huggingface.co/example/repo')
  }
})
test('workflow links use an exact HTTPS allowlist and directories remain single labels', async () => {
  const urls = [
    'https://huggingface.co/a',
    'https://civitai.com/b',
    'http://civitai.com/a',
    'https://huggingface.co.localhost/test',
    'https://huggingface.co@localhost/file',
    'https://localhost@civitai.com/b',
    'javascript:alert(1)',
    'https://civitai.com:9010/a',
    'https://civitai.com\\@example.org',
    'https://huggingface.co./',
    '//civitai.com/x',
  ]
  const data = {
    nodes: [
      {
        type: 'Loader',
        widgets_values: urls.map((url, i) => String(i).padStart(2, '0') + '.pt'),
        properties: {
          models: urls.map((url, i) => ({
            url,
            name: String(i).padStart(2, '0') + '.pt',
            directory: '../bad',
          })),
        },
      },
    ],
  }
  const status = {}
  await inspect(file('x.json', JSON.stringify(data)), status)
  assert.deepEqual(status.required.map((x) => x.url).filter(Boolean), urls.slice(0, 2))
  assert(status.required.every((x) => x.directory === ''))
})
test('inventory match checks aliases, hints, real folders, missing scope and demo isolation', () => {
  const required = ['base.pt', 'two.pt', 'three.pt', 'four.pt', 'five.pt', 'six.pt'].map((name) => ({
    name,
    directory: 'loras',
  }))
  const disk = [
    { id: 0, path: 'D:\\Backup\\BASE.pt', aliases: ['C:\\ComfyUI\\models\\loras\\sub\\BASE.pt'] },
    { id: 1, path: 'F:\\ComfyUI\\models\\old\\two.pt' },
    { id: 2, path: '/app/hub/blobs/cc', snapshotNames: ['four.pt', 'five.pt'] },
    { id: 3, path: '/app/Other/models/loras/six.pt' },
  ]
  assert.deepEqual(
    inspect.match(required, null).map((r) => r.state),
    required.map(() => 'list'),
  )
  const hits = inspect.match(required, disk)
  assert.deepEqual(
    hits.map((r) => r.state),
    ['ready', 'elsewhere', 'missing', 'elsewhere', 'elsewhere', 'elsewhere'],
  )
  assert.equal(hits[0].hits[0].path, disk[0].aliases[0])
  assert.equal(hits[4].hits[0].path, disk[2].path)
})

test('six in place, one elsewhere and one absent, excluding stale template metadata', async () => {
  const node = (type, name, props = []) => ({ type, widgets_values: [name], properties: { models: props } })
  const nodes = [
    node('UNETLoader', 'flux.safetensors'),
    node('CLIPLoader', 't5.safetensors'),
    node('Power Lora Loader (rgthree)', { on: true, lora: 'mine.safetensors' }, [
      { name: 'template-default.safetensors', url: 'https://huggingface.co/old' },
    ]),
    node('UnetLoaderGGUF', 'unet.gguf'),
    node('ControlNetLoader', 'cn.pt'),
    node('Custom', 'custom.pt'),
    node('VAELoader', 'ae.safetensors'),
    node('LoraLoader', 'gone.safetensors'),
    { type: 'Loader', properties: { models: [{ name: 'declared.pt' }] } },
  ]
  const status = {}
  const names = await inspect(file('test.json', JSON.stringify({ nodes })), status)
  assert.equal(names.length, 8)
  assert.deepEqual(
    status.declared.map((x) => x.name),
    ['declared.pt'],
  )
  assert(!JSON.stringify(status).includes('template-default'))
  const disk = [
    'unet/flux.safetensors',
    'clip/t5.safetensors',
    'loras/mine.safetensors',
    'unet/unet.gguf',
    't2i_adapter/cn.pt',
    'custom/custom.pt',
  ].map((s, id) => ({ id, path: 'D:/ComfyUI/models/' + s }))
  disk.push({ id: 6, path: 'E:/Backup/ae.safetensors' })
  const matches = inspect.match(status.required, disk)
  assert.equal(matches.filter((x) => x.state === 'ready').length, 6)
  assert.equal(matches.filter((x) => x.checkDirectory).length, 1)
  assert.deepEqual(
    matches.filter((x) => x.state === 'elsewhere').map((x) => x.name),
    ['ae.safetensors'],
  )
  assert.deepEqual(
    matches.filter((x) => x.state === 'missing').map((x) => x.name),
    ['gone.safetensors'],
  )
})
test('legacy labels work in reverse, all GGUF loaders provide folder hints', async () => {
  for (const [label, dir] of [
    ['unet', 'diffusion_models'],
    ['clip', 'text_encoders'],
    ['t2i_adapter', 'controlnet'],
  ]) {
    const [result] = inspect.match(
      [{ name: 'x.pt', directory: label }],
      [{ id: 1, path: '/ComfyUI/models/' + dir + '/x.pt' }],
    )
    assert.equal(result.state, 'ready')
  }
  for (const type of [
    'UnetLoaderGGUFAdvanced',
    'CLIPLoaderGGUF',
    'DualCLIPLoaderGGUF',
    'TripleCLIPLoaderGGUF',
    'QuadrupleCLIPLoaderGGUF',
  ]) {
    const status = {}
    await inspect(
      file('w.json', JSON.stringify({ 1: { class_type: type, inputs: { name: 'x.gguf' } } })),
      status,
    )
    assert.equal(status.required[0].directory, type.startsWith('Unet') ? 'diffusion_models' : 'text_encoders')
  }
})

test('standalone workflow, API graph, and unrelated data', async () => {
  assert.deepEqual(await inspect(file('w.JSON', '\ufeff' + ui)), ['PASTEL.safetensors', '光.sft'])
  assert.deepEqual(await inspect(new Blob([api])), ['Pastel.safetensors'])
  assert.deepEqual(await inspect(new Blob(['{"name":"a.gguf"}'])), [])
  assert.deepEqual(await inspect(new Blob([png(chunk('tEXt', 'Comment\0', api))])), [])
})

test('all text chunk encodings, case folding and no pixel reads', async () => {
  const start = header.length + 8,
    end = header.length + pixels.length - 4
  for (const part of [
    chunk('tEXt', 'prompt\0', api),
    chunk('zTXt', 'prompt\0\0', deflateSync(api)),
    chunk('iTXt', 'prompt\0\0\0en\0Prompt\0', api),
    chunk('iTXt', 'prompt\0\x01\0\0\0', deflateSync(api)),
  ]) {
    const input = new Blob([png(part, chunk('iTXt', 'workflow\0\0\0zh\0工作流\0', ui))])
    const names = await inspect({
      name: 'test.PNG',
      size: input.size,
      slice(a, b) {
        assert.ok(b <= start || a >= end, 'read from pixels')
        return input.slice(a, b)
      },
    })
    assert.deepEqual(names, ['Pastel.safetensors', '光.sft'])
  }
})

test('Latin-1 fallback for tEXt and zTXt only', async () => {
  const data = Buffer.from(api.replace('Pastel', 'modèle'), 'latin1')
  for (const part of [chunk('tEXt', 'prompt\0', data), chunk('zTXt', 'prompt\0\0', deflateSync(data))]) {
    assert.deepEqual(await inspect(file('sample.png', png(part))), ['modèle.safetensors'])
  }
  await assert.rejects(inspect(file('sample.png', png(chunk('iTXt', 'prompt\0\0\0\0\0', data)))))
  await assert.rejects(inspect(file('sample.json', data)))
})

test('unsupported files and corrupt metadata are rejected', async () => {
  const corrupt = chunk('tEXt', 'workflow\0', ui)
  corrupt[corrupt.length - 1] ^= 1
  for (const input of [
    file('note.txt', ui),
    file('fake.png', ui),
    file('invalid.json', api + '[]'),
    file('bad.png', png().subarray(0, 31)),
    file('bad.png', png(corrupt)),
    file('bad.png', png(chunk('iTXt', 'prompt\0\x01\0en'))),
    file('bad.png', png(chunk('zTXt', 'prompt\0\0oops'))),
  ])
    await assert.rejects(inspect(input))
})

test('raw, inflated and cumulative limits', async () => {
  const spaces = ' '.repeat(8 << 20)
  const part = chunk('zTXt', 'prompt\0\0', deflateSync(spaces.slice(0, spaces.length / 2) + api))
  await assert.rejects(inspect(file('big.json', spaces + api)), /limits/)
  await assert.rejects(inspect(file('big.png', png(part, part))), /limits/)
  await assert.rejects(inspect(file('nested.json', '['.repeat(129) + ']'.repeat(129))), /limits/)
})

test('non-finite literals in arrays and objects leave quoted text and escaped quotes intact', async () => {
  const graph = String.raw`{"1":{"class_type":"CheckpointLoaderSimple","inputs":{"ckpt_name":"base.safetensors","lora":"NaN-Infinity.sft","nonfinite":Infinity,"mix":[-Infinity,NaN],"escaped":"\"NaN\".pt"},"is_changed":[NaN],"NaN":"NaN"}}`
  for (const f of [
    file('graph.json', graph),
    file('test.png', png(chunk('zTXt', 'prompt\0\0', deflateSync(graph)), chunk('tEXt', 'workflow\0{}'))),
  ]) {
    const status = {}
    assert.deepEqual(await inspect(f, status), ['"NaN".pt', 'NaN-Infinity.sft', 'base.safetensors'])
    assert.equal(status.partial, false)
  }
  for (const token of ['NaNx', '+Infinity', 'fooNaN', '0NaN', 'NaN1'])
    await assert.rejects(inspect(file('x.json', '[' + token + ']')))
})

test('one damaged chunk does not poison another, leak partial results, or hide partial status', async () => {
  const good = chunk('tEXt', 'workflow\0', api)
  const crc = chunk('tEXt', 'prompt\0', ui)
  crc[crc.length - 1] ^= 1
  for (const bad of [
    crc,
    chunk('tEXt', 'prompt\0', ui + ' extra'),
    chunk('zTXt', 'prompt\0\0oops'),
    chunk('iTXt', 'prompt\0\x01'),
    chunk('tEXt', 'prompt\0', [255]),
  ]) {
    for (const input of [
      png(bad, good),
      png(good, bad),
      png(chunk('tEXt', 'prompt\0', api), chunk('tEXt', 'workflow\0{')),
    ]) {
      const status = {}
      assert.deepEqual(await inspect(file('image.png', input), status), ['Pastel.safetensors'])
      assert.equal(status.partial, true)
    }
  }
  await assert.rejects(inspect(file('none.png', png(crc, crc))))
})

// Synthetic regression for #1. The instance exposes fewer sockets than the
// definition has widgets. Each model has to reach the corresponding loader.
const promoted = require('../internal/refs/testdata/promoted.json')
const workflow = (data) => file('example.json', JSON.stringify(data))
test('expansion limits apply even to a small graph with exponential fan-out', async () => {
  const subgraphs = [{ id: 'g0', nodes: [{ type: 'Loader', widgets_values: ['model.pt'] }] }]
  for (let i = 1; i <= 18; i++)
    subgraphs.push({ id: 'g' + i, nodes: [{ type: 'g' + (i - 1) }, { type: 'g' + (i - 1) }] })
  const status = {}
  await assert.rejects(
    inspect(workflow({ nodes: [{ type: 'g18' }], definitions: { subgraphs } }), status),
    /limits/,
  )
  assert.deepEqual(status.required, [])
})

test('legacy proxy tuples use the named inner widget only when the host has no override', async () => {
  const status = {}
  const data = require('../internal/refs/testdata/proxies.json')
  const inputs = data.nodes
  const cases = [
    [
      ['original-encoder.pt', 'text_encoders'],
      ['original-vae.pt', 'vae'],
    ],
    [
      ['new-encoder.pt', 'text_encoders'],
      ['new-vae.pt', 'vae'],
    ],
    [],
  ]
  for (const [index, node] of inputs.entries()) {
    await inspect(workflow({ ...data, nodes: [node] }), status)
    assert.deepEqual(
      status.required.map((m) => [m.name, m.directory]),
      cases[index],
    )
  }
})

test('unwired defaults and host proxies respect explicit choices and external links', async (t) => {
  const { definitions } = require('../internal/refs/testdata/proxies.json')
  for (const { label, host, want } of require('../internal/refs/testdata/boundary-cases.json')) {
    await t.test(label, async () => {
      const status = {}
      const doc = workflow({ nodes: [{ type: 'legacy', ...host }], definitions })
      assert.deepEqual(await inspect(doc, status), Object.keys(want).sort())
      assert.deepEqual(Object.fromEntries(status.required.map((m) => [m.name, m.directory])), want)
      assert.deepEqual(status.disabled, [])
      assert.deepEqual(status.declared, [])
      assert.equal(status.partial, false)
    })
  }
})

test('promoted values follow nested tuple links, compact input lists and string IDs', async () => {
  const status = {}
  const data = require('../internal/refs/testdata/nested.json')
  assert.deepEqual(await inspect(workflow(data), status), ['first.pt', 'second.pt'])
  assert.deepEqual(
    status.required.map((m) => m.directory),
    ['vae', 'vae'],
  )
  assert.deepEqual(
    status.disabled.map((m) => m.name),
    ['off.pt'],
  )
  assert.deepEqual(status.declared, [])
})

test('only instantiated subgraphs contribute, linked defaults and their links disappear', async () => {
  for (const input of [
    workflow(promoted),
    file('sample.png', png(chunk('tEXt', 'workflow\0', JSON.stringify(promoted)))),
  ]) {
    const status = {}
    assert.deepEqual(await inspect(input, status), [
      'ae.safetensors',
      'current.safetensors',
      'encoder.safetensors',
    ])
    assert.deepEqual(
      status.required.map((m) => [m.directory, m.url]),
      [
        ['vae', 'https://huggingface.co/demo/ae'],
        ['diffusion_models', ''],
        ['text_encoders', ''],
      ],
    )
    assert.deepEqual(
      status.disabled.map((m) => m.name),
      ['bypassed.safetensors'],
    )
    assert.deepEqual(status.declared, [])
    assert.doesNotMatch(JSON.stringify(status), /stale-|unreachable/)
  }
})

test('overrides affect individual widgets, including link zero and named widgets', async () => {
  const inputs = [
    { name: 'clip_name1', widget: { name: 'clip_name1' }, link: 0 },
    { name: 'clip_name2', widget: { name: 'clip_name2' }, link: null },
  ]
  for (const values of [['stale.pt', 'second.pt'], { clip_name1: 'stale.pt', clip_name2: 'second.pt' }]) {
    const status = {}
    assert.deepEqual(
      await inspect(
        workflow({
          nodes: [
            { type: 'DualCLIPLoader', inputs, widgets_values: values },
            {
              type: 'LoraLoader',
              inputs: [{ name: 'model', type: 'MODEL', link: 1 }],
              widgets_values: ['adapter.sft'],
            },
            {
              type: 'VAELoader',
              inputs: [{ name: 'vae_name', link: 0, widget: { name: 'vae_name' } }],
              widgets_values: ['old.pt'],
              properties: { models: [{ name: 'old.pt' }] },
            },
          ],
        }),
        status,
      ),
      ['adapter.sft', 'second.pt'],
    )
    assert.deepEqual(status.declared, [])
  }
})

test('nested, shared, inactive and cyclic subgraphs resolve in instance scope', async () => {
  const graph = structuredClone(promoted)
  const [active] = graph.nodes
  const other = structuredClone(active)
  other.id = 2
  other.widgets_values[1] = 'other.safetensors'
  other.mode = 2
  graph.nodes = [{ type: 'outer' }]
  graph.definitions.subgraphs.push({ id: 'outer', nodes: [other, active, { type: 'outer' }] })
  const status = {}
  assert.deepEqual(await inspect(workflow(graph), status), [
    'ae.safetensors',
    'current.safetensors',
    'encoder.safetensors',
  ])
  assert.deepEqual(
    status.disabled.map((m) => m.name),
    ['bypassed.safetensors', 'other.safetensors'],
  )
  graph.nodes = []
  assert.deepEqual(await inspect(workflow(graph), status), [])
  assert.deepEqual(status.disabled, [])
})

test('PNG requirements come from the prompt in either order, with matching metadata only', async () => {
  const doc = {
    nodes: [
      {
        type: 'VAELoader',
        widgets_values: ['real.pt'],
        properties: {
          models: [{ name: 'real.pt', directory: 'vae', url: 'https://huggingface.co/sample/vae' }],
        },
      },
      { type: 'CLIPLoader', widgets_values: ['obsolete.pt'] },
      { type: 'LoraLoader', mode: 4, widgets_values: ['muted.pt'] },
      { type: 'Loader', properties: { models: [{ name: 'unconfirmed.pt' }] } },
    ],
  }
  const w = chunk('tEXt', 'workflow\0', JSON.stringify(doc))
  const p = chunk(
    'zTXt',
    'prompt\0\0',
    deflateSync(JSON.stringify({ 1: { class_type: 'CustomLoader', inputs: { name: 'REAL.pt' } } })),
  )
  for (const data of [png(p, w), png(w, p)]) {
    const status = {}
    assert.deepEqual(await inspect(file('test.png', data), status), ['REAL.pt'])
    assert.deepEqual(
      status.required.map((m) => [m.directory, m.url]),
      [['vae', 'https://huggingface.co/sample/vae']],
    )
    assert.deepEqual(
      status.disabled.map((m) => m.name),
      ['muted.pt'],
    )
    assert.deepEqual(status.declared, [])
    assert.equal(status.partial, false)
  }
  const status = {}
  assert.deepEqual(await inspect(file('empty.png', png(w, chunk('tEXt', 'prompt\0{}'))), status), [])
  assert.deepEqual(await inspect(file('recovery.png', png(w, chunk('tEXt', 'prompt\0{'))), status), [
    'obsolete.pt',
    'real.pt',
  ])
  assert.equal(status.partial, true)
})
