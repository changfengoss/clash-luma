'use strict'
const $ = (id) => document.getElementById(id)
const paths = {
  heart: 'M20.8 4.8a5.5 5.5 0 0 0-7.8 0L12 5.9l-1.1-1.1a5.5 5.5 0 1 0-7.8 7.8L12 21.5l8.8-8.9a5.5 5.5 0 0 0 0-7.8Z',
  folder: 'M3 6a2 2 0 0 1 2-2h5l2 3h7a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z',
  folderPlus: 'M3 6a2 2 0 0 1 2-2h5l2 3h7a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2zM12 10v7m-3.5-3.5h7',
  pin: 'M14 3l7 7-4 1-4 5-1 3-7-7 3-1 5-4zM8 16l-5 5',
  cloud: 'M7 18H6a5 5 0 1 1 .8-9.9 6.5 6.5 0 0 1 12.3 2.1 4 4 0 0 1-1 7.8H17M9 15l3-3 3 3m-3-3v9',
  scan: 'M8 3H5a2 2 0 0 0-2 2v3m13-5h3a2 2 0 0 1 2 2v3M3 16v3a2 2 0 0 0 2 2h3m8 0h3a2 2 0 0 0 2-2v-3M3 12h18M8 8h3m2 8h3',
  picture: 'M5 4h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2zM3 17l6-6 5 5 3-3 4 4M16 8a1 1 0 1 0 0.01 0',
  bell: 'M18 8a6 6 0 0 0-12 0c0 6-3 7-3 9h18c0-2-3-3-3-9M10 21h4',
  star: 'M12 2l3.1 6.4L22 9.5l-5 5 1.2 7L12 18.2l-6.2 3.3 1.2-7-5-5 6.9-1.1Z',
  activity: 'M2 12h5l3-9 4 18 3-9h5',
  journal:
    'M6 3h12a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2zM8 8h8M8 12h8M8 16h4',
  search: 'M17 10a7 7 0 1 1-14 0 7 7 0 0 1 14 0M15 15l6 6',
  sun: 'M17 12a5 5 0 1 1-10 0 5 5 0 1 1 10 0M12 2v2M12 20v2M2 12h2M20 12h2M5 5l1.5 1.5M17.5 17.5 19 19M5 19l1.5-1.5M17.5 6.5 19 5',
  moon: 'M21 13A9 9 0 0 1 11 3 9.2 9.2 0 1 0 21 13Z',
  settings:
    'M9 4l1-2h4l1 2 2 1 2-.3 2 3.5-1.4 1.9v3.8l1.4 1.9-2 3.5-2-.3-2 1-1 2h-4l-1-2-2-1-2 .3-2-3.5 1.4-1.9v-3.8L3 8.2l2-3.5L7 5z M15.4 12a3.4 3.4 0 1 1-6.8 0 3.4 3.4 0 1 1 6.8 0',
  pause: 'M8 5v14M16 5v14',
  play: 'M6 4v16l13-8z',
  layers: 'M12 2 2 7l10 5 10-5z M2 12l10 5 10-5M2 17l10 5 10-5',
  shield: 'M12 2 3 6v5q0 7 9 11 9-4 9-11V6z M8 12l3 3 5-6',
  plus: 'M5 12h14M12 5v14',
  trash: 'M3 6h18M9 6V3h6v3M6 6l1 15h10l1-15M10 10v7m4-7v7',
  edit: 'M3 21l1-5L17 3l4 4L8 20z M14 6l4 4',
  check: 'M4 12l5 5L20 6',
  alert: 'M12 3 2 21h20L12 3zM12 9v5m0 3v.1',
  skipped: 'M5 12h14',
  house: 'M3 10l8-7a1.6 1.6 0 0 1 2 0l8 7v9a2 2 0 0 1-2 2h-5v-7h-4v7H5a2 2 0 0 1-2-2z',
  grid: 'M5 3h3q2 0 2 2v3q0 2-2 2H5q-2 0-2-2V5q0-2 2-2z M16 3h3q2 0 2 2v3q0 2-2 2h-3q-2 0-2-2V5q0-2 2-2z M5 14h3q2 0 2 2v3q0 2-2 2H5q-2 0-2-2v-3q0-2 2-2z M16 14h3q2 0 2 2v3q0 2-2 2h-3q-2 0-2-2v-3q0-2 2-2z',
  bolt: 'M14 2 4 14h7l-1 8 10-12h-7z',
  stop: 'M7 5h10a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2z',
  link: 'M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7-7l-2 2M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7 7l2-2',
  palette: 'M12 2a10 10 0 1 0 0 20c2 0 3-1.8 1.8-3.3C12.4 17 14 15 16 15h2a4 4 0 0 0 4-4C22 6 17.5 2 12 2z M7 13v.2M9 8v.2M14 7v.2M18 10v.2',
  file: 'M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z M14 2v6h6M8 12h8m-8 4h6',
  branches:
    'M6 3a3 3 0 1 0 .01 0 M18 3a3 3 0 1 0 .01 0 M6 15a3 3 0 1 0 .01 0 M6 9v6m12-6q0 4-5 4H6',
  monitor: 'M2 4h20v13H2z M8 21h8m-4-4v4',
  phone: 'M6 2h12v20H6z M11 19h2',
  power: 'M12 2v10M6.2 5.4a9 9 0 1 0 11.6 0',
  down: 'M12 3v17m-7-7 7 7 7-7',
  up: 'M12 21V4M5 11l7-7 7 7',
  sliders: 'M3 7h5m4 0h9M3 17h10m4 0h4M8 5h4v4H8z M13 15h4v4h-4z',
  globe: 'M12 2a10 10 0 1 0 .01 0 M12 2c-5 4-5 16 0 20 5-4 5-16 0-20M2 12h20',
  arrow: 'M5 19 19 5M6 5h13v13',
  right: 'm9 5 7 7-7 7',
  cpu: 'M5 5h14v14H5z M9 9h6v6H9z M9 2v3m6-3v3M9 19v3m6-3v3M2 9h3m-3 6h3m14-6h3m-3 6h3',
  help: 'M12 2a10 10 0 1 0 .01 0 M9 9a3 3 0 1 1 4 3q-1 0-1 2M12 17h.01',
  close: 'M5 5l14 14M5 19 19 5',
  refresh: 'M20 10a8 8 0 1 0 0 5M20 4v6h-6',
  more: 'M5 12h.01M12 12h.01M19 12h.01',
  eye: 'M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12Z M15 12a3 3 0 1 1-6 0 3 3 0 1 1 6 0',
  gauge: 'M3 19a10 10 0 1 1 18 0M12 15l5-6M12 15h.01',
  upload: 'M12 16V3M6 9l6-6 6 6 M3 15v6h18v-6',
}
function icon(el, key) {
  el.innerHTML =
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="' +
    paths[key] +
    '"/></svg>'
}
document.querySelectorAll('[data-i]').forEach((i) => icon(i, i.dataset.i))

// Native bridges return data, never executable configuration text.
const ios = window.webkit?.messageHandlers?.luma
const android = window.LumaNative
const communityAPK = android?.communityBuild?.() === true
const githubChannel = 'https://api.github.com/repos/changfengoss/clash-luma/releases'
const canUpdate = (s) => !!s && !s.store && (communityAPK || (s.desktop && !s.vpn))
let key = ''
if (!ios && !android) {
  key = location.hash.slice(1) || sessionStorage.getItem('key') || ''
  sessionStorage.setItem('key', key)
  history.replaceState(history.state, '', location.pathname)
}
// Distinct request ranges prevent a late native reply from satisfying a
// request in a reloaded WebView.
let sequence = Math.floor(Math.random() * 0x3fffffff) + 1
const pending = new Map()
window.lumaReply = (id, body) => {
  const resolve = pending.get(id)
  if (resolve) {
    pending.delete(id)
    resolve(body)
  }
}
async function call(action, params = {}) {
  const data = JSON.stringify({ action, ...params })
  let value
  if (ios || android) {
    const id = ++sequence
    const reply = await new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        pending.delete(id)
        reject(Error(t('操作超时，请检查 VPN 状态')))
      }, ['downloadUpdate','saveUpdate','checkUpdate','autoCheck'].includes(action) ? 600000 : 90000)
      pending.set(id, (text) => {
        clearTimeout(timer)
        resolve(text)
      })
      if (ios) ios.postMessage({ id, data })
      else android.request(id, data)
    })
    value = JSON.parse(reply)
  } else {
    const response = await fetch('/api', {
      method: 'POST',
      headers: { Authorization: 'Bearer ' + key, 'Content-Type': 'application/json' },
      body: data,
    })
    if (!response.ok) throw Error(t('请通过启动器显示的完整地址打开控制页'))
    value = await response.json()
  }
  if (typeof value?.error === 'string' && value.error) throw Object.assign(Error(t(value.error)), { original: value.error, issue: value.issue })
  return value
}
function canvas(el) {
  const w = el.clientWidth,
    h = el.clientHeight,
    d = Math.min(devicePixelRatio || 1, 2)
  // Avoid reallocating the chart bitmap on each sample.
  if (el.width !== Math.floor(w * d)) el.width = Math.floor(w * d)
  if (el.height !== Math.floor(h * d)) el.height = Math.floor(h * d)
  const c = el.getContext('2d')
  c.setTransform(d, 0, 0, d, 0, 0)
  c.clearRect(0, 0, w, h)
  c.lineWidth = 1
  return { c, w, h }
}
// A fixed seed keeps the mountain silhouettes stable during window resizes.
// The illustration is local and only redrawn when the hero changes size.
function landscape() {
  const { c, w, h } = canvas($('mesh'))
  if (!w || !h) return
  let seed = 23
  const rand = () => (seed = (seed * 16807) % 2147483647) / 2147483647
  const sky = c.createLinearGradient(0, 0, 0, h)
  for (const [y, color] of [[0, '#312b82'], [.31, '#7063dd'], [.56, '#c69ced'],
    [.73, '#ffc4bc'], [.8, '#9388ee'], [1, '#393e94']]) sky.addColorStop(y, color)
  c.fillStyle = sky
  c.fillRect(0, 0, w, h)
  const sun = .56 * w, horizon = .76 * h
  const glow = c.createRadialGradient(sun, .61 * h, 0, sun, .61 * h, .56 * h)
  glow.addColorStop(0, '#ffedbe')
  glow.addColorStop(.27, '#ffbbc0aa')
  glow.addColorStop(1, '#ff80bc00')
  c.fillStyle = glow
  c.fillRect(0, 0, w, h)
  for (let n = 0; n < w / 5; n++) {
    c.fillStyle = 'rgba(255,255,255,' + (.18 + rand() * .66) + ')'
    c.beginPath()
    c.arc(rand() * w, rand() * h * .49, .25 + rand() ** 3, 0, 7)
    c.fill()
  }
  c.fillStyle = '#fff3d6'
  c.beginPath()
  c.arc(sun, .62 * h, h * .049, 0, 7)
  c.fill()
  // The ranges taper toward the pass. Subdivide the slopes for finer ridges.
  function ridge(color, base, peaks, trees = false) {
    const points = []
    function slope(x, y, endX, endY) {
      if (endX - x < 2) return points.push([x, y])
      const midX = (x + endX) / 2
      const midY = (y + endY) / 2 + (rand() - .5) * Math.min(10, (endX - x) * .46)
      slope(x, y, midX, midY)
      slope(midX, midY, endX, endY)
    }
    for (let i = 1; i < peaks.length; i++) {
      const [x, y] = peaks[i - 1], [endX, endY] = peaks[i]
      slope(x * w, y * h, endX * w, endY * h)
    }
    c.fillStyle = color
    c.beginPath()
    c.moveTo(0, base * h)
    for (const [x, y] of points) {
      c.lineTo(x, y)
      if (trees) {
        const height = (3 + rand() ** 3 * 26) * Math.abs(x / w - .56) * 2
        c.lineTo(x + 1, y - height)
        c.lineTo(x + 3, y + 2)
      }
    }
    c.lineTo(w, peaks.at(-1)[1] * h)
    c.lineTo(w, base * h)
    c.fill()
  }
  ridge('#a480cd', .76, [[0,.65],[.35,.46],[.5,.67],[.55,.65],[.62,.7],[.78,.47],[1,.57]])
  ridge('#7868c4', .76, [[0,.57],[.2,.66],[.37,.56],[.55,.74],[.73,.58],[.83,.66],[1,.4]])
  ridge('#514ea8', .76, [[0,.56],[.13,.48],[.34,.68],[.42,.65],[.53,.76],[.68,.7],[1,.52]])
  for (let n = 0; n < w; n++) {
    const depth = rand()
    const x = sun + (rand() - .5) * w * .85
    c.fillStyle = Math.abs(x - sun) < (depth + .4) * 18 ? '#ffe2c4a0' : '#f0ddff42'
    c.fillRect(x, horizon + depth * .24 * h, rand() * 12, .35 + rand() * .75)
  }
  ridge('#353880', 1, [[0,.61],[.29,.74],[.48,.81],[.54,1.2],[.66,.83],[.77,.78],[1,.63]])
  ridge('#212557', 1, [[0,.68],[.26,.8],[.47,.93],[.52,1.25],[.71,.92],[1,.69]], true)
  const shade = c.createLinearGradient(0, 0, w, 0)
  shade.addColorStop(0, '#201b62ee')
  shade.addColorStop(.38, '#292472d8')
  shade.addColorStop(.51, '#29247222')
  shade.addColorStop(.56, '#29247200')
  shade.addColorStop(.82, '#21196160')
  shade.addColorStop(1, '#231e6050')
  c.fillStyle = shade
  c.fillRect(0, 0, w, h)
}
const historyPoints = []
function chart() {
  const { c, w, h } = canvas($('plot'))
  if (!w) return
  // Plot by time, so slower polling cannot turn a 60-second chart into 3 minutes.
  const now = performance.now()
  while (historyPoints.length && now - historyPoints[0][2] > 60000) historyPoints.shift()
  const max = Math.max(1, ...historyPoints.flatMap(([down, up]) => [down, up])) * 1.15
  c.setLineDash([3, 4])
  c.strokeStyle = document.documentElement.classList.contains('dark') ? '#363a53' : '#e4e7f1'
  for (let i = 0; i <= 3; i++) {
    const y = 4 + (i * (h - 8)) / 3
    c.beginPath()
    c.moveTo(0, y)
    c.lineTo(w, y)
    c.stroke()
  }
  c.setLineDash([])
  for (const [n, color] of ['#6656ee', '#28b5aa'].entries()) {
    const grad = c.createLinearGradient(0, 0, 0, h)
    grad.addColorStop(0, color + '40')
    grad.addColorStop(1, color + '04')
    c.beginPath()
    c.moveTo(0, h - 4)
    if (historyPoints.length) c.lineTo(w * (1 - (now - historyPoints[0][2]) / 60000), h - 4)
    for (const point of historyPoints) {
      c.lineTo(w * (1 - (now - point[2]) / 60000), h - 4 - (point[n] / max) * (h - 8))
    }
    c.strokeStyle = color
    c.lineWidth = n ? 1 : 2.2
    c.stroke()
    c.lineTo(w, h)
    c.lineTo(0, h)
    c.closePath()
    c.fillStyle = grad
    c.fill()
  }
}
new ResizeObserver(() => {
  landscape()
  chart()
}).observe($('hero'))
function size(n) {
  let idx = 0
  while (n >= 1024 && idx < 4) {
    n /= 1024
    idx++
  }
  return [n.toFixed(idx ? 1 : 0), ['B', 'KB', 'MB', 'GB', 'TB'][idx]]
}
function duration(seconds) {
  return [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60]
    .map((n) => String(n).padStart(2, '0'))
    .join(':')
}
let page = 'home',
  state,
  busy = false,
  reading = false,
  toastTimer,
  groupKey = '',
  epoch = 0,
  editing = false
function toast(message) {
  const host = document.querySelector('dialog[open]:is(#historyDialog,#layoutDialog,#bulkDialog,#labelDialog)')
  if (host) {
    let msg = host.querySelector('.inlineToast')
    if (!msg) {
      msg = elem('small','inlineToast')
      msg.setAttribute('role','status')
      host.append(msg)
    }
    msg.textContent = t(message)
    clearTimeout(msg.timer)
    msg.timer = setTimeout(() => msg.remove(),3500)
    host.addEventListener('close',()=>msg.remove(),{once:true})
    return
  }
  $('toast').textContent = t(message)
  $('toast').hidden = false
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => ($('toast').hidden = true), 3500)
}
function text(id, value) {
  const el = $(id)
  const next = ['profileName', 'policyName', 'monitorName', 'backupFilename'].includes(id) ? value : t(value)
  if (el.textContent !== next) el.textContent = next
}
const singleProfile = (s) => !!s?.vpn && !s.current
const stoppingRecovery = (s) => !!s?.vpn && s.vpnPhase === 'recovering'
const vpnIssue = (s) => s?.vpn && s.store && !s.running && !stoppingRecovery(s)
  ? (s.vpnIssue || (s.sample ? 'missing' : '')) : ''
