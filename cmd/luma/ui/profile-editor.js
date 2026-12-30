'use strict'

function certificateNotice(count) {
  if (!count) return ''
  return language === 'en'
    ? count + (count === 1 ? ' node skips' : ' nodes skip') + ' certificate verification. Only use trusted sources. '
    : count + ' 个节点会跳过证书验证，请确认来源可信。'
}

function nodeImportNotice(format) {
  if (typeof format !== 'string' || !format.endsWith(' JSON')) return ''
  return language === 'en' ? 'Only proxy nodes are imported. Routes, DNS and inbounds are ignored.'
    : '只导入代理节点。原配置中的路由、DNS 和入站设置将忽略。'
}

// Keep one plain textarea for native selection, undo, IME and screen readers.
// The gutter renders only the visible line numbers, even for a 2 MiB draft.
function createProfileEditor() {
  const area = $('yaml'), feedback = $('editorFeedback'), gutter = $('lineNumbers')
  const tr = (zh, en) => language === 'en' ? en : zh
  let version = 0, lines = 1, badLine = 0, frame = 0

  function drawNumbers() {
    if (frame) return
    frame = requestAnimationFrame(() => {
      frame = 0
      if (!area.clientHeight || area.wrap !== 'off') return
      const step = parseFloat(getComputedStyle(area).lineHeight)
      const top = Math.max(0, area.scrollTop)
      const start = Math.floor(top / step)
      const end = Math.min(lines, start + Math.ceil(area.clientHeight / step) + 1)
      const numbers = []
      for (let i = start + 1; i <= end; ++i) {
        const n = document.createElement('div')
        n.textContent = i
        if (i === badLine) n.className = 'badLine'
        numbers.push(n)
      }
      gutter.style.transform = 'translateY(' + (start * step - top) + 'px)'
      gutter.replaceChildren(...numbers)
    })
  }
  function stats() {
    const value = area.value
    lines = 1
    for (let i = value.indexOf('\n'); i >= 0; i = value.indexOf('\n', i + 1)) ++lines
    const bytes = new TextEncoder().encode(value).length
    const size = bytes < 1024 ? bytes + ' B' : bytes < 1048576 ?
      (bytes / 1024).toFixed(1) + ' KiB' : (bytes / 1048576).toFixed(2) + ' MiB'
    const count = tr(lines + ' 行', lines + (lines === 1 ? ' line' : ' lines'))
    $('codeStats').textContent = count + ' · ' + size + ' / 2 MiB'
    $('codeStats').classList.toggle('overLimit', bytes > 2097152)
    gutter.parentElement.style.width = Math.max(4, String(lines).length + 2) + 'ch'
    drawNumbers()
  }

  function clear() {
    ++version
    badLine = 0
    feedback.hidden = true
    $('errorTools').hidden = true
    $('locateIssue').onclick = null
    $('checkDraft').disabled = false
    for (const field of $('editor').querySelectorAll('[aria-invalid]')) field.removeAttribute('aria-invalid')
    drawNumbers()
  }
  // A wrapped visual row is not a source line. Return to numbered view
  // when locating an error without inserting line breaks into the draft.
  function wrap(enabled) {
    area.wrap = enabled ? 'soft' : 'off'
    $('wrapDraft').setAttribute('aria-pressed', String(enabled))
    gutter.parentElement.hidden = enabled
    drawNumbers()
  }
  $('wrapDraft').onclick = () => wrap(area.wrap === 'off')
  function reset() {
    clear()
    queueMicrotask(() => workshop.changed())
    area.scrollLeft = area.scrollTop = 0
    stats()
  }
  $('editor').addEventListener('input', (e) => {
    if (e.target.id === 'file') return
    clear()
    if (e.target === area) stats()
  })
  $('fileLabel').onkeydown = (e) => {
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault()
      $('fileLabel').click()
    }
  }
  area.addEventListener('scroll', drawNumbers, { passive: true })
  new ResizeObserver(drawNumbers).observe(area)

  function locate(field, line) {
    if (line) wrap(false)
    field.focus({preventScroll: true})
    if (line) {
      const value = area.value
      let start = 0
      for (let i = 1; i < line; ++i) start = value.indexOf('\n', start) + 1
      const end = value.indexOf('\n', start)
      area.setSelectionRange(start, end < 0 ? value.length : end)
      area.scrollLeft = 0
      area.scrollTop = (line - 0.5) * parseFloat(getComputedStyle(area).lineHeight) - area.clientHeight / 2
    }
    field.scrollIntoView({block: 'center'})
  }

  function describe(e) {
    const d = e.issue || {}
    const section = {
      proxies: tr('节点', 'Node'), 'proxy-groups': tr('策略组', 'Group'), rules: tr('规则', 'Rule'),
      outbounds: tr('出站', 'Outbound'), links: tr('链接', 'Link'), dns: 'DNS', 'proxy-providers': 'proxy-providers',
    }[d.section]
    const where = [
      d.decoded && tr('解码后', 'Decoded text'),
      d.line && tr('第 ' + d.line + ' 行', 'Line ' + d.line),
      section && (d.item ? tr('第 ' + d.item + ' 个' + section, section + ' ' + d.item) : section),
      d.field,
    ].filter(Boolean).join(' · ')
    const advice = editorAdvice[d.code]
    const title = where || t(e.message)
    const hint = advice ? tr(...advice) : where ? t(e.message) : ''
    return {title, hint}
  }

  function show(ok, title, hint, field, line = 0) {
    clear()
    $('toast').hidden = true
    feedback.hidden = false
    feedback.dataset.state = ok ? 'valid' : 'error'
    icon($('feedbackIcon'), ok ? 'check' : 'alert')
    $('feedbackTitle').textContent = title
    $('feedbackHint').textContent = hint
    $('feedbackHint').hidden = !hint
    const jump = $('locateIssue')
    jump.hidden = !field
    if (field) {
      field.setAttribute('aria-invalid', 'true')
      badLine = line
      jump.textContent = line ? tr('定位到第 ' + line + ' 行', 'Go to line ' + line) : tr('去修改', 'Edit')
      jump.onclick = () => locate(field, line)
    }
    feedback.scrollIntoView({block: 'nearest'})
  }
  function report(e, target = 'yaml') {
    const {title, hint} = describe(e)
    const d = e.issue || {}
    const line = target === 'yaml' && !d.decoded && d.line > 0 && d.line <= lines ? d.line : 0
    show(false, title, hint, target && $(target), line)
    workshop.issue(d, target)
  }

  async function check(format) {
    if (!editing || busy || $('checkDraft').disabled || $('pull').disabled) return
    if (!area.value.trim()) return report(Error('请先粘贴配置内容或选择文件'))
    clear()
    const ticket = version
    $('checkDraft').disabled = true
    try {
      const result = await call('previewImport', { value: area.value, id: editID })
      if (version !== ticket || !editing) return
      if (!Number.isInteger(result.count)) throw Error('无法读取配置')
      const count = result.count ? tr(result.count + ' 个节点', result.count + (result.count === 1 ? ' node' : ' nodes')) :
        tr('没有内置节点', 'No inline nodes')
      show(true, t('本地校验通过') + ' · ' + count, certificateNotice(result.unverified) +
        (nodeImportNotice(format) || tr('尚未保存，未测试连接。', 'Not saved. Connectivity has not been tested.')))
    } catch (e) {
      if (ticket === version && editing) report(e)
    } finally {
      if (ticket === version) $('checkDraft').disabled = false
    }
  }
  $('checkDraft').onclick = check
  return { clear, reset, check, report, describe, go: line => locate(area, line), version: () => version }
}

