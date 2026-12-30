'use strict'
function createNetworkTools() {
  const dialog = $('networkDialog'),
    tr = (zh, en) => (language === 'en' ? en : zh)
  const names = () => ({
    actions: tr('快捷操作', 'Actions'),
    scenes: tr('网络场景', 'Scenes'),
    dns: tr('DNS 分析', 'DNS'),
    rule: tr('规则模式', 'Rule'),
    global: tr('全局模式', 'Global'),
    direct: tr('直连模式', 'Direct'),
    manual: tr('仅手动', 'Manual'),
    startup: tr('代理启动时', 'On start'),
    wifi: 'Wi-Fi',
    wired: tr('有线网络', 'Ethernet'),
    cellular: tr('移动数据', 'Cellular'),
  })
  const el = (tag, cls, str) => {
    const x = elem(tag, cls)
    x.textContent = str
    return x
  }
  const option = (k, label) => new Option(label, k)
  const error = (message = '') => {
    $('netError').textContent = message
    $('netError').hidden = !message
    if (message) $('netError').scrollIntoView({ block: 'nearest' })
  }
  let tab = '',
    editingID = '',
    viewKey = '',
    generation = 0,
    dnsBusy = false,
    reading = false,
    timer,
    rows = [],
    dnsKey = '',
    profile = '',
    capture = false,
    working = false
  function labels() {
    const n = names()
    for (const b of document.querySelectorAll('[data-net]'))
      (b.querySelector('span') || b).textContent = n[b.dataset.net]
    for (const [id, str] of Object.entries({
      networkTitle: tr('网络工具', 'Network tools'),
      sName: tr('场景名称', 'Name'),
      sTrigger: tr('触发条件', 'Trigger'),
      sMode: tr('代理模式', 'Mode'),
      sGroup: tr('策略组', 'Group'),
      sNode: tr('指定节点', 'Node'),
      approveText: tr(
        '允许在匹配时自动修改本配置',
        'Automatically apply to this profile when matched',
      ),
      newScene: tr('＋ 新建场景', '＋ Add scene'),
      sceneCancel: tr('取消', 'Cancel'),
      sceneSave: tr('保存场景', 'Save scene'),
      sceneNote: tr(
        '场景仅保存在本机。按网络类型匹配，不读取 Wi-Fi 名称。无法判断类型时跳过自动切换。应用结果会成为当前配置的设置。',
        'Scenes stay on this device and match transport, not Wi-Fi names. Unknown transports are skipped. Applied changes persist in this profile.',
      ),
      keyboardTip: mobileApp
        ? tr('可将 Luma 小组件添加到主屏幕。', 'Add the Luma widget to your Home Screen.')
        : tr('Ctrl / ⌘ + K 打开快捷操作，加按 Shift 切换节点。', 'Ctrl / ⌘ + K opens actions. Add Shift to switch nodes.'),
      pinTitle: tr('常用场景', 'Saved scenes'),
      dnsGo: tr('查询', 'Query'),
      dnsTitle: tr('会话记录', 'Session history'),
      dnsClear: tr('清空记录', 'Clear'),
      dnsNote: tr(
        '仅记录经内核接管的 DNS 请求，最多 60 条，仅存在内存。关闭记录、停止代理或切换配置会清空。应用自带的加密 DNS 可能不会经过这里。',
        'Keeps up to 60 intercepted DNS requests in memory. Turning off recording, stopping or switching profiles clears them. App-managed encrypted DNS may bypass this view.',
      ),
    }))
      $(id).textContent = str
    $('dnsFilter').placeholder = tr('筛选域名、类型或结果', 'Filter by name, type or result')
    $('sceneName').placeholder = tr('例如 办公、视频', 'Work or streaming')
  }
  const button = (str, fn, cls = 'link') => {
    const b = el('button', cls, str)
    b.onclick = fn
    return b
  }
  function open(next) {
    if (!authorized || !state || busy || working || !['scenes', 'actions', 'dns'].includes(next))
      return
    if (!dialog.open && document.querySelector('dialog[open]')) return
    if (tab === next && dialog.open) return
    reset()
    labels()
    tab = next
    profile = state.current
    for (const [key, id] of Object.entries({
      actions: 'actionPanel',
      scenes: 'scenePanel',
      dns: 'dnsPanel',
    }))
      $(id).hidden = key !== tab
    for (const b of $('netTabs').children) b.setAttribute('aria-pressed', b.dataset.net === tab)
    if (!dialog.open) dialog.showModal()
    dialog.scrollTop = 0
    render(state)
  }
  function reset() {
    generation++
    clearTimeout(timer)
    tab = ''
    rows = []
    viewKey = dnsKey = ''
    capture = dnsBusy = reading = false
    $('dnsDomain').value = $('dnsFilter').value = ''
    $('dnsRows').replaceChildren()
    $('dnsResult').replaceChildren()
    $('dnsResult').hidden = true
    $('sceneForm').hidden = true
    $('sceneList').hidden = false
    $('newScene').hidden = false
    error()
  }
  // The close event is queued. A widget can reopen the same dialog before
  // the previous close event is delivered.
  dialog.addEventListener('close', () => {
    if (!dialog.open) reset()
  })
  for (const b of document.querySelectorAll('[data-net]')) b.onclick = () => open(b.dataset.net)
  document.addEventListener('keydown', (e) => {
    if (
      (e.metaKey || e.ctrlKey) &&
      !e.altKey &&
      !e.shiftKey &&
      e.key.toLowerCase() === 'k' &&
      authorized &&
      state &&
      !document.querySelector('dialog[open]')
    ) {
      e.preventDefault()
      open('actions')
    }
  })
  const leave = (fn) => () => {
    if (busy || working) return
    dialog.close()
    fn()
  }
  $('actToggle').onclick = leave(() => $('switch').click())
  $('actHealth').onclick = leave(() => $('health').click())
  $('actFlows').onclick = leave(() => navigate('streams'))
  $('actNodes').onclick = leave(() => navigate('nodes'))
  $('actImport').onclick = leave(() => {
    navigate('config')
    if (page === 'config') $(mobileApp ? 'quickScan' : 'quickQR').click()
  })
  $('actFlush').onclick = async () => {
    if (working) return
    working = true
    try {
      await call('dnsFlush', { id: state.current, enabled: true })
      toast(tr('已请求清理 DNS 缓存', 'DNS flush requested'))
    } catch (e) {
      error(t(e.message))
    } finally {
      working = false
    }
  }
  async function change(action, params) {
    if (working || busy || profile !== state.current) return
    working = true
    error()
    try {
      const s = await call(action, { id: profile, ...params })
      if (dialog.open && profile === s.current) {
        closeForm()
        viewKey = ''
        show(s)
      }
      if (action === 'sceneApply') toast(tr('已应用场景', 'Scene applied'))
    } catch (e) {
      if (dialog.open) error(t(e.message))
    } finally {
      working = false
    }
  }
  function drawScene(s, row, pinned) {
    const n = names(),
      card = elem('div', 'netCard')
    const title = elem('div', 'netLine')
    title.append(el('strong', '', row.name), el('small', 'netTag', n[row.trigger]))
    card.append(
      title,
      el('small', '', [n[row.mode], row.group, row.node].filter(Boolean).join('  ·  ')),
    )
    const apply = button(
      tr('应用', 'Apply'),
      () => change('sceneApply', { scene: row, enabled: true }),
      'secondary',
    )
    apply.disabled = !s.running || !!s.linkDown
    if (pinned) {
      card.classList.add('pinScene')
      const summary = elem('div')
      summary.append(...card.childNodes)
      card.append(summary, apply)
    } else {
      const controls = elem('div', 'netBtns')
      const del = button(tr('删除', 'Delete'), () => {
        controls.replaceChildren(
          button(tr('取消', 'Cancel'), () => {
            viewKey = ''
            render(state)
          }),
          button(tr('确认删除', 'Confirm delete'), () => change('sceneDelete', { scene: row })),
        )
      })
      controls.append(
        del,
        button(tr('编辑', 'Edit'), () => form(row)),
        apply,
      )
      card.append(controls)
    }
    return card
  }
  function render(s) {
    if (!dialog.open) return
    if (profile !== s.current) {
      dialog.close()
      return
    }
    const a = s.automation || {},
      scenes = s.scenes || [],
      n = names()
    const key = JSON.stringify([
      a,
      scenes,
      s.name,
      s.mode,
      s.running,
      s.linkDown,
      s.vpnPhase,
      s.vpnIssue,
      s.sample,
      s.hasDNS,
      s.guard,
      s.capturing,
      s.session?.reloads,
      s.session?.refreshes,
      language,
    ])
    if (viewKey === key) return
    viewKey = key
    if (tab === 'dns') {
      dnsView(s)
      return
    }
    const last = scenes.find((row) => row.id === a.last)
    const kind = s.linkDown
      ? tr('离线', 'Offline')
      : n[a.kind] || tr('类型未知', 'Unknown transport')
    const running = s.running ? kind : tr('未启动', 'Stopped')
    if (tab === 'actions') {
      $('actionProfile').textContent = s.name
      $('actionState').textContent = (s.vpn ? $('status').textContent : running) + '  ·  ' + n[s.mode]
      for (const [id, label] of Object.entries({
        actToggle: $('powerText').textContent,
        actHealth: tr('网络诊断', 'Diagnostics'),
        actFlows: tr('查看连接', 'Connections'),
        actNodes: tr('切换节点', 'Select node'),
        actImport: mobileApp ? tr('扫码导入', 'Scan QR') : tr('识别二维码', 'Import QR'),
        actFlush: tr('清理 DNS 缓存', 'Flush DNS'),
      }))
        $(id).querySelector('span').textContent = label
      $('actToggle').disabled = $('switch').disabled
      $('actFlush').disabled = !s.hasDNS || !s.running
      $('actImport').disabled = !!(ios && s.running) || editing || dirty
      $('pinTitle').hidden = !scenes.length
      $('pinList').replaceChildren(...scenes.map((x) => drawScene(s, x, true)))
    } else {
      $('netKind').textContent = running + '  ·  ' + s.name
      $('netReport').textContent = a.paused
        ? tr('本次运行已暂停自动切换', 'Paused for this session')
        : last
          ? (a.skipped
              ? tr('已跳过，请检查节点或智能选路 · ', 'Skipped, check node or smart routing · ')
              : tr('上次应用 · ', 'Last applied · ')) + last.name
          : tr('可保存 8 个场景，点击应用可立即切换。', 'Save up to 8 scenes. Tap Apply to switch.')
      $('pauseScene').hidden = !s.running
      $('pauseScene').textContent = a.paused
        ? tr('恢复自动切换', 'Resume')
        : tr('暂停自动切换', 'Pause')
      $('newScene').disabled = scenes.length >= 8
      $('sceneList').replaceChildren(
        ...(scenes.length
          ? scenes.map((x) => drawScene(s, x, false))
          : [
              el(
                'small',
                'netEmpty',
                tr(
                  '还没有场景。先为常用网络选择代理模式。',
                  'Choose a mode for your first network scene.',
                ),
              ),
            ]),
      )
    }
  }
  $('pauseScene').onclick = () => change('scenePause', { enabled: !state.automation?.paused })
  function closeForm() {
    $('sceneForm').hidden = true
    $('sceneList').hidden = false
    $('newScene').hidden = false
    error()
  }
  $('sceneCancel').onclick = closeForm
  $('newScene').onclick = () => form()
  function form(row = {}) {
    error()
    editingID = row.id || ''
    $('sceneForm').hidden = false
    $('sceneList').hidden = $('newScene').hidden = true
    $('sceneName').value = row.name || ''
    const n = names()
    for (const [id, items, v] of [
      ['sceneWhen', ['manual', 'startup', 'wifi', 'wired', 'cellular'], row.trigger || 'manual'],
      ['sceneMode', ['rule', 'global'], row.mode || 'rule'],
    ]) {
      $(id).replaceChildren(...items.map((k) => option(k, n[k])))
      $(id).value = v
    }
    triggers()
    groups(row.group, row.node)
    $('sceneName').focus()
  }
  function triggers() {
    $('approveLabel').hidden = $('sceneWhen').value === 'manual'
    $('sceneApprove').checked = false
  }
  function groups(group = '', node = '') {
    const select = $('sceneGroup')
    const opts = (state.groups || []).filter(
      (g) =>
        g.selectable &&
        g.nodes.some((n) => n.eligible) &&
        ($('sceneMode').value !== 'global' || g.name === 'GLOBAL'),
    )
    select.replaceChildren(
      option('', tr('仅切换模式', 'Change mode only')),
      ...opts.map((g) => option(g.name, g.name)),
    )
    if (group && !opts.some((g) => g.name === group))
      select.add(option(group, group + tr(' · 不可用', ' · unavailable')))
    select.value = group
    nodes(node)
  }
  function nodes(selected = '') {
    const group = state.groups?.find((x) => x.name === $('sceneGroup').value),
      select = $('sceneNode')
    const options = group?.nodes.filter((x) => x.eligible) || []
    $('sceneNodeField').hidden = !$('sceneGroup').value
    select.replaceChildren(...options.map((x) => option(x.name, x.name)))
    if (selected && !options.some((x) => x.name === selected))
      select.add(option(selected, selected + tr(' · 不可用', ' · unavailable')))
    if (selected) select.value = selected
    else if (options.some((x) => x.name === group?.current)) select.value = group.current
    $('sceneHint').textContent = !state.running
      ? tr('启动代理后可选择节点。', 'Start the proxy to select a node.')
      : tr(
          '指定节点需使用未开启智能选路的手动组。全局模式使用 GLOBAL 出口。',
          'Pick a manual group without smart routing. Global mode uses GLOBAL.',
        )
  }
  $('sceneWhen').onchange = triggers
  $('sceneMode').onchange = () => groups()
  $('sceneGroup').onchange = () => nodes()
  $('sceneSave').onclick = () => {
    const scene = {
      id: editingID,
      name: $('sceneName').value.trim(),
      mode: $('sceneMode').value,
      trigger: $('sceneWhen').value,
      group: $('sceneGroup').value,
      node: $('sceneNode').value,
    }
    if (!scene.name) return error(tr('请输入场景名称', 'Enter a name'))
    if (scene.trigger !== 'manual' && !$('sceneApprove').checked)
      return error(tr('请先确认自动切换', 'Confirm automatic switching first'))
    change('sceneSave', { scene, enabled: $('sceneApprove').checked })
  }

  function describe(x) {
    return [
      x.kind,
      x.status,
      x.elapsed + ' ms',
      x.count + tr(' 条', ' records'),
      x.count ? 'TTL ' + x.ttl + ' s' : '',
    ]
      .filter(Boolean)
      .join('  ·  ')
  }
  function displayRows() {
    const query = $('dnsFilter').value.trim().toLowerCase()
    const hits = rows.filter((x) =>
      [x.name, x.kind, x.status].join(' ').toLowerCase().includes(query),
    )
    const failed = hits.filter((x) => x.status !== 'NOERROR').length
    const times = hits.map((x) => x.elapsed).sort((a, b) => a - b)
    $('dnsStats').textContent =
      hits.length +
      tr(' 条 · 异常 ', ' results · Errors ') +
      failed +
      (times.length ? '  ·  P50 ' + times[Math.floor((times.length - 1) / 2)] + ' ms' : '')
    $('dnsRows').replaceChildren(
      ...hits.map((x) => {
        const box = elem('div', x.status === 'NOERROR' ? 'dnsRow' : 'dnsRow failed')
        box.append(
          el('strong', '', x.name),
          el('small', '', new Date(x.at * 1000).toLocaleTimeString() + ' · ' + describe(x)),
        )
        return box
      }),
    )
    if (!hits.length)
      $('dnsRows').append(el('small', 'netEmpty', tr('暂无匹配的查询', 'No matching queries')))
  }
  $('dnsFilter').oninput = displayRows
  function dnsView(s) {
    const available = s.running && s.hasDNS
    $('dnsTools').hidden = !available
    $('dnsSource').textContent = available
      ? 'mihomo DNS · ' + s.name
      : tr('内核 DNS 未运行', 'Core DNS unavailable')
    $('dnsHint').textContent = !s.running
      ? tr('请先启动代理或 VPN。', 'Start the proxy or VPN first.')
      : !available
        ? tr('请使用已启用 DNS 的配置，或开启 TUN。', 'Enable DNS in your profile or use TUN.')
        : s.guard || s.linkDown
          ? tr(
              '直连保护或离线期间暂停主动查询。',
              'Queries are disabled while offline or direct access is blocked.',
            )
          : tr(
              '查询会交给当前内核 DNS，结果可能包含缓存或 Fake-IP。',
              'Uses the active resolver and may return cached or Fake-IP results.',
            )
    $('dnsGo').disabled = !available || s.guard || s.linkDown || dnsBusy
    const stamp = JSON.stringify([
      s.session?.starts,
      s.session?.reloads,
      s.session?.refreshes,
      !!s.linkDown,
      available,
    ])
    if (dnsKey !== stamp) {
      generation++
      clearTimeout(timer)
      reading = false
      dnsBusy = false
      dnsKey = stamp
      $('dnsGo').disabled = !available || s.guard || s.linkDown
      $('dnsResult').hidden = true
      $('dnsResult').replaceChildren()
      rows = []
      displayRows()
      if (available) refreshDNS()
    }
  }
  // Keep the indicator visible even with the compact navigation sheet closed.
  function indicateRecording(active) {
    const more = $('moreButton')
    if (more.classList.contains('recording') === active) return
    $('netDNS').classList.toggle('recording', active)
    more.classList.toggle('recording', active)
    if (active) more.setAttribute('aria-label', tr('更多，正在记录 DNS', 'More, DNS recording on'))
    else more.removeAttribute('aria-label')
  }
  function renderLog(d) {
    capture = d.enabled
    indicateRecording(!!capture)
    rows = d.rows || []
    $('dnsLive').hidden = !capture
    $('dnsCapture').textContent = capture
      ? tr('停止并清空', 'Stop & clear')
      : tr('开启记录', 'Record')
    $('dnsCapture').classList.toggle('recording', capture)
    displayRows()
  }
  async function refreshDNS(action = 'dnsLog') {
    if (tab !== 'dns' || !dialog.open || !state.hasDNS || reading) return
    const token = generation
    reading = true
    clearTimeout(timer)
    $('dnsCapture').disabled = $('dnsClear').disabled = true
    try {
      if (!document.hidden && nativeVisible) {
        const data = await call(action, { id: profile, enabled: !capture })
        if (token !== generation) return
        renderLog(data)
        if (action !== 'dnsLog') error()
      }
    } catch (e) {
      if (token === generation) error(t(e.message))
    } finally {
      if (token === generation) {
        reading = false
        $('dnsCapture').disabled = $('dnsClear').disabled = false
        if (capture) timer = setTimeout(() => refreshDNS(), 2000)
      }
    }
  }
  $('dnsCapture').onclick = () => refreshDNS('dnsCapture')
  $('dnsClear').onclick = () => refreshDNS('dnsClear')
  $('dnsGo').onclick = async () => {
    const value = $('dnsDomain').value.trim()
    if (dnsBusy || !value) return error(tr('请输入要查询的域名', 'Enter a domain'))
    const token = generation
    dnsBusy = true
    error()
    $('dnsGo').disabled = true
    const result = $('dnsResult')
    result.hidden = false
    result.textContent = tr('查询中…', 'Looking up…')
    try {
      const row = await call('dnsQuery', {
        id: profile,
        value,
        target: $('dnsKind').value,
        enabled: true,
      })
      if (token !== generation) return
      result.replaceChildren(el('strong', '', row.name), el('small', '', describe(row)))
      for (const answer of row.answers || []) result.append(el('code', '', answer))
    } catch (e) {
      if (token === generation) {
        result.hidden = true
        error(t(e.message))
      }
    } finally {
      if (token === generation) {
        dnsBusy = false
        dnsView(state)
      }
    }
  }
  $('dnsDomain').onkeydown = (e) => {
    if (e.key === 'Enter') $('dnsGo').click()
  }
  let lang
  return {
    open,
    update(s) {
      if (lang !== language) {
        labels()
        lang = language
      }
      indicateRecording(!!s.capturing)
      if (dialog.open) render(s)
    },
  }
}