function showVPNDetail(s) {
  const issue = vpnIssue(s)
  const online = s.running && !s.linkDown && (!s.vpnPhase || s.vpnPhase === 'online')
  $('vpnDetail').hidden = !s.vpn || (!issue && !online)
  if ($('vpnDetail').hidden) return
  const en = language === 'en'
  const option = $('vpnOptions')
  option.hidden = false
  if (issue) {
    const hints = {
      missing: ['添加含加密节点的订阅或配置文件。Luma 不提供节点。', 'Add a subscription or file with encrypted nodes. Luma supplies no servers.'],
      node: ['请检查节点协议、TLS 设置和外部节点提供器。', 'Check the node protocols, TLS settings and external proxy providers.'],
      route: ['请检查 MATCH 默认线路和全局组，选择加密节点。', 'Check the MATCH rule and GLOBAL group. Select an encrypted node.'],
      invalid: ['请检查配置内容，或切换到其他配置。', 'Review this profile or switch to another.'],
    }
    text('vpnPolicy', issue === 'missing' ? '先添加配置' : '当前配置不可用')
    text('vpnScope', (hints[issue] || hints.invalid)[en ? 1 : 0])
    text('vpnOptions', '切换配置')
    option.hidden = (s.profiles?.length || 0) < 2
    return
  }
  const mode = s.mode === 'direct' ? t('直连模式') : s.mode === 'global' ? t('全局模式') : t('规则分流')
  const policy = s.guard ? (en ? 'Direct blocked' : '阻止内核直连')
    : s.mode === 'global' ? (en ? 'Remote exit' : '远程出口') : t('允许直连')
  text('vpnPolicy', mode + ' · ' + policy)
  text('vpnScope', s.mode === 'direct'
    ? (s.guard ? '内核将阻止直连请求。' : '当前流量直接访问网络，未通过远端节点。')
    : s.mode === 'global' && !s.guard
      ? (en ? 'Traffic handled by Luma uses GLOBAL. ' : '进入内核的流量使用 GLOBAL 组。') + t('系统连接状态不代表远端可用。')
      : t(s.guard ? '仅保护进入内核的流量。' : '规则或回退可能直连。') + (en ? ' ' : '') + t('系统连接状态不代表远端可用。'))
  text('vpnOptions', 'DNS 与隐私')
}
$('vpnOptions').onclick = () => {
  if (vpnIssue(state)) navigate('config')
  else $('openPrivacy').click()
}
function drawRecovery(s) {
  const en = language === 'en'
  const phase = s.vpnPhase || 'idle'
  const settings = $('vpnRecovery')
  settings.hidden = !android
  settings.disabled = s.running || stoppingRecovery(s) || phase === 'connecting'
  settings.setAttribute('aria-checked', String(!!s.recoveryEnabled))
  text(
    'recoveryHint',
    settings.disabled
      ? en
        ? 'Disconnect before changing automatic recovery.'
        : '请先断开 VPN 再修改自动恢复。'
      : en
        ? 'Retry a failed tunnel or a system restart up to 3 times in 10 minutes. Manual stops stay off.'
        : '隧道异常或系统重启服务时，10 分钟内最多重试 3 次。手动断开后不重连。',
  )
  $('hero').dataset.link = phase
  const notes = {
    offline: en
      ? [
          'Offline',
          'Waiting for a network',
          'The VPN stays on. Luma will refresh DNS when a network returns.',
        ]
      : ['等待网络', '暂时没有可用网络', 'VPN 保持开启。网络恢复后会自动刷新 DNS，无需重新连接。'],
    refreshing: en
      ? ['Switching', 'Network changed', 'Refreshing network interfaces and DNS.']
      : ['切换网络中', '网络发生变化', '正在刷新网络接口和 DNS 缓存。'],
    recovering: en
      ? [
          'Reconnecting',
          'Attempt ' + s.recoveryAttempt + ' of 3',
          'Traffic may bypass the VPN during an interruption. Tap Cancel retry to stop.',
        ]
      : [
          '正在重连',
          '第 ' + s.recoveryAttempt + ' 次尝试，共 3 次',
          '中断期间流量可能绕过 VPN。点「取消重连」可停止重试。',
        ],
    failed: en
      ? [
          'Disconnected',
          'VPN interrupted',
          'Check VPN permission, your profile and app selection before trying again.',
        ]
      : ['连接中断', 'VPN 已停止', '请检查 VPN 授权、配置和分应用设置，再手动连接。'],
  }
  $('vpnActivity').hidden = !s.vpn || !s.running || !(s.repairs || s.refreshes)
  if (!$('vpnActivity').hidden)
    text('vpnActivity', en
      ? 'Network refreshes: ' + (s.refreshes || 0) + ' · Tunnel recoveries: ' + (s.repairs || 0)
      : '网络刷新 ' + (s.refreshes || 0) + ' 次 · 隧道恢复 ' + (s.repairs || 0) + ' 次')
  const note = s.vpn && notes[phase]
  $('vpnNotice').hidden = !note
  if (note) {
    if (note[0]) text('status', note[0])
    text('vpnNoticeTitle', note[1])
    text('vpnNoticeBody', note[2])
  }
  if (phase === 'connecting') {
    text('address', '正在等待系统 VPN')
    text('powerText', '连接中…')
    text('status', en ? 'Connecting' : '连接中')
    $('switch').disabled = true
  }
  if (phase === 'failed' && !vpnIssue(s)) text('address', en ? 'Tap Connect VPN to retry' : '点「连接 VPN」重试')
  if (stoppingRecovery(s)) text('address', en ? 'VPN interrupted' : 'VPN 暂时中断')
}
$('unmeteredUpdates').onclick = () => perform('unmeteredUpdates', { enabled: !state.unmeteredOnly })
$('vpnRecovery').onclick = () => perform('vpnRecovery', { enabled: !state.recoveryEnabled })
function show(s, sample = false) {
  if (s.running || s.current !== state?.current || stoppingRecovery(s) || s.vpnPhase === 'connecting') $('startNotice').hidden = true
  if (s.vpn && s.vpnAuthorized == null && !sample) s.vpnAuthorized = state?.vpnAuthorized
  if (s.vpn && state?.vpn && !s.vpnPhase && !sample) {
    for (const k of [
      'vpnPhase',
      'recoveryEnabled',
      'recoveryAttempt',
      'repairs',
      'refreshes',
      'pathStatus',
      'alertsEnabled',
      'alertsBlocked',
      'alwaysOn',
      'lockdown',
      'unmeteredOnly',
      'waitingForUnmetered',
    ])
      s[k] = state[k]
    if (s.running !== state.running) s.vpnPhase = s.running ? 'online' : 'idle'
  }
  if ($('assetDialog').open && state?.current && state.current !== s.current) $('assetDialog').close()
  const single = singleProfile(s)
  const limited = !!ios || single
  $('manualUpdates').hidden = !ios
  $('libraryNote').hidden = !!ios
  $('unmeteredUpdates').hidden = !android
  $('unmeteredUpdates').setAttribute('aria-checked', String(!!s.unmeteredOnly))
  text(
    'unmeteredHint',
    s.waitingForUnmetered
      ? '已暂停订阅和规则集的定时更新，仍可手动刷新。'
      : '按系统标记判断网络费用，仅限制定时更新。',
  )
  $('storeRules').hidden = !s.store
  text('storeRules', '商店版要求加密节点和加密默认线路。直连与直连回退会被拦截，不支持外部节点提供器。')
  if (s.vpn)
    text(
      'privacy',
      !s.protected
        ? '请只导入可信来源。'
        : android && !s.store
          ? '兼容模式 · 配置已在本机加密。明文节点可能暴露流量，请核实来源。'
          : '订阅地址和节点凭据已在本机加密。仅导入可信来源。',
    )
  $('appScope').hidden = !android || single
  document.querySelector('[data-page=policy]').hidden = single
  $('dataTools').hidden = limited
  $('protectionCard').hidden = limited
  $('quickTile').hidden = $('vpnSettings').hidden = !android
  $('guard').disabled = !!s.store || s.running
  $('guard').setAttribute('aria-checked', String(!!s.guard))
  text(
    'guardHint',
    s.store ? '商店版始终开启。仅拦截经过内核的直连与回退，无法保护隧道外的流量。' :
    t(s.guard
      ? '已开启，所有直连规则和直连回退均会被拦截。'
      : '拒绝经过内核的直连，无法保护隧道以外的流量。') +
      (language === 'en' ? ' ' : '') + t(s.running ? '请先断开再修改。' : '对全部配置生效。'),
  )
  $('protectionNote').hidden = s.vpn ? !s.strictDNS : !(s.guard || s.strictDNS)
  text(
    'protectionTitle',
    [s.guard && t('阻止内核直连'), s.strictDNS && t('加密 DNS')].filter(Boolean).join(' · ') +
      (language === 'en' ? (s.running ? ' enabled' : ' on next connection') : (s.running ? ' 已开启' : ' 将在连接后生效')),
  )
  text(
    'protectionText',
    s.guard
      ? s.mode === 'direct'
        ? '当前为直连模式，内核将拦截全部直连。请切换至规则或全局模式。'
        : '直连规则及回退线路将被拦截。请确认已选择远程节点。'
      : '只接管进入 TUN 或 VPN 的常规 DNS 查询。',
  )
  $('login').hidden = s.vpn
  $('updater').hidden = !canUpdate(s)
  $('customChannel').hidden = communityAPK
  const linuxDesktop = s.platform === 'linux' && s.desktop
  if (canUpdate(s) && !updateTimer) {
    updateTimer = setTimeout(checkSavedChannel, 6000)
  }
  $('serviceCard').hidden = !s.desktop
  if (s.desktop && !serviceState && !servicePending && !serviceChecked) readService()
  if (s.desktop && serviceState) drawService(s)
  $('autoLine').hidden = !s.desktop && !(android && !single)
  if (!$('autoLine').hidden) drawStartup(s)
  $('openAssets').hidden = !s.current
  $('openAssets').classList.toggle('hasJob', !!s.geoJob && s.geoJob.phase !== 'done')
  $('assetSummary').textContent = s.geoJob ? assetHeadline(s.geoJob) : 'GeoIP · GeoSite · ASN'
  text('productName', s.vpn ? 'Luma' : 'Luma Desktop')
  for (const b of document.querySelectorAll('.desktopOnly')) b.hidden = limited
  document.body.classList.toggle('desktopApp', !limited)
  $('morePages').hidden = single
  $('connections').disabled = single
  document.querySelector('[data-page=streams]').hidden = single
  setAppearance(s.theme || 'system')
  const proxyIssue = healthPanel.proxyNotice(s)
  $('failure').hidden = !s.warning && !proxyIssue
  text('failure', s.warning || proxyIssue)
  text('profileTab', single ? '配置' : '订阅管理')
  $('access').hidden = s.vpn
  for (const [id, active] of [
    ['system', s.systemProxy],
    ['tun', s.tun],
  ]) {
    $(id).setAttribute('aria-checked', String(!!active))
    $(id).disabled = !s.desktop
    $(id).title = s.desktop ? '' : t('仅 Windows 和 macOS 桌面版可用')
  }
  text(
    'systemHint',
    proxyIssue
      ? '请检查系统代理'
      : s.systemProxy
        ? '已接管 · 127.0.0.1:' + s.port
        : linuxDesktop ? (language === 'en' ? 'GNOME / KDE · System applications' : 'GNOME / KDE · 系统应用') : '为遵循系统设置的应用分流',
  )
  text('tunLabel', s.tunRetry ? '取消 TUN 恢复' : 'TUN 模式')
  text(
    'tunHint',
    s.tunRetry
      ? (language === 'en' ? 'Reconnecting · ' : '正在重连 · ') + s.tunRetry + ' / 3'
      : s.tun
        ? '虚拟网卡运行中 · IPv4 / IPv6'
        : serviceState?.running
          ? '虚拟网卡 · 常驻服务已就绪'
          : serviceState?.installed
            ? '常驻服务不可用，请检查偏好设置'
            : '虚拟网卡 · 需要管理员授权',
  )

  if (!s.running || !state?.running) historyPoints.length = 0
  if (sample && s.running) {
    historyPoints.push([s.down, s.up, performance.now()])
    if (historyPoints.length > 60) historyPoints.shift()
  }
  state = s
  const live = s.running
  text(
    'platform',
    { windows: 'Windows', darwin: 'macOS', linux: 'Linux', ios: 'iOS', android: 'Android' }[
      s.platform
    ] || s.platform,
  )
  text('version', s.version)
  const device = s.vpn ? 'phone' : 'monitor'
  if ($('device').dataset.i !== device) {
    $('device').dataset.i = device
    icon($('device'), device)
  }
  text(
    'kind',
    s.vpn
      ? '系统 VPN'
      : proxyIssue
        ? s.tun
          ? 'TUN 模式'
          : '系统代理待核对'
        : s.tun && s.systemProxy
          ? 'TUN + 系统代理'
          : s.tun
            ? 'TUN 模式'
            : s.systemProxy
              ? '系统代理'
              : '本地代理',
  )
  const issue = vpnIssue(s)
  const sampleOnly = mobileApp && !s.store && !s.running && s.sample && s.profiles?.length === 1 &&
    (!s.vpnPhase || s.vpnPhase === 'idle')
  const onboarding = !single && (issue === 'missing' || sampleOnly)
  $('trySample').hidden = !sampleOnly
  $('hero').toggleAttribute('data-vpn', !!s.vpn)
  text('status', onboarding ? '添加订阅' : s.vpn ? (live ? 'VPN 已连接' : 'VPN 未连接') : live ? '代理已启动' : '代理未启动')
  text(
    'address',
    onboarding ? '请使用可信来源，Luma 不提供节点。' : s.vpn
      ? live
        ? '已运行 ' + duration(s.seconds)
        : issue ? (issue === 'missing' ? '尚无可用配置' : '请检查当前配置') : s.vpnAuthorized === false ? '连接时需授权 VPN' : (language === 'en' ? 'Tap to connect' : '点按连接 VPN')
      : '127.0.0.1:' + s.port + ' · HTTP / SOCKS5',
  )
  $('hero').classList.toggle('live', live)
  const caption = !s.vpn ? (live ? '停止代理' : '启动代理')
    : stoppingRecovery(s) ? '取消重连' : live ? '断开 VPN'
      : issue ? (issue === 'missing' ? '导入配置' : '检查配置') : '连接 VPN'
  const glyph = issue ? 'file' : 'power'
  const buttonIcon = $('switch').querySelector('i')
  if (buttonIcon.dataset.i !== glyph) {
    buttonIcon.dataset.i = glyph
    icon(buttonIcon, glyph)
  }
  text('powerText', caption)
  $('switch').setAttribute('aria-label', t(caption))
  $('switch').disabled = false
  drawRecovery(s)
  showVPNDetail(s)
  $('connection').classList.toggle('withDetail', !$('vpnDetail').hidden)
  $('connection').classList.toggle('withPrivacy', !$('vpnDetail').hidden && !issue)
  $('setupActions').hidden = !onboarding
  if (s.vpn) {
    $('empty').querySelector('h3').textContent = t('连接 VPN 后查看策略组')
    $('locked').querySelector('h3').textContent = $('status').textContent
    $('locked').querySelector('p').textContent = t('请先断开 VPN 再编辑配置。')
  }
  healthPanel.update(s)
  organizer.update(s)
  dashboard.update(s)
  networkTools.update(s)
  mobileFlow.checkPicker(s)
  workbench.update(s, sample)
  text('profileName', s.name)
  text(
    'hint',
    s.sample
      ? '仅供测试，无远程节点'
      : live
        ? s.rules + ' 条规则 · ' + duration(s.seconds)
        : '本机存储',
  )
  text('manageLabel', single ? (live ? '查看策略组' : '管理配置') : '切换配置')
  text('connections', s.connections + ' 个连接')
  for (const id of ['up', 'down']) {
    const [v, u] = size(s[id])
    if ($(id).dataset.rate !== v + u) {
      $(id).dataset.rate = v + u
      $(id).innerHTML = v + ' <small>' + u + '/s</small>'
    }
  }
  for (const id of ['uploaded', 'downloaded']) text(id, size(s[id]).join(' '))
  document.querySelectorAll('[data-mode]').forEach((b) => {
    b.disabled = !!s.guard && b.dataset.mode === 'direct'
    b.title = b.disabled ? t(s.store ? '商店版始终阻止内核直连' : '请先关闭直连保护') : ''
    b.classList.toggle('chosen', s.mode === b.dataset.mode)
    b.setAttribute('aria-pressed', s.mode === b.dataset.mode)
  })
  $('portField').hidden = s.vpn
  $('fileLabel').hidden = false
  text(
    'method',
    s.vpn
      ? '2. 点「保存并连接」或首页电源按钮，允许系统建立 VPN。'
      : linuxDesktop
        ? '2. 电源启动本地代理。GNOME 和 KDE 可开启系统代理。TUN 需先在偏好设置启用 DEB 版服务。按 Ctrl+Q 退出并恢复设置。'
        : s.desktop
        ? '2. 点击电源仅启动本地代理。开启系统代理可接管遵循系统设置的应用。TUN 会申请系统授权，修改路由和 DNS。关闭窗口后仍在后台运行，退出请使用托盘或菜单栏。'
        : '2. 启动后，将需要使用代理的应用指向 127.0.0.1:' +
          s.port +
          '，支持 HTTP 和 SOCKS5。程序不会自动修改系统代理。关闭此页后代理继续运行。',
  )
  if (page === 'home' && (live || !sample || $('plot').dataset.live !== 'false')) {
    chart()
    $('plot').dataset.live = String(live)
  }
  if (page === 'nodes') renderGroups()
  if (page === 'preferences') {
    const count = s.profiles.filter((p) => p.hours > 0).length
    text(
      'scheduleSummary',
      count
        ? '已为 ' + count + ' 份订阅开启 · 仅在 Luma 运行时更新'
        : '前往订阅管理，按订阅设置更新间隔',
    )
    text('buildInfo', '1.1.0-beta.29 (46) · mihomo ' + s.version)
  }
  if (!limited || (ios && !single && page === 'streams')) loadActivity()
  if (profileMenu.open && (page !== 'config' || single || editing || (limited && live)))
    profileMenu.close()
  if (page !== 'config' || single || editing || (limited && live)) folderTools.suspend()
  if (page === 'config') {
    workshop.sync(s)
    $('cancelEdit').hidden = single
    const canStart = !!s.current && !live && !stoppingRecovery(s) && s.vpnPhase !== 'connecting'
    $('saveStart').hidden = !canStart
    if (!$('saveStart').disabled) text('saveStart', s.vpn ? '保存并启动 VPN' : '保存并启动本地代理')
    $('save').classList.toggle('primary', !canStart)
    $('save').classList.toggle('secondary', canStart)
    const locked = limited && live
    $('locked').hidden = !locked
    if (ios) text('stopFirst', '断开并管理配置')
    $('library').hidden = single || editing || locked
    $('editor').hidden = locked || (!single && !editing)
    if (single) {
      if (s.protected) text('privacy', '保存将替换当前配置，订阅和凭据在本机加密。')
      if (!live && !editing) loadEditor()
    } else if (!editing && !locked) renderLibrary()
  }
  if (mobileApp) mobileFlow.update(s)
}
// The core chooses the official URLs and resolves a node name against the
// same profile revision. TUN may enable additional DNS rules.
async function prepareGeo(justSaved, forTun) {
  text('startNotice', justSaved ? '配置已保存，正在检查地区数据…' : '正在检查地区数据…')
  $('startNotice').hidden = false
  const plan = await call('geoPlan', { id: state.current, forTun })
  if (plan.id !== state.current) throw Error('配置已更新，请重新启动并选择下载方式')
  if (!plan.files.length) return true
  if (!nativeVisible || document.hidden) return false
  $('startNotice').hidden = true
  const dialog = $('geoDialog'), picker = $('geoNode'), filter = $('geoFilter')
  const en = language === 'en'
  let viaNode = plan.nodes.length > 0, running = false, job = '', complete = false
  text('geoIntro', '启动前需从 GitHub 下载以下文件。已下载且有效的文件会自动复用。')
  $('geoFiles').replaceChildren(...plan.files.map((name) => {
    const item = document.createElement('span')
    const saved = plan.partial?.[name]
    item.textContent = !saved ? name : name + (en ? ' · Resume ' : ' · 可续传 ') + bytes(saved)
    return item
  }))
  filter.hidden = plan.nodes.length < 10
  filter.value = ''
  function update() {
    $('geoViaNode').disabled = running || !plan.nodes.length
    $('geoDirect').disabled = running || !plan.direct
    $('geoViaNode').setAttribute('aria-pressed', String(viaNode))
    $('geoDirect').setAttribute('aria-pressed', String(!viaNode && plan.direct))
    $('geoPicker').hidden = !viaNode
    picker.disabled = filter.disabled = running
    $('geoConfirm').disabled = running || (viaNode ? !picker.value : !plan.direct)
    $('geoMeter').hidden = !running
    text('geoConfirm', running ? '正在下载…' : '下载并继续启动')
    text('geoHint', !plan.nodes.length
      ? plan.direct ? '没有可独立连接的本地节点，可使用当前网络下载。' : '没有可用节点，直连保护已开启。请换用包含独立节点的配置。'
      : viaNode ? (plan.direct ? '仅本次下载使用所选节点，可能消耗订阅流量。失败后不会自动直连。' :
        '直连保护已开启。仅本次下载使用所选节点，可能消耗订阅流量。')
      : '通过当前网络直接下载，仅影响本次地区数据下载。')
  }
  function populate() {
    const query = filter.value.trim().toLowerCase()
    const selected = picker.value || plan.preferred
    const matches = plan.nodes.filter((name) => name.toLowerCase().includes(query))
    picker.replaceChildren(...matches.map((name) => new Option(name, name)))
    if (matches.includes(selected)) picker.value = selected
    if (!matches.length) picker.add(new Option(t('没有匹配的节点'), ''))
    update()
  }
  let samples = [], lastByteAt = 0, currentFile = ''
  function fileProgress(s) {
    if (!s.file) return ''
    const pct = s.total > 0 ? ' · ' + Math.min(100, Math.floor(100 * s.received / s.total)) + '%' : ''
    return s.index + '/' + s.count + ' · ' + s.file + pct
  }
  function progress(s) {
    const bar = $('geoBar')
    if (s.total > 0) {
      bar.max = s.total
      bar.value = s.received
    } else bar.removeAttribute('value')
    const downloading = s.phase === 'downloading'
    const now = performance.now()
    if (!downloading || currentFile !== s.file) {
      samples = []
      lastByteAt = now
      currentFile = s.file
    }
    const stage = downloading ? (s.offset ? t('已从断点继续') : '') :
      s.phase === 'retrying' ? t('连接中断，正在尝试续传…') :
      s.phase === 'verifying' ? t('正在校验文件…') : t('正在连接…')
    $('geoProgress').textContent = [fileProgress(s), stage].filter(Boolean).join(' · ')
    $('geoTransfer').hidden = !downloading
    if (!downloading) return
    // Measure recent received bytes over the actual polling interval. A
    // backgrounded WebView may receive replies much less often than 350 ms.
    if (!samples.length || s.received > samples[samples.length - 1].received) lastByteAt = now
    samples.push({ at: now, received: s.received })
    while (samples.length > 1 && now - samples[0].at > 5000) samples.shift()
    const elapsed = (now - samples[0].at) / 1000
    const idle = Math.floor((now - lastByteAt) / 1000)
    let detail = ''
    if (idle >= 5) {
      detail = en ? 'No data for ' + idle + 's' : '已 ' + idle + ' 秒未收到数据'
    } else if (elapsed >= 1) {
      detail = bytes((s.received - samples[0].received) / elapsed) + '/s'
    }
    const amount = bytes(s.received) + (s.total > 0 ? ' / ' + bytes(s.total) : '')
    $('geoTransfer').textContent = [amount, detail].filter(Boolean).join(' · ')
  }
  function cancel() {
    if (job) call('geoCancel', { id: job }).catch(() => {})
    job = ''
  }
  $('geoDirect').onclick = () => { viaNode = false; update() }
  $('geoViaNode').onclick = () => { viaNode = true; update() }
  filter.oninput = populate
  picker.onchange = update
  picker.replaceChildren()
  populate()
  sheetMessage('geoIssue')
  let closed = false, failure
  $('geoConfirm').onclick = async () => {
    if (running || closed) return
    running = true
    sheetMessage('geoIssue')
    progress({ phase: 'connecting', received: 0 })
    update()
    try {
      let s = await call('geoBegin', {
        id: plan.id, revision: plan.revision, forTun,
        group: viaNode ? 'node' : 'direct', value: viaNode ? picker.value : '',
      })
      job = s.id
      if (closed || !dialog.open) return cancel()
      while (dialog.open && !closed) {
        if (s.phase === 'done') {
          complete = true
          job = ''
          dialog.close()
          return
        }
        if (s.phase === 'failed') {
          const error = Error(s.message)
          error.progress = fileProgress(s)
          throw error
        }
        if (s.phase === 'cancelled') return dialog.close()
        progress(s)
        await new Promise((resolve) => setTimeout(resolve, 350))
        if (closed || !dialog.open) return
        s = await call('geoStatus', { id: job })
      }
    } catch (e) {
      cancel()
      if (closed || !dialog.open) return
      if ((e.original || e.message) === '配置已更新，请重新启动并选择下载方式') {
        failure = e
        dialog.close()
        return
      }
      running = false
      update()
      const tip = (e.original || e.message) !== '地区数据下载失败，请检查网络后重试' ? '' :
        en ? ' Choose another route or retry.' : '。可切换线路或重试。'
      sheetMessage('geoIssue', [e.progress, t(e.message) + tip].filter(Boolean).join(' · '))
    }
  }
  return new Promise((resolve, reject) => {
    dialog.onclose = () => {
      closed = true
      cancel()
      picker.replaceChildren()
      filter.value = ''
      dialog.onclose = filter.oninput = picker.onchange = null
      $('geoConfirm').onclick = $('geoDirect').onclick = $('geoViaNode').onclick = null
      if (failure) reject(failure)
      else resolve(complete)
    }
    dialog.showModal()
  })
}
function savedNotice() {
  return state.vpn ? '配置已保存，请在概览启动 VPN' : '配置已保存，请在概览启动本地代理'
}
async function perform(action, params = {}, message = '', justSaved = false) {
  if (busy) return
  busy = true
  epoch++
  $('switch').disabled = true
  for (const id of ['tun', 'system']) $(id).disabled = true
  if (action === 'system' || action === 'tun') {
    text(action + 'Hint', params.enabled ? '正在启用，请确认系统授权…' : '正在还原网络设置…')
  }
  if (action === 'start' || action === 'stop')
    text('powerText', state?.vpn ? (action === 'start' ? '连接中…' : '断开中…') :
      action === 'start' ? '启动中…' : '停止中…')
  const checkGeo = state?.current && (action === 'start' ||
    (params.enabled && (action === 'tun' || (action === 'system' && !state.running))))
  try {
    if (checkGeo) {
      if (action === 'start' && state.vpn) $('toast').hidden = true
      if (!(await prepareGeo(justSaved, action === 'tun')) || !nativeVisible || document.hidden) {
        $('startNotice').hidden = true
        show(state)
        if (justSaved) toast(savedNotice())
        return false
      }
      text('startNotice', state.vpn && state.vpnAuthorized === false
        ? (justSaved ? '配置已保存，正在申请 VPN 授权并加载规则…' : '正在申请 VPN 授权并加载规则…')
        : (justSaved ? '配置已保存，正在加载规则…' : '正在加载规则…'))
      $('startNotice').hidden = false
    }
    const s = await call(action, params)
    show(s)
    if (message && !(action === 'start' && s.vpn && !s.sample)) toast(message)
    return true
  } catch (e) {
    if (state) show(state)
    if (checkGeo) {
      $('startNotice').textContent = (justSaved ? t('配置已保存。') + ' ' : '') + t(e.message)
      $('startNotice').hidden = false
      if (action === 'start' && state.vpn && !state.running && !stoppingRecovery(state)) {
        const retry = elem('button', 'link', vpnIssue(state) ? '检查配置' : '重试连接')
        retry.onclick = () => $('switch').click()
        $('startNotice').append(retry)
      }
    }
    if (action === 'mode' && (e.original || e.message).includes('无法确定全局出口')) {
      if (!state?.running) {
        toast(language === 'en' ? 'Connect in Rule mode, then choose a remote exit in GLOBAL.' : '请先用规则模式连接，再到节点页的 GLOBAL 组选择远程出口。')
        return false
      }
      resetNodeFilters()
      navigate('nodes')
      groupExpansion.set('GLOBAL', true)
      groupKey = ''
      renderGroups()
      const target = [...$('groups').children].find(card => card.dataset.group === 'GLOBAL')
      target?.scrollIntoView({ block: 'center' })
      target?.querySelector('.groupLine')?.focus({ preventScroll: true })
    }
    if (['appendNodes', 'createInbox', 'folder'].includes(action)) throw e
    if (editing && (action === 'save' || action === 'add')) {
      if (mobileFlow.reviewing()) mobileFlow.reviewError(e, false)
      else profileEditor.report(e, params.profile.url && !params.profile.yaml.trim() ? 'url' : 'yaml')
      return false
    }
    if (action === 'refresh') toast(t('刷新失败，已保留原配置') + ' · ' + t(e.message))
    else if (!(checkGeo && action === 'start' && state.vpn && page === 'home')) toast(e.message)
    return false
  } finally {
    busy = false
    schedulePoll()
  }
}
async function poll() {
  if (!authorized || busy || reading || document.hidden || !nativeVisible) return
  const ticket = epoch
  reading = true
  try {
    const previous = state
    let s = await call('state', previous?.nodeVersion ? { nodeVersion: previous.nodeVersion } : {})
    if (ticket !== epoch) return
    if (s.vpnTransition) {
      // iOS may have no provider to query during a system-initiated transition.
      text('status', s.vpnTransition === 'disconnecting' ? '断开中…'
        : s.vpnTransition === 'reasserting' ? '正在重连' : '连接中…')
      text('address', '正在等待系统 VPN')
      text('powerText', '请稍候')
      $('hero').classList.remove('live')
      $('switch').disabled = $('vpnDetail').hidden = $('vpnNotice').hidden = true
      mobileFlow.suspend()
      dashboard.clearExit()
      return
    }
    if (s.nodesUnchanged) {
      // Bind replies to the exact snapshot that requested the delta. A
      // changed provider, session or profile always gets a full refresh.
      if (s.nodeVersion && s.nodeVersion === previous?.nodeVersion &&
          s.current === previous.current && s.groups.length === previous.groups.length &&
          s.groups.every((g, i) => g.name === previous.groups[i].name)) {
        s.groups.forEach((g, i) => { g.nodes = previous.groups[i].nodes })
      } else s = await call('state')
    }
    if (ticket === epoch) {
      mobileFlow.resume()
      show(s, true)
      // Restore only the active tab after a language reload, never editor data.
      if (!previous && history.state?.languagePage) {
        const target = history.state.languagePage
        history.replaceState(null, '')
        if (pages.some(b => !b.hidden && b.dataset.page === target)) navigate(target)
      }
    }
  } catch (e) {
    if (ticket !== epoch) return
    $('failure').hidden = false
    text('failure', '无法读取内核状态。' + e.message)
    $('switch').disabled = true
    text('status', '状态未知')
    mobileFlow.closePicker()
    if (ios || android) {
      $('vpnDetail').hidden = $('vpnNotice').hidden = true
      $('hero').classList.remove('live')
      text('address', '正在等待系统 VPN')
      mobileFlow.suspend()
      dashboard.clearExit()
    }
  } finally {
    reading = false
  }
}
function elem(tag, cls, value) {
  const el = document.createElement(tag)
  if (cls) el.className = cls
  if (value !== undefined)
    el.textContent =
      [
        'inUse',
        'source',
        'eventText',
        'overrideField',
        'monitorTag',
        'scheduleNote',
        'retryNote',
        'usageLabel',
        'muted',
      ].includes(cls) || cls?.startsWith('level ')
        ? t(value)
        : value
  return el
}
let favoritesOnly = false
let regionMode = true,
  nodeProfile,
  regionOptions = ''
