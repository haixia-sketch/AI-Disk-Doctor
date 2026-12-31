'use strict'
const $ = (selector) => document.querySelector(selector)
const layout = $('#layout'),
  modal = $('#modal')
let zh = navigator.language.toLowerCase().startsWith('zh')
const t = (en, cn) => (zh ? cn : en)
const esc = (v) =>
  String(v).replace(
    /[&<>"']/g,
    (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c],
  )
const base = (path) => path.split(/[\\/]/).pop()
const folder = (path) => path.slice(0, -base(path).length)
const num = (n) => n.toLocaleString('en-US')
function units(bytes) {
  const i = Math.min(4, Math.max(0, Math.floor(Math.log10(bytes || 1) / 3)))
  const n = bytes / 1000 ** i
  return Number(n.toFixed(i ? (n < 10 ? 2 : 1) : 0)) + ' ' + ['B', 'KB', 'MB', 'GB', 'TB'][i]
}
const glyphs = {
  home: 'M3 3h7v9H3zM14 3h7v5h-7zM3 16h7v5H3zM14 12h7v9h-7z',
  model: 'm12 2 9 5v10l-9 5-9-5V7zM3 7l9 5 9-5M12 12v10M8 4.8l9 5',
  copies: 'M9 9h12v12H9zM5 15H3V3h12v2',
  refs: 'M8 6h6a5 5 0 0 1 0 10h-3m5 2h-6a5 5 0 0 1 0-10h3',
  photo: 'M3 4h18v16H3zM3 17l6-6 4 4 3-3 5 5M14 8a1 1 0 1 0 2 0 1 1 0 0 0-2 0',
  scan: 'M3 8V5a2 2 0 0 1 2-2h3m8 0h3a2 2 0 0 1 2 2v3m0 8v3a2 2 0 0 1-2 2h-3M8 21H5a2 2 0 0 1-2-2v-3M2 12h20',
  download: 'M12 3v12m-5-5 5 5 5-5M3 16v3a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-3',
  help: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M9 9a3 3 0 1 1 4.8 2.4C12.5 12.2 12 13 12 14M12 17v.2',
  language: 'M3 5h12M9 2v3M5 8q2 5 7 8M13 5q-2 9-10 13M12 21l5-12 5 12M14 17h6',
  shutdown: 'M12 2v10M6 5a9 9 0 1 0 12 0',
  chip: 'M6 6h12v12H6zM9 3v3m6-3v3m6 3h-3m3 6h-3M9 18v3m6-3v3M3 9h3m-3 6h3M10 10h4v4h-4z',
  layers: 'M12 3 1.8 8 12 13 22.2 8zM2 12l10 5 10-5M2 16l10 5 10-5',
  arrow: 'M4 12h16m-6-6 6 6-6 6',
  right: 'm9 6 6 6-6 6',
  left: 'm15 6-6 6 6 6',
  shield: 'M12 2 3 6v5c0 5 4 9 9 11 5-2 9-6 9-11V6zM8 12l3 3 5-6',
  check: 'm4 12 5 5L20 6',
  close: 'M6 6l12 12M18 6 6 18',
  info: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M12 11v5m0-9v.2',
  folder: 'M2 18V6a2 2 0 0 1 2-2h5l3 3h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2z',
  plus: 'M12 4v16M4 12h16',
  search: 'M17 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0m-2 5 6 6',
  alert: 'M12 3 2 21h20L12 3zM12 10v4m0 3v.2',
}
function icon(k, size = 18) {
  return `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${glyphs[k]}"/></svg>`
}
function driveArt() {
  return `<svg width="158" height="95" viewBox="0 0 158 95" fill="none" aria-hidden="true">
  <g stroke="#424964" stroke-width="1" stroke-dasharray="3 4"><path d="M-6 80 159 2M-20 48 86 98M151 90 -9 13M56 0 162 51M0 62 129 0M36 96 156 39"/></g>
  ${[35, 20, 5]
    .map(
      (
        y,
        i,
      ) => `<g transform="translate(28 ${y})" stroke="#AAA6FF" stroke-width="1.1" stroke-linejoin="round">
    <path d="M4 23h93v9L51 54 4 32Z" fill="#333461"/>
    <path d="M51 54V45L97 23v9Z" fill="#5954A6"/>
    <path d="M4 23 51 1l46 22-46 22Z" fill="${i === 2 ? '#7267D7' : '#3E3E79'}"/>
    <path d="M11 30l2 1m3 1 2 1" stroke="#81F6C9" stroke-width="2.6" stroke-linecap="round"/></g>`,
    )
    .join('')}
  <path d="m56 27 11-5 11 10 3-10 9 4 10-5" stroke="white" stroke-linecap="round" stroke-linejoin="round" stroke-width="2.4"/>
  <path d="M122 10v12m-6-6h12M24 36v9m-4.5-4.5h9" stroke="#91E9CD" stroke-width="2"/></svg>`
}

const isLocal = false
let key = ''
if (isLocal) {
  key = location.hash.slice(1) || sessionStorage.getItem('session') || ''
  sessionStorage.setItem('session', key)
  history.replaceState(null, '', location.pathname)
}
const live = isLocal && /^[a-f0-9]{64}$/.test(key)
async function api(action, body) {
  const response = await fetch('/api/' + action, {
    method: 'POST',
    headers: { 'X-Session': key, 'Content-Type': 'application/json' },
    body: JSON.stringify(body || {}),
  })
  if (response.status === 403)
    throw Error(t('Reopen AI Disk Doctor to start a new session.', '请重新打开 AI Disk Doctor 开始新会话。'))
  const data = await response.json()
  if (!response.ok) throw Error(data.error)
  return data
}
let demo = true,
  data = sampleReport(),
  view = 'home',
  q = '',
  filter = 'all',
  offset = 0,
  sort = 'size',
  activeRoots = []
let models, groups, used, byApp, total, extra, linked
const limit = 40
const appName = (k) =>
  ({
    comfyui: 'ComfyUI',
    huggingface: 'Hugging Face',
    lmstudio: 'LM Studio',
    ollama: 'Ollama',
    other: t('Other', '其他'),
  })[k] || k
function prepare() {
  const digests = new Map()
  const sizes = new Map()
  total = extra = linked = 0
  models = data.report.models
  models.forEach((m, i) => {
    m.id = i
    total += m.size
    if (m.links > 1) linked++
    sizes.set(m.app, (sizes.get(m.app) || 0) + m.size)
    if (m.digest) {
      if (!digests.has(m.digest)) digests.set(m.digest, [])
      digests.get(m.digest).push(m)
    }
  })
  groups = Array.from(digests.values())
    .filter((a) => a.length > 1)
    .map((ms) => {
      const first = ms[0],
        size = first.size * (ms.length - 1)
      extra += size
      return {
        ...first,
        ms,
        size,
        disabledRefs: ms.some((m) => m.disabledRefs),
        refs: ms.reduce((max, m) => Math.max(max, m.refs), 0),
      }
    })
    .sort((a, b) => b.size - a.size)
  groups.forEach((g, i) => {
    g.id = i
    g.ms.forEach((m) => (m.group = i))
  })
  byApp = Array.from(sizes.entries()).sort((a, b) => b[1] - a[1])
  used = models.filter((m) => m.refs || m.disabledRefs)
}
let timer
function toast(message) {
  const el = $('#toast')
  if (modal.open) modal.appendChild(el)
  else document.body.appendChild(el)
  el.textContent = message
  el.hidden = false
  clearTimeout(timer)
  timer = setTimeout(() => {
    el.hidden = true
  }, 3200)
}
function moveToast() {
  document.body.appendChild($('#toast'))
  $('#toast').hidden = true
}
function change(next, mode = 'all') {
  view = next
  filter = mode
  q = ''
  sort = 'size'
  offset = 0
  render()
  window.scrollTo(0, 0)
}
function nav() {
  const items = [
    ['home', t('Overview', '扫描概览')],
    ['copies', t('Duplicates', '重复模型'), groups.length],
    ['model', t('All models', '模型清单'), models.length],
    ['photo', t('References', '引用追踪'), used.length],
  ]
  return `<aside><div class="brand"><img alt="" width="37" height="37" src="mark.svg">AI Disk Doctor</div>
    <nav>${items.map(([k, label, n]) => `<button data-view="${k}" class="${view === k ? 'active' : ''}">${icon(k, 19)}<span>${label}</span>${n === undefined ? '' : `<small>${num(n)}</small>`}</button>`).join('')}</nav>
    <div class="end">
    <div class="private">${driveArt()}<b>${icon('shield', 16)}${t('Read-only scan', '只读扫描')}</b><p>${t('Your files stay on your device.', '本地分析，文件不上传。')}</p></div>
    <button data-do="help">${icon('help')}${t('How it works', '使用说明')}</button>
    <button data-do="lang">${icon('language')}${t('简体中文', 'English')}</button>
    <div class="version">v0.3.0${live ? `<button data-do="exit">${icon('shutdown', 15)}${t('Quit', '退出')}</button>` : ''}</div>
    </div></aside>`
}
function render() {
  document.documentElement.lang = zh ? 'zh-CN' : 'en'
  const headings = {
    home: [
      t('Storage overview', '扫描概览'),
      t('See where your local AI models take up space.', '查看本地 AI 模型占用了多少空间。'),
    ],
    copies: [
      t('Duplicate models', '重复模型'),
      t(
        'Separate files with identical SHA-256 hashes. Hard links count once.',
        '完整 SHA-256 一致的独立文件。多个硬链接只计算一次。',
      ),
    ],
    model: [
      t('All models', '模型清单'),
      t(
        'One row per physical file. Select a model to see all known paths.',
        '每个实体文件只列一次。点开模型可查看已识别的路径。',
      ),
    ],
    photo: [
      t('Reference explorer', '引用追踪'),
      t(
        'Filename matches from ComfyUI PNGs and workflows. A missing reference is no reason to delete a file.',
        '按 ComfyUI 成图和工作流内的文件名匹配。未匹配到引用并不代表可以删除。',
      ),
    ],
  }
  const [title, sub] = headings[view]
  layout.innerHTML =
    nav() +
    `<main><div class="wrap">
    <header><div><h1>${title}${demo ? `<span class="badge demo">${t('Demo', '示例数据')}</span>` : ''}</h1>
    <p>${demo ? t('Drop a PNG or JSON to inspect model names. Storage figures are examples.', '拖入 PNG 或 JSON 即可查看模型名。磁盘数据为示例。') : sub}</p></div>
    <div class="actions">
    <a class="btn" href="https://github.com/haixia-sketch/AI-Disk-Doctor" rel="noopener noreferrer" target="_blank">GitHub</a>
    <a class="btn primary" href="https://github.com/haixia-sketch/AI-Disk-Doctor/releases/latest" rel="noopener noreferrer" target="_blank">${icon('download', 17)}${t('Download','下载桌面版')}</a>
  </div></header>
    ${!demo ? `<button class="scanline" data-do="summary">${icon('folder', 16)}<span>${esc(data.roots[0])}</span> · ${data.roots.length} ${t('folders', '个目录')} · ${num(data.report.files)} ${t('files', '个文件')} · ${new Date(data.finished).toLocaleTimeString()} ${data.report.skipped ? `<b>${num(data.report.skipped)} ${t('skipped', '项跳过')}</b>` : ''}${icon('right', 15)}</button>` : ''}
    ${!demo && data.report.partial ? `<button class="scanline" data-do="summary"><b>${num(data.report.partial)} · ${t('Some metadata could not be read. Recovered names are shown.', '部分元数据无法读取，已保留可识别的模型。')}</b>${icon('right', 15)}</button>` : ''}
    ${view === 'home' || view === 'photo' ? reversePanel() : ''}
    ${view === 'home' ? summary() : controls()}
    ${view==='home'?'<a href="workflow.json" download class="sample">'+t('Download a sample workflow to try','下载示例工作流试用')+'</a>':''}<section class="card" id="list"></section>
    <footer>${icon('info', 15)}<span>${view === 'photo' ? t('Names alone cannot identify versions. Models can still be in use with zero matches.', '同名文件可能属于不同版本。未发现引用的模型也可能仍在使用。') : t('Logical file sizes, counting hard links once. Duplicate bytes are not guaranteed free space.', '按逻辑大小统计，硬链接只计一次。重复副本体积不等于实际可释放空间。')}</span></footer>
    </div></main>`
  drawList()
}
function summary() {
  let start = 0
  const donut = byApp
    .map(([app, size], i) => {
      const pct = (100 * size) / total
      const piece = `<circle cx="100" cy="100" r="86" class="${app}" pathLength="100" stroke-dasharray="${pct - (byApp.length > 1 ? Math.min(0.55, pct / 4) : 0)} 100" stroke-dashoffset="-${start}"/>`
      start += pct
      return piece
    })
    .join('')
  return `<div class="stats"><section class="card share">
    <div class="flex"><h2>${t('Storage by app', '模型空间分布')}</h2><span>${num(models.length)} ${t('models', '个模型')}</span></div>
    <div class="spread">
      <div class="ring"><svg viewBox="0 0 200 200" fill="none" stroke-width="22"><circle cx="100" cy="100" r="86" stroke="#eef1f6"/>${donut}</svg>
      <div><strong>${units(total).split(' ')[0]} <small>${units(total).split(' ')[1]}</small></strong><span>${t('Total size', '模型总体积')}</span></div></div>
      <div class="legend">${byApp.map(([app, size]) => `<button data-app="${app}"><i class="${app}"></i>${appName(app)}<b>${units(size)}</b></button>`).join('') || `<p>${t('No models found', '没有找到模型')}</p>`}</div>
    </div>
  </section>
  <button class="card stat" data-view="copies"><span class="tile amber">${icon('copies', 21)}</span>
    <div><h3>${t('Duplicate size', '重复副本体积')}</h3><strong>${units(extra).split(' ')[0]} <small>${units(extra).split(' ')[1]}</small></strong>
    <p>${groups.length} ${t('groups', '组重复')} · ${num(groups.reduce((n, g) => n + g.ms.length, 0))} ${t('files', '个文件')}</p></div>${icon('right', 16)}</button>
  <button class="card stat" data-view="photo"><span class="tile green">${icon('photo', 22)}</span>
    <div><h3>${t('Referenced models', '有引用的模型')}</h3><strong>${num(used.length)} <small>/ ${num(models.length)}</small></strong>
    <p>${num(data.report.sources)} ${t('source files matched', '份成图或工作流含模型名')}</p></div>${icon('right', 16)}</button>
  </div>`
}
function controls() {
  const options =
    view === 'photo'
      ? [
          ['all', t('Matched models', '已匹配模型')],
          ['missing', t('Unmatched names', '未找到的名称') + ' (' + data.report.missing.length + ')'],
        ]
      : [
          ['all', t('All files', '全部文件')],
          ['refs', t('Has references', '有引用')],
          ['unknown', t('No match', '未发现引用')],
        ]
  if (view === 'model')
    options.push(['links', t('Hard links', '含硬链接')], ...byApp.map(([app]) => [app, appName(app)]))
  return `<div class="tools"><label>${icon('search')}<input id="query" type="search" placeholder="${t('Search names and paths', '搜索文件名或路径')}" value="${esc(q)}"></label>
    <select id="filter" aria-label="${t('Filter', '筛选')}">${options.map(([v, l]) => `<option value="${v}" ${filter === v ? 'selected' : ''}>${l}</option>`).join('')}</select>
    <select id="sort" aria-label="${t('Sort', '排序')}">${[
      ['size', t('Largest first', '体积优先')],
      ['refs', t('Most references', '引用最多')],
      ['name', t('Name A–Z', '名称 A–Z')],
    ]
      .map(([v, l]) => `<option value="${v}" ${sort === v ? 'selected' : ''}>${l}</option>`)
      .join('')}</select></div>`
}
function fileIcon(name) {
  const gg = /\.gg[um]/i.test(name)
  return `<span class="tile ${gg ? 'sky' : 'indigo'}">${icon(gg ? 'chip' : 'model', 19)}</span>`
}
function displayName(model) {
  const label = (model.labels || []).join(' · ')
  if (label && model.roles?.length && !model.roles.includes('model'))
    return (
      label +
      ' · ' +
      model.roles
        .map(
          (r) =>
            ({
              adapter: t('Adapter', '适配器'),
              projector: t('Projector', '投影层'),
              unknown: t('Unclassified layer', '未分类层'),
            })[r] || r,
        )
        .join(' / ')
    )
  if (label) return [label, ...(model.snapshotNames || [])].join(' · ')
  const name = base(model.path || model.name)
  if (model.app === 'ollama' && /^sha256-[0-9a-f]{64}$/i.test(name))
    return t('Unmapped Ollama blob', '未关联标签的 Ollama 文件')
  return name
}
function drawList() {
  const home = view === 'home'
  const dup = view === 'copies' || (home && groups.length)
  const missing = view === 'photo' && filter === 'missing'
  const query = q.trim().toLowerCase()
  let list = dup ? groups : missing ? data.report.missing : view === 'photo' ? used : models
  function includes(m) {
    return (
      (m.path || m.name).toLowerCase().includes(query) ||
      displayName(m).toLowerCase().includes(query) ||
      (m.aliases || []).some((p) => p.toLowerCase().includes(query)) ||
      (m.examples || []).some((p) => p.toLowerCase().includes(query))
    )
  }
  const name = displayName
  if (!home) {
    list = list.filter((m) => {
      if (query && !(dup ? m.ms.some(includes) : includes(m))) return false
      switch (filter) {
        case 'all':
        case 'missing':
          return true
        case 'refs':
          return !!(m.refs || m.disabledRefs)
        case 'unknown':
          return !m.refs && !m.disabledRefs
        case 'links':
          return m.links > 1
        default:
          return m.app === filter
      }
    })
    list.sort((a, b) =>
      sort === 'name'
        ? name(a).localeCompare(name(b))
        : missing
          ? b.count - a.count
          : sort === 'refs'
            ? b.refs - a.refs
            : b.size - a.size,
    )
  }
  const heading = dup
    ? home
      ? t('Largest duplicates', '重复体积最大的模型')
      : t('Duplicate groups', '重复文件组')
    : missing
      ? t('Unmatched names', '未找到的名称')
      : view === 'photo'
        ? t('Matched models', '已匹配模型')
        : home
          ? t('Largest files', '体积最大的模型')
          : t('Models', '模型')
  const cols = dup
    ? [t('Model', '模型名称'), t('Files', '文件数'), t('References', '引用状态'), t('Extra size', '重复体积')]
    : missing
      ? [t('Model name', '模型名称'), t('Sources', '来源数')]
      : [t('Model', '模型名称'), t('Application', '所属应用'), t('Sources', '引用来源'), t('Size', '体积')]
  const rows = list
    .slice(offset, offset + (home ? 5 : limit))
    .map((m) => {
      const id = missing ? data.report.missing.indexOf(m) : m.id
      const title = name(m)
      const more = dup
        ? Array.from(new Set(m.ms.map((x) => appName(x.app)))).join('  ·  ')
        : missing
          ? ''
          : folder(m.path)
      return `<button class="row ${missing ? 'short' : ''}" data-${dup ? 'group' : missing ? 'missing' : 'item'}="${id}">
      <span class="filename">${fileIcon(title)}<span><b title="${esc(title)}">${esc(title)}</b>${more ? `<small title="${esc(more)}">${esc(more)}</small>` : ''}</span></span>
      ${
        missing
          ? `<span>${num(m.count)}</span>`
          : `<span>${dup ? m.ms.length : appName(m.app)}</span>
      <span>${m.refs ? `<em class="badge yes">${dup ? t('Referenced', '有引用') : num(m.refs) + ' ' + t('files', '份文件')}</em>` : m.disabledRefs ? `<em class="badge">${t('Disabled only', '仅停用引用')}</em>` : `<em class="badge">${t('No match', '未发现引用')}</em>`}</span>
      <b>${units(m.size)}</b>`
      }
      ${icon('right', 16)}</button>`
    })
    .join('')
  $('#list').innerHTML =
    `<div class="listhead flex"><h2>${heading}${home ? '' : ` <small>${num(list.length)}</small>`}</h2>
    ${home ? `<button class="link" data-view="${dup ? 'copies' : 'model'}">${t('View all', '查看全部')}${icon('arrow', 16)}</button>` : ''}</div>
    ${list.length ? `<div class="row head ${missing ? 'short' : ''}">${cols.map((x) => `<span>${x}</span>`).join('')}</div>${rows}` : `<div class="empty">${icon('search', 26)}<b>${t('No results', '没有符合条件的项目')}</b><p>${q || filter !== 'all' ? t('Try a different search or filter.', '请尝试其他关键词或筛选条件。') : view === 'photo' ? t('Include ComfyUI PNGs or JSON workflows along with your models.', '请同时选择模型目录、ComfyUI 原始 PNG 或 JSON 工作流目录。') : t('Try including another model folder in your scan.', '可以添加其他模型目录重新扫描。')}</p></div>`}
    ${!home && list.length > limit ? `<div class="pager">${offset + 1}–${Math.min(offset + limit, list.length)} / ${num(list.length)}<button data-do="prev" aria-label="Previous" ${offset ? '' : 'disabled'}>${icon('left')}</button><button data-do="next" aria-label="Next" ${offset + limit < list.length ? '' : 'disabled'}>${icon('right')}</button></div>` : ''}`
  if ($('#sort')) {
    $('#sort').options[0].disabled = missing
    $('#sort').value = missing && sort === 'size' ? 'refs' : sort
  }
}
let locked = false,
  paths = []
function dialog(title, body, buttons = '', lock = false) {
  moveToast()
  locked = lock
  modal.innerHTML = `<div class="dialoghead flex"><h2 id="dialogtitle">${title}</h2>${lock ? '' : `<button data-do="close" aria-label="${t('Close', '关闭')}">${icon('close', 21)}</button>`}</div><div class="body">${body}</div>${buttons ? `<div class="bar">${buttons}</div>` : ''}`
  modal.setAttribute('aria-labelledby', 'dialogtitle')
  if (!modal.open) modal.showModal()
  modal.scrollTop = 0
}
function pathLine(p) {
  const i = paths.push(p) - 1
  return `<div class="path"><code>${esc(p)}</code><button data-copy="${i}" title="${t('Copy path', '复制路径')}" aria-label="${t('Copy path', '复制路径')}">${icon('copies', 16)}</button></div>`
}
function refList(m) {
  return `<h4>${t('Matching PNG / JSON files', '匹配的 PNG / JSON 文件')} · ${num(m.refs || m.count)}</h4>${(m.examples || []).map(pathLine).join('')}<p>${t('Up to five examples, matched by filename only.', '最多列出 5 个例子，仅按文件名匹配。')}</p>`
}
function detail(m) {
  return `<div class="detail"><div class="flex"><h3>${appName(m.app)}</h3><b>${units(m.size)}</b></div>
    ${m.labels?.length ? `<h4>${t('Cache names', '缓存名称')}</h4><code>${m.labels.map(esc).join(' · ')}</code>` : ''}
    ${m.snapshotNames?.length ? `<h4>${t('Snapshot filenames', '快照文件名')}</h4><code>${m.snapshotNames.map(esc).join(' · ')}</code>` : ''}
    ${pathLine(m.path)}
    ${m.links > 1 ? `<h4>${t('Hard links including this path', '硬链接数（含此路径）')} · ${m.links}</h4>${m.aliases.map(pathLine).join('')}<p>${t('Other paths can be outside this scan. All share one file.', '其他路径可能位于扫描范围外。这些路径共享一份文件。')}</p>` : ''}
    ${m.refs ? refList(m) : m.disabledRefs ? '' : `<p>${t('No matching filename. This file may still be needed.', '未发现同名引用，该文件仍可能在使用中。')}</p>`}
    ${m.disabledRefs ? `<h4>${m.refs ? t('Additional disabled references', '另有停用引用') : t('Only in disabled nodes', '仅在停用节点中出现')} · ${num(m.disabledRefs)}</h4>${(m.disabledExamples || []).map(pathLine).join('')}<p>${t('Re-enabling these nodes may require this model.', '重新启用这些节点时可能需要此模型。')}</p>` : ''}</div>`
}
function details(m, dup) {
  paths = []
  const list = dup ? m.ms : [m]
  const extra = dup
    ? `<p>${list.length} ${t('independent files', '个独立文件')} · ${units(m.size)} ${t('of duplicate content', '重复体积')}</p>`
    : ''
  dialog(
    esc(displayName(m)),
    `${extra}${m.digest ? `<h4>${demo ? t('Example hash', '示例哈希') : 'SHA-256'}</h4><code>${esc(m.digest)}</code>` : ''}
    ${list.map(detail).join('')}<div class="hint">${t('Check every path before making changes. Moving a file can break a workflow, even if an identical copy exists.', '请先核对各个路径。即使内容相同，移动文件也可能导致工作流失效。')}</div>`,
    !dup && m.group != null
      ? `<button class="btn primary" data-group="${m.group}">${t('Compare duplicates', '查看重复副本')}</button>`
      : '',
  )
}
function scanSummary() {
  paths = []
  dialog(
    t('Scan details', '扫描详情'),
    `<p>${num(data.report.files)} ${t('files scanned', '个文件已扫描')} · ${linked} ${t('models with hard links', '个模型含硬链接')}</p>
  ${data.roots.map(pathLine).join('')}
  ${extrasSummary()}
  ${data.report.cacheJson ? `<p>${t('Hugging Face JSON excluded', '未作为工作流读取的 Hugging Face JSON')} · ${num(data.report.cacheJson)}</p>` : ''}
  ${data.report.largeJson ? `<p>${t('Other JSON above 8 MiB', '其他大于 8 MiB 的 JSON')} · ${num(data.report.largeJson)}</p>` : ''}
  ${data.report.partial ? `<h4>${t('Partially read PNGs', '部分元数据无法读取的 PNG')} · ${data.report.partial}</h4>${(data.report.partialExamples || []).map(pathLine).join('')}` : ''}
  <h4>${t('Skipped', '跳过')} · ${num(data.report.skipped)}</h4>
  <p>${t('Includes excluded directories, links, unreadable files and unsupported metadata. Up to 12 warnings appear below.', '包括排除的目录、链接、无法读取的文件和无法解析的元数据。下方最多显示 12 条警告。')}</p>
  ${data.report.warnings.map((x) => `<div class="path"><code>${esc(x)}</code></div>`).join('')}`,
  )
}
function extrasSummary() {
  const items = data.report.ollamaExtras || []
  if (!items.length) return ''
  const total = items.reduce((s, m) => s + m.size, 0)
  return `<details><summary>${t('Ollama supporting files', 'Ollama 附属文件')} · ${num(items.length)} · ${units(total)}</summary>
 <p>${t('Excluded from model totals. First 100 shown, full list in the full JSON report.', '未计入模型总数与体积。此处最多显示 100 项，完整清单见完整 JSON 报告。')}</p>
 ${items
   .slice(0, 100)
   .map((m) => `<h4>${esc(displayName(m))} · ${units(m.size)}</h4>${pathLine(m.path)}`)
   .join('')}</details>`
}
function help() {
  dialog(
    t('How it works', '使用说明'),
    `<h3>1 · ${t('Choose your folders', '选择目录')}</h3>
  <p>${t('Select local model folders and folders with your original ComfyUI PNGs and workflow JSONs. Pick several locations to find duplicates across drives.', '可同时选择多个硬盘上的模型文件夹，以及保存 ComfyUI 原始 PNG 和工作流 JSON 的目录。')}</p>
  <h3>2 · ${t('Compare files', '查看重复文件')}</h3><p>${t('We identify models and cache blobs using extensions and folder names. Some may be unrelated files. We count hard links once, then compare candidate files by size, samples and full SHA-256. Compressed or sparse files may occupy less space.', '根据扩展名和目录识别模型及缓存，可能包含非模型文件。硬链接只计一次，按大小和抽样筛选后再核验完整 SHA-256。压缩文件或稀疏文件的实际占用可能更小。')}</p>
  <h3>3 · ${t('Trace references', '核对引用')}</h3><p>${t('Names in PNG metadata and JSON workflows are matched without case or directory. Identical names may refer to different versions. Renamed files and stripped metadata can hide dependencies.', '只按文件名匹配，忽略目录和大小写。同名项可能属于不同版本，改名、元数据丢失或自定义节点都可能导致漏检。')}</p>
  <div class="hint">${t('The scanner never deletes files. Reports stay in memory until you quit. Closing the tab stops an idle session after about five minutes.', '扫描器不提供删除功能。报告仅保存在内存中，退出即清除。关闭页面后，空闲的本地服务会在约 5 分钟后退出。')}</div>`,
  )
}
function exportOptions() {
  dialog(
    t('Export report', '导出报告'),
    `<p>${demo ? t('This export contains sample data only.', '当前仅导出示例数据。') : t('Choose which details to save on your device.', '选择要保存到本机的内容。')}</p><h4>${t('Summary', '摘要')}</h4>
  <p>${t('Totals by app, duplicate size and counts. No names, paths or hashes.', '各应用体积、重复副本体积和计数，不包含名称、路径及哈希。')}</p>
  <h4>${t('Full JSON report', '完整 JSON 报告')}</h4><p>${t('Contains private local paths and filenames. Review before sharing.', '包含本机路径和文件名，分享前请检查隐私信息。')}</p>`,
    `<button class="btn" data-do="full">${t('Full JSON', '完整 JSON')}</button><button class="btn primary" data-do="brief">${t('Summary only', '仅导出摘要')}</button>`,
  )
}
function save(brief) {
  const summary = {
    modelCount: models.length,
    modelBytes: total,
    duplicateGroups: groups.length,
    duplicateBytes: extra,
    referenced: used.length,
    apps: Object.fromEntries(byApp),
  }
  const report = { demo, version: '0.3.0', summary }
  if (!brief) Object.assign(report, data)
  const link = document.createElement('a')
  link.href = URL.createObjectURL(new Blob([JSON.stringify(report, null, 2)], { type: 'application/json' }))
  link.download = 'ai-disk-doctor-' + (demo ? 'demo-' : '') + (brief ? 'summary' : 'report') + '.json'
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 5000)
  modal.close()
}
function reversePanel() {
  return `<button data-do="source" class="reverse">
    <span class="tile indigo">${icon('photo', 20)}</span>
    <span><b>${t('Can I run this ComfyUI image?', '这张 ComfyUI 图，我能跑吗？')}</b>
    <small>${t('Drop up to 50 PNGs or workflow JSONs. Find shared models and one-offs locally.', '可拖入最多 50 份 PNG 或工作流 JSON，在本机找出共用和独有的模型。')}</small></span>
    <span class="link">${t('Choose files', '选择文件')}${icon('arrow', 16)}</span>
    </button>${demo ? `<button class="link try" data-do="example">${icon('photo', 16)}${t('Try a sample with three results', '用示例体验三种结果')}</button>` : ''}`
}
let inspection,
  reading = 0,
  compareAfterScan = false
