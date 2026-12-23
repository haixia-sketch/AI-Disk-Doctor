function sampleWorkflow() {
  return JSON.stringify({
    nodes: [
      { type: 'UNETLoader', widgets_values: ['flux1-dev.safetensors'] },
      { type: 'DualCLIPLoader', widgets_values: ['t5xxl_fp16.safetensors', 'clip_l.safetensors'] },
      { type: 'LoraLoader', widgets_values: ['studio-light.safetensors'], mode: 4 },
      { type: 'UNETLoader', widgets_values: ['dev-fp16.safetensors'] },
      {
        type: 'LoraLoader',
        widgets_values: ['ink-lines.safetensors'],
        properties: { models: [{ name: 'ink-lines.safetensors', directory: 'loras' }] },
      },
    ],
  })
}

// An entirely synthetic example. This data is never mixed with a local scan.
function sampleReport() {
  const roots = ['D:\\ComfyUI', 'E:\\Models', 'C:\\AI']
  const appRoots = {
    comfyui: 'D:\\ComfyUI\\models\\',
    lmstudio: 'C:\\AI\\.lmstudio\\models\\',
    huggingface: 'C:\\AI\\huggingface\\hub\\',
    ollama: 'C:\\AI\\.ollama\\models\\blobs\\',
    other: 'E:\\Models\\',
  }
  const models = []
  function add(app, path, gb, refs = 0, group = 0) {
    const digest = group ? ('a1b2c3d' + group).repeat(8) : ''
    const examples = Array.from(
      { length: Math.min(refs, 5) },
      (_, i) =>
        'D:\\ComfyUI\\' +
        (i % 2 ? 'workflows\\portrait_' + i + '.json' : 'output\\studio_00' + (5 + i) + '.png'),
    )
    models.push({
      app,
      path: appRoots[app] + path,
      size: Math.round(gb * 1e9),
      digest,
      refs,
      examples,
      links: 1,
      aliases: [],
    })
  }
  add('comfyui', 'diffusion_models\\flux1-dev.safetensors', 23.8, 12, 1)
  add('huggingface', 'models--studio--flux\\snapshots\\v1\\flux1-dev.safetensors', 23.8, 12, 1)
  add('other', 'FLUX\\dev-fp16.safetensors', 23.8, 0, 1)
  add('lmstudio', 'Qwen\\Qwen3-32B-Q4_K_M.gguf', 19.8, 0, 2)
  add('other', 'LLM\\qwen3-32b-q4.gguf', 19.8, 0, 2)
  add('comfyui', 'text_encoders\\t5xxl_fp16.safetensors', 9.8, 4, 3)
  add('other', 'encoders\\t5xxl_fp16.safetensors', 9.8, 4, 3)
  add('comfyui', 'checkpoints\\sd_xl_base_1.0.safetensors', 6.9, 3, 4)
  add('other', 'SDXL\\sd_xl_base_1.0.safetensors', 6.9, 3, 4)
  add('comfyui', 'checkpoints\\v1-5-pruned.ckpt', 4.2, 1, 5)
  add('other', 'archive\\v1-5-pruned.ckpt', 4.2, 1, 5)
  add('comfyui', 'unet\\wan2.1_i2v_14B.safetensors', 32.8, 1)
  add('comfyui', 'upscale_models\\studio-4x.pth', 0.1, 2)
  add('comfyui', 'checkpoints\\illustration.safetensors', 6.5, 4)
  add('comfyui', 'unet\\studio-film-fp16.safetensors', 27.5, 6)
  add('comfyui', 'loras\\paper-cut.safetensors', 0.4, 2)
  add('comfyui', 'vae\\ae.safetensors', 0.3, 7)
  add('comfyui', 'text_encoders\\clip_l.safetensors', 0.2, 9)
  add('huggingface', 'models--studio--demo\\blobs\\' + '3a452bad'.repeat(8), 28.3)
  models.at(-1).labels = ['studio/demo']
  models.at(-1).snapshotNames = ['demo-00001-of-00002.safetensors']
  add('huggingface', 'models--studio--demo\\blobs\\' + 'ad32bc11'.repeat(8), 18.4)
  models.at(-1).labels = ['studio/demo']
  models.at(-1).snapshotNames = ['demo-00002-of-00002.safetensors']
  add('lmstudio', 'Llama\\Llama-3.1-8B-Instruct-Q8.gguf', 8.5)
  add('lmstudio', 'DeepSeek\\DeepSeek-R1-Q4_K_M.gguf', 12.9)
  add('ollama', 'sha256-' + '5d3d9733'.repeat(8), 44.6)
  models.at(-1).labels = ['studio:70b']
  add('ollama', 'sha256-' + 'ef1009ac'.repeat(8), 7.6)
  models.at(-1).labels = ['qwen3:8b', 'qwen3:latest']
  models[0].links = 2
  models[0].aliases = ['D:\\ComfyUI\\links\\flux1-dev.safetensors']
  return {
    roots,
    finished: null,
    report: {
      models,
      files: 1632,
      sources: 18,
      skipped: 0,
      warnings: [],
      missing: [
        { name: 'portrait-light-v2.safetensors', count: 3, examples: models[0].examples.slice(0, 3) },
        { name: 'film-grain.safetensors', count: 1, examples: models[0].examples.slice(0, 1) },
      ],
    },
  }
}