const folded = new Set()
for (const [toggle, panel] of [['nodeOptions', 'nodeBody'], ['profileOptions', 'library']]) {
  $(toggle).onclick = () => {
    const expanded = $(panel).classList.toggle('optionsOpen')
    $(toggle).setAttribute('aria-expanded', String(expanded))
  }
}
function arrange(regional) {
  regionMode = regional
  $('byRegion').setAttribute('aria-pressed', String(regional))
  $('bySource').setAttribute('aria-pressed', String(!regional))
  renderGroups()
}
$('byRegion').onclick = () => arrange(true)
$('bySource').onclick = () => arrange(false)
$('regionFilter').onchange = () => renderGroups()
$('searchNodes').oninput = () => renderGroups()
$('onlyStars').onclick = () => {
  favoritesOnly = !favoritesOnly
  renderGroups()
}
$('clearNodes').onclick = () => {
  favoritesOnly = false
  $('regionFilter').value = ''
  $('nodeFilter').value = ''
  $('searchNodes').value = ''
  renderGroups()
}
function regionBlock(group, code, items) {
  const slot = JSON.stringify([group.name, code])
  const block = elem('details', 'regionBlock')
  block.open = !folded.has(slot)
  const summary = elem('summary')
  const active = items.some((n) => n.name === group.current)
  summary.append(
    elem('span', 'regionCode', { '?': '…', '-': '◇' }[code] || code),
    elem('strong', '', LumaRegions.label(code)),
    elem('span', 'regionCount', String(items.length)),
  )
  if (active) summary.append(elem('span', 'regionActive', language === 'en' ? 'Selected' : '当前选择'))
  const list = elem('div', 'nodeList')
  block.append(summary, list)
  block.ontoggle = () => {
    if (!block.isConnected) return
    if (block.open) folded.delete(slot)
    else folded.add(slot)
  }
  return { block, list }
}
let testTarget
function openSpeed(group) {
  if (state.speed?.running) return toast('已有下载测试正在进行')
  testTarget = { id: state.current, group: group.name }
  const nodes = $('speedNode')
  nodes.replaceChildren()
  for (const n of group.nodes) {
    if (n.eligible) nodes.add(new Option(n.name, n.name, false, n.name === group.current))
  }
  $('speedDialog').showModal()
}
$('startSpeed').onclick = async () => {
  $('speedDialog').close()
  if (
    await perform('speed', {
      ...testTarget,
      value: $('speedNode').value,
      mib: Number($('speedSize').value),
      enabled: true,
    })
  )
    $('speedNote').scrollIntoView({ block: 'nearest' })
}
$('stopSpeed').onclick = () =>
  perform('cancelSpeed', {}, state.speed?.running ? '已取消下载测试' : '')
function drawSpeed(s) {
  $('speedNote').hidden = !s
  if (!s) return
  text('speedTitle', s.node + ' · ' + (s.rate ? size(s.rate).join(' ') + '/s' : t(s.message)))
  $('speedProgress').max = s.limit
  $('speedProgress').value = s.received
  text(
    'speedStatus',
    t(s.running && s.received ? '下载中' : s.message) +
      ' · ' +
      (s.received / 1048576).toFixed(2) +
      ' / ' +
      s.limit / 1048576 +
      ' MiB',
  )
  text('stopSpeed', s.running ? '取消' : '收起')
}
const groupExpansion = new Map()
const expandedTools = new Set()
function resetNodeFilters() {
  favoritesOnly = false
  folded.clear()
  $('searchNodes').value = ''
  $('regionFilter').value = ''
  $('nodeFilter').value = ''
}
let resultLimit = 72, resultKey = ''
function showDelay(el, ms) {
  el.classList.remove('slow', 'fast', 'medium')
  el.textContent = ms > 0 ? ms + ' ms' : t('失败')
  el.classList.add(ms <= 0 ? 'slow' : ms < 300 ? 'fast' : 'medium')
}
function delayOf(name, job) {
  const value = job?.times?.[name]
  const current = typeof value === 'number' ? value : undefined
  return job?.running ? current : organizer.mark(name).delay ?? current
}
$('testAll').onclick = () => {
  const id = state.current
  if (state.batch?.all && state.batch.running)
    return perform('cancelBatch', { id, target: 'all' }, '已停止测速')
  $('toast').hidden = true
  return perform('batch', { id, target: state.running ? 'all' : 'inline' })
}
$('latencyMore').onclick = () => {
  resultLimit += 72
  drawLatency()
}
$('latencyReport').ontoggle = () => {
  if ($('latencyReport').open) drawLatency()
}
function drawLatency() {
  const en = language === 'en'
  const online = state.running
  const profile = state.profiles?.find(p => p.id === state.current)
  const available = !!state.current && (online || !!state.batch?.folder || !(state.sample || profile?.sample))
  const job = state.batch?.all ? state.batch : null
  const testing = !!job?.running
  const button = $('testAll'), report = $('latencyReport')
  $('empty').hidden = online || available
  $('latencyHead').hidden = !online && !available
  $('nodeOptions').hidden = $('refresh').hidden = !online
  if (!online) $('groupCount').textContent = profile?.name || state.name || ''
  button.hidden = !available
  let block = ''
  if (state.linkDown) block = '等待网络恢复'
  else if (state.speed?.running) block = '请先停止下载测速'
  else if ((online && state.monitor) || state.batch?.running || state.batch?.auto)
    block = '请先停止当前测速或智能选路'
  button.disabled = !testing && !!block
  const actionLabel = t(testing ? '取消测速' : '测试全部节点延迟')
  button.title = testing ? actionLabel : actionLabel + ' · www.gstatic.com'
  button.setAttribute('aria-label', actionLabel)
  if (button.classList.contains('testing') !== testing) {
    button.classList.toggle('testing', testing)
    icon(button.querySelector('i'), testing ? 'stop' : 'bolt')
  }
  $('latencyHint').hidden = !available || (!!job && !button.disabled)
  text('latencyHint', button.disabled ? block : online
    ? '通过各节点访问 www.gstatic.com，不切换线路。'
    : '无需连接即可通过独立节点访问 www.gstatic.com 测速。使用外部提供器或链式节点时，请先连接。')
  if (!job) {
    report.hidden = true
    report.open = false
    resultKey = ''
    resultLimit = 72
    $('latencyResults').replaceChildren()
    return
  }
  if (report.hidden) report.open = !online || !!job.folder
  report.hidden = false
  const times = job.times || {}, names = Object.keys(times)
  const ok = names.filter(n => times[n] > 0).length
  const failed = names.length - ok
  const parts = [testing ? (en ? 'Tested ' : '已测 ') + names.length + ' / ' + job.total :
    (en ? 'Results · ' + ok + ' passed' : '测速结果 · ' + ok + ' 可用')]
  if (failed) parts.push(en ? failed + ' failed' : failed + ' 失败')
  if (job.fastest) parts.push((en ? 'Best ' : '最快 ') + times[job.fastest] + ' ms')
  if (job.folder) parts.unshift(folderTools.name(job.folder))
  text('latencyStatus', parts.join(' · '))
  $('latencyProgress').hidden = !testing
  $('latencyProgress').max = job.total
  $('latencyProgress').value = names.length
  if (!report.open) return
  const key = JSON.stringify([state.current, job.inline, times, testing, resultLimit, language])
  if (resultKey === key) return
  resultKey = key
  const list = $('latencyResults')
  list.replaceChildren()
  // Keep the original order while offline probes arrive. Rank a finished
  // round only once so rows do not jump underneath a moving finger.
  const rows = testing && job.inline ? job.inline : names
  const rank = n => times[n] > 0 ? times[n] : Infinity
  if (!testing) rows.sort((a, b) => rank(a) - rank(b))
  for (const name of rows.slice(0, resultLimit)) {
    const row = elem('div', 'latencyRow')
    const value = elem('span', 'delayValue', '…')
    if (typeof times[name] === 'number') showDelay(value, times[name])
    row.append(elem('span', '', name), value)
    list.append(row)
  }
  $('latencyMore').hidden = rows.length <= resultLimit
  text('latencyMore', (en ? 'Show more' : '加载更多') + ' · ' + resultLimit + ' / ' + rows.length)
}
function groupLine(group, matches, opened, byName) {
  const button = elem('button', 'groupLine')
  button.setAttribute('aria-expanded', String(opened))
  const label = elem('span', 'groupLabel')
  const count = matches.length === group.nodes.length ? matches.length : matches.length + '/' + group.nodes.length
  const countText = language === 'en' ? count + (count === 1 ? ' item' : ' items') : count + ' 项'
  const info = elem('small')
  let leaf = group.current
  const seen = new Set()
  while (byName.has(leaf) && !seen.has(leaf)) {
    seen.add(leaf)
    leaf = byName.get(leaf).current
  }
  const ms = leaf && delayOf(leaf, state.batch)
  const context = opened || matches.length !== group.nodes.length || typeof ms !== 'number' ? countText : ''
  info.textContent = [group.kind, context].filter(Boolean).join(' · ')
  if (typeof ms === 'number') {
    const delay = elem('span', 'delayValue')
    showDelay(delay, ms)
    info.append(delay)
  }
  label.append(elem('strong', '', group.name), info)
  const arrow = elem('i')
  icon(arrow, 'right')
  const current = group.current || ''
  button.title = [group.name, current].filter(Boolean).join(' · ')
  button.append(label, elem('span', 'groupCurrent', organizer.label(current).alias || current), arrow)
  button.onclick = () => {
    const index = [...$('groups').children].indexOf(button.parentElement)
    groupExpansion.set(group.name, !opened)
    groupKey = ''
    renderGroups()
    $('groups').children[index]?.querySelector('.groupLine').focus({ preventScroll: true })
  }
  return button
}
const nodePages = new Map()
let nodePageFilter = ''
function renderGroups() {
  drawSpeed(state.speed)
  drawLatency()
  $('nodeBody').hidden = !state.running
  if (!state.running) {
    groupKey = ''
    return
  }
  text(
    'nodeTip',
    state.mode === 'direct'
      ? '当前为直连模式，切换节点不影响流量。'
      : state.mode === 'global'
        ? '当前为全局模式，请选择 GLOBAL 的出口。'
        : '',
  )
  $('nodeTip').hidden = !$('nodeTip').textContent
  organizer.prepareNodes(state)
  const identity = state.current || state.name
  if (identity !== nodeProfile) {
    nodeProfile = identity
    resetNodeFilters()
  }
  const query = $('searchNodes').value.trim().toLowerCase()
  let filter = $('regionFilter').value
  const primary = (state.mode === 'global' && state.groups.some(g => g.name === 'GLOBAL'))
    ? 'GLOBAL' : healthPanel.routeGroup(state)?.name
  const pageFilter = JSON.stringify([identity, state.mode, state.vpnRoute, primary, state.nodeVersion, query, filter, regionMode, favoritesOnly, $('nodeFilter').value])
  if (pageFilter !== nodePageFilter) {
    nodePageFilter = pageFilter
    nodePages.clear()
    groupExpansion.clear()
    expandedTools.clear()
  }
  const data = JSON.stringify([
    pageFilter,
    state.nodeVersion ? [state.nodeVersion, state.groups.map(g => [g.name, g.kind, g.current, g.selectable])] : state.groups,
    state.batch,
    !!state.speed?.running,
    state.monitor,
    state.monitors,
    state.recheck,
    state.linkDown,
    query,
    filter,
    regionMode,
    favoritesOnly,
    state.favorites,
    state.layout,
    state.labels,
    $('nodeFilter').value,
  ])
  if (data === groupKey) return
  groupKey = data
  const starred = new Set(state.favorites || [])
  $('onlyStars').setAttribute('aria-pressed', String(favoritesOnly))
  $('monitorNote').hidden = !state.monitor
  if (state.monitor) {
    const w = state.monitor, en = language === 'en'
    const mode = { quality: '综合评分', fastest: '最低延迟', stable: '稳定优先' }[w.strategy] || '故障切换'
    $('monitorGroup').textContent = [t(mode), w.region && [w.region,...(w.extraRegions || [])].map(code => LumaRegions.label(code)).join(' / '), w.group].filter(Boolean).join(' · ')
    const next = state.linkDown ? t('等待网络恢复') :
      state.recheck ? (en ? 'Retry after ' + state.recheck + 's' : state.recheck + ' 秒后复测') :
        state.batch?.minutes ? t(state.batch.running ? '正在检测' : state.batch.message) : t('策略组或指定地区暂无可测节点')
    $('monitorStatus').textContent = (en ? 'Every ' + w.minutes + ' min' : '每 ' + w.minutes + ' 分钟') + ' · ' + next
  }
  const watches = state.monitors || (state.monitor ? [state.monitor] : [])
  drawWatchList(watches)
  text('groupCount', state.groups.length + ' 个策略组')
  $('groups').replaceChildren()
  const codes = new Map()
  for (const group of state.groups)
    for (const node of group.nodes) {
      if (!codes.has(node.name)) codes.set(node.name, LumaRegions.of(node))
    }
  const count = [...codes].filter(([name, code]) => code !== '-' && starred.has(name)).length
  $('onlyStars').querySelector('span').textContent = t('收藏') + ' ' + count
  $('noNodes').querySelector('h3').textContent =
    favoritesOnly && !count ? '点击节点旁的星标添加收藏' : '没有匹配的节点'
  const rank = (c) => (c === '-' ? 2 : c === '?' ? 1 : 0)
  const available = [...new Set(codes.values())].sort((a, b) => rank(a) - rank(b))
  const options = JSON.stringify(available)
  if (options !== regionOptions) {
    regionOptions = options
    $('regionFilter').replaceChildren(
      new Option(t('全部地区'), ''),
      ...available.map((c) => new Option(LumaRegions.label(c), c)),
    )
    if (!available.includes(filter)) filter = ''
    $('regionFilter').value = filter
  }
  $('nodeOptions').classList.toggle('filtered', !!filter || !!$('nodeFilter').value)
  const byName = new Map(state.groups.map(g => [g.name, g]))
  const filtered = !!(filter || query || favoritesOnly || $('nodeFilter').value)
  let visible = 0
  const ordered = primary ? [byName.get(primary), ...state.groups.filter(g => g.name !== primary)] : state.groups
  for (const group of ordered) {
    const matches = group.nodes.filter((n) => {
      const code = codes.get(n.name)
      return (
        organizer.matches(n) &&
        (!favoritesOnly || (n.eligible && starred.has(n.name))) &&
        (!filter || filter === code) &&
        (!query ||
          [group.name, n.name, code, LumaRegions.label(code), organizer.label(n.name).alias || '', organizer.label(n.name).note || ''].some((x) =>
            x.toLowerCase().includes(query),
          ))
      )
    })
    organizer.sort(matches, codes, starred)
    const currentJob =
      state.batch?.group === group.name && (state.batch.running || state.batch.auto)
    if (!matches.length && !currentJob && (query || filter || favoritesOnly || $('nodeFilter').value)) continue
    visible += matches.length
    const card = elem('article')
    card.dataset.group = group.name
    const opened = groupExpansion.get(group.name) ?? (filtered || currentJob || primary === group.name || state.groups.length === 1)
    const line = groupLine(group, matches, !!opened, byName)
    if (group.name === primary) {
      const detail = line.querySelector('small')
      detail?.prepend(language === 'en' ? 'Default route · ' : '默认出口 · ')
    }
    card.append(line)
    $('groups').append(card)
    if (!opened) continue
    card.classList.add('expandedGroup')
    const watchForGroup = watches.find(w => w.group === group.name)
    const batch = state.batch?.group === group.name ? state.batch : null
    const tools = elem('div', 'probeTools')
    const extra = elem('div', 'extraTools')
    const fresh = group.nodes.some((n) => n.eligible)
    if (fresh) {
      const subset = matches.filter(n => n.eligible)
      if (state.current && subset.length) extra.append(profileAction('secondary bulkNodes', '批量管理', '', () => organizer.bulk(group, subset)))
      if (watchForGroup) {
        extra.append(profileAction('secondary watchProbe', '调整选路', '', () => openMonitor(group)))
      } else if (batch?.running || batch?.auto) {
        const stop = profileAction(
          'secondary stopProbe',
          batch.auto ? '停止优选' : '取消测速',
          '',
          () => perform('cancelBatch', {}, '已停止测速'),
        )
        tools.append(stop)
      } else {
        const blocked = !!state.batch?.running || !!state.batch?.auto || !!state.monitor
        if (group.selectable && state.current) {
          const watch = profileAction('secondary watchProbe', '智能选路', '', () => openMonitor(group))
          watch.disabled = !!(state.batch?.running && !state.batch?.minutes) || !!state.batch?.auto || watches.length >= 6
          extra.append(watch)
        }
        if (state.current) {
          const start = profileAction('secondary startProbe', '测本组', 'bolt', () =>
            perform('batch', { group: group.name, enabled: false }))
          start.disabled = blocked || !!state.linkDown
          tools.append(start)
        }
      }
      if (state.current) {
        const speed = profileAction('secondary speedProbe', '下载测速', '', () => openSpeed(group))
        speed.disabled = !!state.speed?.running || !!state.batch?.running
        extra.append(speed)
      }
      if (extra.childElementCount) {
        const more = profileAction('secondary groupMore', language === 'en' ? 'More group actions' : '更多分组操作', 'more', () => {
          if (extra.hidden) expandedTools.add(group.name)
          else expandedTools.delete(group.name)
          extra.hidden = !extra.hidden
          more.setAttribute('aria-expanded', String(!extra.hidden))
        })
        extra.hidden = !expandedTools.has(group.name)
        more.setAttribute('aria-expanded', String(!extra.hidden))
        tools.append(more, extra)
      }
      if (batch) {
        const times = batch.times || {}
        const best = watchForGroup?.strategy === 'quality' ? batch.best : batch.fastest
        const report = []
        if (batch.running) {
          report.push((language === 'en' ? 'Tested ' : '已测 ') + Object.keys(times).length + ' / ' + batch.total)
        } else {
          if (batch.message) report.push(t(batch.message))
          if (best && times[best] > 0) report.push(best + ' ' + times[best] + ' ms')
          if (batch.auto) report.push(language === 'en' ? 'Retest every 10 minutes' : '每 10 分钟复测')
        }
        if (batch.candidateCount > batch.total)
          report.push(t('轮换检测') + ' ' + batch.total + '/' + batch.candidateCount)
        if (report.length) tools.append(elem('small', 'probeReport', report.join(' · ')))
      }
    }
    if (tools.childElementCount) card.append(tools)
    const buckets = new Map()
    for (const node of matches) {
      const code = regionMode ? codes.get(node.name) : ''
      if (!buckets.has(code)) buckets.set(code, [])
      buckets.get(code).push(node)
    }
    for (const [code, items] of [...buckets].sort(([a], [b]) => rank(a) - rank(b))) {
      let list
      if (code) {
        const region = regionBlock(group, code, items)
        card.append(region.block)
        list = region.list
      } else {
        list = elem('div', 'nodeList')
        card.append(list)
      }
      const pageKey = JSON.stringify([group.name, code])
      const limit = nodePages.get(pageKey) || 72
      const pageItems = items.slice(0, limit)
      const pinned = items.length > limit && items.slice(limit).find(n => n.name === group.current)
      if (pinned) pageItems.unshift(pinned)
      for (const node of pageItems) {
        const active = group.current === node.name
        const row = elem('div', active ? 'node selected' : 'node')
        const pick = elem('button', 'pick')
        pick.append(
          elem('span', '', organizer.label(node.name).alias || node.name),
          elem('small', '', [active && t('已选'), node.kind].filter(Boolean).join(' · ')),
        )
        organizer.annotate(pick, node)
        const quality = batch?.quality?.[node.name]
        if (quality?.count) {
          const info = [quality.score + '/100', t('成功率') + ' ' + quality.success + '%', t('波动') + ' ' + quality.jitter + ' ms']
          if (quality.cooling) info.push(t('冷却中'))
          pick.append(elem('small', 'nodeQuality', info.join(' · ')))
        }
        if (batch?.backup?.[node.name]) pick.append(elem('small', 'backupMark', t('已换站复测')))
        const blocked = (state.store || group.name === 'GLOBAL') && ['DIRECT', 'COMPATIBLE', 'PASS', 'PASS-RULE', 'REJECT', 'REJECT-DROP'].includes(node.name)
        pick.disabled = !group.selectable || blocked
        if (blocked) pick.append(elem('small', 'nodeMeta', state.store ? t('商店版不可选')
          : language === 'en' ? 'Global requires a remote exit' : '全局模式需选择远程出口'))
        const params = { group: group.name, value: node.name }
        pick.onclick = () => perform('select', params, '已切换节点')
        const test = elem('button', 'test')
        icon(test, 'gauge')
        test.title = t('测试延迟 · www.gstatic.com')
        const job = state.batch?.all && !state.batch.folder ? state.batch : batch
        const ms = delayOf(node.name, job)
        if (typeof ms === 'number') showDelay(test, ms)
        else if (job?.running && node.eligible) test.textContent = '…'
        if (job?.fastest === node.name && ms > 0) row.classList.add('fastest')
        test.disabled = !!job?.running || blocked
        test.onclick = async () => {
          test.disabled = true
          test.textContent = '…'
          try {
            showDelay(test, await call('delay', params))
          } catch (e) {
            showDelay(test, -1)
            toast(e.message)
          } finally {
            test.disabled = false
          }
        }
        row.append(pick)
        if (node.eligible) {
          const marked = starred.has(node.name)
          const star = elem('button', 'markNode')
          icon(star, 'star')
          star.title = t(marked ? '取消收藏' : '收藏节点')
          star.setAttribute('aria-label', star.title + ' ' + node.name)
          star.setAttribute('aria-pressed', String(marked))
          const profile = state.current || ''
          star.onclick = () => perform('favorite', { ...params, id: profile, enabled: !marked })
          if (state.current) row.append(profileAction('editNode', '节点详情', 'edit', () => organizer.edit(group,node)))
          row.append(star)
        }
        row.append(test)
        list.append(row)
      }
      if (pageItems.length < items.length) {
        const more = elem('button', 'secondary moreNodes',
          (language === 'en' ? 'Show more' : '加载更多') + ' · ' + pageItems.length + ' / ' + items.length)
        more.onclick = () => {
          nodePages.set(pageKey, limit + 72)
          groupKey = ''
          renderGroups()
        }
        list.append(more)
      }
    }
  }
  $('noNodes').hidden = visible > 0
  if (filter || query || favoritesOnly || $('nodeFilter').value)
    text('groupCount', '匹配 ' + visible + ' 项 · ' + state.groups.length + ' 个策略组')
}
let loadedUsage = null,
  editRevision = 0,
  loadedURL = '',
  editID = '',
  removeID = '',
  libraryKey = '',
  libraryMinute = 0,
  editorEpoch = 0
