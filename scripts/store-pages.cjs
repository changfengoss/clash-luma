// Generates offline policy previews using the same text as the mobile client.
'use strict'
const fs = require('node:fs')
const path = require('node:path')
const legal = require('../cmd/luma/ui/legal.js')
const dest = path.resolve(__dirname, '../store')
const { LUMA_PUBLISHER: owner, LUMA_CONTACT: contact, LUMA_EFFECTIVE: date } = process.env
if ([owner, contact, date].some(Boolean) && ![owner, contact, date].every((v) => v?.trim())) {
  throw new Error('Supply LUMA_PUBLISHER, LUMA_CONTACT and LUMA_EFFECTIVE together')
}
function esc(value) {
  return String(value)
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
}
const styles = `
:root{font:16px/1.7 system-ui,-apple-system,sans-serif;background:#f5f6fc;color:#202642}
*{box-sizing:border-box}
body{max-width:800px;margin:auto;padding:32px 20px 60px}
a{color:#523dcc;text-underline-offset:4px}
header,footer{display:flex;gap:1em;justify-content:space-between;align-items:center;flex-wrap:wrap}
header strong{font-size:24px;letter-spacing:-1px}
header strong::before{content:"";display:inline-block;background:linear-gradient(140deg,#9386ff,#4936db);border-radius:9px;width:23px;height:23px;vertical-align:-3px;margin-right:9px}
article{box-shadow:0 8px 40px #28225108;margin:22px auto;border:1px solid #e6e8f3;border-radius:22px;padding:clamp(18px,5vw,44px);background:white}
h1,h2{line-height:1.35;letter-spacing:-.02em}
h1{font-size:clamp(26px,5vw,34px);margin:0 0 18px}
h2{font-size:19px;margin:30px 0 6px}
p{margin:0;color:#48516a;overflow-wrap:anywhere}
aside{background:#f1efff;color:#4638a8;padding:12px 16px;font-size:14px;border-radius:10px;overflow-wrap:anywhere}
footer{color:#555e7b;font-size:14px}
@media(prefers-color-scheme:dark){:root{background:#131521;color:#f1f2ff}article{background:#1e2231;border-color:#343851}p,footer{color:#c5c9dc}aside{background:#302a59;color:#ddd9ff}a{color:#bdb2ff}}
`
fs.mkdirSync(dest, { recursive: true })
for (const lang of ['zh', 'en']) {
  const zh = lang === 'zh',
    c = legal[lang],
    alt = zh ? 'en' : 'zh'
  const info = owner
    ? [owner, contact, (zh ? '生效日期 ' : 'Effective ') + date].map(esc).join(' · ')
    : zh
      ? '预览稿 · 上线前请填写运营主体、联系方式和生效日期。'
      : 'Draft · Publisher, contact and effective date required before publication.'
  for (const kind of ['privacy', 'terms']) {
    const other = kind === 'privacy' ? 'terms' : 'privacy'
    const page = `<!doctype html>
<html lang="${zh ? 'zh-CN' : 'en'}"><head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="referrer" content="no-referrer">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">
<title>Luma · ${esc(c[kind])}</title><style>${styles}</style></head>
<body><header><strong>Luma</strong><a href="${kind}-${alt}.html" lang="${alt}">${esc(c.change)}</a></header>
<main><article><h1>${esc(c[kind])}</h1><aside>${info}</aside>
${c[kind + 'Body'].map(([title, body]) => '<h2>' + esc(title) + '</h2><p>' + esc(body) + '</p>').join('\n')}
</article></main>
<footer><span>Luma ${require('../release.json').version} · Android &amp; iOS</span><a href="${other}-${lang}.html">${esc(c[other])}</a></footer>
</body></html>
`
    const filename = path.join(dest, kind + '-' + lang + '.html')
    if (process.argv.includes('--check')) {
      if (fs.readFileSync(filename, 'utf8') !== page) throw new Error('Regenerate ' + filename)
    } else fs.writeFileSync(filename, page)
  }
}