async function inspectFiles(files) {
  if (!files?.length || scanning) return
  if (files.length === 1) return inspectSource(files[0])
  const token = ++reading
  inspection = null
  if (files.length > inspect.batchLimit) {
    return dialog(t('Too many files', '文件过多'), `<p>${t('Choose up to 50 files per batch.', '每批最多选择 50 份文件。')}</p>`)
  }
  dialog(t('Reading metadata', '正在读取元数据'), '<progress class="reading"></progress><p id="batchProgress"></p>')
  const current = () => token === reading && !scanning && modal.open && $('.reading')
  try {
    const batch = await inspect.batch(Array.from(files), (i, total) => {
      if (!current()) return false
      $('.reading').max = total
      $('.reading').value = i
      $('#batchProgress').textContent = `${i + 1} / ${total}`
    })
    if (batch && current()) showBatch(batch, 'all')
  } catch {
    if (current()) dialog(t('Cannot read batch', '无法读取这批文件'), `<p>${t('Try a smaller selection.', '请尝试减少文件数量。')}</p>`)
  }
}
function showBatch(batch, scope) {
  const { sources, all } = batch
  const file = sources[Number(scope)]
  if (file?.error) return
  let source = file || all
  if (scope === 'shared' || scope === 'unique') {
    const required = all.required.filter((m) => (m.uses.length > 1) === (scope === 'shared'))
    source = { required, disabled: [], declared: [] }
  }
  inspection = { batch, scope, ...source, names: source.required.map((m) => m.name) }
  showInspection()
}
function batchHeader({ batch, scope }) {
  const { sources, all } = batch
  const issues = []
  const shared = all.required.filter((m) => m.uses.length > 1).length
  const opt = (value, label, blocked = false) =>
    `<option value="${value}" ${String(value) === scope ? 'selected' : ''} ${blocked ? 'disabled' : ''}>${esc(label)}</option>`
  const choices = sources.map((s, i) => {
    const problem = s.error === 'limit' ? t('Batch limit', '超出汇总上限')
      : s.error ? t('Unreadable', '读取失败') : s.partial ? t('Partial metadata', '元数据不完整') : ''
    const label = `${i + 1}. ${s.filename}`
    if (problem) issues.push(`<li>${esc(label)} · ${problem}</li>`)
    return opt(i, `${label} · ${problem || s.required.length}`, !!s.error)
  })
  return `<div class="batchTools">
    <label for="batchScope">${t('Compare files', '对比文件')} · ${sources.length}</label>
    <select id="batchScope">
      ${opt('all', t('All required', '所有必需模型') + ' · ' + all.required.length)}
      ${opt('shared', t('In two or more files', '多份共用') + ' · ' + shared)}
      ${opt('unique', t('In just one file', '单份独有') + ' · ' + (all.required.length - shared))}
      <optgroup label="${t('By file', '逐份查看')}">${choices.join('')}</optgroup>
    </select>
    <button data-do="manifest" class="link">${icon('download', 15)}${t('All files · JSON', '全批清单 · JSON')}</button>
  </div>
  <p class="batchNote">${t('The JSON includes filenames and model lists for this batch. No prompts or local paths.', '导出的 JSON 含全批文件名和模型清单，省略提示词和本机路径。')}</p>
  ${issues.length ? `<details open class="batchIssues"><summary>${t('Incomplete results', '结果不完整')} · ${issues.length}</summary><ul>${issues.join('')}</ul></details>` : ''}`
}
function downloadBatch() {
  const link = document.createElement('a')
  link.download = 'comfyui-models.json'
  link.href = URL.createObjectURL(new Blob([JSON.stringify(inspect.manifest(inspection.batch), null, 2)], { type: 'application/json' }))
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 5000)
}
async function inspectSource(file, sample = false) {
  if (!file || scanning) return
  const token = ++reading
  inspection = null
  dialog(t('Reading metadata', '正在读取元数据'), '<progress class="reading"></progress>')
  try {
    const status = {}
    const names = await inspect(file, status)
    if (!modal.open || scanning || token !== reading || !$('.reading')) return
    inspection = { filename: file.name, names, ...status, sample }
    showInspection()
  } catch {
    if (modal.open && token === reading && $('.reading'))
      dialog(
        t('Cannot read metadata', '无法读取元数据'),
        `<p>${t('Use an original ComfyUI PNG or workflow JSON. Invalid or oversized metadata is skipped.', '请选择 ComfyUI 的原始 PNG 或工作流 JSON。损坏或过大的元数据无法读取。')}</p>`,
      )
  }
}
function showInspection() {
  paths = []
  const { filename, names, partial, required, disabled, declared, sample, batch, scope } = inspection
  const compare = !demo || sample
  const items = inspect.match(required, compare ? models : null)
  const order = { missing: 0, elsewhere: 1, ready: 2 }
  if (compare) items.sort((a, b) => order[a.state] - order[b.state])
  const labels = {
    ready: t('In place', '已就位'),
    elsewhere: t('Elsewhere', '在别处'),
    missing: t('Not found', '未找到'),
    list: t('Required', '所需模型'),
  }
  const counts = { ready: 0, elsewhere: 0, missing: 0 }
  inspection.missing = items.filter((x) => x.state === 'missing').map((x) => x.name)
  if (compare) for (const item of items) counts[item.state]++
  const summary = compare
    ? `<div class="states">${Object.entries(counts)
        .map(([s, n]) => `<span class="state ${s}"><b>${n}</b> ${labels[s]}</span>`)
        .join('')}</div>`
    : ''
  const results = items
    .slice(0, 250)
    .map(({ name, state, hits, directory, url, count, checkDirectory, uses, folders }) => {
      const where = uses ? `<details class="batchSources"><summary>${uses.length} ${t(uses.length === 1 ? 'file' : 'files', '份文件')}</summary>
        ${uses.map((i) => `<button class="link" data-scope="${i}">${i + 1}. ${esc(batch.sources[i].filename)}</button>`).join('')}</details>` : ''
      const conflict = folders?.length > 1
        ? `<small class="folderWarning">${t('Different folders, check each file', '目录提示不同，请逐份核对')} · ${esc(folders.join(' / '))}</small>` : ''
      const dir = directory ? `<code>models/${esc(directory)}/</code>` : ''
      const link = url
        ? `<a class="sourceLink" target="_blank" rel="noopener noreferrer" referrerpolicy="no-referrer" href="${esc(url)}" title="${esc(url)}">${esc(new URL(url).hostname)} ↗</a>`
        : ''
      return `<div class="sourceRow"><div class="resultName"><b>${esc(name)}</b>${compare ? `<span class="state ${state}">${checkDirectory ? t('In ComfyUI · verify folder', '已在 ComfyUI 中，目录待确认') : labels[state]}</span>` : ''}</div>
    ${dir || link ? `<div class="target">${dir}${link}</div>` : ''}${conflict}${where}
    ${hits.map((h) => `<button class="match" data-hit="${h.id}"><span>${esc(h.path)}</span>${icon('right', 14)}</button>`).join('')}
    ${count > 12 ? `<small>${t('Showing 12 of', '显示前 12 项，共')} ${count}</small>` : ''}
    ${state === 'elsewhere' ? `<small>${t('Same name, version unverified. Check this copy before downloading.', '同名，版本未核实。先核对现有文件，可能无需重下。')}</small>` : ''}
    </div>`
    })
    .join('')
  const note = compare
    ? t(
        'Name and standard ComfyUI folder matches only. Check versions, custom paths and node requirements. Missing means absent from the scanned folders.',
        '按文件名和标准 ComfyUI 目录匹配。请核对版本、自定义路径和节点依赖。未找到仅限本次扫描范围。',
      )
    : t(
        'These names come from your file. Download the desktop app to match local paths. Demo models are excluded.',
        '以上名称来自所选文件。桌面版可扫描本机模型并匹配路径，示例数据不参与匹配。',
      )
  const fallback = t(
    'No recognizable model names. Try the original PNG before it was re-saved, or the workflow JSON.',
    '未识别到模型名。图片转存可能丢失元数据，可尝试原始 PNG 或工作流 JSON。',
  )
  const inactive = disabled.length
    ? `<details class="inactive"><summary>${t('Disabled or bypassed', '已停用或绕过')} · ${disabled.length}</summary>${disabled
        .slice(0, 250)
        .map((x) => `<code>${esc(x.name)}</code>`)
        .join('')}</details>`
    : ''
  const unconfirmed = declared.length
    ? `<details class="inactive declared"><summary>${t('Declared in workflow · use unconfirmed', '工作流声明，未确认使用')} · ${declared.length}</summary>${declared
        .slice(0, 250)
        .map((x) => `<code>${esc(x.name)}</code>`)
        .join('')}</details>`
    : ''
  const disclaimer = items.some((x) => x.url)
    ? `<p>${t('Links supplied by the workflow may start a download. Check the address before opening.', '链接由工作流提供，点击可能触发下载。打开前请核实地址。')}</p>`
    : ''
  dialog(
    batch ? t('Batch model check', '批量模型检查') : compare ? t('Model check', '模型检查') : t('Model names in this file', '文件中提到的模型'),
    `${batch ? batchHeader(inspection) : ''}<div class="sourceTitle">${sample ? t('Example only · ', '仅为示例 · ') : ''}${esc(filename || t('Filtered results', '当前结果'))} · ${num(names.length)} ${t('required', '个所需模型')}${names.length > 250 ? t(' · first 250 shown', ' · 显示前 250 个') : ''}</div>
    ${partial ? `<div class="hint">${t('Some metadata could not be read. Recovered names are shown.', '部分元数据无法读取，已保留可识别的模型。')}</div>` : ''}
    ${names.length || disabled.length || declared.length ? `${summary}${results}${inactive}${unconfirmed}${disclaimer}<div class="hint">${note}</div>` : `<div class="hint">${scope === 'shared' || scope === 'unique' ? t('No models match this filter.', '没有符合此筛选条件的模型。') : fallback}</div>`}`,
    `<button class="btn" data-do="source">${t('Choose another', '选择其他文件')}</button>${names.length ? `<button class="btn ${!compare && !live ? 'primary' : ''}" data-do="copyNames">${t('Copy names', '复制名称')}</button>` : ''}
    ${inspection.missing.length ? `<button class="btn primary" data-do="copyMissing">${t('Copy missing', '复制缺失清单')}</button>` : !compare && live && names.length ? `<button class="btn primary" data-do="compare">${t('Scan & match', '扫描并匹配')}</button>` : ''}`,
  )
}
$('#source').addEventListener('change', (e) => {
  inspectFiles(e.target.files)
  e.target.value = ''
})
modal.addEventListener('change', (e) => {
  if (e.target.id === 'batchScope') {
    showBatch(inspection.batch, e.target.value)
    $('#batchScope').focus()
  }
})
let dragTimer
document.addEventListener('dragover', (e) => {
  if (!e.dataTransfer.types.includes('Files')) return
  e.preventDefault()
  if (scanning || modal.open || !data) return
  const drop = $('#drop')
  drop.textContent = t('Drop ComfyUI PNG or JSON files', '松开以解析 ComfyUI PNG 或 JSON 文件')
  drop.hidden = false
  clearTimeout(dragTimer)
  dragTimer = setTimeout(() => (drop.hidden = true), 300)
})
document.addEventListener('drop', (e) => {
  e.preventDefault()
  $('#drop').hidden = true
  if (!scanning && !modal.open && data) inspectFiles(e.dataTransfer.files)
})
let picks = [],
  suggested = [],
  scanning = false