function profileAction(name, label, svg, handler) {
  const btn = elem('button', name)
  btn.type = 'button'
  label = t(label)
  btn.title = label
  btn.setAttribute('aria-label', label)
  if (svg) icon(btn, svg)
  else btn.textContent = label
  btn.onclick = handler
  return btn
}
function resetProfiles() {
  $('profileSearch').value = ''
  $('profileFilter').value = ''
  $('profileOrder').value = 'default'
  libraryKey = ''
}
$('profileSearch').oninput =
  $('profileFilter').onchange =
  $('profileOrder').onchange =
    () => renderLibrary()
$('resetProfiles').onclick = () => {
  resetProfiles()
  renderLibrary()
}
let expandedProfile = ''
let refreshingProfile = ''
const profileMenu = $('profileMenu')
// A touch released after a long press can synthesize a click on whatever
// is now under the finger. Only accept a new press inside the sheet.
let menuPressed = false
profileMenu.onpointerdown = () => { menuPressed = true }
profileMenu.addEventListener('click', (e) => {
  if (e.detail && !menuPressed) {
    e.preventDefault()
    e.stopImmediatePropagation()
  }
}, true)
async function refreshSubscription(id, folder = '') {
  if (busy || refreshingProfile) return
  refreshingProfile = id
  renderLibrary()
  try {
    const ok = await perform('refresh', { id, folder: folder || undefined })
    if (!ok) await poll()
    else if (!folder) toast(state.refreshChanged === false ? '订阅已是最新' : '订阅已更新')
    return ok
  } finally {
    refreshingProfile = ''
    if (page === 'config' && !editing && !$('library').hidden) renderLibrary()
  }
}
function profileCommands(p, card) {
  return {
    details: () => toggleProfile(card, p.id),
    activate: () => perform('activate', { id: p.id }, '已切换配置'),
    refresh: () => refreshSubscription(p.id),
    preview: () => dashboard.versions(p, true),
    edit: () => p.mixed ? composer.open(p) : loadEditor(p.id),
    nodes: async () => {
      if (await loadEditor(p.id, false)) workshop.open()
    },
    policy: () => navigate('policy'),
    history: () => openHistory(p.id),
    versions: () => dashboard.versions(p),
    compare: () => composer.compareWith(p.id),
    move: () => folderTools.move(p),
    remove: () => {
      removeID = p.id
      text('removeLabel', '将移除「' + p.name + '」及其本地订阅信息。此操作无法撤销。')
      $('removeDialog').showModal()
    },
  }
}
function openProfileMenu(p, commands, anchor, point) {
  openLibraryMenu(p.name, commands, anchor, point, (add) => {
    const active = state.current === p.id
    if (!active) add('activate', '使用此配置', 'check')
    if (p.remote) {
      add('refresh', p.fetching ? '更新中…' : '刷新订阅', 'refresh', p.fetching)
      add('preview', '预览更新', 'eye', p.fetching)
    }
    add('edit', p.mixed ? '编辑组合' : '编辑配置', 'edit')
    if (!p.mixed) add('nodes', '节点管理', 'globe')
    if (active) add('policy', '规则与覆写', 'sliders')
    if (p.remote || p.mixed) add('versions', p.mixed ? '组合历史' : '订阅版本', 'layers')
    if (state.profiles.length > 1) add('compare', '配置对比', 'branches')
    if (!ios) add('history', '流量历史', 'activity')
    add('move', '移动到分组', 'folder')
    add('details', expandedProfile === p.id ? '收起详情' : '查看详情', 'file')
    if (!active) add('remove', '删除配置', 'trash')
  })
}
function openLibraryMenu(title, commands, anchor, point, build) {
  if (busy || !nativeVisible || document.hidden || profileMenu.open ||
      !anchor.isConnected || $('library').hidden || page !== 'config') return
  $('profileMenuName').textContent = title
  const items = $('profileMenuItems')
  items.replaceChildren()
  function add(key, label, symbol, disabled = false) {
    const button = elem('button')
    button.dataset.action = key
    button.disabled = !!disabled
    const glyph = elem('i')
    icon(glyph, symbol)
    button.append(glyph, elem('span', '', t(label)))
    button.onclick = () => {
      profileMenu.close()
      if (anchor.isConnected && !busy) commands[key]()
    }
    items.append(button)
  }
  build(add)
  anchor.focus({ preventScroll: true })
  menuPressed = false
  profileMenu.showModal()
  profileMenu.scrollTop = 0
  if (!mobileApp) {
    const box = anchor.getBoundingClientRect()
    const { width, height } = profileMenu.getBoundingClientRect()
    const x = point ? point.clientX : box.right - width
    const y = point ? point.clientY : box.bottom + 4
    profileMenu.style.left = Math.max(8, Math.min(x, innerWidth - width - 8)) + 'px'
    profileMenu.style.top = Math.max(8, Math.min(y, innerHeight - height - 8)) + 'px'
    if (!point) items.querySelector('button:enabled').focus({ preventScroll: true })
  }
}
profileMenu.onclick = (e) => {
  if (e.target !== profileMenu) return
  const rect = profileMenu.getBoundingClientRect()
  if (e.clientX < rect.left || e.clientX > rect.right || e.clientY < rect.top || e.clientY > rect.bottom)
    profileMenu.close()
}
profileMenu.onkeydown = (e) => {
  if (!['ArrowUp', 'ArrowDown', 'Home', 'End'].includes(e.key)) return
  e.preventDefault()
  const buttons = [...$('profileMenuItems').querySelectorAll('button:enabled')]
  const i = buttons.indexOf(document.activeElement)
  if (e.key === 'Home') buttons[0].focus()
  else if (e.key === 'End') buttons.at(-1).focus()
  else if (e.key === 'ArrowUp') buttons.at(i > 0 ? i - 1 : -1).focus()
  else buttons[(i + 1) % buttons.length].focus()
}
profileMenu.onclose = () => {
  if (!profileMenu.open) $('profileMenuItems').replaceChildren()
}
window.addEventListener('resize', () => {
  if (!mobileApp && profileMenu.open) profileMenu.close()
})
function bindRowMenu(card, toggle, open, primary) {
  let hold, startX, startY, held = false
  const cancel = () => clearTimeout(hold)
  card.oncontextmenu = (e) => {
    e.preventDefault()
    cancel()
    open(e)
  }
  card.onkeydown = (e) => {
    if (e.key === 'ContextMenu' || (e.shiftKey && e.key === 'F10')) {
      e.preventDefault()
      open()
    }
  }
  // Only the name area starts a hold. Scrolling or tapping a row action cancels it.
  toggle.onpointerdown = (e) => {
    cancel()
    held = false
    if (e.pointerType === 'mouse' || !e.isPrimary) return
    startX = e.clientX
    startY = e.clientY
    hold = setTimeout(() => {
      held = true
      open()
    }, 500)
  }
  toggle.onpointermove = (e) => {
    if (Math.hypot(e.clientX - startX, e.clientY - startY) > 10) cancel()
  }
  toggle.onpointerup = toggle.onpointercancel = toggle.onlostpointercapture = cancel
  toggle.addEventListener('touchend', (e) => {
    if (e.cancelable && (held || profileMenu.open)) e.preventDefault()
  }, { passive: false })
  toggle.onclick = (e) => {
    if (!profileMenu.open && (!held || e.detail === 0)) primary()
    held = false
  }
}
function profileSummary(p, info, warning) {
  const en = language === 'en'
  const u = p.usage
  const parts = []
  if (p.failure) parts.push(t('更新失败'))
  if (p.mixStale) parts.push(t('来源有变更，请检查组合'))
  if (warning) parts.push(warning)
  const summary = elem('small', parts.length ? 'profileAlert' : '')
  if (u && (u.upload !== undefined || u.download !== undefined)) {
    const [used, unit] = size((u.upload || 0) + (u.download || 0))
    if (u.total > 0) {
      const [total, totalUnit] = size(u.total)
      parts.push(Number(used) + (unit === totalUnit ? '' : ' ' + unit) + ' / ' + Number(total) + ' ' + totalUnit)
    } else parts.push((en ? 'Used ' : '已用 ') + Number(used) + ' ' + unit)
  }
  if (!warning && u?.expire)
    parts.push((en ? 'Exp. ' : '到期 ') + new Date(u.expire * 1000).toLocaleDateString(en ? 'en-US' : 'zh-CN', {
      month: 'numeric', day: 'numeric',
    }))
  summary.textContent = parts.length ? parts.join(' · ') : info.join(' · ')
  summary.title = summary.textContent
  return summary
}
function toggleProfile(card, id) {
  const open = expandedProfile !== id
  const previous = $('profiles').querySelector('.profileToggle[aria-expanded=true]')
  if (previous) {
    previous.setAttribute('aria-expanded', 'false')
    previous.closest('article').querySelector('.profileDetails').hidden = true
  }
  expandedProfile = open ? id : ''
  card.querySelector('.profileToggle').setAttribute('aria-expanded', String(open))
  card.querySelector('.profileDetails').hidden = !open
}
function renderLibrary() {
  const query = $('profileSearch').value.trim().toLowerCase()
  const filter = $('profileFilter').value
  const order = $('profileOrder').value
  $('profileOptions').classList.toggle('filtered', !!filter || order !== 'default')
  const now = Date.now() / 1000
  const matches = folderTools.search(query)
  const key = JSON.stringify([
    state.current, state.folders, state.looseClosed, [...matches],
    state.profiles,
    refreshingProfile,
    query,
    filter,
    order,
    state.pathStatus,
    state.waitingForUnmetered,
  ])
  const minute = Math.floor(now / 60)
  if (key === libraryKey && (minute === libraryMinute || profileMenu.open)) return
  if (profileMenu.open) profileMenu.close()
  libraryMinute = minute
  libraryKey = key
  $('profiles').replaceChildren()
  const items = state.profiles.filter((p) => {
    if (query && !p.name.toLowerCase().includes(query) && !matches.has(p.id) &&
        !folderTools.name(p.folder).toLowerCase().includes(query)) return false
    const end = p.usage?.expire
    switch (filter) {
      case 'remote':
        return p.remote
      case 'local':
        return !p.remote
      case 'failed':
        return p.remote && !!p.failure
      case 'expiring':
        return p.remote && end > now && end <= now + 7 * 86400
      case 'expired':
        return p.remote && end > 0 && end <= now
      default:
        return true
    }
  })
  if (order === 'name')
    items.sort((a, b) => a.name.localeCompare(b.name, language === 'zh' ? 'zh-CN' : 'en'))
  if (order === 'updated') items.sort((a, b) => (b.updated || 0) - (a.updated || 0))
  if (order === 'expires') {
    const expiry = (p) => (p.usage?.expire > 0 ? p.usage.expire : Number.MAX_SAFE_INTEGER)
    items.sort((a, b) => expiry(a) - expiry(b))
  }
  const targets = folderTools.render(items, query, filter)
  $('noProfiles').hidden = $('profiles').childElementCount > 0 || items.length > 0
  text(
    'profileCount',
    '我的配置 · ' +
      (items.length !== state.profiles.length ? items.length + ' / ' : '') +
      state.profiles.length,
  )
  for (const p of items) {
    const parent = targets.get(p.folder || '')
    if (!parent) continue
    const active = p.id === state.current
    const card = elem('article', 'profileCard' + (active ? ' currentProfile' : ''))
    const commands = profileCommands(p, card)
    const updating = !!p.fetching || refreshingProfile === p.id
    const line = elem('div', 'profileLine')
    const toggle = elem('button', 'profileToggle')
    toggle.setAttribute('aria-expanded', String(expandedProfile === p.id))
    const tile = elem('span', 'tile')
    icon(tile, p.mixed ? 'layers' : p.remote ? 'globe' : 'file')
    const title = elem('span', 'profileAbout')
    const arrow = elem('i')
    icon(arrow, 'right')
    toggle.append(tile, title)
    line.append(toggle)
    const details = elem('div', 'profileDetails')
    details.hidden = expandedProfile !== p.id
    const about = elem('div', 'profileInfo')
    const name = elem('strong', '', p.name)
    name.title = p.name
    const info = [t(p.mixed ? '组合配置' : p.remote ? 'HTTPS 订阅' : '本地配置')]
    if (!state.vpn) info.push((language === 'en' ? 'Port ' : '端口 ') + p.port)
    if (p.updated)
      info.push(
        new Date(p.updated * 1000).toLocaleString(language === 'en' ? 'en-US' : 'zh-CN', {
          month: 'numeric',
          day: 'numeric',
          hour: '2-digit',
          minute: '2-digit',
        }),
      )
    const warning = dashboard.warning(p.usage)
    const heading = elem('span', 'profileNameLine')
    heading.append(name, arrow)
    title.append(heading, updating ? elem('small', '', t('更新中…')) : profileSummary(p, info, warning))
    about.append(elem('strong', 'fullName', p.name), elem('small', '', info.join('  ·  ')))
    if (p.remote) {
      const label = p.hours
        ? $('hours').querySelector('[value="' + p.hours + '"]')?.textContent
        : '仅手动'
      const next = Math.max(p.retry || 0, p.updated + p.hours * 3600)
      const note = updating
        ? '更新中…'
        : p.failure
          ? healthPanel.failureText(p)
          : p.hours && state.waitingForUnmetered
            ? t('等待非计费网络')
            : p.hours
              ? label +
                (language === 'en' ? ' · Next ' : '更新 · 预计 ') +
                new Date(next * 1000).toLocaleString(language === 'en' ? 'en-US' : 'zh-CN', {
                  month: 'numeric',
                  day: 'numeric',
                  hour: '2-digit',
                  minute: '2-digit',
                })
              : '仅手动更新'
      about.append(elem('small', p.retry ? 'retryNote' : 'scheduleNote', note))
    }
    if (p.remote) {
      const u = p.usage,
        parts = []
      if (u) {
        const used = (u.upload || 0) + (u.download || 0)
        const known = u.upload !== undefined || u.download !== undefined
        if (known) parts.push((language === 'en' ? 'Used ' : '已用 ') + size(used).join(' '))
        if (u.total > 0)
          parts.push((language === 'en' ? 'Total ' : '共 ') + size(u.total).join(' '))
        if (u.expire)
          parts.push(
            (u.expire * 1000 < Date.now()
              ? language === 'en'
                ? 'Expired '
                : '已到期 '
              : language === 'en'
                ? 'Expires '
                : '到期 ') +
              new Date(u.expire * 1000).toLocaleDateString(language === 'en' ? 'en-US' : 'zh-CN'),
          )
        if (known && u.total > 0) {
          const bar = elem('progress', 'usageBar')
          bar.max = u.total
          bar.value = Math.min(used, u.total)
          bar.setAttribute('aria-label', language === 'en' ? 'Subscription usage' : '订阅流量')
          about.append(bar)
        }
      }
      about.append(
        elem(
          'small',
          'usageLabel',
          parts.length ? parts.join(' · ') : '订阅方未提供流量或到期信息',
        ),
      )
    }
    const stats = profileAction('link historyBtn', '流量历史', '', commands.history)
    const chartIcon = elem('i')
    icon(chartIcon, 'activity')
    stats.prepend(chartIcon)
    const links = elem('div', 'profileLinks')
    if (!ios) links.append(stats)
    if (p.mixed) {
      links.append(profileAction('link editMix', '编辑组合', '', commands.edit))
      if (p.mixStale) about.append(elem('small', 'mixWarn', t('来源有变更，请检查组合')))
    }
    if (p.remote || p.mixed) {
      const versions = profileAction('link versionBtn', p.mixed ? '组合历史' : '订阅版本', '', commands.versions)
      const symbol = elem('i')
      icon(symbol, 'layers')
      versions.prepend(symbol)
      links.append(versions)
      if (warning) about.append(elem('small', 'quotaWarning', warning))
    }
    about.append(links)
    const actions = elem('div', 'profileActions')
    if (active) {
      const tag = elem('span', 'inUse', '使用中')
      const mark = elem('i')
      icon(mark, 'check')
      tag.prepend(mark)
      line.append(tag)
    } else line.append(profileAction('secondary activate', '使用', '', commands.activate))
    if (p.remote) {
      const refresh = profileAction('profileRefresh', updating ? '更新中…' : '刷新订阅', 'refresh', commands.refresh)
      refresh.setAttribute('aria-label', refresh.title + ' · ' + p.name)
      refresh.setAttribute('aria-busy', String(updating))
      refresh.disabled = updating
      refresh.classList.toggle('spinning', updating)
      line.append(refresh)
      const preview = profileAction('icon update', '预览更新', 'eye', commands.preview)
      preview.disabled = updating
      actions.append(preview)
    }
    const more = profileAction('profileMore', '更多操作', 'more', () => openProfileMenu(p, commands, more))
    more.setAttribute('aria-label', more.title + ' · ' + p.name)
    more.setAttribute('aria-haspopup', 'dialog')
    more.setAttribute('aria-controls', 'profileMenu')
    line.append(more)
    bindRowMenu(card, toggle, point => openProfileMenu(p, commands, more, point), commands.details)
    folderTools.draggable(toggle, p)
    actions.append(profileAction('icon edit', '编辑配置', 'edit', commands.edit))
    if (!active) actions.append(profileAction('icon remove', '删除配置', 'trash', commands.remove))
    for (const action of actions.children) action.append(elem('span', '', action.title))
    details.append(about, actions)
    card.append(line, details)
    if (refreshingProfile)
      for (const btn of card.querySelectorAll('button:not(.profileToggle)')) btn.disabled = true
    parent.append(card)
  }
}
function updateSchedule() {
  $('scheduleField').hidden = !!ios || singleProfile(state) || !$('url').value.trim()
}
$('url').oninput = updateSchedule
let localNodes = []
function fill(p) {
  localNodes = [...(p.localNodes || [])]
  $('name').value = p.name
  $('port').value = p.port
  $('yaml').value = p.yaml
  loadedUsage = p.usage || null
  loadedURL = p.url || ''
  $('url').value = loadedURL
  $('hours').value = String(p.hours || 0)
  updateSchedule()
  profileEditor.reset()
}
let editorBaseline = [], editorFolder = ''
const editorValues = () => ['name', 'url', 'port', 'hours', 'yaml'].map((id) => $(id).value).concat(JSON.stringify(localNodes))
function profileChanged() {
  return editing && editorValues().some((field, i) => field !== editorBaseline[i])
}
function closeEditor() {
  workshop.finish()
  mobileFlow.endReview()
  $('pull').disabled = false
  text('pull', '读取订阅')
  editorBaseline = []
  ++editorEpoch
  editing = false
  editorFolder = ''
  editID = ''
  fill({ name: '', port: '', yaml: '' })
  $('file').value = ''
}
async function loadEditor(id = '', focus = true, folder = '') {
  if (busy) return
  const ticket = ++editorEpoch
  try {
    const p =
      id || singleProfile(state)
        ? await call('edit', { id })
        : { name: '', port: state.port, yaml: '' }
    if (ticket !== editorEpoch || page !== 'config') return
    editing = true
    editorFolder = folder
    editID = id
    editRevision = p.revision || 0
    fill(p)
    editorBaseline = editorValues()
    text('editorTitle', id ? '编辑配置' : '添加配置')
    if (folder) $('editorTitle').append(' · ' + folderTools.name(folder))
    show(state)
    if (focus) $('name').focus()
    return true
  } catch (e) {
    toast(e.message)
  }
}
// Move the actual controls across the breakpoint so platform restrictions,
// unsaved-draft checks and live tool state stay attached to one set of buttons.
const compactNav = matchMedia('(max-width: 850px), (max-height: 500px) and (max-width: 1100px) and (pointer: coarse)')
const pages = [...document.querySelectorAll('[data-page]')]
const secondaryPages = pages.filter(b => !['home', 'nodes', 'config'].includes(b.dataset.page))
const glassNav = ios ? createGlassNav() : null
// Reuse one control so the open sheet and Settings always agree.
function placeLanguageSetting(inMore = $('moreSheet').open) {
  if (!mobileApp) return
  const row = $('languageSetting')
  if (android && page === 'preferences' && !inMore) {
    $('preferences').prepend(row)
  } else {
    const sheet = compactNav.matches ? $('moreSheet') : $('layoutDialog')
    sheet.querySelector('.cap').after(row)
  }
}
function markPage() {
  placeLanguageSetting()
  const selected = pages.find(b => b.dataset.page === page)
  for (const b of pages) {
    b.classList.toggle('active', b === selected)
    if (b === selected) b.setAttribute('aria-current', 'page')
    else b.removeAttribute('aria-current')
  }
  const inMore = secondaryPages.includes(selected)
  $('moreButton').classList.toggle('active', inMore)
  if (inMore) $('moreButton').setAttribute('aria-current', 'true')
  else $('moreButton').removeAttribute('aria-current')
  glassNav?.sync()
  const compactTitle = { home: 'Luma', nodes: t('节点') }
  text('heading', (compactNav.matches && compactTitle[page]) || selected.textContent.trim())
}
function arrangeNavigation() {
  const compact = compactNav.matches
  const menu = $('moreSheet')
  if (menu.open) menu.close()
  $('moreButton').hidden = !compact
  if (compact) {
    $('morePages').append(...secondaryPages)
    $('moreNetwork').append($('quickStrip'))
    $('moreApp').append($('customize'), $('help'))
  } else {
    $('moreButton').before(...secondaryPages)
    $('setupActions').after($('quickStrip'))
    $('health').before($('customize'))
    $('health').after($('help'))
  }
  for (const b of document.querySelectorAll('nav [data-short]')) {
    if (compact) b.setAttribute('aria-label', b.dataset.short)
    else b.removeAttribute('aria-label')
  }
  text('backHome', compact ? '前往首页' : '前往概览')
  markPage()
}
$('moreButton').onclick = () => {
  placeLanguageSetting(true)
  $('moreSheet').showModal()
  $('moreSheet').scrollTop = 0
  $('moreButton').setAttribute('aria-expanded', 'true')
  glassNav?.sync()
}
$('moreSheet').onclose = () => {
  if (!$('moreSheet').open) {
    placeLanguageSetting(false)
    $('moreButton').setAttribute('aria-expanded', 'false')
    glassNav?.sync()
  }
}
// Close before dispatching an action that may itself open a dialog.
$('moreSheet').addEventListener('click', (event) => {
  const sheet = $('moreSheet')
  if (event.target.closest('[data-language][aria-pressed=true]')) return
  if (event.target.closest('button:enabled:not([data-dismiss])')) sheet.close()
  else if (event.target === sheet) {
    const r = sheet.getBoundingClientRect()
    if (event.clientX < r.left || event.clientX > r.right || event.clientY < r.top || event.clientY > r.bottom)
      sheet.close()
  }
}, true)
$('setupLink').onclick = () => workbench.openImport()
$('setupImage').onclick = () => {
  navigate('config')
  if (page === 'config') $('quickQR').click()
}
function navigate(next) {
  if (!state || next === page) return
  if ($('qrChoices').open) $('qrChoices').close()
  if (ios && next === 'policy' && state.running) return toast('请先断开 VPN')
  if (page === 'config' && $('save').disabled) return
  if (page === 'policy' && dirty) {
    guardDraft(() => navigate(next))
    return
  }
  if (page === 'config' && profileChanged()) {
    guardDraft(() => {
      closeEditor()
      navigate(next)
    }, true)
    return
  }
  if (page === 'config') closeEditor()
  activityRevision++
  if (page === 'streams') {
    streams = []
    $('streamRows').replaceChildren()
    $('endAll').disabled = true
  }
  page = next
  document.body.classList.toggle('overviewPage', page === 'home')
  document.querySelector('main').scrollTop = 0
  document.body.classList.toggle('feedPage', ['streams', 'journal'].includes(page))
  if (next === 'policy') loadPolicy()
  else workbench.resetFlow()
  if (next === 'preferences' && android) {
    call('scopeInfo')
      .then(({ mode, count }) => {
        const label = $('scopeMode').querySelector('[value="' + mode + '"]')?.textContent
        text('scopeHint', label + (mode === 'all' ? '' : ' · ' + count + ' 个应用'))
      })
      .catch(() => text('scopeHint', '请检查分应用设置'))
  }
  if (next === 'preferences' && !state.vpn) {
    loadLogin()
    if (state.desktop) readService()
  }
  if (next === 'preferences' && canUpdate(state)) updateApp('updateInfo')
  for (const b of pages) $(b.dataset.page).hidden = page !== b.dataset.page
  markPage()
  show(state)
  schedulePoll()
  window.scrollTo(0, 0)
}
for (const b of pages) b.onclick = () => navigate(b.dataset.page)
document
  .querySelectorAll('[data-mode]')
  .forEach((b) => (b.onclick = async () => {
    if (await perform('mode', { value: b.dataset.mode })) mobileFlow.collapseModes()
  }))
