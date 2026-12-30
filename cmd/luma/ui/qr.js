'use strict'

// Coordinates always refer to the image as seen by the user. Camera2 supplies
// sensor-space pixels, so rotate only the positions, never the camera image.
function readQRs(pixels, width, height, rotation = 0) {
  return window.jsQR.scanAll(pixels, width, height).map(({data, location: loc}) => {
    let x = (loc.topLeftCorner.x + loc.bottomRightCorner.x) / (2 * width)
    let y = (loc.topLeftCorner.y + loc.bottomRightCorner.y) / (2 * height)
    if (rotation === 90) [x, y] = [1 - y, x]
    else if (rotation === 180) [x, y] = [1 - x, 1 - y]
    else if (rotation === 270) [x, y] = [y, 1 - x]
    return {code: data, x, y}
  }).filter(item => item.code.trim())
}

function scanCamera(folder = '') {
  return receiveQR(async () => {
    const reply = await call('scanQR')
    return reply.codes || reply.code
  }, editorEpoch, folder)
}

function qrPosition({x, y}) {
  if (!Number.isFinite(x) || !Number.isFinite(y)) return ''
  const column = x < 0.38 ? 0 : x > 0.62 ? 2 : 1
  const row = y < 0.38 ? 0 : y > 0.62 ? 2 : 1
  const names = language === 'en'
    ? ['Top left','Top','Top right','Left','Center','Right','Bottom left','Bottom','Bottom right']
    : ['左上','上方','右上','左侧','中间','右侧','左下','下方','右下']
  return names[row * 3 + column]
}

// Never show a QR payload, userinfo, path, fragment or query in the list.
// Parsing, validation and network access stay in the existing import flow.
function qrLabel(code) {
  let source
  try { source = qrSource(code) } catch { return t('无法识别的链接') }
  if (/^https:\/\//i.test(source)) {
    try {
      const u = new URL(source)
      if (!u.username && !u.password) return t('HTTPS 订阅') + ' · ' + u.host
    } catch { /* Never use the raw string as a fallback */ }
    return t('无法识别的链接')
  }
  const scheme = /^(vless|vmess|ssr?|trojan|tuic|hy2|hysteria2?|anytls|socks5?|wireguard|wg):\/\//i.exec(source)
  if (scheme) return scheme[1].toUpperCase() + (language === 'en' ? ' node' : ' 节点')
  return t('其他内容')
}

async function chooseQRResult(value) {
  let candidates = []
  for (const item of Array.isArray(value) ? value : [value]) {
    const raw = typeof item === 'string' ? item : item?.code
    if (typeof raw !== 'string') continue
    const code = raw.trim()
    if (code) candidates.push({code, x: item.x, y: item.y})
  }
  const located = candidates.every(item => Number.isFinite(item.x) && Number.isFinite(item.y))
  // Group approximately level symbols into rows before numbering left to right.
  // Keep the first visible copy even if the decoder found another copy first.
  if (located) {
    const rows = []
    for (const item of candidates.sort((a, b) => a.y - b.y)) {
      if (!rows.length || item.y - rows.at(-1)[0].y > 0.08) rows.push([])
      rows.at(-1).push(item)
    }
    rows.forEach((row, r) => row.sort((a, b) => a.x - b.x).forEach((item, c) => {
      item.row = r + 1
      item.column = c + 1
    }))
    candidates = rows.flat()
  }
  const unique = new Map()
  for (const item of candidates) {
    if (!unique.has(item.code)) unique.set(item.code, item)
    if (unique.size === 12) break
  }
  const items = [...unique.values()]
  if (items.length < 2) return items[0]?.code
  const dialog = $('qrChoices'), map = $('qrMap'), list = $('qrOptions')
  const en = language === 'en'
  $('qrChoiceTitle').textContent = (en ? 'Choose a QR code' : '选择二维码') + ' · ' + items.length
  $('qrChoiceNote').textContent = items.length === 12
    ? t('最多显示 12 个二维码。未找到时，请裁剪图片后重试。')
    : t('选择一个二维码继续，确认前不会访问订阅。')
  map.hidden = !located
  for (const [index, item] of items.entries()) {
    const number = String(index + 1)
    const label = qrLabel(item.code)
    let pos = qrPosition(item)
    if (located && items.some(other => other !== item && qrPosition(other) === pos)) {
      pos = en ? 'Row ' + item.row + ' · No. ' + item.column : '第 ' + item.row + ' 行 · 从左数第 ' + item.column + ' 个'
    }
    const row = elem('button', 'qrOption')
    row.onclick = () => dialog.close(number)
    const info = elem('span', 'qrOptionText')
    const title = elem('strong')
    title.textContent = label
    info.append(title, elem('small', '', pos || t('选择后在本机校验')))
    const arrow = elem('i')
    icon(arrow, 'right')
    row.append(elem('span', 'qrOrdinal', number), info, arrow)
    list.append(row)
    if (located) {
      const pin = elem('button', 'qrPin', number)
      pin.onclick = row.onclick
      pin.setAttribute('aria-label', [number, pos, label].join(' · '))
      pin.style.left = (100 * Math.max(0, Math.min(1, item.x))) + '%'
      pin.style.top = (100 * Math.max(0, Math.min(1, item.y))) + '%'
      map.append(pin)
    }
  }
  dialog.returnValue = ''
  const choice = await new Promise(resolve => {
    dialog.addEventListener('close', () => resolve(dialog.returnValue), {once: true})
    dialog.showModal()
    // Hide the schematic if buttons would overlap, keeping every list row accessible.
    const rects = [...map.children].map(pin => pin.getBoundingClientRect())
    map.hidden = !located || rects.some((r, i) => rects.slice(0, i).some(s =>
      Math.abs(s.x - r.x) < 44 && Math.abs(s.y - r.y) < 44))
  })
  list.replaceChildren()
  map.replaceChildren()
  return items[Number(choice) - 1]?.code
}

