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