$('help').onclick = () => $('guide').showModal()
$('closeHelp').onclick = () => $('guide').close()
$('manage').onclick = () => navigate(singleProfile(state) && state.running ? 'nodes' : 'config')
$('backHome').onclick = () => navigate('home')
$('refresh').onclick = () => {
  groupKey = ''
  poll()
}
$('switch').onclick = () => {
  const issue = vpnIssue(state)
  if (issue) {
    navigate('config')
    if (issue === 'missing' && !singleProfile(state)) $('sourceDialog').showModal()
    return
  }
  return perform(
    state.running || stoppingRecovery(state) ? 'stop' : 'start',
    {},
    state.running || stoppingRecovery(state)
      ? (state.vpn ? 'VPN 已断开' : '代理已停止')
      : state.sample
        ? '示例没有远程节点，请导入自己的配置'
        : state.vpn
          ? 'VPN 已连接'
          : state.desktop
            ? '本地代理已启动，可按需开启系统代理或 TUN'
            : '请在需要代理的应用中设置上方地址',
  )
}
$('stopFirst').onclick = async () => {
  if ((await perform('stop')) && singleProfile(state)) loadEditor()
}
$('system').onclick = () =>
  perform(
    'system',
    { enabled: !state.systemProxy },
    state.systemProxy ? '已结束系统代理接管' : '系统代理已开启',
  )
$('tun').onclick = () =>
  perform(
    'tun',
    { enabled: !state.tun && !state.tunRetry },
    state.tunRetry ? '已取消 TUN 恢复' : state.tun ? 'TUN 已关闭' : 'TUN 已开启',
  )
$('tunRecovery').onclick = () => perform('tunRecovery', { enabled: !state.tunRecovery })
$('newProfile').onclick = () => mobileApp ? $('sourceDialog').showModal() : workbench.openImport()
$('cancelEdit').onclick = () => {
  if ($('save').disabled) return
  const discard = () => {
    closeEditor()
    show(state)
  }
  if (mobileFlow.reviewing()) {
    const folder = editorFolder
    discard()
    if (!$('locked').hidden) return
    if (folder) folderTools.reopen(folder)
    else $('sourceDialog').showModal()
  } else if (profileChanged()) guardDraft(discard, true)
  else discard()
}
$('cancelDelete').onclick = () => $('removeDialog').close()
$('confirmDelete').onclick = () => {
  $('removeDialog').close()
  perform('delete', { id: removeID }, '已删除配置')
}
$('sample').onclick = async () => {
  const version = profileEditor.version()
  try {
    const sample = await call('example')
    if (version !== profileEditor.version()) return
    sample.port = state.port
    fill(sample)
  } catch (e) {
    if (version === profileEditor.version()) profileEditor.report(e, '')
  }
}
async function readProfileFile(file) {
  if (!file.size) throw Error('导入内容为空')
  const bytes = await file.arrayBuffer().catch(() => { throw Error('无法读取文件') })
  try {
    const value = new TextDecoder('utf-8', { fatal: true }).decode(bytes)
    if (value.includes('\0')) throw Error()
    return value
  } catch {
    throw Error('文件不可读，请选择 UTF-8 文本文件')
  }
}
async function importFile(file) {
  const version = profileEditor.version()
  try {
    if (file && file.size > 2097152) throw Error('文件超过 2 MiB')
    const value = file ? await readProfileFile(file) : (await call('openConfigFile')).yaml
    if (value === undefined || version !== profileEditor.version() || !editing) return
    if ($('yaml').value.trim()) {
      const doc = await call('parseImport', {value})
      if (version !== profileEditor.version() || !editing) return
      if (doc && workbench.offerNodes(doc)) return
    }
    localNodes = []
    $('yaml').value = value
    if (file || !$('name').value) $('name').value = suggestedName(file?.name || t('本地配置'))
    $('url').value = ''
    loadedURL = ''
    loadedUsage = null
    updateSchedule()
    profileEditor.reset()
    await profileEditor.check()
  } catch (e) {
    if (version === profileEditor.version()) profileEditor.report(e, '')
  }
}
if (android || ios)
  $('fileLabel').onclick = (event) => {
    event.preventDefault()
    importFile()
  }
$('file').onchange = () => {
  const file = $('file').files[0]
  $('file').value = ''
  if (file) importFile(file)
}
async function previewImport(source, ticket, fromQR = false, folder = '') {
  if (page !== 'config' || ticket !== editorEpoch) return
  const version = profileEditor.version()
  const doc = await call('parseImport', { value: source })
  if (page !== 'config' || ticket !== editorEpoch || version !== profileEditor.version()) return
  if (fromQR && !readyForQR()) return
  if (fromQR && workbench.offerNodes(doc, false, folder)) return
  if (!fromQR && editing && source === $('url').value.trim() && workbench.offerNodes({...doc,fromAddress:true})) return
  if (fromQR && doc.yaml && (doc.nodesOnly || doc.count)) {
    const summary = await call('previewImport',{value:doc.yaml})
    doc.count = summary.count
    doc.unverified = summary.unverified
    if (!readyForQR() || ticket !== editorEpoch || version !== profileEditor.version()) return
  }
  if (!doc.url && !doc.count && (fromQR || doc.format === 'YAML')) {
    if (fromQR) return toast('二维码中没有可用的节点或 HTTPS 订阅')
    if (source === $('yaml').value) return profileEditor.check()
    return profileEditor.report(Error('请输入有效的 HTTPS 订阅地址'), 'url')
  }
  const guided = fromQR && mobileApp && !editing
  if (fromQR && !(await confirmQR(doc, ticket, folder))) return
  localNodes = []
  $('url').value = doc.url || ''
  $('yaml').value = doc.yaml || ''
  $('hours').value = '0'
  loadedURL = ''
  loadedUsage = null
  if (!$('name').value) $('name').value = suggestedName(doc.url ? t('我的订阅') : doc.name || t('导入的节点'))
  updateSchedule()
  profileEditor.reset()
  if (guided) {
    if (doc.url) $('name').value = suggestedName(new URL(doc.url).host)
    mobileFlow.beginReview()
    if (doc.url) $('pull').click()
    else await mobileFlow.validate(editorEpoch,doc.format)
    return
  }
  if (doc.url) {
    if (fromQR) $('pull').focus()
    else $('url').focus()
    toast(language === 'en' ? 'Verify the source before fetching the subscription.' :
      '已识别 ' + new URL(doc.url).hostname + '，请确认来源后读取订阅')
  } else if (nodeImportNotice(doc.format)) await profileEditor.check(doc.format)
  else toast(t(doc.format) + (doc.count ? ' · ' + t(doc.count + ' 个节点') : '') + (language === 'en' ? ' · Review before saving.' : '，请检查后保存'))
}
$('parseLinks').onclick = async () => {
  const version = profileEditor.version()
  try {
    if (await workshop.review(true)) return
    if (version === profileEditor.version()) await previewImport($('yaml').value, editorEpoch)
  } catch (e) {
    if (version === profileEditor.version()) profileEditor.report(e)
  }
}
$('pull').onclick = async () => {
  const ticket = editorEpoch
  profileEditor.clear()
  const version = profileEditor.version()
  const url = $('url').value.trim()
  $('pull').disabled = true
  text('pull', '读取中…')
  try {
    if (/^(clash|luma):/i.test(url)) return await previewImport(qrSource(url), ticket, true)
    if (url && !/^https?:/i.test(url)) return await previewImport(url, ticket)
    const keep = url === loadedURL && localNodes.length > 0
    const data = await call('download', { value: url, profile: keep ? { yaml: $('yaml').value, localNodes } : undefined })
    if (page === 'config' && ticket === editorEpoch && version === profileEditor.version() && url === $('url').value.trim()) {
      if (!keep) localNodes = []
      loadedURL = url
      updateSchedule()
      $('yaml').value = data.yaml
      loadedUsage = data.usage || null
      if (singleProfile(state)) $('url').value = ''
      if (!$('name').value || singleProfile(state)) $('name').value = '我的订阅'
      profileEditor.reset()
      if (mobileFlow.reviewing()) await mobileFlow.validate(ticket,data.nodeSource)
      else {
        $('pull').disabled = false
        profileEditor.check(data.nodeSource)
      }
    }
  } catch (e) {
    if (ticket !== editorEpoch || page !== 'config' || version !== profileEditor.version()) return
    if (mobileFlow.reviewing()) mobileFlow.reviewError(e, true)
    else profileEditor.report(e, 'url')
  } finally {
    if (ticket === editorEpoch) {
      $('pull').disabled = false
      text('pull', '读取订阅')
    }
  }
}
$('save').onclick = () => saveProfile(false)
$('saveStart').onclick = () => saveProfile(true)
function suggestedName(value) {
  const base = [...value.trim()].slice(0, 60)
  const used = new Set((state.profiles || []).map(p => p.name.toLowerCase()))
  let name = base.join('')
  for (let i = 2; used.has(name.toLowerCase()); i++) {
    const suffix = ' (' + i + ')'
    name = base.slice(0, 60 - suffix.length).join('').trimEnd() + suffix
  }
  return name
}
async function saveProfile(start) {
  if (busy || $('save').disabled || (start && $('saveStart').hidden) || !mobileFlow.canSave()) return
  if ($('pull').disabled) return toast('正在读取订阅，请稍候')
  const profile = {
    name: $('name').value.trim(),
    port: Number($('port').value),
    yaml: $('yaml').value,
    usage: loadedUsage,
    localNodes: $('url').value.trim() && localNodes.length ? localNodes : undefined,
    url: singleProfile(state) ? '' : $('url').value.trim(),
    hours: !ios && !singleProfile(state) && $('url').value.trim() ? Number($('hours').value) : 0,
  }
  if (!profile.name && !singleProfile(state)) {
    if (!mobileFlow.reviewing()) return profileEditor.report(Error('请填写配置名称'), 'name')
    $('name').focus()
    return toast('请填写配置名称')
  }
  if (!$('portField').hidden && (!Number.isInteger(profile.port) || profile.port < 1024 || profile.port > 65535))
    return profileEditor.report(Error('本地端口范围为 1024–65535'), 'port')
  if (profile.url && profile.url !== loadedURL && profile.yaml.trim())
    return profileEditor.report(Error('订阅地址已更改，请点击「读取订阅」确认新内容'), 'url')
  if (!profile.url && !profile.yaml.trim())
    return profileEditor.report(Error('请先粘贴配置内容或选择文件'))
  profileEditor.clear()
  const ticket = editorEpoch
  const add = !singleProfile(state) && !editID
  const reloading = state.running && editID && state.current === editID
  const progress = profile.url && !profile.yaml.trim() ? '下载订阅中…' :
    reloading ? '校验并重载中…' : singleProfile(state) ? '校验中…' : '本地校验中…'
  $('editor').inert = true
  $('save').disabled = $('saveStart').disabled = true
  text(start ? 'saveStart' : 'save', progress)
  let saved
  try {
    saved = await perform(
      add ? 'add' : 'save',
      { profile, id: editID, folder: editorFolder || undefined, revision: editID ? editRevision : undefined, useAfterSave: start || undefined },
      start ? '' : add ? '已添加，点击「使用」切换配置' : '配置已保存',
    )
  } finally {
    $('editor').inert = false
    $('save').disabled = $('saveStart').disabled = false
    text('save', '校验并保存')
    text('saveStart', state.vpn ? '保存并启动 VPN' : '保存并启动本地代理')
    if (mobileFlow.reviewing()) mobileFlow.reviewLabels()
  }
  if (!saved || ticket !== editorEpoch || page !== 'config') return
  closeEditor()
  if (start || singleProfile(state)) navigate('home')
  else {
    resetProfiles()
    show(state)
  }
  if (start && !state.running) {
    if (ios) await workshop.settled()
    if (document.hidden || !nativeVisible) return toast(savedNotice())
    await perform('start', {}, state.vpn ? 'VPN 已连接' : state.desktop
      ? '本地代理已启动，可按需开启系统代理或 TUN'
      : '请在需要代理的应用中设置上方地址', true)
  }
}
const osTheme = window.matchMedia('(prefers-color-scheme: dark)')
let appliedDark, androidDark = android?.systemDark?.()
if (android) window.lumaSystemTheme = dark => {
  androidDark = dark
  setAppearance(state?.theme || 'system')
  if (state) chart()
}
function setAppearance(theme) {
  const dark = theme === 'dark' || (theme === 'system' && (androidDark ?? osTheme.matches))
  if (dark !== appliedDark) {
    appliedDark = dark
    android?.appearance?.(dark)
    window.webkit?.messageHandlers?.appearance?.postMessage(dark)
  }
  document.documentElement.classList.toggle('dark', dark)
  for (const b of document.querySelectorAll('[data-theme]')) {
    b.setAttribute('aria-pressed', String(b.dataset.theme === theme))
  }
}
osTheme.addEventListener?.('change', () => {
  setAppearance(state?.theme || 'system')
  if (state) {
    chart()
  }
})
for (const b of document.querySelectorAll('[data-theme]')) {
  b.onclick = () => perform('theme', { value: b.dataset.theme })
}
let serviceState,
  servicePending = false,
  serviceChecked = false
function drawService(s) {
  const { installed, running, busy: occupied } = serviceState
  $('tunRecovery').setAttribute('aria-checked', String(!!s.tunRecovery))
  $('tunRecovery').disabled = servicePending || (!s.tunRecovery && (!installed || !running))
  text(
    'tunRecoveryHint',
    (installed && running) || s.tunRecovery
      ? '仅通过已安装的服务重连。10 分钟内最多 3 次，断开期间流量可能直连。'
      : '请先安装并启动 TUN 常驻服务',
  )
  text(
    'serviceState',
    !installed
      ? '未安装'
      : !running
        ? '已安装 · 无法连接'
        : occupied
          ? '运行中 · TUN 使用中'
          : '运行中 · 待命',
  )
  text(
    'serviceHint',
    s.tun || occupied
      ? '请先关闭 TUN 模式，再更改服务。'
      : !installed
        ? s.platform === 'linux'
          ? (language === 'en' ? 'Requires the DEB package, systemd-resolved and pkexec.' : '需先安装 DEB 包、pkexec 并使用 systemd-resolved。仅授权当前用户。')
          : '可选安装。授权一次后，当前用户可直接开关 TUN。'
        : !running
          ? '请检查系统服务状态和安装用户，必要时移除后重新安装。'
          : '服务随系统启动，不会自动接管流量。退出客户端会释放网卡。',
  )
  text('changeService', installed ? '移除服务' : '安装服务')
  $('changeService').classList.toggle('destructive', installed)
  $('changeService').disabled = servicePending || !serviceState.supported || s.tun || occupied
}
async function readService(action = 'tunService') {
  if (servicePending) return
  serviceChecked = true
  servicePending = true
  $('refreshService').disabled = $('changeService').disabled = true
  $('serviceError').hidden = true
  if (action !== 'tunService') text('serviceState', '请确认系统授权…')
  try {
    serviceState = await call(action, { enabled: action !== 'tunService' })
    if (action !== 'tunService')
      toast(action === 'installService' ? '常驻服务已安装' : '常驻服务已移除')
  } catch (e) {
    $('serviceError').hidden = false
    text('serviceError', e.message)
    if (action !== 'tunService') {
      try {
        serviceState = await call('tunService')
      } catch {
        serviceState = null
      }
    }
  } finally {
    servicePending = false
    $('refreshService').disabled = false
    if (serviceState) drawService(state)
    else text('serviceState', '无法读取服务状态')
  }
}
$('refreshService').onclick = () => readService()
$('changeService').onclick = () => {
  const remove = serviceState.installed
  text('serviceQuestion', remove ? '移除 TUN 常驻服务？' : '安装 TUN 常驻服务？')
  text(
    'serviceExplain',
    state.platform === 'linux'
      ? remove
        ? '将停止本用户的 TUN 服务并取消开机启用，保留客户端和配置。'
        : '将请求管理员授权，为当前用户启用 systemd 套接字。开启 TUN 会接管系统流量和 DNS，退出时释放网卡。'
      : remove
      ? '移除系统服务和辅助程序后，再次开启 TUN 时将逐次申请系统授权。'
      : '系统将请求管理员授权。服务随系统启动，只允许安装用户通过本机连接使用。关闭 TUN 或退出 Luma 后，网卡会释放，服务继续待命。',
  )
  text('confirmService', remove ? '确认移除' : '确认安装')
  $('confirmService').classList.toggle('danger', remove)
  $('confirmService').dataset.action = remove ? 'removeService' : 'installService'
  $('serviceDialog').showModal()
}
$('cancelService').onclick = () => $('serviceDialog').close()
$('confirmService').onclick = () => {
  $('serviceDialog').close()
  readService($('confirmService').dataset.action)
}
function drawStartup(s) {
  const input = $('autoMode')
  if (!input.options.length) {
    const options = s.vpn
      ? [
          ['off', '关闭'],
          ['vpn', '系统 VPN'],
        ]
      : [
          ['off', '关闭'],
          ['local', '本地代理'],
          ['system', '系统代理'],
          ['tun', 'TUN 模式'],
        ]
    input.replaceChildren(
      ...options.map(
        ([value, label]) =>
          new Option(value === 'off' && language === 'en' ? 'Off' : t(label), value),
      ),
    )
  }
  if (!input.disabled) input.value = s.startup || 'off'
  const hints = {
    vpn: '仅在冷启动且已获得 VPN 权限时连接',
    local: '打开 Luma 时启动本机监听',
    system: '打开 Luma 时接管系统代理，退出时还原',
    tun: '打开 Luma 时使用常驻服务连接，不弹出管理员授权',
  }
  text('autoHint', hints[s.startup] || '每次启动后手动连接')
}
$('autoMode').onchange = async () => {
  const input = $('autoMode')
  input.disabled = true
  try {
    await perform('startupMode', { value: input.value }, '已保存，下次启动时生效')
  } finally {
    input.disabled = false
    drawStartup(state)
  }
}
let loginBusy = false
async function loadLogin(toggle = false) {
  if (loginBusy) return
  loginBusy = true
  const button = $('login')
  button.disabled = true
  try {
    const enabled = button.getAttribute('aria-checked') !== 'true'
    const data = toggle ? await call('setLogin', { enabled }) : await call('login')
    button.setAttribute('aria-checked', String(data.enabled || data.pending))
    button.disabled = !data.supported
    text(
      'loginHint',
      !data.supported
        ? '请使用 Windows 或 macOS 客户端'
        : data.pending
          ? '等待批准，请在「系统设置 → 通用 → 登录项」中允许 Luma'
          : '登录时打开 Luma，连接方式由下方设置决定',
    )
  } catch (e) {
    text('loginHint', e.message)
    if (toggle) button.disabled = false
  } finally {
    loginBusy = false
  }
}
$('login').onclick = () => loadLogin(true)
$('showSubs').onclick = () => navigate('config')
$('supportProject').onclick = () => $('supportDialog').showModal()
$('openSupport').onclick = () => call('openSupport').catch((e) => toast(e.message))
$('copySupport').onclick = async () => {
  const input = $('supportAddress')
  try {
    if (!navigator.clipboard?.writeText) throw Error()
    await navigator.clipboard.writeText(input.value)
  } catch {
    input.select()
    if (!document.execCommand('copy')) return toast(t('请选择并复制链接'))
  }
  toast(t('已复制链接'))
}
$('aboutHelp').onclick = () => $('guide').showModal()
window.addEventListener('focus', () => {
  if (page === 'preferences' && !state?.vpn) loadLogin()
})
let streams = [],
  events = [],
  paused = false,
  streamIndex = 0,
  activityRevision = 0,
  updating = false,
  lastLogKey = ''