async function scanCode(data, ticket) {
  if (!/^data:image\/(png|jpeg|gif|webp);base64,/.test(data))
    throw Error('请选择 PNG、JPEG、GIF 或 WebP 图片')
  const img = new Image()
  await new Promise((resolve, reject) => {
    img.onload = resolve
    img.onerror = () => reject(Error('无法读取二维码图片'))
    img.src = data
  })
  if (ticket !== editorEpoch || page !== 'config') return
  const scale = Math.min(1, 1600 / Math.max(img.naturalWidth, img.naturalHeight))
  const el = document.createElement('canvas')
  const w = (el.width = Math.max(1, Math.round(img.naturalWidth * scale)))
  const h = (el.height = Math.max(1, Math.round(img.naturalHeight * scale)))
  const ctx = el.getContext('2d')
  ctx.fillStyle = 'white'
  ctx.fillRect(0, 0, w, h)
  ctx.drawImage(img, 0, 0, w, h)
  const codes = readQRs(ctx.getImageData(0, 0, w, h).data, w, h)
  if (!codes.length) throw Error('未识别到二维码，请裁剪后重试')
  return codes
}

// The Android preview stays in the native camera window. Only one bounded
// grayscale frame can be pending. No image or QR value goes to a web service.
if (android) {
  window.lumaDecodeQR = (pixels, size, rotation) => {
    if (!qrPending || !readyForQR(qrPending) || size < 128 || size > 720) return null
    const gray = atob(pixels)
    if (gray.length !== size * size) return null
    const data = new Uint8ClampedArray(gray.length * 4)
    for (let i = 0, j = 0; i < gray.length; i++, j += 4) {
      data[j] = data[j + 1] = data[j + 2] = gray.charCodeAt(i)
      data[j + 3] = 255
    }
    const codes = readQRs(data, size, size, rotation)
    return codes.length ? codes : null
  }
}

function readyForQR(origin = 'config') {
  return (
    authorized &&
    page === origin &&
    (origin === 'home' ? mobileApp && !(ios && state.running) :
      origin === 'config' && !$('config').hidden && $('locked').hidden) &&
    !document.querySelector('dialog[open]') &&
    !busy &&
    !$('pull').disabled &&
    !$('save').disabled
  )
}

async function confirmQR(doc, ticket, folder) {
  if (!readyForQR() || editorEpoch !== ticket) return false
  const wasEditing = editing
  const guided = mobileApp && !wasEditing
  text('useQR', guided ? (doc.url ? '确认并读取' : '预览配置') : '填入编辑器')
  const dialog = $('qrDialog')
  const en = language === 'en'
  text(
    'qrSummary',
    doc.url
      ? t('HTTPS 订阅') + ' · ' + new URL(doc.url).host
      : t(doc.format) + ' · ' + t(doc.count + ' 个节点'),
  )
  text(
    'qrNote',
    guided ? (doc.url ? '请核对来源。确认后将访问此地址并读取订阅。' : '仅在本机识别，预览后可选择保存。') :
    wasEditing
      ? '仅在本机识别。填入后会替换编辑器中的订阅地址和内容，原有配置在保存前保持不变。'
      : en
        ? 'Decoded on this device. Review the source before fetching or saving a new profile.'
        : '仅在本机识别。请核对来源，填入新配置后再读取或保存。',
  )
  if (doc.unverified) $('qrNote').prepend(certificateNotice(doc.unverified))
  const accepted = await new Promise((resolve) => {
    dialog.returnValue = ''
    dialog.addEventListener('close', () => resolve(dialog.returnValue === 'use'), { once: true })
    dialog.showModal()
  })
  text('qrSummary', '')
  if (!accepted || ticket !== editorEpoch || !readyForQR() || editing !== wasEditing) return false
  if (wasEditing) return true
  // Opening the editor only after confirmation keeps a cancelled scan on the list.
  return await loadEditor('', false, folder)
}

