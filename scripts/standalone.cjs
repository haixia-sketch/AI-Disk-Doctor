// Bundle the static browser demo as one offline HTML file, with no dependencies.
const fs = require('node:fs')
const path = require('node:path')
const read = (name) => fs.readFileSync(path.join(__dirname, '..', 'web', name), 'utf8')
const destination = path.resolve(process.argv[2] || 'dist/AI-Disk-Doctor.html')
const scripts = []
let html = read('index.html')
  .replace(
    /<link[^>]+href="mark\.svg"[^>]*>/,
    () =>
      '<link rel="icon" href="data:image/svg+xml;base64,' +
      Buffer.from(read('mark.svg')).toString('base64') +
      '">',
  )
  .replace(/<link[^>]+href="style\.css"[^>]*>/, () => '<style>' + read('style.css') + '</style>')
  .replace(/<script src="([^"]+)"[^>]*><\/script>/g, (_, name) => {
    let source = read(name).replaceAll(
      'src="mark.svg"',
      'src="data:image/svg+xml;base64,' + Buffer.from(read('mark.svg')).toString('base64') + '"',
    )
    scripts.push('<script>' + source.replace(/<\/script/gi, '<\\/script') + '</script>')
    return ''
  })
if (scripts.length !== 3) throw Error('Check the script tags in web/index.html')
html = html.replace('</body>', () => scripts.join('\n') + '\n</body>')
fs.mkdirSync(path.dirname(destination), { recursive: true })
fs.writeFileSync(destination, html)