const pageLimit = 50
let dateTime
function showEmpty(id, visible, title, tip) {
  const card = $(id)
  card.hidden = !visible
  card.querySelector('h3').textContent = t(title)
  card.querySelector('small').textContent = t(tip)
}
function drawStreams() {
  const query = $('findStream').value.trim().toLowerCase(),
    protocol = $('protocol').value
  const filtered = streams.filter(
    (c) =>
      (!protocol || c.network === protocol) &&
      [c.target, c.ip, c.owner, c.route, c.rule, c.condition, c.inbound, ...(c.chain || [])].join(' ').toLowerCase().includes(query),
  )
  text('streamCount', '当前连接 · ' + streams.length)
  text(
    'streamHint',
    query || protocol
      ? '匹配 ' + filtered.length + ' 条连接'
      : state.running
        ? '按建立时间倒序排列'
        : '代理未启动',
  )
  $('endAll').disabled = streams.length === 0
  showEmpty(
    'noStreams',
    !filtered.length,
    streams.length ? '没有匹配的连接' : '暂无连接',
    streams.length ? '请更换关键词或协议' : '启动代理后，在使用代理的应用中访问网络。',
  )
  const pages = Math.ceil(filtered.length / pageLimit)
  streamIndex = Math.max(0, Math.min(streamIndex, pages - 1))
  $('streamPager').hidden = pages <= 1
  $('streamPrev').disabled = !streamIndex
  $('streamNext').disabled = streamIndex + 1 >= pages
  text('streamPage', streamIndex + 1 + ' / ' + pages)
  const rows = $('streamRows')
  const existing = new Map([...rows.children].map((el) => [el.dataset.id, el]))
  let pos = 0
  for (const c of filtered.slice(streamIndex * pageLimit, (streamIndex + 1) * pageLimit)) {
    let row = existing.get(c.id)
    if (!row) {
      row = elem('div', 'streamGrid streamRow')
      row.dataset.id = c.id
      const dest = elem('div'),
        path = elem('div'),
        traffic = elem('div')
      dest.append(elem('strong', '', c.target), elem('small', '', c.network + ' · ' + c.inbound))
      dest.title = c.target
      dest.setAttribute('role','button')
      dest.tabIndex=0
      dest.className='flowTarget'
      dest.onclick=()=>workbench.inspect(c.id)
      dest.onkeydown=(event)=>{if(['Enter',' '].includes(event.key)){event.preventDefault();dest.click()}}
      path.append(elem('span', '', c.route || '—'), elem('small', '', c.rule || '—'))
      path.title = [c.route, c.rule].join(' · ')
      traffic.append(elem('span', 'streamDown'), elem('small', 'streamUp'))
      const close = profileAction('icon', '断开 ' + c.target, 'close', () => disconnect(c.id))
      row.append(dest, path, traffic, elem('span', 'age'), close)
    }
    row.querySelector('.streamDown').textContent = '↓ ' + size(c.down).join(' ')
    row.querySelector('.streamUp').textContent = '↑ ' + size(c.up).join(' ')
    row.querySelector('.age').textContent = duration(
      Math.max(0, Math.floor((Date.now() - c.started) / 1000)),
    )
    if (rows.children[pos] !== row) rows.insertBefore(row, rows.children[pos] || null)
    pos++
  }
  while (rows.children.length > pos) rows.lastElementChild.remove()
}
function drawEvents() {
  const query = $('findLog').value.trim().toLowerCase(),
    severity = $('severity').value
  const key = JSON.stringify([events[0]?.id, events.length, query, severity])
  if (key === lastLogKey) return
  lastLogKey = key
  const filtered = events.filter(
    (e) =>
      (!severity || e.level === severity) &&
      (!query || (t(e.source) + ' ' + t(e.text)).toLowerCase().includes(query)),
  )
  text(
    'logCount',
    query || severity
      ? '匹配 ' + filtered.length + ' / ' + events.length + ' 条'
      : '已记录 ' + events.length + ' 条事件',
  )
  showEmpty(
    'noLogs',
    !filtered.length,
    events.length ? '没有匹配的日志' : '暂无日志',
    events.length ? '请更换关键词或级别' : '后续事件会显示在这里。',
  )
  const rows = $('logRows'),
    viewport = rows.parentElement
  const anchor =
    viewport.scrollTop > 2
      ? [...rows.children].find(
          (row) => row.getBoundingClientRect().bottom > viewport.getBoundingClientRect().top,
        )
      : null
  const top = anchor?.getBoundingClientRect().top
  const fragment = document.createDocumentFragment()
  for (const e of filtered) {
    const row = elem('div', 'logGrid logRow')
    row.dataset.entry = e.id
    const time = elem('time', '', dateTime.format(e.when))
    time.title = new Date(e.when).toLocaleString(language === 'en' ? 'en-US' : 'zh-CN')
    row.append(
      time,
      elem('span', 'level ' + e.level, { info: '信息', warn: '警告', error: '错误' }[e.level]),
      elem('span', 'source', e.source),
      elem('span', 'eventText', e.text),
    )
    fragment.append(row)
  }
  rows.replaceChildren(fragment)
  if (anchor) {
    const match = rows.querySelector('[data-entry="' + anchor.dataset.entry + '"]')
    if (match) viewport.scrollTop += match.getBoundingClientRect().top - top
  }
}
async function loadActivity() {
  if (updating || !['streams', 'journal'].includes(page) || (page === 'journal' && paused)) return
  const view = page,
    ticket = activityRevision
  updating = true
  try {
    const records = await call(view === 'streams' ? 'connections' : 'logs')
    if (ticket !== activityRevision || view !== page) return
    if (view === 'streams') {
      streams = records
      drawStreams()
    } else {
      events = records
      drawEvents()
    }
  } catch (e) {
    toast(e.message)
  } finally {
    updating = false
    if (ticket !== activityRevision) loadActivity()
  }
}
async function disconnect(id) {
  const ticket = ++activityRevision
  try {
    const list = await call(id ? 'disconnect' : 'disconnectAll', id ? { id } : { enabled: true })
    if (ticket === activityRevision && page === 'streams') {
      streams = list
      drawStreams()
    }
    toast(id ? '已断开连接' : '已断开全部连接')
  } catch (e) {
    toast(e.message)
  }
}
$('endAll').onclick = () => $('disconnectDialog').showModal()
$('cancelEnd').onclick = () => $('disconnectDialog').close()
$('confirmEnd').onclick = () => {
  $('disconnectDialog').close()
  disconnect()
}
$('pauseLog').onclick = () => {
  paused = !paused
  activityRevision++
  $('pauseLog').setAttribute('aria-pressed', String(paused))
  $('pauseLog').querySelector('span').textContent = t(paused ? '继续' : '暂停')
  icon($('pauseLog').querySelector('i'), paused ? 'play' : 'pause')
  $('liveDot').classList.toggle('paused', paused)
  text('logStatus', paused ? '已暂停刷新' : '实时接收中')
  if (!paused) loadActivity()
}
$('clearLog').onclick = async () => {
  activityRevision++
  try {
    events = await call('clearLogs')
    drawEvents()
    toast('日志已清空')
  } catch (e) {
    toast(e.message)
  }
}
$('findStream').oninput = $('protocol').onchange = () => {
  streamIndex = 0
  drawStreams()
}
$('streamPrev').onclick = () => {
  streamIndex--
  drawStreams()
}
$('streamNext').onclick = () => {
  streamIndex++
  drawStreams()
}
$('findLog').oninput = $('severity').onchange = () => {
  $('logRows').parentElement.scrollTop = 0
  drawEvents()
}
$('connections').onclick = () => {
  if (!singleProfile(state)) navigate('streams')
}

let draft = null,
  dirty = false,
  policyTicket = 0,
  ruleIndex = -1,
  rulePage = 0,
  leaveAction
const overrideLabels = {
  ipv6: 'IPv6',
  concurrent: 'TCP 并发连接',
  unified: '统一延迟',
  sniff: '域名嗅探',
}
function dirtyPolicy() {
  dirty = true
  $('savePolicy').disabled = false
  text('policyHint', '有未应用的修改')
}
function guardDraft(action, profile = false) {
  if (!profile && !dirty) {
    action()
    return
  }
  leaveAction = action
  text(
    'draftHint',
    profile ? '未保存的配置内容将丢失。' : '保留草稿可以继续编辑。放弃后将重新读取已保存的规则。',
  )
  $('leaveEditor').showModal()
}
$('keepEditing').onclick = () => $('leaveEditor').close()
$('dropDraft').onclick = () => {
  dirty = false
  $('leaveEditor').close()
  leaveAction?.()
}
function policyTab(id) {
  for (const tab of document.querySelectorAll('[data-policy]')) {
    const on = tab.dataset.policy === id
    tab.setAttribute('aria-pressed', String(on))
    $(tab.dataset.policy).hidden = !on
  }
}
for (const tab of document.querySelectorAll('[data-policy]'))
  tab.onclick = () => policyTab(tab.dataset.policy)
function policyError(message) {
  text('policyMessage', message)
  $('policyMessage').hidden = !message
}
async function loadPolicy() {
  const ticket = ++policyTicket
  dirty = false
  draft = null
  $('savePolicy').disabled = true
  $('policy').classList.add('loading')
  text('policyName', state.name)
  text('policyHint', '正在加载规则…')
  policyError('')
  try {
    const value = await call('policy')
    if (ticket !== policyTicket || page !== 'policy') return
    draft = value
    syncTools.resetRules()
    draft.policy.extra ??= []
    draft.policy.muted ??= []
    draft.policy.sets ??= []
    drawSets()
    $('searchRule').value = ''
    rulePage = 0
    drawRules()
    drawBase()
    drawOverrides()
    text(
      'policyHint',
      state.mode === 'rule' ? '按顺序匹配，本地规则优先' : '切换至规则模式后，分流规则才会生效',
    )
    $('policy').classList.remove('loading')
    workbench.policyReady()
  } catch (e) {
    if (ticket === policyTicket) {
      policyError(e.message)
      text('policyHint', '请检查当前配置后重新载入')
    }
  }
}
$('reloadPolicy').onclick = () => guardDraft(loadPolicy)
$('savePolicy').onclick = async () => {
  if (!draft || busy) return
  $('savePolicy').disabled = true
  policyError('')
  const id = draft.id
  const revision = draft.revision
  $('policy').inert = true
  try {
    const s = await call('applyPolicy', { id, revision, profile: { policy: draft.policy } })
    dirty = false
    epoch++
    show(s)
    if (page === 'policy') await loadPolicy()
    toast('规则和覆写已应用')
  } catch (e) {
    policyError(e.message)
    $('savePolicy').disabled = false
  } finally {
    $('policy').inert = false
  }
}
function newRuleRow(index, line, off, onChange) {
  const row = elem('div', 'ruleRow' + (off ? ' off' : ''))
  const box = elem('input')
  box.type = 'checkbox'
  box.checked = !off
  box.setAttribute('aria-label', language === 'en' ? (off ? 'Enable' : 'Disable') + ' rule ' + (index + 1) : (off ? '启用' : '停用') + '第 ' + (index + 1) + ' 条规则')
  box.onchange = () => {
    onChange(!box.checked)
    row.classList.toggle('off', !box.checked)
    dirtyPolicy()
  }
  row.append(box, elem('small', '', String(index + 1)), elem('code', '', line))
  return row
}
function drawRules() {
  const rules = draft.policy.extra
  text('extraCount', '优先匹配 · ' + rules.length)
  $('rulesEmpty').hidden = rules.length > 0
  $('extraList').replaceChildren()
  for (const [i, item] of rules.entries()) {
    const row = newRuleRow(i, item.text, !!item.disabled, (v) => (item.disabled = v))
    const actions = elem('div', 'ruleActions')
    const move = (by) => {
      const pos = i + by
      rules.splice(i, 1)
      rules.splice(pos, 0, item)
      dirtyPolicy()
      drawRules()
      $('extraList').children[pos]?.scrollIntoView({ block: 'nearest' })
    }
    const up = profileAction('icon', '上移', 'up', () => move(-1))
    const down = profileAction('icon', '下移', 'down', () => move(1))
    up.disabled = i === 0
    down.disabled = i === rules.length - 1
    actions.append(
      up,
      down,
      profileAction('icon', '编辑规则', 'edit', () => editRule(i)),
      profileAction('icon', '移除规则', 'trash', () => {
        rules.splice(i, 1)
        dirtyPolicy()
        drawRules()
      }),
    )
    row.append(actions)
    $('extraList').append(row)
  }
}
function drawBase() {
  if (!draft) return
  const muted = new Set(draft.policy.muted)
  const key = $('searchRule').value.trim().toLowerCase()
  const results = draft.rules
    .map((text, i) => ({ text, i }))
    .filter((r) => r.text.toLowerCase().includes(key))
  const pages = Math.ceil(results.length / 60)
  rulePage = Math.max(0, Math.min(rulePage, pages - 1))
  $('baseList').replaceChildren()
  const count = () => text('baseCount', '原始规则 · ' + results.length + ' / ' + draft.rules.length)
  count()
  for (const r of results.slice(rulePage * 60, rulePage * 60 + 60)) {
    const row = newRuleRow(r.i, r.text, muted.has(r.text), (off) => {
      if (off) muted.add(r.text)
      else muted.delete(r.text)
      draft.policy.muted = [...muted]
      drawBase()
    })
    $('baseList').append(row)
  }
  if (!results.length) $('baseList').append(elem('p', 'muted', '没有匹配的规则'))
  $('rulePager').hidden = pages <= 1
  text('rulePage', rulePage + 1 + ' / ' + pages)
  $('rulePrev').disabled = rulePage === 0
  $('ruleNext').disabled = rulePage + 1 >= pages
}
$('enableRules').onclick = () => {
  draft.policy.muted = []
  dirtyPolicy()
  drawBase()
}
$('searchRule').oninput = () => {
  rulePage = 0
  drawBase()
  $('baseList').scrollTop = 0
}
$('rulePrev').onclick = () => {
  rulePage--
  drawBase()
  $('baseList').scrollTop = 0
}
$('ruleNext').onclick = () => {
  rulePage++
  drawBase()
  $('baseList').scrollTop = 0
}
function drawOverrides() {
  const fields = $('overrideFields')
  fields.replaceChildren()
  for (const [key, title] of Object.entries(overrideLabels)) {
    const field = elem('label', 'overrideField', title)
    const pick = elem('select')
    pick.id = 'override-' + key
    for (const [label, value] of [
      ['继承配置', ''],
      ['开启', 'true'],
      ['关闭', 'false'],
    ])
      pick.add(new Option(t(label), value))
    pick.value = String(draft.policy[key] ?? '')
    pick.onchange = () => {
      if (!pick.value) delete draft.policy[key]
      else draft.policy[key] = pick.value === 'true'
      dirtyPolicy()
    }
    field.append(pick)
    fields.append(field)
  }
  $('dnsMode').value = draft.policy.dnsMode || ''
  $('strictDNS').setAttribute('aria-checked', String(!!draft.policy.strictDNS))
  $('overrideFallback').value = (draft.policy.fallback || []).join('\n')
  $('overrideDNS').value = (draft.policy.dns || []).join('\n')
}
$('dnsMode').onchange = () => {
  draft.policy.dnsMode = $('dnsMode').value
  dirtyPolicy()
}
$('strictDNS').onclick = () => {
  const strict = (draft.policy.strictDNS = !draft.policy.strictDNS)
  if (strict && !draft.policy.dns?.length) {
    draft.policy.dns = ['https://1.1.1.1/dns-query']
    $('overrideDNS').value = draft.policy.dns[0]
  }
  $('strictDNS').setAttribute('aria-checked', String(strict))
  dirtyPolicy()
}
for (const [id, key] of [
  ['overrideDNS', 'dns'],
  ['overrideFallback', 'fallback'],
])
  $(id).oninput = () => {
    draft.policy[key] = $(id)
      .value.split('\n')
      .map((v) => v.trim())
      .filter(Boolean)
    dirtyPolicy()
  }
$('resetOverrides').onclick = () => {
  for (const key of Object.keys(overrideLabels)) delete draft.policy[key]
  for (const key of ['dns', 'dnsMode', 'fallback', 'strictDNS']) delete draft.policy[key]
  drawOverrides()
  dirtyPolicy()
}
function editRule(index) {
  if (!draft) return
  workbench.resetFlow()
  ruleIndex = index
  const old = draft.policy.extra[index]?.text || ''
  $('ruleTarget').replaceChildren(...draft.targets.map((value) => new Option(value, value)))
  $('ruleKind').value = old ? 'raw' : 'DOMAIN-SUFFIX'
  $('ruleMatch').value = old
  $('ruleTarget').value = 'DIRECT'
  text('ruleTitle', old ? '编辑规则' : '添加规则')
  $('ruleEditor').showModal()
  previewRule()
  $('ruleMatch').focus()
}
function previewRule() {
  const kind = $('ruleKind').value
  const content = $('ruleMatch').value.trim()
  $('ruleMatchLabel').hidden = kind === 'MATCH'
  $('ruleTargetLabel').hidden = kind === 'raw'
  const sample =
    {
      'IP-CIDR': '192.0.2.0/24',
      'RULE-SET': '已有规则集名称',
      'DST-PORT': '443',
      'PROCESS-NAME': 'app.exe',
      raw: 'DOMAIN-SUFFIX,example.org,DIRECT',
    }[kind] || 'example.org'
  $('ruleMatch').placeholder = sample
  text('ruleMatchText', kind === 'raw' ? '一行 mihomo 规则' : '匹配内容')
  const line =
    kind === 'raw'
      ? content
      : [kind, ...(kind === 'MATCH' ? [] : [content]), $('ruleTarget').value].join(',')
  text('ruleExample', kind === 'MATCH' ? '这条规则会匹配所有剩余流量。' : line)
  return line
}
$('addRule').onclick = () => editRule(-1)
$('ruleKind').onchange = $('ruleTarget').onchange = $('ruleMatch').oninput = previewRule
$('closeRule').onclick = $('discardRule').onclick = () => $('ruleEditor').close()
$('keepRule').onclick = () => {
  const line = previewRule()
  if (!line || (!$('ruleMatch').value.trim() && $('ruleKind').value !== 'MATCH')) {
    text('ruleExample', '请输入匹配内容')
    return
  }
  const rules = draft.policy.extra
  if (workbench.stageRule(line)) return
  if (ruleIndex < 0) rules.push({ text: line })
  else rules[ruleIndex].text = line
  dirtyPolicy()
  drawRules()
  $('ruleEditor').close()
  if (ruleIndex < 0) $('extraList').lastElementChild?.scrollIntoView({ block: 'nearest' })
}

let updateVersion = '',
  updatePending = false,
  updateInitialized = false,
  updateTimer,
  verifiedChannel = ''
function autoSwitch(enabled) {
  $('updateURL').readOnly = enabled
  $('updateURL').title = enabled ? t('请先关闭自动检查再修改更新源') : ''
  const official = $('updateURL').value.trim() === githubChannel
  text('channelLabel', official ? 'GitHub Releases' : '自定义更新源')
  $('autoUpdate').setAttribute('aria-checked', String(enabled))
  $('autoUpdate').disabled = !enabled && !official && (!verifiedChannel || verifiedChannel !== $('updateURL').value.trim())
  if (language === 'en') {
    $('autoUpdateLabel').firstChild.textContent = 'Check for updates daily'
    $('autoUpdateLabel').lastElementChild.textContent = 'Only while in use. No automatic download or installation.'
  }
}
async function checkSavedChannel() {
  try {
    if (!canUpdate(state) || document.hidden || updatePending || (communityAPK && !authorized)) return
    if (!updateInitialized) await updateApp('updateInfo')
    if (!updateInitialized || updatePending || $('autoUpdate').getAttribute('aria-checked') !== 'true') return
    const result = await call('autoCheck')
    if (result.checked && result.available) {
      toast((language === 'en' ? 'New version available · ' : '有可用更新 · ') + result.version)
      if (updatePending || $('updateURL').value.trim() !== verifiedChannel || updateVersion === result.version) return
      $('saveUpdate').hidden = $('installUpdate').hidden = $('openUpdates').hidden = true
      updateVersion = result.version
      text('updateStatus', '发现新版本 ' + result.version + ' · 已验证发布签名')
      $('downloadUpdate').hidden = false
    }
  } catch {
    // A transient background failure must not interrupt a live connection.
  } finally {
    updateTimer = setTimeout(checkSavedChannel, 3600000)
  }
}
$('autoUpdate').onclick = async () => {
  const enabled = $('autoUpdate').getAttribute('aria-checked') === 'true'
  $('autoUpdate').disabled = true
  try {
    const result = await call(enabled ? 'autoDisable' : 'autoEnable', { value: $('updateURL').value.trim() })
    if (result.auto) verifiedChannel = $('updateURL').value.trim()
    autoSwitch(!!result.auto)
  } catch (e) {
    autoSwitch(enabled)
    toast(e.message)
  }
}
async function updateApp(action) {
  if (updatePending) return
  const source = $('updateURL').value.trim()
  if (action === 'updateInfo' && updateInitialized) return
  updatePending = true
  for (const id of ['checkUpdate', 'downloadUpdate', 'updateURL', 'autoUpdate','defaultChannel','saveUpdate']) $(id).disabled = true
  if (action === 'checkUpdate' || action === 'installUpdate') $('installUpdate').hidden = true
  if (action === 'checkUpdate') {
    $('saveUpdate').hidden = $('openUpdates').hidden = true
    text('updateStatus', '正在验证更新清单…')
  }
  if (action === 'downloadUpdate') text('updateStatus', '正在下载并校验安装包…')
  try {
    const result = await call(action, {
      value: source,
      id: updateVersion,
      enabled: action === 'installUpdate',
    })
    if (action === 'resetUpdateURL') {
      $('updateURL').value = result.url
      verifiedChannel = ''
      autoSwitch(false)
      $('customChannel').open = false
      $('updateURL').oninput()
    }
    if (action === 'updateInfo') {
      updateInitialized = true
      $('updateURL').value = result.url || githubChannel
      verifiedChannel = result.verified ? result.url : ''
      if ($('updateURL').value !== githubChannel) {
        $('customChannel').open = true
        text('updateStatus', '自定义更新源需先手动验证。')
      }
      autoSwitch(!!result.auto)
    }
    if (action === 'checkUpdate') {
      verifiedChannel = source
      autoSwitch(!!result.auto)
      updateVersion = result.version
      $('downloadUpdate').hidden = !result.available
      $('openUpdates').hidden = true
      text(
        'updateStatus',
        result.available
          ? '发现新版本 ' + updateVersion + ' · 已验证发布签名'
          : '已验证更新清单，当前没有可用的新版本',
      )
    }
    if (action === 'saveUpdate' && result.saved) {
      $('saveUpdate').hidden = true
      text('updateStatus', '已保存 APK。请在文件管理器中打开并确认安装。')
    }
    if (action === 'downloadUpdate') {
      $('downloadUpdate').hidden = true
      if (communityAPK) {
        if (!result.verified) throw Error(t('请重新下载并验证安装包'))
        $('saveUpdate').hidden = false
        text('updateStatus', '签名与当前应用一致。保存后请在文件管理器中安装。')
        return
      }
      $('openUpdates').hidden = false
      $('installUpdate').hidden = !result.installer
      text(
        'updateStatus',
        result.installer
          ? '已核对安装包，可停止代理后退出并安装。'
          : '已核对压缩包，请完整退出后解压替换。文件位于 ' + result.path,
      )
    }
  } catch (e) {
    text('updateStatus', e.message)
    $('downloadUpdate').hidden = true
  } finally {
    updatePending = false
    for (const id of ['checkUpdate', 'downloadUpdate', 'updateURL','defaultChannel','saveUpdate']) $(id).disabled = false
    autoSwitch($('autoUpdate').getAttribute('aria-checked') === 'true')
  }
}
$('installUpdate').onclick = () => {
  if (state.running) return toast('请先停止代理再安装更新')
  text(
    'installNote',
    'Luma ' +
      updateVersion +
      ' · ' + t('确认后会重新校验安装包并退出当前应用。') + (language === 'en' ? ' ' : '') +
      t(state.platform === 'linux'
        ? '请在系统软件安装器中核对版本并确认安装 DEB 包。'
        : state.platform === 'darwin'
        ? '请将新版本拖到「应用程序」并确认替换。'
        : '请按安装向导完成升级。'),
  )
  $('installDialog').showModal()
}
$('confirmInstall').onclick = () => {
  $('installDialog').close()
  updateApp('installUpdate')
}
$('defaultChannel').onclick = () => updateApp('resetUpdateURL')
$('saveUpdate').onclick = () => updateApp('saveUpdate')
$('updateURL').oninput = () => {
  text('updateStatus', $('updateURL').value.trim() === githubChannel ? '仅在检查时访问 GitHub。安装前会验证签名和文件。' : '自定义更新源需先手动验证。')
  autoSwitch($('autoUpdate').getAttribute('aria-checked') === 'true')
  $('installUpdate').hidden = true
  $('downloadUpdate').hidden = true
  $('openUpdates').hidden = true
  updateVersion = ''
}
$('checkUpdate').onclick = () => updateApp('checkUpdate')
$('downloadUpdate').onclick = () => updateApp('downloadUpdate')
$('openUpdates').onclick = () => updateApp('updateFolder')

// Only the policy draft changes here. The engine validates and commits the
// complete overlay when the user presses Apply.
const setKinds = { domain: '域名', ipcidr: 'IP 网段', classical: '混合规则' }
let setIndex = -1,
  setTicket = 0,
  setReadURL = '',
  setReadAt = 0