// Some providers encode an install link. Extract one HTTPS address only.
// Never navigate to the QR payload, run OS handlers, or follow nested schemes.
function qrSource(value) {
  const src = value.trim()
  if (!/^(?:clash|luma):\/\//i.test(src)) return src
  try {
    const u = new URL(src)
    const urls = u.searchParams.getAll('url')
    if (
      u.host === 'install-config' &&
      !u.username &&
      !u.password &&
      (!u.pathname || u.pathname === '/') &&
      urls.length === 1 &&
      /^https:\/\//i.test(urls[0]) &&
      !/[\s\\]/.test(urls[0])
    )
      return urls[0]
  } catch {
    /* invalid wrapper */
  }
  throw Error('二维码中没有可用的节点或 HTTPS 订阅')
}

// Keep the launch page visible until the camera returns usable content.
// Android also needs this origin while decoding frames on the home screen.
let qrPending = ''
async function receiveQR(read, ticket = editorEpoch, folder = '') {
  const origin = page
  if (qrPending || ticket !== editorEpoch || !readyForQR(origin)) return
  qrPending = origin
  clearTimeout(toastTimer)
  $('toast').hidden = true
  try {
    const value = await read(ticket)
    if (!value || ticket !== editorEpoch || !readyForQR(origin)) return
    const selected = await chooseQRResult(value)
    if (!selected || ticket !== editorEpoch || !readyForQR(origin)) return
    const source = qrSource(selected)
    if (origin === 'home') navigate('config')
    if (readyForQR()) await previewImport(source, ticket, true, folder)
  } catch (e) {
    if (ticket === editorEpoch && (page === origin || page === 'config')) {
      if (editing && e.issue) profileEditor.report(e, '')
      else toast(e.message)
    }
  } finally {
    qrPending = ''
  }
}

function decodeQRFile(file, ticket) {
  if (!file.type.match(/^image\/(png|jpeg|gif|webp)$/))
    throw Error('请选择 PNG、JPEG、GIF 或 WebP 图片')
  if (file.size > 2097152) throw Error('图片超过 2 MiB，请裁剪后重试')
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(scanCode(reader.result, ticket))
    reader.onerror = () => reject(Error('无法打开图片'))
    reader.readAsDataURL(file)
  })
}

$('useQR').onclick = () => $('qrDialog').close('use')
let pickerTicket, pickerFolder
$('quickQR').onclick = $('chooseQR').onclick = () => chooseQRCode('')
function chooseQRCode(folder) {
  if (!readyForQR() || qrPending) return
  if (android)
    return receiveQR(async (ticket) => {
      const doc = await call('pickQR')
      if (doc.image) return scanCode(doc.image, ticket)
    }, editorEpoch, folder)
  pickerFolder = folder
  pickerTicket = editorEpoch
  $('qrFile').click()
}
$('qrFile').onchange = () => {
  const file = $('qrFile').files[0]
  $('qrFile').value = ''
  if (file) receiveQR((ticket) => decodeQRFile(file, ticket), pickerTicket, pickerFolder)
  pickerTicket = undefined
}

if (mobileApp) {
  $('setupScan').onclick = () => scanCamera()
  for (const id of ['quickScan', 'scanQR']) {
    $(id).hidden = false
    $(id).onclick = () => scanCamera()
  }
} else {
  // Read only the files supplied with a user paste/drop. Never poll the clipboard.
  const showFile = (files) => {
    if (files.length !== 1) return toast('请一次选择一张二维码图片')
    const file = files[0]
    receiveQR((ticket) => decodeQRFile(file, ticket))
  }
  document.addEventListener('paste', (e) => {
    const files = e.clipboardData?.files
    if (!readyForQR() || !files?.length || !files[0].type.startsWith('image/')) return
    e.preventDefault()
    showFile(files)
  })
  const fileDrag = (e) => Array.from(e.dataTransfer?.types || []).includes('Files')
  const hideDrop = () => {
    $('qrDrop').hidden = true
  }
  document.addEventListener('dragover', (e) => {
    if (!fileDrag(e)) return
    e.preventDefault()
    const available = readyForQR() && !qrPending
    e.dataTransfer.dropEffect = available ? 'copy' : 'none'
    $('qrDrop').hidden = !available
  })
  document.addEventListener('dragleave', (e) => {
    if (!e.relatedTarget) hideDrop()
  })
  window.addEventListener('blur', hideDrop)
  document.addEventListener('dragend', hideDrop)
  document.addEventListener('drop', (e) => {
    hideDrop()
    if (!fileDrag(e)) return
    e.preventDefault()
    if (readyForQR()) showFile(e.dataTransfer.files)
  })
}
