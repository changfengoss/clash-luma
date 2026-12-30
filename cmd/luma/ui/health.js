'use strict'
// Opening the panel is passive. DNS and node tests require an explicit tap.
function createHealthPanel() {
  const tr = (zh, en) => (language === 'en' ? en : zh)
  const modal = $('healthDialog')
  let checkEpoch = 0, checkKey = '', checking = false
  let profileKey = '',
    optionKey = '',
    probeEpoch = 0,
    probing = false,
    nodes = [],
    pendingID = '',
    setting = false
  const reason = {
    network: ['网络请求失败', 'Network request failed'],
    dns: ['无法解析订阅域名', 'DNS lookup failed'],
    timeout: ['下载超时', 'Request timed out'],
    certificate: ['证书校验失败', 'Certificate check failed'],
    access: ['订阅失效或没有访问权限', 'Expired or access denied'],
    address: ['订阅地址不存在', 'Subscription not found'],
    rate: ['请求过于频繁', 'Rate limited'],
    server: ['服务商响应异常', 'Unexpected response'],
    format: ['无法识别订阅格式', 'Invalid subscription format'],
    policy: ['节点不符合加密要求', 'Unsupported node security'],
    apply: ['配置校验或保存失败', 'Validation or save failed'],
  }
  const allowed = (v, list) => (list.includes(v) ? v : 'unknown')
  const category = (p) => allowed(p.failure, Object.keys(reason))
  const problem = (p) => tr(...(reason[category(p)] || reason.network))
  const failures = (s) => (s.profiles || []).filter((p) => p.remote && p.failure)
  const time = (n) =>
    new Date(n * 1000).toLocaleString(language === 'en' ? 'en-US' : 'zh-CN', {
      month: 'numeric',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    })
  const paused = (s) => ['offline', 'portal'].includes(s.pathStatus)
  const failureText = (p) => {
    const next = Math.max(p.retry || 0, (p.updated || 0) + p.hours * 3600)
    const after = !p.hours
      ? tr('仅手动更新', 'Manual only')
      : paused(state)
        ? tr('等待联网', 'Waiting for network')
        : state.waitingForUnmetered
          ? t('等待非计费网络')
          : next * 1000 <= Date.now()
            ? tr('等待定时检查', 'Due at the next check')
            : tr('预计重试 ', 'Retry around ') + time(next)
    return problem(p) + ' · ' + after
  }
  function proxyStatus(s) {
    return s.desktop && s.systemProxy
      ? allowed(s.proxyCheck, ['matched', 'network', 'changed', 'unknown'])
      : 'off'
  }
  function proxyNotice(s) {
    switch (proxyStatus(s)) {
      case 'network':
        return tr(
          '当前网络服务已切换，系统代理可能未生效。请先关闭系统代理，再按需为当前网络开启。',
          'Network service changed. Turn the system proxy off, then enable it for the new network if needed.',
        )
      case 'changed':
        return tr(
          '系统代理设置已被修改。Luma 已保留当前设置，请检查系统设置后再决定是否重新开启。',
          'System proxy settings changed. Luma preserved them. Review your settings before turning it on again.',
        )
      case 'unknown':
        return tr(
          '暂时无法核对系统代理。请检查网络后在网络诊断中刷新。',
          'Could not verify the system proxy. Check your network and refresh in Diagnostics.',
        )
      default:
        return ''
    }
  }
  function session(s) {
    if (!s.session || (ios && !s.running)) return null
    const count = (v) => (Number.isSafeInteger(v) && v >= 0 ? v : null)
    return {
      uptime: s.running ? count(s.seconds) : 0,
      starts: count(s.session.starts),
      stops: count(s.session.stops),
      reloads: count(s.session.reloads),
      ...(s.vpn
        ? { refreshes: count(s.session.refreshes) }
        : s.desktop
          ? {
              refreshes: count(s.session.refreshes ?? 0),
              wakes: count(s.session.wakes ?? 0),
              tunDrops: count(s.session.tunDrops ?? 0),
              tunRestores: count(s.session.tunRestores ?? 0),
            }
          : {}),
    }
  }
  function drawSession(s) {
    const stats = session(s)
    $('sessionSection').hidden = !stats
    if (!stats) return
    const show = (n) => String(n ?? '—')
    const metric = (name, value) => {
      const cell = elem('div')
      cell.append(elem('dt', '', name), elem('dd', '', value))
      return cell
    }
    text('sessionHeading', tr('内核运行记录', 'Core activity'))
    text(
      'sessionNote',
      ios
        ? tr('仅统计当前 VPN 扩展进程。', 'Counts reset when the VPN extension exits.')
        : tr('计数在内核进程退出后清零。', 'Counts reset when the core process exits.'),
    )
    $('sessionStats').replaceChildren(
      metric(
        tr('本次连接时长', 'Uptime'),
        s.running && stats.uptime !== null ? duration(stats.uptime) : '—',
      ),
      metric(tr('配置重载', 'Config reloads'), show(stats.reloads)),
      ...(s.vpn
        ? [
            metric(
              tr('启动 / 停止', 'Starts / stops'),
              show(stats.starts) + ' / ' + show(stats.stops),
            ),
            metric(tr('网络刷新', 'Network refreshes'), show(stats.refreshes)),
          ]
        : [
            metric(tr('启动次数', 'Starts'), show(stats.starts)),
            metric(tr('停止次数', 'Stops'), show(stats.stops)),
            ...(s.desktop
              ? [
                  metric(tr('网络刷新', 'Network refreshes'), show(stats.refreshes)),
                  metric(tr('唤醒刷新', 'Wake refreshes'), show(stats.wakes)),
                  metric(tr('TUN 异常断开', 'TUN interruptions'), show(stats.tunDrops)),
                  metric(tr('TUN 自动恢复', 'TUN recoveries'), show(stats.tunRestores)),
                ]
              : []),
          ]),
    )
  }
  function report(s) {
    // Build from flags and fixed vocabularies only. Never serialize state, log
    // entries, probe targets, dynamic backend errors or the editor.
    const version = /^v[0-9]+\.[0-9]+\.[0-9]+$/.test(s.version) ? s.version : 'unknown'
    const os = allowed(s.platform, ['android', 'ios', 'darwin', 'windows', 'linux'])
    const phase = allowed(s.vpnPhase, [
      'idle',
      'connecting',
      'online',
      'offline',
      'refreshing',
      'recovering',
      'failed',
    ])
    const path = allowed(s.pathStatus, ['validated', 'unverified', 'portal', 'offline'])
    const mode = allowed(s.mode, ['global', 'direct', 'rule'])
    const stats = session(s)
    const types = Array.from(new Set(failures(s).map(category))).sort()
    return [
      'Luma 1.1.0-beta.27 (44) · mihomo ' + version,
      'platform=' + os + ' store=' + !!s.store,
      'running=' + !!s.running + ' mode=' + mode + ' vpn=' + !!s.vpn,
      ...(s.desktop ? ['proxyCheck=' + proxyStatus(s)] : []),
      'phase=' + phase + ' path=' + path,
      'systemProxy=' + !!s.systemProxy + ' tun=' + !!s.tun,
      'strictDNS=' +
        !!s.strictDNS +
        ' blockDirect=' +
        !!s.guard +
        ' recovery=' +
        !!s.recoveryEnabled,
      ...(stats
        ? [
            Object.entries(stats)
              .map(([key, value]) => key + '=' + (value ?? 'unknown'))
              .join(' '),
          ]
        : []),
      'failedUpdates=' + failures(s).length + ' categories=' + (types.join(',') || 'none'),
    ].join('\n')
  }
  function row(glyph, title, value, tone) {
    const line = elem('div', 'checkLine'),
      i = elem('i')
    icon(i, glyph)
    line.append(i, elem('span', '', title), elem('strong', tone || '', value))
    return line
  }
  // The first effective MATCH (or GLOBAL) is the only authoritative root.
  // Follow nested groups. A fixed leaf is not controlled by another selector
  // just because that selector happens to use the same node.
  function routeGroup(s) {
    if (!s.running || s.mode === 'direct') return
    const groups = new Map((s.groups || []).map(g => [g.name, g]))
    let name = s.mode === 'global' ? 'GLOBAL' : s.vpnRoute
    let group
    while (name && groups.has(name)) {
      group = groups.get(name)
      groups.delete(name)
      name = group.current
    }
    return group
  }
  function target(s) {
    const online = s.running && !s.linkDown && !paused(s) &&
      !['connecting', 'recovering', 'refreshing', 'offline'].includes(s.vpnPhase)
    const active = online && routeGroup(s)
    const group = active?.nodes?.some(n => n.eligible && n.name === active.current) ? active : null
    return { id: s.current, backupProbe: true, enabled: !!online, group: group?.name || '', value: group?.current || '' }
  }
  function resetDiagnosis() {
    checkEpoch++
    checking = false
    $('diagnosisResult').hidden = $('diagnosisAction').hidden = true
    $('diagnosisResult').replaceChildren()
    $('diagnosisAction').onclick = null
    $('quickCheck').classList.remove('hasRemedy')
    $('runDiagnosis').disabled = false
    text('runDiagnosis', '一键诊断')
  }
  function drawQuick(s) {
    $('quickCheck').hidden = !s.current
    const req = target(s)
    const key = JSON.stringify([
      req,
      s.nodeVersion, s.vpnRoute, s.repairs, s.refreshes,
      s.running,
      s.session?.starts,
      s.session?.refreshes,
      s.session?.reloads,
      s.linkDown,
      s.mode,
      s.guard,
      s.profiles?.find((p) => p.id === s.current)?.updated,
    ])
    if (key !== checkKey) {
      checkKey = key
      resetDiagnosis()
    }
    const name = req.value ? tr('测试当前节点 ', 'Test the current node ') + req.group + ' → ' + req.value + ' · ' : ''
    $('diagnosisNote').textContent = !req.enabled
      ? tr(
          '仅检查本机接口、内核与地区库。连接后可测试 DNS 和节点。',
          'Local interface, core and region data only. Connect to test DNS and nodes.',
        )
      : name +
        (s.guard
          ? req.value
            ? tr(
                '通过节点访问 www.gstatic.com，跳过独立 DNS 查询。',
                'Contact www.gstatic.com via the node. No separate DNS lookup.',
              )
            : tr('直连保护已开启，仅检查本机。', 'Direct traffic blocked. Local checks only.')
          : req.value
            ? tr(
                '解析 www.gstatic.com 并通过节点测试该站点。',
                'Resolve www.gstatic.com and test it through this node.',
              )
            : tr(
                '解析 www.gstatic.com。当前没有可测试的已选远程节点。',
                'Resolve www.gstatic.com. No selected remote node to test.',
              ))
    if (req.enabled && req.value)
      $('diagnosisNote').textContent += tr(
        '失败后通过同一节点复测 cp.cloudflare.com。',
        ' On failure, retry cp.cloudflare.com via the same node.',
      )
  }
  function showDiagnosis(d, req) {
    mobileFlow.recordCheck(d, req)
    const out = $('diagnosisResult'),
      action = $('diagnosisAction')
    const labels = {
      ok: tr('正常', 'OK'),
      unknown: tr('无法确认', 'Unknown'),
      offline: tr('未联网', 'Offline'),
      stopped: tr('未启动', 'Stopped'),
      failed: tr('未通过', 'Failed'),
      skip: tr('未测试', 'Skipped'),
      guard: tr('直连保护已跳过', 'Skipped by guard'),
      partial: tr('待续传', 'Partial'),
      missing: tr('缺失或损坏', 'Missing or invalid'),
      unused: tr('无需下载', 'Not required'),
    }
    const item = (title, code, value) => {
      const warn = ['offline', 'failed', 'partial', 'missing'].includes(code)
      return row(
        warn ? 'alert' : code === 'ok' ? 'check' : 'skipped',
        title,
        value || labels[code] || labels.unknown,
        warn ? 'warn' : code === 'ok' ? 'good' : '',
      )
    }
    const files = ['GeoIP', 'GeoSite', 'ASN'].filter((k) => d.geo?.[k])
    out.replaceChildren(
      item(tr('网络接口', 'Network interface'), d.link),
      item(tr('代理内核', 'Core'), d.core),
      ...(!state.vpn ? [item(tr('本机端口', 'Local port'), d.port)] : []),
      ...files.map((k) => item(k, d.geo[k])),
      ...(!files.length ? [item(tr('地区数据库', 'Region data'), 'unused')] : []),
      item(tr('DNS 解析', 'DNS lookup'), d.dns),
      item(tr('当前节点', 'Selected node'), d.node, d.delay ? d.delay + ' ms' : ''),
    )
    if (d.backup)
      out.append(
        item('cp.cloudflare.com', d.node, tr('备用站点 · ', 'Fallback · ') + labels[d.node]),
      )
    let hint = tr(
      '已完成检查。结果仅反映本次测试。',
      'Checks complete. Results reflect this test only.',
    )
    const go = (label, fn) => {
      action.hidden = false
      action.textContent = label
      action.onclick = () => {
        modal.close()
        fn()
      }
    }
    if (files.some((k) => d.geo[k] !== 'ok')) {
      hint = tr(
        '从概览启动以下载或续传所需文件。',
        'Start from Overview to fetch or resume the required files.',
      )
      go(t('地区库管理'), () => $('openAssets').click())
    } else if (d.link === 'offline' || paused(state)) {
      hint = tr(
        '请检查网络连接或完成 Wi-Fi 登录后重试。',
        'Reconnect or complete Wi-Fi sign-in and try again.',
      )
    } else if (d.port === 'failed') {
      hint = tr(
        '代理端口无响应，请检查端口占用并重启代理。',
        'Check for a port conflict and restart the proxy.',
      )
    } else if (d.node === 'failed') {
      hint = tr(
        '当前节点或测试站点不可达。可复测或换用其他节点。',
        'This node or the test site is unreachable. Retry or choose another node.',
      )
      const group = state.groups.find((g) => g.name === req.group && g.selectable)
      if (mobileApp && req.enabled && mobileFlow.manual(state, mobileFlow.route(state)))
        go(t('换个节点'), () => mobileFlow.openPicker())
      else if (group && !state.monitor)
        go(t('智能选路'), () => {
          navigate('nodes')
          openMonitor(group)
        })
      else go(tr('查看策略组', 'View groups'), () => navigate('nodes'))
    } else if (d.dns === 'failed')
      hint = tr(
        '请检查 DNS 配置和当前网络，再重新测试。',
        'Check your DNS settings and network, then retry.',
      )
    else if (d.backup && d.node === 'ok')
      hint = tr(
        '首选站点未通过，备用站点可达。节点仍能联网。',
        'Primary failed, fallback succeeded. The node can still reach the network.',
      )
    else if (d.core === 'stopped')
      hint = tr('代理未启动，已完成本地检查。', 'Proxy stopped. Local checks complete.')
    out.append(elem('p', 'checkAdvice', hint))
    out.hidden = false
    if (mobileApp && !action.hidden) {
      $('quickCheck').classList.add('hasRemedy')
      $('healthScroll').scrollTop = $('quickCheck').offsetTop - $('healthScroll').offsetTop
    }
  }
  $('runDiagnosis').onclick = async () => {
    if (checking || busy) return
    const req = target(state)
    resetDiagnosis()
    const ticket = checkEpoch
    checking = $('runDiagnosis').disabled = true
    text('runDiagnosis', tr('正在诊断…', 'Checking…'))
    try {
      const result = await call('diagnose', req)
      if (ticket === checkEpoch && modal.open) showDiagnosis(result, req)
    } catch (e) {
      if (ticket !== checkEpoch) return
      $('diagnosisResult').hidden = false
      text('diagnosisResult', e.message)
    } finally {
      if (ticket === checkEpoch) {
        checking = $('runDiagnosis').disabled = false
        text('runDiagnosis', tr('重新诊断', 'Run again'))
      }
    }
  }
  function drawState(s, bad) {
    drawQuick(s)
    const offline = s.linkDown || s.vpnPhase === 'offline' || s.pathStatus === 'offline'
    const waiting =
      s.vpnPhase === 'recovering' || s.vpnPhase === 'refreshing' || s.vpnPhase === 'connecting'
    const portal = s.pathStatus === 'portal'
    const vpn = s.vpn,
      live = s.running
    const current = tr('当前状态', 'Current status')
    let title = tr('本机检查完成', 'Local checks complete')
    let note = tr(
      '本机检查不发送请求。可在下方单独测试节点。',
      'Local checks use no data. You can test a node below.',
    )
    if (offline) {
      title = tr('等待网络恢复', 'Waiting for network')
      note = tr(
        '检查 Wi-Fi 或移动数据。网络恢复后会补查到期任务。',
        'Check Wi-Fi or mobile data. Due tasks resume on reconnect.',
      )
    } else if (portal) {
      title = tr('需要登录网络', 'Network sign-in required')
      note = tr(
        '请在系统中完成 Wi-Fi 登录，定时任务已暂停。',
        'Complete Wi-Fi sign-in in system settings to resume scheduled tasks.',
      )
    } else if (waiting) {
      title = $('status').textContent
      note = tr(
        '连接状态正在变化，请稍后再测试。',
        'Wait for the connection to settle before testing.',
      )
    } else if (s.vpnPhase === 'failed' || s.warning) {
      title = tr('连接需要检查', 'Connection needs attention')
      note = tr(
        '请检查系统授权、当前配置和主页上的提示。',
        'Check system permissions, your profile and the overview.',
      )
    } else if (proxyNotice(s)) {
      title = tr('请检查系统代理', 'Check system proxy')
      note = proxyNotice(s)
    } else if (s.guard && s.mode === 'direct') {
      title = tr('直连被拦截', 'Direct traffic blocked')
      note = tr(
        '已开启直连保护，请切换至规则或全局模式。',
        'Direct traffic is blocked. Select Rules or Global.',
      )
    } else if (bad.length) {
      title = tr('订阅需要处理', 'Check your subscriptions')
      note = tr(
        '失败的更新未覆盖本地配置，请查看下方原因。',
        'Failed updates kept the previous profiles. See the details below.',
      )
    } else if (!live) {
      title = tr('当前未连接', 'Disconnected')
      note = tr(
        '可以查看本机设置。连接后才能测试远程节点。',
        'Local settings are available. Connect to test a node.',
      )
    } else if (s.sample) {
      title = tr('当前为直连示例', 'Direct sample in use')
      note = tr('请导入自己的节点后测试。', 'Import your own nodes to test connectivity.')
    }
    text('summaryTitle', title)
    text('summaryNote', note)
    const lines = [
      row(
        'power',
        current,
        $('status').textContent,
        live && !waiting && !offline && !portal ? 'good' : '',
      ),
    ]
    if (android || ios) {
      const link = offline
        ? tr('已离线', 'Offline')
        : portal
          ? tr('需要登录', 'Sign in required')
          : s.pathStatus === 'validated'
            ? tr('系统已验证', 'OS validated')
            : s.pathStatus === 'unverified'
              ? tr('系统未验证', 'Unverified')
              : ios && live && s.vpnPhase === 'online'
                ? tr('路径可用', 'Path available')
                : tr('暂无数据', 'Unknown')
      lines.push(
        row('globe', tr('设备网络', 'Network path'), link, offline || portal ? 'warn' : ''),
      )
    } else {
      lines.push(
        row(
          'monitor',
          tr('接管方式', 'System routing'),
          !live
            ? '—'
            : proxyNotice(s)
              ? s.tun
                ? 'TUN'
                : tr('系统代理待核对', 'Proxy unverified')
              : s.tun
                ? s.systemProxy
                  ? tr('TUN + 系统代理', 'TUN + proxy')
                  : 'TUN'
                : s.systemProxy
                  ? tr('系统代理', 'System proxy')
                  : tr('仅本机端口', 'Local port only'),
        ),
      )
    }
    lines.push(
      row(
        'sliders',
        tr('代理模式', 'Proxy mode'),
        s.mode === 'rule'
          ? tr('规则', 'Rules')
          : s.mode === 'direct'
            ? tr('直连', 'Direct')
            : tr('全局', 'Global'),
      ),
    )
    lines.push(
      row(
        'shield',
        tr('加密 DNS 覆写', 'Encrypted DNS override'),
        s.strictDNS ? tr('已开启', 'Enabled') : tr('未开启', 'Off'),
      ),
    )
    if (s.profiles)
      lines.push(
        row(
          'refresh',
          tr('订阅更新', 'Subscriptions'),
          bad.length ? bad.length + tr(' 份失败', ' failed') : tr('无失败记录', 'No failures'),
          bad.length ? 'warn' : '',
        ),
      )
    if (s.desktop && s.systemProxy) {
      const status = proxyStatus(s)
      const caption = {
        matched: tr('与设置一致', 'Settings match'),
        network: tr('网络服务已切换', 'Network service changed'),
        changed: tr('设置已变化', 'Settings changed'),
        unknown: tr('无法核对', 'Unverified'),
      }[status]
      lines.push(
        row(
          'monitor',
          tr('系统代理核对', 'System proxy check'),
          caption,
          status === 'matched' ? 'good' : 'warn',
        ),
      )
    }
    $('networkTools').hidden = s.vpn || !live
    text('refreshNetwork', tr('刷新网络', 'Refresh network'))
    text(
      'refreshNote',
      tr(
        '刷新接口与 DNS 缓存，核对系统代理。不会修改系统设置。',
        'Refresh interface and DNS caches and check the system proxy. System settings stay unchanged.',
      ),
    )
    $('diagnosticRows').replaceChildren(...lines)
    drawSession(s)
    drawFailures(bad)
    drawSelector(s, live && !waiting && !offline && !portal)
  }
  function drawFailures(bad) {
    $('failedUpdates').hidden = !bad.length
    const key = JSON.stringify([
      language,
      paused(state),
      pendingID,
      ios && state.running,
      bad.map((p) => [p.id, p.name, p.fetching, p.failedAt, p.failures, p.failure, failureText(p)]),
    ])
    if (key === profileKey) return
    profileKey = key
    const out = $('failedList')
    out.replaceChildren()
    for (const p of bad) {
      const item = elem('div', 'updateProblem'),
        desc = elem('div')
      desc.append(
        elem('strong', '', p.name),
        elem('small', '', failureText(p)),
        elem(
          'small',
          '',
          time(p.failedAt) + ' · ' + p.failures + tr(' 次连续失败', ' consecutive failures'),
        ),
      )
      const btn = elem(
        'button',
        'secondary',
        p.fetching || p.id === pendingID ? tr('更新中…', 'Updating…') : tr('重试', 'Retry'),
      )
      btn.disabled = !!pendingID || !!p.fetching || (!!ios && state.running)
      if (ios && state.running) {
        btn.title = t('请先断开 VPN 再管理配置')
        desc.append(elem('small', '', btn.title))
      }
      btn.onclick = async () => {
        if (pendingID || busy) return
        pendingID = p.id
        drawFailures(failures(state))
        try {
          const ok = await perform('refresh', { id: p.id })
          if (!ok) await poll()
        } finally {
          pendingID = ''
          if (modal.open) drawFailures(failures(state))
        }
      }
      item.append(desc, btn)
      out.append(item)
    }
  }
  function clearProbe() {
    probing = false
    probeEpoch++
    $('probeResult').hidden = true
  }
  function drawSelector(s, canTest) {
    const seen = new Set(),
      list = []
    if (canTest)
      for (const g of s.groups || []) {
        for (const n of g.nodes || [])
          if (n.eligible && !seen.has(n.name)) {
            seen.add(n.name)
            list.push({ group: g.name, value: n.name, current: g.current === n.name })
          }
      }
    const key = JSON.stringify([s.current, list])
    if (key !== optionKey) {
      optionKey = key
      clearProbe()
      nodes = list
      $('checkNode').replaceChildren(...nodes.map((n, index) => new Option(n.value, String(index))))
      $('checkNode').selectedIndex = Math.max(
        0,
        nodes.findIndex((n) => n.current),
      )
    }
    $('testSelector').hidden = !nodes.length
    text(
      'checkNote',
      nodes.length
        ? tr(
            '仅在点击测试后，通过所选节点访问 www.gstatic.com，不改变节点选择。',
            'Test sends one request to www.gstatic.com via the chosen node. Your selection is unchanged.',
          )
        : !canTest
          ? tr('连接并联网后可测试。', 'Connect and get online to test.')
          : tr('当前配置没有可测试的远程节点。', 'No eligible remote node in this profile.'),
    )
    $('checkNode').disabled = $('runCheck').disabled = probing
  }
  $('refreshNetwork').onclick = async () => {
    if (busy || state?.vpn || !state?.running) return
    $('refreshNetwork').disabled = true
    try {
      clearProbe()
      const ok = await perform('refreshNetwork')
      text('refreshResult', ok ? tr('已刷新', 'Refreshed') : tr('刷新失败', 'Refresh failed'))
    } finally {
      $('refreshNetwork').disabled = false
    }
  }
  $('checkNode').onchange = clearProbe
  $('runCheck').onclick = async () => {
    const selected = nodes[$('checkNode').selectedIndex]
    if (!selected || probing) return
    const ticket = ++probeEpoch
    const req = target(state)
    probing = $('checkNode').disabled = $('runCheck').disabled = true
    $('probeResult').hidden = false
    text('probeResult', tr('正在测试…', 'Testing…'))
    try {
      const result = await call('delay', { group: selected.group, value: selected.value })
      if (ticket !== probeEpoch) return
      if (!Number.isFinite(result) || result <= 0 || result >= 65535) throw Error()
      if (selected.value === req.value) mobileFlow.recordCheck({ node: 'ok', delay: result }, req)
      text('probeResult', tr('节点可达', 'Reachable') + ' · ' + result + ' ms')
    } catch {
      if (ticket === probeEpoch)
        text(
          'probeResult',
          tr(
            '测试未成功。请检查节点或测试站点的可用性。',
            'Test failed. Check the node or test site.',
          ),
        )
    } finally {
      if (ticket === probeEpoch) probing = $('checkNode').disabled = $('runCheck').disabled = false
    }
  }
  $('copyReport').onclick = async () => {
    const input = $('safeReport')
    input.value = report(state)
    input.hidden = false
    input.focus()
    input.select()
    input.setSelectionRange(0, input.value.length)
    let copied = false
    try {
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(input.value)
        copied = true
      } else copied = document.execCommand('copy')
    } catch {
      try {
        copied = document.execCommand('copy')
      } catch {}
    }
    text(
      'copyResult',
      copied
        ? tr('已复制诊断摘要', 'Summary copied')
        : tr('请手动复制上方摘要', 'Copy the summary above manually'),
    )
    $('copyResult').scrollIntoView({ block: 'nearest' })
  }
  function open() {
    if (!state || modal.open) return
    drawState(state, failures(state))
    modal.showModal()
    schedulePoll()
    $('healthScroll').scrollTop = 0
  }
  $('health').onclick = $('updateAlert').onclick = open
  modal.onclose = () => {
    resetDiagnosis()
    schedulePoll()
    clearProbe()
    $('safeReport').hidden = true
    $('safeReport').value = ''
    text('copyResult', '')
    text('refreshResult', '')
  }
  $('updateAlerts').onclick = async () => {
    if (setting || !android) return
    setting = $('updateAlerts').disabled = true
    try {
      const reply = await call('updateAlerts', { enabled: !state.alertsEnabled })
      state.alertsEnabled = reply.enabled
      state.alertsBlocked = reply.blocked
    } catch (e) {
      toast(e.message)
    } finally {
      setting = false
      update(state)
    }
  }
  $('notificationSettings').onclick = () =>
    call('notificationSettings').catch((e) => toast(e.message))
  function update(s) {
    const bad = failures(s)
    $('health').disabled = false
    $('health').classList.toggle('hasAlert', !!bad.length || !!proxyNotice(s))
    $('updateAlert').hidden = !bad.length
    if (bad.length) {
      text(
        'updateAlertTitle',
        bad.length +
          tr(
            ' 份订阅更新失败',
            bad.length === 1 ? ' subscription failed' : ' subscriptions failed',
          ),
      )
      text(
        'updateAlertBody',
        tr('已保留原配置，查看原因并重试', 'Previous profiles kept. View details and retry.'),
      )
    }
    $('updateAlerts').hidden = !android
    $('updateAlerts').disabled = setting
    $('updateAlerts').setAttribute('aria-checked', String(!!s.alertsEnabled))
    const blocked = !!android && s.alertsEnabled && s.alertsBlocked
    $('notificationSettings').hidden = !blocked
    text(
      'alertsHint',
      blocked
        ? tr(
            '系统已禁止通知，仍可在应用内查看。',
            'Notifications blocked. In-app alerts still work.',
          )
        : tr(
            '定时更新失败时通知，不显示订阅名称或地址。',
            'Notify on scheduled failures without showing names or URLs.',
          ),
    )
    if (modal.open) drawState(s, bad)
  }
  return { update, failureText, proxyNotice, routeGroup, target, resetDiagnosis }
}