function drawSets() {
  const list = $('setList'),
    sets = draft.policy.sets
  list.replaceChildren()
  text('setCount', '本地规则集 · ' + sets.length)
  $('emptySets').hidden = sets.length > 0
  const change = () => {
    dirtyPolicy()
    drawSets()
  }
  for (const [i, item] of sets.entries()) {
    const row = elem('div', 'setRow')
    const enable = elem('input')
    enable.type = 'checkbox'
    enable.checked = !item.disabled
    enable.setAttribute('aria-label', t('启用') + ' ' + item.name)
    enable.onchange = () => {
      item.disabled = !enable.checked
      change()
    }
    const detail = elem('div', 'setDetail')
    const label = item.url
      ? 'HTTPS · ' +
        (item.hours
          ? $('hours').querySelector('[value="' + item.hours + '"]').textContent
          : '仅手动') +
        (item.updated
          ? ' · ' +
            new Date(item.updated * 1000).toLocaleDateString(language === 'en' ? 'en-US' : 'zh-CN')
          : '')
      : '手动录入'
    detail.append(
      elem('strong', '', item.name),
      elem('small', '', setKinds[item.behavior] + ' · ' + item.entries.length + ' 条 · ' + label),
    )
    const actions = elem('div', 'ruleActions')
    const move = (by) => {
      const next = i + by
      if (next < 0 || next >= sets.length) return
      sets.splice(next, 0, sets.splice(i, 1)[0])
      change()
    }
    const up = profileAction('icon', '上移', 'up', () => move(-1)),
      down = profileAction('icon', '下移', 'down', () => move(1))
    up.disabled = i === 0
    down.disabled = i === sets.length - 1
    actions.append(up, down)
    if (item.url)
      actions.append(
        profileAction('icon', '读取更新', 'refresh', () => {
          editSet(i)
          readSet()
        }),
      )
    actions.append(
      profileAction('icon', '编辑规则集', 'edit', () => editSet(i)),
      profileAction('icon', '移除规则集', 'trash', () => {
        sets.splice(i, 1)
        change()
      }),
    )
    row.append(
      enable,
      detail,
      elem('span', 'setDestination', item.disabled ? '已停用' : item.target),
      actions,
    )
    list.append(row)
  }
  $('sourceSets').hidden = !draft.providers?.length
  $('providerList').replaceChildren()
  for (const p of draft.providers || []) {
    const row = elem('div', 'setRow supplied')
    const info = elem('div', 'setDetail')
    info.append(
      elem('strong', '', p.name),
      elem(
        'small',
        '',
        (setKinds[p.behavior] || p.behavior) + ' · ' + (p.remote ? 'HTTPS' : '内嵌'),
      ),
    )
    row.append(
      info,
      profileAction('secondary', '引用规则', '', () => {
        policyTab('extraRules')
        editRule(-1)
        $('ruleKind').value = 'RULE-SET'
        $('ruleMatch').value = p.name
        previewRule()
      }),
    )
    $('providerList').append(row)
  }
}
function editSet(i) {
  if (!draft) return
  setTicket++
  setIndex = i
  const item = draft.policy.sets[i]
  text('setTitle', item ? '编辑规则集' : '添加规则集')
  $('setName').value = item?.name || ''
  $('setKind').value = item?.behavior || 'domain'
  $('setTarget').replaceChildren(...draft.targets.map((t) => new Option(t, t)))
  $('setTarget').value = item?.target || 'DIRECT'
  setReadURL = item?.url || ''
  setReadAt = item?.updated || 0
  $('setURL').value = setReadURL
  $('setHours').value = String(item?.hours || 0)
  $('setSchedule').hidden = !!ios || !setReadURL
  $('setBody').value = (item?.entries || []).join('\n')
  $('setError').hidden = true
  setLoading(false)
  setFormat()
  $('setEditor').showModal()
  $('setName').focus()
}
function setFormat() {
  const kind = $('setKind').value
  const examples = {
    domain: 'example.org\n+.example.net',
    ipcidr: '192.0.2.0/24\n2001:db8::/32',
    classical: 'DOMAIN-SUFFIX,example.org\nDST-PORT,443',
  }
  $('setBody').placeholder = examples[kind]
  text(
    'setFormat',
    {
      domain: '域名用 +. 前缀同时匹配子域名。',
      ipcidr: '支持 IPv4 和 IPv6 的 CIDR 网段。',
      classical: '按 mihomo 规则语法填写，行末不加执行策略。',
    }[kind],
  )
}
function setLoading(on) {
  for (const id of ['readSet', 'keepSet', 'setURL', 'setBody']) $(id).disabled = on
  text('readSet', on ? '读取中…' : '读取')
}
function setError(msg) {
  $('setError').hidden = false
  text('setError', msg)
}
async function readSet() {
  const url = $('setURL').value.trim()
  if (!url) return setError('请先输入 HTTPS 规则集地址')
  const ticket = ++setTicket
  setLoading(true)
  $('setError').hidden = true
  try {
    const data = await call('fetchSet', { value: url })
    if (ticket !== setTicket || !$('setEditor').open) return
    $('setBody').value = data.entries.join('\n')
    setReadURL = data.url
    setReadAt = data.updated
  } catch (e) {
    if (ticket === setTicket) setError(e.message)
  } finally {
    if (ticket === setTicket) setLoading(false)
  }
}
$('newSet').onclick = () => editSet(-1)
$('setEditor').onclose = () => {
  setTicket++
  $('setURL').value = ''
  $('setBody').value = ''
}
$('setHours').replaceChildren(
  ...[...$('hours').options].map((o) => new Option(o.textContent, o.value)),
)
$('setURL').oninput = () => {
  $('setSchedule').hidden = !!ios || !$('setURL').value.trim()
}
$('setKind').onchange = setFormat
$('readSet').onclick = readSet
$('discardSet').onclick = $('closeSet').onclick = () => $('setEditor').close()
$('keepSet').onclick = () => {
  const sets = draft.policy.sets
  const name = $('setName').value.trim(),
    url = $('setURL').value.trim(),
    target = $('setTarget').value
  const entries = $('setBody')
    .value.split('\n')
    .map((line) => line.trim())
    .filter((line) => line && !line.startsWith('#'))
  if (!name || /[,()]/.test(name)) return setError('请输入名称，避免使用逗号和括号')
  if (
    sets.some((s, i) => s.name === name && i !== setIndex) ||
    draft.providers?.some((s) => s.name === name)
  )
    return setError('已有同名规则集')
  if (!target) return setError('请选择目标策略')
  if (url && setReadURL !== url) return setError('地址已更改，请先读取远程内容')
  if (!entries.length || entries.length > 50000) return setError('请提供 1 至 50000 条规则')
  const set = {
    name,
    target,
    entries,
    url,
    updated: url ? setReadAt : 0,
    hours: !ios && url ? Number($('setHours').value) : 0,
    behavior: $('setKind').value,
    disabled: !!sets[setIndex]?.disabled,
  }
  if (setIndex < 0) sets.push(set)
  else sets[setIndex] = set
  dirtyPolicy()
  drawSets()
  $('setEditor').close()
}

// Only explicit dialog actions change network or stored configurations.
for (const btn of document.querySelectorAll('[data-dismiss]'))
  btn.onclick = () => btn.closest('dialog').close()
function sheetMessage(id, msg = '') {
  text(id, msg)
  $(id).hidden = !msg
}
$('guard').onclick = () =>
  state.guard
    ? perform('guard', { enabled: false }, '已关闭直连保护')
    : $('guardDialog').showModal()
$('confirmGuard').onclick = () => {
  $('guardDialog').close()
  perform('guard', { enabled: true }, '已开启直连保护')
}
$('quickTile').onclick = async () => {
  if (!android || !authorized || $('quickTile').disabled) return
  const manual = '下拉系统快捷设置，点编辑并添加 Luma VPN。首次连接需要在应用内授权。'
  $('quickTile').disabled = true
  try {
    const {tile} = await call('addTile')
    text('tileHint', ({added:'已添加 Luma VPN 快捷开关', present:'已在系统快捷设置中添加',
      cancelled:'已取消，可随时重新添加'})[tile] || manual)
  } catch { text('tileHint', manual) }
  finally { $('quickTile').disabled = false }
}
$('vpnSettings').onclick = () => call('vpnSettings').catch((e) => toast(e.message))
let watchedGroup = '',
  watchedProfile = ''
function explainStrategy() {
  const hints = {
    quality:
      '参考最近 12 轮的成功率、平均延迟和波动。同一节点连续两轮领先至少 6 分才切换，当前节点复测失败时立即切换。',
    stable: '同一节点连续两轮快至少 50 毫秒且降幅达到 25% 才切换。当前节点复测失败时立即切换。',
    fastest: '每轮选择延迟最低的可用节点。延迟相同时保留当前选择。',
    failover: '当前节点连续两次检测失败时，切换至可用节点。全部失败则保持原选择。',
  }
  text('strategyHint', hints[$('monitorStrategy').value])
  text(
    'regionHint',
    $('monitorRegion').value
      ? '地区由名称推测。若当前节点不在所选地区，将优先切入该地区。没有可用节点时保留原选择。'
      : '仅检测本组的远程节点，排除直连、拒绝和嵌套策略组。',
  )
}
function regionChoices() {
  const root = $('moreRegions'),
    sel = $('monitorRegion')
  root.replaceChildren()
  root.hidden = !sel.value || sel.options.length < 3
  if (!root.hidden) {
    root.append(elem('small', '', t('同时考虑其他地区，最多选 7 个')))
    for (const option of sel.options) {
      if (!option.value || option.value === sel.value) continue
      const btn = elem('button', 'regionChip', LumaRegions.label(option.value))
      btn.type = 'button'
      btn.dataset.code = option.value
      btn.setAttribute('aria-pressed', 'false')
      btn.onclick = () => {
        const active = btn.getAttribute('aria-pressed') === 'true'
        if (!active && root.querySelectorAll('[aria-pressed=true]').length >= 7) return
        btn.setAttribute('aria-pressed', String(!active))
      }
      root.append(btn)
    }
  }
  explainStrategy()
}
function showProbeOptions() {
  const target = $('monitorTarget').value
  $('probeURL').hidden = target !== 'custom'
  let host = ''
  try {
    host = new URL($('probeURL').value).hostname
  } catch {}
  const backup =
    target === 'cloudflare' || (target === 'custom' && host === 'cp.cloudflare.com')
      ? 'www.gstatic.com'
      : 'cp.cloudflare.com'
  const en = language === 'en'
  $('probeNote').textContent =
    ($('useBackup').checked ? (en ? 'Fallback to ' : '备用站点 ') + backup + ' · ' : '') +
    (en
      ? 'Periodic and network-change checks use data. A manual selection disables this policy.'
      : '定期及换网后检测，可能消耗流量。手选本组节点后关闭。')
  sheetMessage('probeError')
}
$('monitorRegion').onchange = regionChoices
$('monitorStrategy').onchange = explainStrategy
$('monitorTarget').onchange = $('useBackup').onchange = $('probeURL').oninput = showProbeOptions
function openMonitor(group) {
  if (!group.nodes.some((n) => n.eligible && n.name === group.current))
    return toast('请先选中一个远程节点')
  watchedGroup = group.name
  watchedProfile = state.current
  text('monitorName', group.name)
  const counts = new Map()
  for (const n of group.nodes.filter((n) => n.eligible)) {
    const code = LumaRegions.of(n)
    if (/^[A-Z]{2}$/.test(code)) counts.set(code, (counts.get(code) || 0) + 1)
  }
  $('monitorRegion').replaceChildren(
    new Option(t('全部地区'), ''),
    ...[...counts].map(([code, n]) => new Option(LumaRegions.label(code) + ' · ' + n, code)),
  )
  const current = state.monitors?.find(w => w.group === group.name)
  $('monitorStrategy').value = current ? current.strategy || 'failover' : 'quality'
  $('monitorInterval').value = String(current?.minutes || 5)
  $('monitorLimit').value = String(current?.probeLimit || 24)
  const target = current?.target || 'google'
  $('monitorTarget').value = target.startsWith('https://') ? 'custom' : target
  $('probeURL').value = target.startsWith('https://') ? target : ''
  $('useBackup').checked = current ? !!current.backupProbe : true
  if (current?.region && !counts.has(current.region)) $('monitorRegion').add(new Option(LumaRegions.label(current.region), current.region))
  $('monitorRegion').value = current?.region || ''
  regionChoices()
  for (const opt of $('moreRegions').querySelectorAll('[data-code]'))
    if(current?.extraRegions?.includes(opt.dataset.code)) opt.setAttribute('aria-pressed','true')
  showProbeOptions()
  $('monitorDialog').showModal()
  $('monitorDialog').scrollTop = 0
}
$('confirmMonitor').onclick = async () => {
  const target =
    $('monitorTarget').value === 'custom' ? $('probeURL').value.trim() : $('monitorTarget').value
  if ($('monitorTarget').value === 'custom') {
    try {
      const u = new URL(target)
      if (
        u.protocol !== 'https:' ||
        u.username ||
        u.password ||
        u.port ||
        /[?#]/.test(target) ||
        !/\.[a-z]+$/i.test(u.hostname)
      )
        throw Error()
    } catch {
      return sheetMessage('probeError', '请检查候选地区及 HTTPS 检测地址')
    }
  }
  $('monitorDialog').close()
  await perform(
    'monitor',
    {
      id: watchedProfile,
      group: watchedGroup,
      strategy: $('monitorStrategy').value,
      region: $('monitorRegion').value,
      extraRegions: [...$('moreRegions').querySelectorAll('[aria-pressed=true]')].map(
        (btn) => btn.dataset.code,
      ),
      target,
      backupProbe: $('useBackup').checked,
      minutes: Number($('monitorInterval').value),
      probeLimit: Number($('monitorLimit').value),
      enabled: true,
    },
    '已开启智能选路',
  )
}
$('stopMonitor').onclick = () =>
  perform('monitor', { id: state.current, enabled: false }, '已关闭智能选路')

let appEntries = [],
  chosenApps = new Set()
$('appScope').onclick = async () => {
  if (state.running) return toast('请先断开 VPN 再修改分应用代理')
  const btn = $('appScope')
  btn.disabled = true
  try {
    const res = await call('listApps')
    appEntries = res.apps.sort(
      (a, b) =>
        Number(b.selected) - Number(a.selected) ||
        a.name.localeCompare(b.name, language === 'en' ? 'en-US' : 'zh-CN'),
    )
    chosenApps = new Set(appEntries.filter((a) => a.selected).map((a) => a.pkg))
    $('scopeMode').value = res.mode
    $('searchApps').value = ''
    sheetMessage('scopeError')
    drawApps()
    $('scopeDialog').showModal()
  } catch (e) {
    toast(e.message)
  } finally {
    btn.disabled = false
  }
}
function appCount() {
  text('scopeCount', '已选 ' + chosenApps.size + ' / ' + appEntries.length)
  $('saveScope').disabled = $('scopeMode').value !== 'all' && !chosenApps.size
}
function drawApps() {
  const mode = $('scopeMode').value
  $('appPicker').hidden = mode === 'all'
  text(
    'scopeInfo',
    t({
      all: '所有应用都交给 VPN 分流，Luma 自身除外。',
      allow: '只有勾选的应用通过 VPN，其余应用使用原网络。',
      exclude: '勾选的应用使用原网络，其余应用通过 VPN。',
    }[mode]) + ' ' + t('保存后下次连接生效。'),
  )
  const list = $('appList')
  list.replaceChildren()
  const query = $('searchApps').value.toLowerCase().trim()
  for (const app of appEntries) {
    if (!(app.name + ' ' + app.pkg).toLowerCase().includes(query)) continue
    const row = elem('label', 'appEntry')
    const box = elem('input')
    box.type = 'checkbox'
    box.checked = chosenApps.has(app.pkg)
    box.onchange = () => {
      if (box.checked) chosenApps.add(app.pkg)
      else chosenApps.delete(app.pkg)
      appCount()
    }
    const desc = elem('span')
    desc.append(elem('strong', '', app.name), elem('small', '', app.pkg))
    row.append(desc, box)
    list.append(row)
  }
  if (!list.childElementCount)
    list.append(elem('small', '', t(query ? '没有匹配的应用' : '没有可选的启动器应用')))
  appCount()
}
$('scopeMode').onchange = drawApps
$('searchApps').oninput = drawApps
$('clearApps').onclick = () => {
  chosenApps.clear()
  drawApps()
}
$('saveScope').onclick = async () => {
  const mode = $('scopeMode').value
  $('saveScope').disabled = true
  try {
    await call('saveApps', { mode, selected: mode === 'all' ? [] : [...chosenApps] })
    text(
      'scopeHint',
      $('scopeMode').selectedOptions[0].textContent +
        (mode === 'all' ? '' : ' · ' + chosenApps.size + ' 个应用'),
    )
    $('scopeDialog').close()
    toast('分应用设置已保存')
  } catch (e) {
    sheetMessage('scopeError', e.message)
  } finally {
    appCount()
  }
}
$('scopeDialog').onclose = () => {
  appEntries = []
  chosenApps.clear()
  $('appList').replaceChildren()
}

// Local transfer history counts only bytes. Keep the provider quota separate.
let days = [],
  period = 7,
  historyTicket = 0
const bytes = (n) => size(n).join(' ')
function openHistory(id) {
  $('historyProfile').replaceChildren(...state.profiles.map((p) => new Option(p.name, p.id)))
  $('historyProfile').value = id
  $('historyDialog').showModal()
  readHistory()
}
async function readHistory() {
  const ticket = ++historyTicket
  $('saveCSV').disabled = $('saveBudget').disabled = true
  $('sessionRanks').replaceChildren()
  $('budgetInfo').hidden = $('appMeter').hidden = $('csvResult').hidden = true
  days = []
  drawHistory()
  try {
    const data = await call('usageReport', { id: $('historyProfile').value })
    if (ticket !== historyTicket) return
    days = data.days
    organizer.report(data)
  } catch (e) {
    if (ticket === historyTicket) {
      $('historyDialog').close()
      toast(e.message)
    }
  }
}
function drawHistory() {
  const rows = days.slice(-period)
  const down = rows.reduce((n, r) => n + r.down, 0),
    up = rows.reduce((n, r) => n + r.up, 0)
  text('historyTotal', bytes(up + down))
  text('historyDown', bytes(down))
  text('historyUp', bytes(up))
  $('week').setAttribute('aria-pressed', String(period === 7))
  $('month').setAttribute('aria-pressed', String(period === 30))
  $('noTraffic').hidden = !!(up + down)
  const plot = $('historyPlot'),
    axis = $('historyAxis')
  plot.replaceChildren()
  axis.replaceChildren()
  text('historyDetail', rows.length ? '' : '正在读取…')
  const max = Math.max(1, ...rows.map((d) => d.up + d.down))
  // Include both endpoints without placing adjacent labels at the end of a cycle.
  const ticks = rows.length <= 7 ? rows.length : 5
  const labels = new Set(Array.from({ length: ticks }, (_, i) =>
    Math.round(i * (rows.length - 1) / Math.max(1, ticks - 1))))
  const choose = (day, btn) => {
    for (const b of plot.children) b.setAttribute('aria-pressed', String(b === btn))
    text('historyDetail', day.date + '　↓ ' + bytes(day.down) + '　↑ ' + bytes(day.up))
  }
  rows.forEach((day, i) => {
    const bar = elem('button', 'dayBar')
    const desc = day.date + ' 下载 ' + bytes(day.down) + ' 上传 ' + bytes(day.up)
    bar.title = desc
    bar.setAttribute('aria-label', desc)
    bar.onclick = () => choose(day, bar)
    for (const key of ['up', 'down']) {
      const part = elem('span', key)
      part.style.height = (day[key] * 100) / max + '%'
      bar.append(part)
    }
    plot.append(bar)
    axis.append(
      elem(
        'span',
        '',
        labels.has(i) ? day.date.slice(5).replace('-', '/') : '',
      ),
    )
    if (i === rows.length - 1) choose(day, bar)
  })
}
$('week').onclick = () => {
  organizer.selectRange('', 7)
}
$('month').onclick = () => {
  organizer.selectRange('', 30)
}
$('historyProfile').onchange = readHistory
$('historyDialog').onclose = () => {
  historyTicket++
  days = []
  $('sessionRanks').replaceChildren()
}
$('viewHistory').onclick = () => openHistory(state.current)

let restoring = false,
  backupData = '',
  previewed = false,
  previewToken = '',
  backupBusy = false
function clearPreview() {
  previewed = false
  previewToken = ''
  $('replaceAgree').checked = false
  $('confirmBackup').disabled = false
  $('backupPreview').hidden = true
  $('restoreNames').replaceChildren()
  sheetMessage('backupError')
  sheetMessage('backupResult')
  $('openBackups').hidden = true
  text('confirmBackup', restoring ? '预览备份' : '导出加密备份')
}
function backupTab(restore) {
  restoring = restore
  backupData = ''
  $('backupPassword').value = $('repeatPassword').value = $('backupFile').value = ''
  text('backupFilename', '')
  clearPreview()
  $('exportTab').setAttribute('aria-pressed', String(!restore))
  $('restoreTab').setAttribute('aria-pressed', String(restore))
  $('backupInput').hidden = !restore
  $('dailyTools').hidden = restore
  text('dailyToggle', state.archiveActive ? '关闭定时备份' : '用此密码开启定时备份')
  $('archiveSelect').replaceChildren(new Option(t('选择本机定时备份'), ''))
  $('archiveSelect').hidden = true
  if (restore) call('archiveList').then(items=>{
    if (!restoring || !items?.length) return
    for (const a of items) $('archiveSelect').append(new Option(new Date(a.saved).toLocaleString(), a.key))
    $('archiveSelect').hidden = false
  }).catch(e=>sheetMessage('backupError', e.message))
  $('passwordAgain').hidden = restore
  text(
    'backupHint',
    restore
      ? '请先断开代理，预览后选择恢复方式。备份可能启用定时更新或智能选路，请仅导入可信文件。'
      : '包含全部配置、订阅凭据、规则和收藏。请保管好密码，遗失后无法恢复。流量历史和设备设置不会导出。',
  )
}
$('archiveSelect').onchange = () => {
  clearPreview()
  backupData = $('backupFile').value = ''
  text('backupFilename', $('archiveSelect').value)
}
$('dailyToggle').onclick = async () => {
  if (backupBusy) return
  const enabled = !state.archiveActive, password = enabled ? $('backupPassword').value : ''
  if (enabled && [...password].length < 8) return sheetMessage('backupError','请使用至少 8 个字符的密码')
  if (enabled && password !== $('repeatPassword').value) return sheetMessage('backupError','两次输入的密码不一致')
  backupBusy = $('backupDialog').inert = true
  try {
    const s = await call('autoArchive',{enabled,password})
    epoch++
    show(s)
    backupTab(false)
    sheetMessage('backupResult', enabled ? '已创建首份本机备份' : '已停止定时备份，已有副本仍保留')
  } catch (e) { sheetMessage('backupError',e.message) }
  finally {backupBusy = $('backupDialog').inert = false}
}
function restoreChoice(){
  const mode = $('restoreMode').value
  $('replaceAgree').checked = false
  $('replaceLine').hidden = mode !== 'replace'
  $('confirmBackup').disabled = mode === 'replace'
  text('confirmBackup',mode === 'append' ? '确认追加并切换' : '确认恢复')
  text('restoreModeHint', {
    append:'全部另存为新配置，并切换到备份中的活动配置。',
    skip:'仅导入新来源，保持当前配置。',
    merge:'同源时保留本机设置，补充缺少的收藏、规则与标注。新来源将追加。',
    replace:'同源时覆盖配置内容，保留本机流量历史。新来源将追加。'
  }[mode])
}
$('restoreMode').onchange = restoreChoice
$('replaceAgree').onchange = () => { $('confirmBackup').disabled = !$('replaceAgree').checked }
$('backupTools').onclick = () => {
  if (ios && state.running) return toast(t('请先断开 VPN'))
  backupTab(false)
  $('backupDialog').showModal()
}
$('exportTab').onclick = () => backupTab(false)
$('restoreTab').onclick = () => backupTab(true)
$('backupPassword').oninput = $('repeatPassword').oninput = clearPreview
$('backupDialog').oncancel = (event) => {
  if (backupBusy) event.preventDefault()
}
$('backupDialog').onclose = () => {
  backupTab(false)
  if (android) call('clearBackup').catch(() => {})
}
$('chooseBackup').onclick = async () => {
  clearPreview()
  backupData = $('archiveSelect').value = $('backupFile').value = ''
  text('backupFilename','')
  if (!android && !ios) {
    $('backupFile').click()
    return
  }
  clearPreview()
  text('backupFilename', '')
  try {
    const res = await call('pickBackup')
    if (!restoring || !$('backupDialog').open || $('archiveSelect').value) return
    if (ios && res.ok) backupData = res.data
    if (res.ok) text('backupFilename', '已选中备份文件')
  } catch (e) {
    sheetMessage('backupError', e.message)
  }
}
$('backupFile').onchange = async () => {
  const file = $('backupFile').files[0]
  if (!file) return
  clearPreview()
  backupData = ''
  text('backupFilename', '')
  try {
    if (file.size > 11 * 1024 * 1024) throw Error('备份文件不能超过 11 MiB')
    const data = await file.text()
    if (!restoring || $('backupFile').files[0] !== file) return
    backupData = data
    text('backupFilename', file.name)
  } catch (e) {
    sheetMessage('backupError', e.message)
  }
}
$('openBackups').onclick = () =>
  call('backupFolder').catch((e) => sheetMessage('backupError', e.message))
$('confirmBackup').onclick = async () => {
  if (backupBusy) return
  const password = $('backupPassword').value
  if ([...password].length < 8) return sheetMessage('backupError', '请使用至少 8 个字符的密码')
  if (!restoring && password !== $('repeatPassword').value)
    return sheetMessage('backupError', '两次输入的密码不一致')
  if (restoring && !$('backupFilename').textContent)
    return sheetMessage('backupError', '请先选择备份文件')
  sheetMessage('backupError')
  const dialog = $('backupDialog')
  backupBusy = true
  dialog.inert = true
  try {
    if (!restoring) {
      const res = await call('backup', { password })
      if (res.cancelled) return
      $('backupPassword').value = $('repeatPassword').value = ''
      sheetMessage('backupResult', res.path ? '已保存加密备份 · ' + res.path : '加密备份已保存')
      $('openBackups').hidden = !res.path
    } else if (!previewed) {
      const res = await call('previewBackup', { password, value: backupData, archive:$('archiveSelect').value })
      previewToken = res.token
      const ambiguous = res.repeated || res.rows.some(r=>r.matches>1)
      $('restoreNames').replaceChildren(...res.rows.map(r=>{
        const status = !r.matches ? t('新来源') : r.matches>1 ? t('多份同源') : [r.local===r.name?'':r.local,t(r.changed?'有差异':'同源')].filter(Boolean).join(' · ')
        return elem('small','',r.name+' · '+status+' · '+t('收藏')+' '+r.stars+' · '+t('规则')+' '+r.rules)
      }))
      for (const opt of $('restoreMode').options) opt.disabled = ambiguous && ['merge','replace'].includes(opt.value)
      $('restoreMode').value='append'
      $('restoreCount').textContent = res.rows.length+' · '+t(ambiguous?'同源配置重复，请追加或跳过':'配置预览')
      restoreChoice()
      $('backupPreview').hidden = false
      previewed = true
      $('restoreMode').scrollIntoView({block:'nearest'})
    } else {
      const strategy = $('restoreMode').value
      if (!previewToken || (strategy==='replace' && !$('replaceAgree').checked)) return
      const s = await call('restore', { password, value: backupData, enabled: true, archive:$('archiveSelect').value,token:previewToken,strategy })
      epoch++
      dialog.close()
      show(s)
      navigate('config')
      toast(t('已完成恢复'))
    }
  } catch (e) {
    if (previewed) clearPreview()
    sheetMessage('backupError', e.message)
  } finally {
    dialog.inert = false
    backupBusy = false
  }
}
// The native entry points independently enforce this gate for VPN launches,
// quick settings and scheduled work. The disclosure itself is entirely offline.
const healthPanel = createHealthPanel()
const dashboard = createDashboard()
const organizer = createOrganizer()
const syncTools = createSyncTools()
const composer = createComposer()
const networkTools = createNetworkTools()
const workbench = createWorkbench()
window.lumaBack = () => {
  const open = Array.from(document.querySelectorAll('dialog[open]'))
  if (open.length) {
    const top = open.find((d) => d.id === 'legalDialog') || open.at(-1)
    if (!top.inert && top.dispatchEvent(new Event('cancel', { cancelable: true }))) top.close()
    return true
  }
  if (!authorized || !state || page === 'home') return false
  if (page === 'config' && editing) {
    if (!busy) $('cancelEdit').click()
    return true
  }
  navigate('home')
  return true
}
let privacyRevision = 3,
  authorized = false,
  declined = false
const mobileApp = !!(android || ios)
document.body.classList.toggle('mobile', mobileApp)
setAppearance('system')
const profileEditor = createProfileEditor()
const mobileFlow = createMobileFlow()
const folderTools = createFolders()
const workshop = createNodeWorkshop()
const copy = () => LumaLegal[language]
function renderWelcome() {
  const c = copy()
  document.body.classList.add('initializing')
  $('welcome').hidden = false
  $('welcome').scrollTop = 0
  $('welcomeTitle').textContent = declined ? c.paused : c.headline
  $('welcomeIntro').textContent = declined ? c.pauseNote : c.intro
  $('welcomeLanguage').textContent = c.change
  $('agree').textContent = declined ? c.review : c.accept
  $('decline').textContent = c.decline
  $('decline').hidden = declined
  const list = $('disclosureList')
  list.replaceChildren()
  if (!declined)
    for (const [path, title, note] of c.rows) {
      const row = elem('div'),
        glyph = elem('i'),
        body = elem('div')
      icon(glyph, path)
      body.append(elem('strong', '', title), elem('p', '', note))
      row.append(glyph, body)
      list.append(row)
    }
  for (const b of document.querySelectorAll('[data-legal]')) b.textContent = c[b.dataset.legal]
  $('legalDialog').querySelector('.icon').setAttribute('aria-label', c.leave)
}
for (const btn of document.querySelectorAll('[data-legal]'))
  btn.onclick = () => {
    const c = copy(),
      kind = btn.dataset.legal
    $('legalTitle').textContent = c[kind]
    $('legalClose').textContent = c.leave
    const body = $('legalCopy')
    body.replaceChildren()
    for (const [title, p] of c[kind + 'Body'])
      body.append(elem('strong', '', title), elem('p', '', p))
    $('legalDialog').showModal()
    $('legalDialog').scrollTop = 0
  }
function accessError(err) {
  if (authorized && !$('guide').open) return toast(err.message)
  const target = $('guide').open ? 'guideError' : 'welcomeError'
  $(target).hidden = false
  $(target).textContent = t(err.message)
}
async function changeLanguage(event) {
  const button = event.currentTarget
  const next = button.dataset.language || (language === 'en' ? 'zh' : 'en')
  if (next === language) return
  try {
    if (authorized && (busy || $('save').disabled || (editing && $('pull').disabled)))
      return accessError(Error('请稍候'))
    if (authorized && (profileChanged() || dirty))
      return accessError(Error('请先保存或放弃更改，再切换语言。'))
    button.disabled = true
    await call('language', { value: next })
    if (authorized) {
      if (page !== 'home') history.replaceState({languagePage: page}, '')
      location.reload()
      return
    }
    language = next
    document.documentElement.lang = next === 'en' ? 'en' : 'zh-CN'
    renderWelcome()
  } catch (e) {
    accessError(e)
  } finally {
    button.disabled = false
  }
}
for (const button of document.querySelectorAll('[data-language]')) button.onclick = changeLanguage
$('welcomeLanguage').onclick = $('changeLanguage').onclick = changeLanguage
$('decline').onclick = () => {
  declined = true
  renderWelcome()
}
$('agree').onclick = async () => {
  if (declined) {
    declined = false
    renderWelcome()
    return
  }
  $('agree').disabled = true
  try {
    const status = await call('privacyConsent', { revision: privacyRevision, enabled: true })
    if (status.accepted !== true || status.revision !== privacyRevision)
      throw Error('请先阅读并同意隐私说明')
    enterApp()
  } catch (e) {
    accessError(e)
  } finally {
    $('agree').disabled = false
  }
}
$('withdraw').onclick = async () => {
  syncTools.clearWatch()
  workbench.forget()
  try {
    if (state?.running) throw Error('请先断开 VPN 再撤回同意')
    const status = await call('privacyConsent', { revision: privacyRevision, enabled: false })
    if (status.accepted === false) {
      authorized = false
      epoch++
      location.reload()
    }
  } catch (e) {
    accessError(e)
  }
}
let refreshPolicy = 'auto',
  lowPower = false
const reducedRefresh = () =>
  mobileApp && (refreshPolicy === 'reduced' || (refreshPolicy === 'auto' && lowPower))
function drawRefreshPolicy() {
  $('refreshLine').hidden = !mobileApp
  $('refreshPolicy').value = refreshPolicy
  text(
    'refreshHint',
    reducedRefresh()
      ? '已连接时概览每 3 秒刷新一次，未连接时每 10 秒一次。VPN 保持运行。'
      : '已连接时概览每秒刷新，未连接时每 5 秒一次。切到后台暂停刷新。',
  )
}
window.lumaPowerSaving = (enabled) => {
  if (!mobileApp) return
  lowPower = enabled === true
  if (authorized) {
    drawRefreshPolicy()
    schedulePoll()
  }
}
async function changeRefresh(value) {
  $('refreshPolicy').disabled = true
  try {
    const result = await call('refreshPolicy', value ? { value } : {})
    if (['auto', 'normal', 'reduced'].includes(result.policy)) refreshPolicy = result.policy
    lowPower = result.lowPower === true
  } catch (e) {
    if (value) toast(e.message)
  } finally {
    $('refreshPolicy').disabled = false
    drawRefreshPolicy()
    schedulePoll()
  }
}
$('refreshPolicy').onchange = () => changeRefresh($('refreshPolicy').value)
// Suspend UI work independently of the VPN and the subscription scheduler.
// Native pause/resume also covers WebViews that do not update document.hidden.
let pollTimer,
  nativeVisible = true
function schedulePoll() {
  clearTimeout(pollTimer)
  if (!authorized || !nativeVisible || document.hidden) return
  const live = state?.running || state?.speed?.running || state?.batch?.running
  const transition = ['connecting', 'recovering', 'refreshing', 'offline'].includes(state?.vpnPhase)
  const delay =
    !mobileApp ||
    !state ||
    transition ||
    state?.speed?.running ||
    state?.batch?.running ||
    ['streams', 'journal'].includes(page) ||
    $('healthDialog').open
      ? 1000
      : reducedRefresh()
        ? live
          ? page === 'home' || page === 'nodes'
            ? 3000
            : 6000
          : 10000
        : live
          ? page === 'home' || page === 'nodes'
            ? 1000
            : 3000
          : 5000
  pollTimer = setTimeout(resumePolling, delay)
}
async function resumePolling() {
  clearTimeout(pollTimer)
  if (!authorized || !nativeVisible || document.hidden) return
  await poll()
  schedulePoll()
}
// Coalesce system VPN notifications without racing an outstanding bridge
// call or displaying a stale status from the previous provider session.
let vpnRefresh
window.lumaVPNChanged = () => {
  if (!ios || !authorized || !nativeVisible || document.hidden) return
  clearTimeout(vpnRefresh)
  vpnRefresh = setTimeout(() => {
    if (busy || reading) return window.lumaVPNChanged()
    resumePolling()
  }, 180)
}
window.lumaVisibility = (visible) => {
  nativeVisible = !!visible
  if (!visible || document.hidden) {
    if (profileMenu.open) profileMenu.close()
    if ($('qrChoices').open) $('qrChoices').close()
    clearTimeout(vpnRefresh)
    mobileFlow.closePicker()
    if (authorized) workshop.background()
    glassNav?.cancel()
    dashboard.clearExit()
    clearTimeout(pollTimer)
    historyPoints.length = 0
    return
  }
  resumePolling()
}
function enterApp() {
  if (authorized) return
  authorized = true
  const c = copy()
  localizeLabels()
  dateTime = new Intl.DateTimeFormat(language === 'en' ? 'en-US' : 'zh-CN', {
    hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false,
  })
  arrangeNavigation()
  compactNav.addEventListener('change', arrangeNavigation)
  if (ios) $('privacyLinks').before($('refreshLine'), $('supportProject'))
  if (mobileApp) {
    changeRefresh()
    text('guideImport', '1. 点「导入配置」，粘贴订阅或节点，也可扫码、选图或导入文件。')
    text('guideRoute', '3. 点首页线路切换节点或查看策略组。要检查当前节点，点「网络诊断」再点「一键诊断」。')
    for (const id of ['quickQR', 'chooseQR']) $(id).querySelector('span').textContent = t('选图')
  } else {
    const shortcut = /Mac/.test(navigator.platform) ? '⌘ V' : 'Ctrl + V'
    text(
      'profileTip',
      language === 'en'
        ? 'Drop a QR image here or paste a screenshot with ' + shortcut
        : '拖入二维码图片，或按 ' + shortcut + ' 粘贴截图',
    )
  }
  $('privacyLinks').hidden = !mobileApp
  for (const button of document.querySelectorAll('[data-language]'))
    button.setAttribute('aria-pressed', String(button.dataset.language === language))
  $('changeLanguage').textContent = c.change
  $('languageNotice').textContent = c.notice
  $('withdraw').textContent = c.withdraw
  for (const b of document.querySelectorAll('[data-legal]')) b.textContent = c[b.dataset.legal]
  $('welcome').hidden = true
  document.body.classList.remove('initializing')
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) mobileFlow.closePicker()
    resumePolling()
  })
  resumePolling()
}
async function boot() {
  if (!mobileApp) {
    try {
      const saved = await call('language')
      // Migrate a pre-existing desktop session only if no durable preference exists.
      const previous = sessionStorage.getItem('lumaLanguage')
      if (!saved.language && (previous === 'zh' || previous === 'en')) {
        language = previous
        await call('language', {value: language})
      } else language = saved.language === 'en' ? 'en' : 'zh'
      sessionStorage.removeItem('lumaLanguage')
    } catch (e) {
      toast(e.message)
    }
    enterApp()
    return
  }
  try {
    const status = await call('privacyStatus')
    language = status.language === 'en' ? 'en' : 'zh'
    document.documentElement.lang = language === 'en' ? 'en' : 'zh-CN'
    if (status.revision !== privacyRevision) throw Error('请更新应用后重试')
    if (status.accepted === true) enterApp()
    else renderWelcome()
  } catch (e) {
    renderWelcome()
    accessError(e)
  }
}
boot()

