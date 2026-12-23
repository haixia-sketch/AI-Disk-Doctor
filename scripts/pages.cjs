// Stage a static copy for a GitHub Pages project site. Does not publish anything.
const fs = require('node:fs')
const path = require('node:path')
const repository = process.argv[2] || ''
if (!/^[a-z0-9][a-z0-9-]*\/[a-z0-9][a-z0-9._-]*$/i.test(repository)) {
  throw Error('Usage: node scripts/pages.cjs owner/repository [destination]')
}
const url = 'https://github.com/' + repository
const out = path.resolve(process.argv[3] || 'dist/pages')
const root = path.join(__dirname, '..')
const source = (name) => fs.readFileSync(path.join(root, 'web', name), 'utf8')
const save = (name, data) => fs.writeFileSync(path.join(out, name), data)
fs.mkdirSync(out, { recursive: true })
for (const file of ['mark.svg', 'inspect.js', 'demo.js']) save(file, source(file))
save('.nojekyll', '')
save('workflow.json', fs.readFileSync(path.join(root, 'examples/workflow.json')))
save(
  'index.html',
  source('index.html').replace(
    '<title>AI Disk Doctor</title>',
    `
<title>AI Disk Doctor · ComfyUI PNG &amp; workflow inspector</title>
<meta name="description" content="Inspect model names in a ComfyUI PNG or workflow JSON locally in your browser. Explore a read-only AI disk usage demo.">
<meta name="referrer" content="no-referrer">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'none'; base-uri 'none'; form-action 'none'">`,
  ),
)
const js = source('app.js')
const actions = /<div class="actions">[\s\S]*?<\/div><\/header>/
if (!actions.test(js)) throw Error('Expected dashboard header')
save(
  'app.js',
  js
    .replace(/^const isLocal = .*$/m, 'const isLocal = false')
    .replace(
      actions,
      `<div class="actions">
    <a class="btn" href="${url}" rel="noopener noreferrer" target="_blank">GitHub</a>
    <a class="btn primary" href="${url}/releases/latest" rel="noopener noreferrer" target="_blank">\${icon('download', 17)}\${t('Download','下载桌面版')}</a>
  </div></header>`,
    )
    .replace(
      'Explore sample data or scan your own folders.',
      'Drop a PNG or JSON to inspect model names. Storage figures are examples.',
    )
    .replace(
      '当前显示示例数据，可选择本机文件夹开始扫描。',
      '拖入 PNG 或 JSON 即可查看模型名。磁盘数据为示例。',
    )
    .replace(
      'Scan local models for path matches. Demo models are excluded.',
      'Download the desktop app to match local paths. Demo models are excluded.',
    )
    .replace(
      '扫描本机模型后可匹配路径，示例数据不参与匹配。',
      '桌面版可扫描本机模型并匹配路径，示例数据不参与匹配。',
    )
    .replace(
      '<section class="card" id="list">',
      `\${view==='home'?'<a href="workflow.json" download class="sample">'+t('Download a sample workflow to try','下载示例工作流试用')+'</a>':''}<section class="card" id="list">`,
    ),
)
save(
  'style.css',
  source('style.css') +
    `
.actions a{display:inline-flex;align-items:center;justify-content:center;gap:8px;text-decoration:none;color:var(--ink)}
.actions a.primary{color:white}
.sample{display:block;width:fit-content;color:var(--purple);margin:-10px 0 18px;font-size:13px}
@media(max-width:480px){.actions a{flex:1}}
`,
)