function selected() {
  $('#picked').innerHTML = picks
    .map(
      (p, i) =>
        `<div class="path"><code>${esc(p)}</code><button data-remove="${i}" aria-label="${t('Remove', '移除')}">${icon('close')}</button></div>`,
    )
    .join('')
  $('#suggestions').innerHTML = suggested.length
    ? `<h4>${t('Detected folders', '发现常用目录')}</h4>` +
      suggested
        .map(
          (p, i) =>
            `<button class="suggest" data-suggest="${i}" ${picks.includes(p) ? 'disabled' : ''}>${icon(picks.includes(p) ? 'check' : 'plus', 17)}${esc(p)}</button>`,
        )
        .join('')
    : ''
  $('#start').disabled = !picks.length && !$('#dir').value.trim()
}
function add(value) {
  const p = value.trim().replace(/^"(.*)"$/, '$1')
  if (p && !picks.includes(p)) picks.push(p)
  selected()
}
async function choose() {
  if (!live) {
    dialog(
      t('Scan locally', '本地扫描'),
      `<p>${t('This page is a demo. Run AI-Disk-Doctor.exe and scan in the browser window it opens.', '这是静态演示页面。请运行 AI-Disk-Doctor.exe，在它打开的浏览器页面中扫描。')}</p>`,
    )
    return
  }
  picks = [...activeRoots]
  suggested = []
  dialog(
    t('Choose local folders', '选择本机目录'),
    `<p>${t('Include models, original PNGs and JSON workflows. Add multiple folders to compare across drives.', '可跨盘添加多个文件夹。建议同时包含模型、ComfyUI 原始 PNG 和 JSON 工作流。')}</p>
  <button data-do="pick" class="btn wide">${icon('folder')}${t('Browse for a folder', '浏览文件夹')}</button>
  <div class="manual"><input id="dir" aria-label="${t('Folder path', '文件夹路径')}" placeholder="${t('Or paste an absolute folder path', '或粘贴完整目录路径')}"><button class="btn" data-do="add">${icon('plus', 16)}${t('Add', '添加')}</button></div>
  <div id="picked"></div><div id="suggestions"></div>
  <p id="error" role="alert"></p>
  <div class="hint">${t('Read-only. Large duplicate candidates may take several minutes to verify.', '仅读取所选目录。大型重复文件的校验可能需要几分钟。')}</div>`,
    `<button class="btn" data-do="close">${t('Cancel', '取消')}</button><button id="start" data-do="start" class="btn primary">${icon('scan')}${t('Start scan', '开始扫描')}</button>`,
  )
  selected()
  suggested = await api('suggest')
  if (modal.open && $('#picked')) selected()
}
async function start() {
  add($('#dir').value)
  if (!picks.length) return
  $('#start').disabled = true
  try {
    await api('scan', { roots: picks })
    await monitor()
  } catch (e) {
    if ($('#error')) {
      $('#error').textContent = e.message
      $('#start').disabled = false
    } else throw e
  }
}
async function monitor() {
  if (scanning) return
  scanning = true
  dialog(
    t('Scanning locally', '正在本机扫描'),
    '<div id="status" role="status"></div>',
    `<button data-do="cancel" class="btn">${t('Cancel scan', '取消扫描')}</button>`,
    true,
  )
  try {
    while (true) {
      const s = await api('state')
      if (s.state !== 'running') {
        locked = false
        modal.close()
        if (s.state === 'done') await loadReport()
        else if (s.state === 'error') dialog(t('Scan failed', '扫描失败'), `<p>${esc(s.error)}</p>`)
        else toast(t('Scan cancelled', '已取消扫描'))
        return
      }
      const p = s.progress,
        hashing = p.phase === 'hash',
        refs = p.phase === 'refs'
      const progress = hashing ? p.hashed : p.read,
        max = hashing ? p.total : p.sources
      $('#status').innerHTML =
        `<h3>${hashing ? t('Verifying duplicates', '核验重复文件') : refs ? t('Reading workflow names', '读取成图与工作流引用') : t('Finding models', '查找模型文件')}</h3>
      <progress ${max ? `max="${max}" value="${progress}"` : ''}></progress>
      <p>${hashing ? units(progress) + ' / ' + units(max) : refs ? num(progress) + ' / ' + num(max) : num(p.files) + ' ' + t('files', '个文件')} · ${num(p.models)} ${t('models', '个模型')} · ${units(p.bytes)}</p>`
      await new Promise((resolve) => setTimeout(resolve, 400))
    }
  } catch (e) {
    locked = false
    modal.close()
    throw e
  } finally {
    scanning = false
  }
}
async function loadReport() {
  data = await api('report')
  activeRoots = data.roots
  demo = false
  prepare()
  change('home')
  if (compareAfterScan && inspection && !inspection.sample) showInspection()
  compareAfterScan = false
}
function end() {
  clearInterval(heartbeat)
  locked = false
  modal.close()
  moveToast()
  modal.innerHTML = ''
  data = models = groups = used = inspection = null
  paths = picks = suggested = activeRoots = []
  layout.innerHTML = `<div class="ended"><img src="mark.svg" alt=""><h2>${t('Session ended', '会话已结束')}</h2><p>${t('Close this tab. Open AI Disk Doctor again to start a new scan.', '可关闭此页面。重新运行 AI Disk Doctor 即可再次扫描。')}</p></div>`
}
async function action(b) {
  const d = b.dataset
  if ('scope' in d) return showBatch(inspection.batch, d.scope)
  if (d.view) return change(d.view)
  if (d.app) return change('model', d.app)
  if ('item' in d) return details(models[d.item], false)
  if ('hit' in d) {
    details(models[d.hit], false)
    modal
      .querySelector('.dialoghead')
      .insertAdjacentHTML(
        'afterend',
        '<button class="link back" data-do="back">' +
          icon('left', 15) +
          t('Back to file', '返回文件') +
          '</button>',
      )
    return
  }
  if ('group' in d) return details(groups[d.group], true)
  if ('missing' in d) {
    paths = []
    const m = data.report.missing[d.missing]
    return dialog(
      esc(m.name),
      refList(m) +
        `<p>${t('No matching name was found in the scanned folders.', '本次扫描目录中没有匹配的文件名。')}</p>`,
    )
  }
  if ('copy' in d) {
    await navigator.clipboard.writeText(paths[d.copy])
    return toast(t('Copied path', '已复制路径'))
  }
  if ('suggest' in d) return add(suggested[d.suggest])
  if ('remove' in d) {
    picks.splice(Number(d.remove), 1)
    return selected()
  }
  switch (d.do) {
    case 'manifest':
      downloadBatch()
      break
    case 'source':
      $('#source').click()
      break
    case 'back':
      showInspection()
      break
    case 'example':
      if (demo) await inspectSource(new File([sampleWorkflow()], 'example.json'), true)
      break
    case 'compare':
      compareAfterScan = true
      await choose()
      break
    case 'copyMissing':
      await navigator.clipboard.writeText(inspection.missing.join('\n'))
      toast(t('Missing names copied', '已复制缺失模型名称'))
      break
    case 'copyNames':
      await navigator.clipboard.writeText(inspection.names.join('\n'))
      toast(t('Names copied', '已复制模型名称'))
      break
    case 'lang':
      zh = !zh
      render()
      break
    case 'help':
      help()
      break
    case 'close':
      modal.close()
      break
    case 'summary':
      scanSummary()
      break
    case 'choose':
      compareAfterScan = false
      await choose()
      break
    case 'pick':
      b.disabled = true
      try {
        const p = await api('pick')
        if (p && modal.open && $('#picked')) add(p)
      } catch (e) {
        if ($('#error'))
          $('#error').textContent =
            t('Paste the folder path instead. ', '可手动粘贴文件夹路径。 ') + e.message
      } finally {
        b.disabled = false
      }
      break
    case 'add':
      add($('#dir').value)
      $('#dir').value = ''
      selected()
      break
    case 'start':
      await start()
      break
    case 'cancel':
      await api('cancel')
      b.disabled = true
      break
    case 'export':
      exportOptions()
      break
    case 'full':
    case 'brief':
      save(d.do === 'brief')
      break
    case 'prev':
    case 'next':
      offset += d.do === 'next' ? limit : -limit
      drawList()
      window.scrollTo(0, 0)
      break
    case 'exit':
      dialog(
        t('Quit AI Disk Doctor?', '退出 AI Disk Doctor？'),
        `<p>${t('This will stop the local service and clear the in-memory report.', '将停止本地服务并清除内存中的扫描结果。')}</p>`,
        `<button class="btn" data-do="close">${t('Stay', '取消')}</button><button class="btn primary" data-do="quit">${t('Quit', '退出')}</button>`,
      )
      break
    case 'quit':
      await api('quit')
      sessionStorage.removeItem('session')
      end()
      break
  }
}
function failure(e) {
  toast(
    e.message === 'Failed to fetch'
      ? t('Connection lost. Reopen AI Disk Doctor.', '连接中断，请重新运行 AI Disk Doctor。')
      : e.message,
  )
}
document.addEventListener('click', (e) => {
  const b = e.target.closest('button')
  if (b) action(b).catch(failure)
  if (e.target === modal && !locked) {
    const r = modal.getBoundingClientRect()
    if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) modal.close()
  }
})
modal.addEventListener('cancel', (e) => {
  if (locked) e.preventDefault()
})
modal.addEventListener('close', moveToast)
document.addEventListener('input', (e) => {
  if (e.target.id === 'query') {
    q = e.target.value
    offset = 0
    drawList()
  }
  if (e.target.id === 'dir') selected()
})
document.addEventListener('keydown', (e) => {
  if (e.key === 'Enter' && e.target.id === 'dir') $('[data-do=add]').click()
})
document.addEventListener('change', (e) => {
  if (e.target.id === 'filter') filter = e.target.value
  else if (e.target.id === 'sort') sort = e.target.value
  else return
  offset = 0
  drawList()
})
let heartbeat
prepare()
render()
if (live) {
  api('state')
    .then((s) => {
      if (s.state === 'running') return monitor()
      if (s.state === 'done') return loadReport()
    })
    .catch(failure)
  heartbeat = setInterval(
    () =>
      api('state').catch(() => {
        if (!scanning) end()
      }),
    40000,
  )
}