// Managed downloads outlive this dialog. Startup downloads remain separate
// and are cancelled when their confirmation sheet is dismissed.
function assetHeadline(j) {
  const phase = {
    done: '更新完成',
    paused: '已暂停',
    failed: '下载失败',
    waiting: '等待网络恢复',
    verifying: '正在校验文件…',
    retrying: '正在重试',
    connecting: '正在连接…',
    downloading: '正在下载…',
  }
  const percent =
    j.phase === 'downloading' && j.total > 0
      ? Math.min(100, Math.floor((j.received * 100) / j.total)) + '%'
      : ''
  return [j.automatic && t('自动更新'), j.file, t(phase[j.phase] || '正在连接…'), percent]
    .filter(Boolean)
    .join(' · ')
}
;(() => {
  const dialog = $('assetDialog'),
    route = $('assetRoute')
  let plan,
    task,
    pendingAction = false,
    epoch = 0,
    timer,
    last,
    lastRate = ''
  const en = () => language === 'en'
  const active = (j) => j && !['done', 'failed', 'paused', 'cancelled'].includes(j.phase)
  const selection = () => {
    const index = route.selectedIndex
    if (index < 0) return { group: '', value: '' }
    const value = plan.nodes[index]
    return value ? { group: 'node', value } : { group: 'direct', value: '' }
  }
  const locked = () => pendingAction || !!active(task)
  function syncControls() {
    route.disabled = locked() || !route.options.length
    const blocked = locked() || route.selectedIndex < 0
    for (const button of $('assetItems').querySelectorAll('button')) button.disabled = blocked
    $('assetMissing').disabled = blocked
    $('assetAuto').disabled = locked() || (!plan.policy && route.selectedIndex < 0)
    $('pauseAsset').disabled = pendingAction
    text(
      'assetRouteNote',
      !route.options.length
        ? '直连保护已开启，当前配置没有独立节点。'
        : selection().group === 'node'
          ? '仅通过所选节点访问 GitHub，可能消耗流量。失败后不会自动直连。'
          : '通过当前网络直接访问 GitHub，可能消耗流量。',
    )
  }
  function progress(j) {
    task = j
    $('assetMeter').hidden = !active(j)
    syncControls()
    if (!active(j)) return
    $('assetStage').textContent = assetHeadline(j)
    const bar = $('assetBar')
    if (j.total > 0) {
      bar.max = j.total
      bar.value = j.received
    } else bar.removeAttribute('value')
    const now = performance.now()
    if (!last || last.id !== j.id || last.file !== j.file || last.n > j.received) {
      last = { id: j.id, file: j.file, n: j.received, at: now }
      lastRate = ''
    } else if (now - last.at >= 1000) {
      lastRate = bytes((1000 * (j.received - last.n)) / (now - last.at)) + '/s'
      last.n = j.received
      last.at = now
    }
    const resume = j.offset
      ? t('已从断点继续')
      : j.phase === 'downloading' && j.resumable === false
        ? t('此来源无法续传')
        : ''
    $('assetTransfer').textContent = [
      j.index && j.index + '/' + j.count,
      bytes(j.received || 0) + (j.total ? ' / ' + bytes(j.total) : ''),
      lastRate,
      resume,
    ]
      .filter(Boolean)
      .join(' · ')
  }
  function render(data, keep) {
    const prev = keep && route.options.length && plan ? selection() : null
    plan = data
    const pref = (active(plan.job) && plan.route) ||
      prev ||
      plan.route ||
      plan.policy || { value: plan.preferred }
    route.replaceChildren(...plan.nodes.map((name, i) => new Option(name, String(i))))
    if (plan.direct) route.add(new Option(t('直接下载'), 'direct'))
    const idx = plan.nodes.indexOf(pref.value)
    if (pref.group === 'direct' && plan.direct) route.value = 'direct'
    else if (idx >= 0) route.selectedIndex = idx
    else if (pref.group === 'node') route.selectedIndex = -1
    $('assetContext').textContent =
      state.name + ' · ' + t('关闭面板后继续下载，新文件在下次启动代理时生效。')
    $('assetItems').replaceChildren(
      ...plan.assets.map((a) => {
        const line = elem('div', 'dbRow'),
          info = elem('div'),
          button = elem('button', 'secondary')
        const title = elem('strong', '', a.name)
        title.append(elem('span', 'dbBadge', a.format))
        if (a.required) title.append(elem('span', 'dbRequired', t('必需')))
        const details = a.ready
          ? [bytes(a.size), new Date(a.updated * 1000).toLocaleDateString(en() ? 'en-US' : 'zh-CN')]
          : [t('未安装或已损坏')]
        if (a.saved) details.push(t('可续传') + ' ' + bytes(a.saved) + ' / ' + bytes(a.total))
        info.append(title, elem('small', '', details.join(' · ')))
        button.textContent = t(a.saved ? '继续下载' : a.ready ? '更新' : '下载')
        button.onclick = () => run('geoFetch', { asset: a.name })
        line.append(info, button)
        return line
      }),
    )
    $('assetMissing').hidden = !plan.assets.some((a) => a.required && !a.ready)
    const auto = plan.policy
    $('assetAuto').setAttribute('aria-checked', String(!!auto))
    text('assetAuto', auto ? '关闭' : '开启')
    const via = auto && (auto.group === 'direct' ? t('直接下载') : auto.value)
    $('assetAutoNote').textContent = [
      via,
      t('仅对当前配置生效。连接期间按所选线路更新已安装且需要的地区库。'),
      state.vpn && t('移动端仅在非计费 Wi-Fi 下自动更新。'),
    ]
      .filter(Boolean)
      .join(' · ')
    const job = plan.job
    progress(job)
    const msg = job && !active(job) ? assetHeadline(job) : ''
    sheetMessage('assetResult', msg)
    sheetMessage('assetError', job?.phase === 'failed' ? job.message : '')
  }
  function watch(token) {
    clearTimeout(timer)
    if (!dialog.open || token !== epoch || !active(task)) return
    timer = setTimeout(async () => {
      if (!dialog.open || token !== epoch) return
      try {
        const job = await call('geoStatus', { id: task.id })
        if (token !== epoch) return
        if (!active(job)) return load(true)
        progress(job)
      } catch {
        if (token === epoch) return load(true)
      }
      watch(token)
    }, 550)
  }
  async function load(keep) {
    const token = ++epoch
    clearTimeout(timer)
    pendingAction = true
    if (plan) syncControls()
    try {
      const data = await call('geoList', { id: state.current })
      if (token !== epoch || !dialog.open) return
      if (data.id !== state.current) return dialog.close()
      render(data, keep)
      watch(token)
    } catch (e) {
      if (token === epoch) {
        dialog.close()
        toast(e.message)
      }
    } finally {
      if (token === epoch) {
        pendingAction = false
        if (plan) syncControls()
      }
    }
  }
  async function run(action, params = {}) {
    if (!plan || pendingAction || !dialog.open) return
    const token = ++epoch
    clearTimeout(timer)
    pendingAction = true
    syncControls()
    sheetMessage('assetError')
    sheetMessage('assetResult')
    try {
      const reply = await call(action, {
        id: plan.id,
        revision: plan.revision,
        ...selection(),
        ...params,
      })
      if (token !== epoch || !dialog.open) return
      if (action === 'geoFetch' && active(reply)) {
        progress(reply)
        watch(token)
      } else return load(true)
    } catch (e) {
      if (token === epoch) {
        sheetMessage('assetError', e.message)
        watch(token)
      }
    } finally {
      if (token === epoch) {
        pendingAction = false
        syncControls()
      }
    }
  }
  route.onchange = syncControls
  $('openAssets').onclick = () => {
    if (!state?.current || dialog.open || busy) return
    plan = task = last = null
    $('assetItems').replaceChildren()
    route.replaceChildren()
    text('assetContext', '正在检查地区数据…')
    $('assetMissing').hidden =
      $('assetMeter').hidden =
      $('assetError').hidden =
      $('assetResult').hidden =
        true
    $('assetAuto').disabled = route.disabled = true
    text('assetRouteNote', '')
    text('assetAutoNote', '')
    dialog.showModal()
    dialog.scrollTop = 0
    load(false)
  }
  $('pauseAsset').onclick = () => run('geoPause', { id: task.id })
  $('assetAuto').onclick = () => run('geoPolicy', { enabled: !plan.policy })
  $('assetMissing').onclick = () => run('geoFetch', { asset: 'missing' })
  dialog.onclose = () => {
    epoch++
    clearTimeout(timer)
    route.replaceChildren()
    plan = task = null
  }
})()