// The bridge supplies only fixed diagnostic codes and positions. Never include
// parser messages, a node URI or the contents of the offending line here.
const editorAdvice = {
  outboundJSON: ['请粘贴完整的 JSON 对象或出站数组，检查引号、逗号、括号和字段类型。','Paste the complete JSON object or outbound array. Check quotes, commas, brackets and field types.'],
  outboundProtocol: ['此出站协议暂不支持。可向服务商获取 VLESS、Trojan、VMess 或 Shadowsocks 分享链接。','Unsupported outbound. Ask for VLESS, Trojan, VMess or Shadowsocks share links.'],
  outboundServer: ['请填写服务器域名或 IP，把端口放在单独的端口字段。','Enter a hostname or IP address and use a separate port field.'],
  outboundTransport: ['此传输设置暂不支持或不完整。请核对 TCP、WebSocket、gRPC 和 TLS 参数，或使用节点分享链接。','Unsupported or incomplete transport. Check TCP, WebSocket, gRPC and TLS settings or use a share link.'],
  outboundChain: ['此节点依赖代理链或插件，无法单独转换。请使用服务商提供的 mihomo 配置。','This node requires a proxy chain or plugin. Use a mihomo profile from the provider.'],
  outboundCert: ['无法转换自定义证书、证书指纹绑定或禁用 SNI 的设置。请检查 TLS 配置。','Custom certificates, certificate pins and disabled SNI cannot be converted. Check the TLS settings.'],
  outboundCount: ['转换结果超出限制。请分批导入，每次最多 4096 个节点且不超过 2 MiB。','Split the input into batches of at most 4,096 nodes and 2 MiB.'],
  identical: ['与前面的节点参数相同，将保留首次出现的节点。', 'Identical connection settings. Only the first occurrence will be kept.'],
  yaml: ['检查这一行和上一行的缩进。冒号后留一个空格，同级字段对齐。', 'Check indentation here and above. Align sibling keys and add a space after each colon.'],
  tab: ['YAML 缩进不能用 Tab。请改用空格，并与同级字段对齐。', 'Replace leading tabs with spaces and align sibling keys.'],
  key: ['同一层级出现重复字段。请合并内容，保留一个字段名。', 'Merge duplicate keys at this indentation level.'],
  bracket: ['YAML 列表或对象未闭合。检查逗号、引号以及成对的 [] 和 {}。', 'Check YAML commas, quotes and matching [] or {}.'],
  shape: ['字段类型不匹配。proxies、proxy-groups 和 rules 都需要列表，每一项可用短横线开头。', 'Check field types. Use lists for proxies, proxy-groups and rules. Start each entry with a dash.'],
  encoding: ['无法识别内容。请粘贴完整的 Base64、每行一条节点链接，或选择 UTF-8 编码的 YAML 文件。', 'Paste complete Base64 text, one node link per line, or select a UTF-8 YAML file.'],
  html: ['收到的是网页。请从服务商复制订阅地址，检查登录状态及订阅有效期。', 'This is a web page. Copy the subscription URL from your provider and check whether it has expired.'],
  scheme: ['不支持这条链接的协议。请使用完整的节点分享链接。HTTPS 订阅地址请填在上方单独读取。', 'Unsupported link scheme. Paste a supported share link, or fetch the HTTPS subscription separately.'],
  link: ['节点链接不完整或格式有误。每行只放一条完整链接，检查协议、服务器和端口。', 'Use one complete link per line. Check the protocol, server and port.'],
  missing: ['缺少必填字段。请按服务商提供的配置补全上面的字段。', 'A required field is missing. Fill it in using your provider’s settings.'],
  protocol: ['无法识别节点类型。请核对 type 的协议名和大小写。', 'Unknown node type. Check the spelling and case of type.'],
  port: ['节点端口应为 1 到 65535 的整数。请移除地址、单位或其他字符。', 'Use a numeric port from 1 to 65535 without a host or suffix.'],
  duplicate: ['名称重复或与内置名称冲突。请改成唯一名称，并同步更新策略组和规则中的引用。', 'Choose a unique, non-reserved name and update its references in groups and rules.'],
  node: ['节点参数有误。请按协议检查服务器、端口和认证字段。', 'Check the server, port and authentication fields for this protocol.'],
  group: ['检查策略组类型和成员。引用的节点或组必须存在，名称和大小写要一致。', 'Check the group type and members. Referenced names must exist and match exactly.'],
  rule: ['检查规则类型、匹配内容和目标，用英文逗号分隔。', 'Separate the rule type, match and destination with commas.'],
  reference: ['规则引用的目标不存在。请核对节点、策略组或规则集名称及大小写。', 'Check that the referenced node, group or rule set exists with the same spelling and case.'],
  override: ['请同时检查本地规则覆写、规则集和原配置中的目标名称。', 'Check local overrides, rule sets and target names in the profile.'],
  dns: ['请检查 DNS 服务器地址、协议和 nameserver 列表格式。', 'Check DNS addresses, protocols and the nameserver list.'],
  provider: ['商店版不支持外部节点提供器。请使用包含内置加密节点的订阅。', 'Use a profile with encrypted inline nodes. External node providers are unavailable in the store build.'],
  lowercase: ['请将节点字段名改成小写，保留字段值原有的大小写。', 'Use lowercase keys without changing their values.'],
  certificate: ['请将 skip-cert-verify 设为 true 或 false。链接中的证书选项请使用一致的值。', 'Use true or false for skip-cert-verify. Check for conflicting link options.'],
  wireguard: ['当前商店版不支持 WireGuard 节点。', 'This store build does not support WireGuard nodes.'],
  cipher: ['请向服务商确认加密方式，使用商店版支持的 Shadowsocks AEAD 线路。', 'Ask your provider for a supported Shadowsocks AEAD connection.'],
  tls: ['这条线路需要 TLS。请确认服务器支持 TLS，并使用服务商提供的加密配置。', 'This connection requires TLS. Confirm server support and use the provider’s TLS settings.'],
  socksUDP: ['SOCKS5 的 UDP 流量不受 TLS 保护。请关闭此节点的 udp 或改用加密 UDP 线路。', 'Disable UDP on this SOCKS5 node or use a connection with encrypted UDP.'],
  secure: ['请检查 type，使用商店版支持的加密节点。', 'Check type and select an encrypted node supported in the store build.'],
  emptyNodes: ['请导入包含可用加密节点的配置，直连示例不能用于连接。', 'Import a profile with encrypted nodes. The direct example cannot connect.'],
  route: ['请让第一条 MATCH 规则和全局组都指向加密线路，并检查策略组当前选择。', 'Point the first MATCH rule and the global group to encrypted connections. Check selected group members.'],
  direct: ['商店版会阻止直连，请改用指向加密节点的规则或全局模式。', 'The store build blocks direct traffic. Select encrypted routes in rule or global mode.'],
  config: ['请检查节点字段、策略组引用、规则顺序及所需的地区数据文件。', 'Check node fields, group references, rule order and required geo files.'],
  'fetch-access': ['请检查订阅是否到期，或从服务商重新复制完整的订阅地址。', 'Check the expiry date or copy a fresh subscription URL from the provider.'],
  'fetch-address': ['请核对完整地址和路径，确认订阅链接仍然有效。', 'Check the host, path and validity of the subscription link.'],
  'fetch-certificate': ['请检查设备时间，并联系服务商确认证书有效。', 'Check the device clock and contact your provider about the certificate.'],
  'fetch-dns': ['请核对域名，确认网络可以访问该订阅服务器。', 'Check the hostname and network access to the subscription server.'],
  'fetch-format': ['请确认地址返回 UTF-8 配置或完整节点列表，文件不超过 2 MiB。', 'Use a URL returning a UTF-8 profile or node list up to 2 MiB.'],
  'fetch-network': ['请检查网络后重新读取，或从本机选择文件。', 'Check the network and retry, or choose a local file.'],
  'fetch-rate': ['请稍后再试，避免连续刷新同一订阅。', 'Wait before fetching this subscription again.'],
  'fetch-server': ['请稍后重新读取。若仍然失败，请联系订阅服务商。', 'Retry later. Contact the provider if the problem persists.'],
  'fetch-timeout': ['请确认网络稳定后重试，或换一个网络。', 'Retry on a stable network.'],
}
