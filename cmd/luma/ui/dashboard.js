'use strict'

// Read existing polling data. The audit parses effective settings only when
// opened, and neither opening the sheet nor polling it sends a network probe.
function createDashboard() {
  const tr = (zh, en) => (language === 'en' ? en : zh)
  const put = (id, value) => {
    const el = $(id)
    if (el.textContent !== value) el.textContent = value
  }
  const onOff = (v) => (v ? tr('开启', 'On') : tr('关闭', 'Off'))
  const privacy = $('privacyDialog')
  const sheet = $('versionsDialog')
  let routeKey = '',
    exitTicket = 0,
    auditTicket = 0,
    versionTicket = 0,
    expiryTimer
  let preview = null,
    audit = null,
    auditKey = '',
    viewing = null
  const fmt = (n) => size(n || 0).join(' ')
  const bytes = (u) => (u?.upload || 0) + (u?.download || 0)
  const known = (u) => u && (u.upload !== undefined || u.download !== undefined)
  const days = (u) => (u?.expire ? Math.ceil((u.expire * 1000 - Date.now()) / 86400000) : null)
  function warning(u) {
    const n = days(u),
      warnings = []
    if (n !== null && n <= 7)
      warnings.push(n <= 0 ? tr('已到期', 'Expired') : tr(n + ' 天内到期', 'Expires in ' + n + 'd'))
    if (known(u) && u.total > 0 && bytes(u) >= u.total * 0.9)
      warnings.push(
        bytes(u) >= u.total
          ? tr('额度已用完', 'Quota used up')
          : tr('剩余额度 ≤ 10%', '10% or less left'),
      )
    return warnings.join(' · ')
  }
  function quota(p) {
    const u = p?.usage,
      line = $('quotaLine')
    line.hidden = !p?.remote || (mobileApp && !known(u) && days(u) === null)
    if (line.hidden) return
    const used = bytes(u),
      n = days(u),
      hasBar = known(u) && u.total > 0
    const bar = $('quotaBar')
    bar.hidden = !hasBar
    if (hasBar) {
      if (bar.max !== u.total) bar.max = u.total
      const remaining = Math.max(0, u.total - used)
      if (bar.value !== remaining) bar.value = remaining
    }
    const left = hasBar
      ? tr('剩余 ', 'Left ') + fmt(Math.max(u.total - used, 0)) + ' / ' + fmt(u.total)
      : known(u)
        ? tr('订阅已用 ', 'Used ') + fmt(used)
        : tr('订阅额度未提供', 'No usage data')
    put('quotaText', left)
    const alert = warning(u)
    line.classList.toggle('attention', !!alert)
    put(
      'quotaEnd',
      alert || (n === null ? tr('未提供到期日', 'No expiry') : tr(n + ' 天后到期', n + ' days left')),
    )
  }
  $('quotaLine').onclick = () => navigate('config')
  $('dashRoute').onclick = () => mobileFlow.openPicker()
  function update(s) {
    if (page !== 'home' && !privacy.open && !sheet.open) return
    const p = s.profiles?.find((v) => v.id === s.current)
    $('dashboard').hidden = !p
    if (!p) {
      if (privacy.open) privacy.close()
      return
    }
    const req = healthPanel.target(s)
    const group = mobileFlow.route(s)
    let switchKeys = ''
    if (!mobileApp) {
      const canPick = req.enabled && mobileFlow.manual(s, group)
      if (canPick) switchKeys = (s.platform === 'darwin' ? '⌘' : 'Ctrl') + ' + Shift + K'
      $('dashRoute').title = canPick ? t('切换节点') + ' · ' + switchKeys : ''
      $('dashRoute').classList.toggle('canSwitch', !!canPick)
      $('routeAction').hidden = !canPick
      text('routeAction', '切换节点')
    }
    const direct = s.mode === 'direct'
    const key = JSON.stringify([
      req.id,
      s.vpnRoute,
      req.enabled,
      req.group,
      req.value,
      s.running,
      s.tun,
      s.mode,
      s.session?.starts,
      s.session?.refreshes,
      s.session?.reloads,
      s.refreshes,
      s.repairs,
      s.linkDown,
      s.pathStatus,
    ])
    if (key !== routeKey) {
      routeKey = key
      clearExit()
    }
    const running = s.running && !direct && group
    put('routeGroup', s.vpnRoute && s.mode === 'rule' ? tr('默认出口', 'Default route')
      : running ? group.name : tr('当前线路', 'Route'))
    put(
      'routeValue',
      !s.running ? (mobileApp ? s.name || '—' : tr('尚未连接', 'Disconnected')) : direct ? 'DIRECT' : group?.current || s.vpnRoute || tr('按规则分流', 'By rule'),
    )
    if (!mobileApp) {
      const batch = running && s.batch?.group === group.name ? s.batch : null
      const q = batch?.quality?.[group?.current],
        ms = batch?.times?.[group?.current]
      const info = []
      if (ms > 0) info.push(ms + ' ms')
      if (ms < 0) info.push(tr('检测失败', 'Test failed'))
      if (q?.count) info.push(tr('评分 ', 'Score ') + q.score)
      put(
        'routeQuality',
        !s.running
          ? tr('管理订阅', 'Profiles')
          : !req.enabled
            ? tr('等待网络恢复', 'Waiting for network')
            : info.join(' · ') || switchKeys ||
              (req.value ? tr('查看策略组', 'View groups') : tr('未选远程节点', 'No remote node')),
      )
    }
    const today = s.today || { up: s.uploaded, down: s.downloaded }
    put('dayLabel', s.today ? tr('今日流量', 'Today') : tr('本次流量', 'Session'))
    put(
      'dayValue',
      !s.today && !s.running ? '—' : fmt(bytes({ upload: today.up, download: today.down })),
    )
    put(
      'dayBreakdown',
      s.running && !s.vpn
        ? tr('已运行 ', 'Up ') + duration(s.seconds)
        : s.today || s.running
          ? '↓ ' + fmt(today.down) + '  ↑ ' + fmt(today.up)
          : tr('连接后统计', 'While connected'),
    )
    put(
      'privacyLevel',
      s.strictDNS
        ? tr('加密 DNS', 'Secure DNS')
        : s.guard
          ? tr('阻止直连', 'Direct blocked')
          : tr('检查保护', 'Check settings'),
    )
    const status =
      s.linkDown || s.pathStatus === 'offline'
        ? tr('离线', 'Offline')
        : s.pathStatus === 'portal'
          ? tr('网络待登录', 'Sign-in required')
          : req.value
            ? tr('检测出口 IP', 'Check exit IP')
            : tr('DNS 与 IPv6', 'DNS & IPv6')
    put('privacySummary', status)
    quota(p)
    if (privacy.open) {
      const k = JSON.stringify([
        p.id,
        p.updated,
        s.running,
        s.tun,
        s.strictDNS,
        s.session?.reloads,
        s.guard,
      ])
      if (k !== auditKey) {
        auditKey = k
        readAudit()
      }
      renderPrivacy()
    }
    if (sheet.open && (!s.profiles.some((item) => item.id === viewing?.id) || (ios && s.running)))
      sheet.close()
  }
  function clearExit() {
    exitTicket++
    clearTimeout(expiryTimer)
    $('traceResult').replaceChildren()
    $('traceResult').hidden = true
    $('traceRun').disabled = false
    text('traceRun', '检测节点出口')
  }
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) clearExit()
  })
  privacy.addEventListener('close', () => {
    clearExit()
    auditTicket++
    auditKey = ''
    audit = null
  })
  $('openPrivacy').onclick = () => {
    privacy.showModal()
    privacy.scrollTop = 0
    update(state)
  }
  async function readAudit() {
    const ticket = ++auditTicket
    audit = null
    try {
      const data = await call('privacyCheck', { id: state.current })
      if (ticket !== auditTicket || !privacy.open) return
      audit = data
      renderPrivacy()
    } catch (e) {
      if (ticket === auditTicket) {
        audit = {error: t(e.message)}
        renderPrivacy()
      }
    }
  }
  function renderPrivacy() {
    const s = state,
      req = healthPanel.target(s),
      locked = !!ios && s.running
    const labels = {
      system: tr('系统解析', 'System resolver'),
      mixed: tr('存在明文或未核实的解析路径', 'Plain or unverified resolver paths'),
      encrypted: tr('已配置加密上游', 'Encrypted upstreams configured'),
      strict: tr('严格加密', 'Strict encryption'),
    }
    put('auditDNS', 'DNS · ' + (audit ? audit.error || labels[audit.dns] || '—' : tr('正在检查…', 'Checking…')))
    put(
      'auditDetail',
      !audit
        ? ''
        : audit.dns === 'system'
          ? tr(
              '配置未启用内核 DNS，系统解析可能在代理外完成。',
              'Core DNS is off. System lookups may bypass the proxy.',
            )
          : (audit.mode || '') +
            ' · ' +
            (audit.dns === 'mixed'
              ? tr(
                  '请核对主、备用、引导 DNS 和分域策略。',
                  'Review primary, fallback, bootstrap and domain policies.',
                )
              : tr(
                  '已检查主、备用和引导解析器的加密设置。',
                  'Checked encryption for primary, fallback and bootstrap resolvers.',
                )),
    )
    put(
      'auditIPv6',
      audit
        ? 'IPv6 · ' +
            onOff(audit.ipv6) +
            '   /   DNS AAAA · ' +
            (audit.dns === 'system' ? tr('系统决定', 'System') : onOff(audit.dns6))
        : '',
    )
    if (audit?.error) {
      put('auditDetail','')
      put('auditIPv6','')
    }
    $('privacyDNS').disabled = locked || !audit || !!audit.error
    put(
      'privacyDNS',
      !ios
        ? tr('配置加密 DNS', 'Configure encrypted DNS')
        : locked
          ? tr('断开后可更改 DNS', 'Disconnect to change DNS')
          : s.strictDNS
            ? tr('恢复订阅 DNS', 'Restore profile DNS')
            : tr('启用 Cloudflare 加密 DNS', 'Enable Cloudflare DNS over HTTPS'),
    )
    put(
      'auditRoute',
      (s.running
        ? s.vpn
          ? 'VPN'
          : s.tun
            ? 'TUN'
            : s.systemProxy
              ? tr('系统代理', 'System proxy')
              : tr('本地代理', 'Local proxy')
        : tr('未连接', 'Disconnected')) +
        ' · ' +
        (s.guard ? tr('已设置阻止直连', 'Block direct enabled') : tr('允许直连', 'Direct allowed')),
    )
    put(
      'guardDetail',
      tr(
        '直连保护仅拦截进入内核的直连和回退。应用退出、隧道断开或绕过代理的流量不受此开关保护。',
        'Direct blocking covers core routes and fallbacks only. Traffic outside the tunnel or after disconnection is unaffected.',
      ),
    )
    $('privacyGuard').disabled = !!s.store || s.running
    put(
      'privacyGuard',
      s.store ? tr('商店版始终开启', 'Always on in store builds') : s.running
        ? tr('断开后可修改', 'Disconnect to edit')
        : s.guard
          ? tr('允许内核直连', 'Allow direct')
          : tr('阻止内核直连', 'Block direct'),
    )
    $('privacyOS').hidden = !android
    const nativeFlag = (v) => (typeof v === 'boolean' ? onOff(v) : tr('未知', 'Unknown'))
    put(
      'osProtection',
      android
        ? tr('始终开启 VPN · ', 'Always-on VPN · ') +
            nativeFlag(s.alwaysOn) +
            tr('，系统阻断 · ', ' / Lockdown · ') +
            nativeFlag(s.lockdown) +
            tr(
              '。阻断可能导致断网，可在系统 VPN 设置中恢复。',
              '. Lockdown can cut off access. Restore it in system VPN settings.',
            )
        : tr('未配置系统级断网阻断。', 'Luma does not enforce OS lockdown.'),
    )
    put('traceTitle', tr('节点出口', 'Node exit') + (req.value ? ' · ' + req.value : ''))
    put(
      'traceNote',
      req.value
        ? tr(
            '手动通过此节点访问 Cloudflare 检测 IPv4 / IPv6。服务方能看到出口 IP。结果仅在本页显示 60 秒。',
            'Manually check IPv4 and IPv6 via this node. Cloudflare sees the exit address. Results disappear after 60 seconds.',
          )
        : tr(
            '连接后在策略组选择独立远程节点，即可检测。',
            'Connect and choose a remote node in a group to check its exit.',
          ),
    )
    $('traceRun').hidden = !req.value
    put(
      'auditScope',
      tr(
        '此处检查内核配置。出口仅代表所选节点，无法证明系统或浏览器没有 DNS 或 IPv6 泄漏。',
        'This audit covers core settings. The exit represents one node. It cannot rule out OS or browser DNS or IPv6 leaks.',
      ),
    )
  }
  $('privacyGuard').onclick = () => {
    privacy.close()
    $('guard').click()
  }
  $('privacyOS').onclick = () => {
    privacy.close()
    $('vpnSettings').click()
  }
  $('privacyDNS').onclick = () => {
    privacy.close()
    if (ios)
      perform(
        'privacyDNS',
        { id: state.current, revision: audit.revision, enabled: !state.strictDNS },
        tr('DNS 设置已保存', 'DNS settings saved'),
      )
    else {
      navigate('policy')
      policyTab('overrides')
    }
  }
  $('traceRun').onclick = async () => {
    clearExit()
    const ticket = exitTicket,
      req = healthPanel.target(state)
    if (!req.value) return
    $('traceRun').disabled = true
    put('traceRun', tr('正在检测…', 'Checking…'))
    const result = $('traceResult')
    try {
      const data = await call('exitCheck', req)
      if (ticket !== exitTicket || !privacy.open) return
      for (const family of ['v4', 'v6']) {
        const v = data[family]
        const row = elem('div', 'traceLine')
        const values = [v?.ip, v?.country, v?.ms && v.ms + ' ms'].filter(Boolean)
        row.textContent =
          'IP' +
          family +
          '   ' +
          (v ? values.join(' · ') : tr('未连通或检测超时', 'Unavailable or timed out'))
        result.append(row)
      }
    } catch (e) {
      if (ticket === exitTicket) result.textContent = t(e.message)
    } finally {
      if (ticket === exitTicket) {
        $('traceRun').disabled = false
        text('traceRun', '检测节点出口')
        result.hidden = false
        expiryTimer = setTimeout(clearExit, 60000)
      }
    }
  }

  function message(value, error = false) {
    $('versionStatus').hidden = !value
    $('versionStatus').classList.toggle('sheetError', error)
    put('versionStatus', value)
  }
  function browse() {
    preview = null
    $('versionBrowse').hidden = false
    $('versionCompare').hidden = true
    $('versionBrowse').inert = false
    message('')
  }
  sheet.addEventListener('close', () => {
    versionTicket++
    preview = null
    viewing = null
    $('diffNodes').replaceChildren()
    $('versionItems').replaceChildren()
    $('previewRoute').replaceChildren()
    put('versionsName', '')
  })
  async function versions(p, refresh = false) {
    if (ios && state.running) return toast('请先断开 VPN 再管理配置')
    const ticket = ++versionTicket
    viewing = p
    browse()
    put('versionsName', p.name)
    const route = $('previewRoute'),
      req = healthPanel.target(state)
    route.replaceChildren(new Option(tr('默认网络', 'Default network'), 'default'))
    if (req.value) route.add(new Option(tr('当前节点 · ', 'Selected node · ') + req.value, 'node'))
    if (state.guard && req.value) route.value = 'node'
    $('previewRouteLine').hidden = !!p.mixed || (!req.value && !state.guard)
    $('fetchPreview').hidden = !!p.mixed
    $('versionBrowse').inert = true
    put('historyNote', tr('正在读取…', 'Loading…'))
    sheet.showModal()
    sheet.scrollTop = 0
    try {
      const list = await call('versions', { id: p.id })
      if (!sheet.open || ticket !== versionTicket) return
      for (const v of list) {
        const row = elem('div', 'dbRow')
        const label = elem('div')
        label.append(
          elem(
            'strong',
            '',
            v.updated
              ? new Date(v.updated * 1000).toLocaleString(language === 'en' ? 'en-US' : 'zh-CN')
              : tr('旧版本', 'Previous version'),
          ),
          elem('small', '', v.nodes + tr(' 个内置节点', ' inline nodes')),
        )
        row.append(
          label,
          profileAction('secondary rollbackBtn', '预览回退', '', () => review(v.key)),
        )
        $('versionItems').append(row)
      }
      put(
        'historyNote',
        (list.length ? '' : tr('还没有历史版本。', 'No history yet. ')) +
          tr(
            '仅在订阅内容变更时保存，最多 5 份。更换地址会清除历史。',
            'Keeps up to five previous sources on this device. Changing the URL clears history.',
          ),
      )
      $('versionBrowse').inert = false
      if (p.mixed) put('historyNote', tr('保留最近 5 次内容变更。回退会同时恢复当时的组合设置。','Keeps five prior snapshots including their group settings.'))
      if (refresh && !p.mixed && !req.value && !state.guard) review()
    } catch (e) {
      if (ticket === versionTicket) {
        put('historyNote', '')
        message(t(e.message), true)
      }
    }
    async function review(key) {
      const via = !key && route.value === 'node'
      const live = healthPanel.target(state)
      if (via && (live.id !== req.id || live.group !== req.group || live.value !== req.value))
        return message(tr('节点已变化，请重新打开。', 'Node changed. Reopen this panel.'), true)
      $('versionBrowse').inert = true
      message(
        key
          ? tr('正在校验历史版本…', 'Checking version…')
          : tr('正在下载并校验…', 'Fetching and validating…'),
      )
      try {
        const diff = await call(
          key ? 'previewRollback' : 'previewRefresh',
          key
            ? { id: p.id, value: key }
            : {
                id: p.id,
                enabled: via,
                ...(via ? { target: req.id, group: req.group, value: req.value } : {}),
              },
        )
        if (!sheet.open || ticket !== versionTicket) return
        preview = { token: diff.token, rollback: !!key }
        $('versionBrowse').hidden = true
        $('versionCompare').hidden = false
        put(
          'diffTitle',
          diff.same
            ? tr('内容相同，仅刷新订阅信息', 'Same source · refresh metadata only')
            : tr('内置节点 ', 'Inline nodes ') + diff.before + ' → ' + diff.after,
        )
        composer.impact($('versionImpact'),diff.impact)
        $('applyVersion').disabled = !!diff.blocked
        $('diffNodes').replaceChildren()
        for (const [name, zh, en] of [
          ['added', '新增', 'Added'],
          ['removed', '移除', 'Removed'],
          ['changed', '修改', 'Changed'],
        ]) {
          const d = diff[name]
          const row = elem('div', 'diffRow ' + name)
          row.append(elem('strong', '', tr(zh, en) + ' ' + d.count))
          if (d.count)
            row.append(
              elem(
                'small',
                '',
                (d.names || []).join(' · ') + (d.count > (d.names?.length || 0) ? ' …' : ''),
              ),
            )
          $('diffNodes').append(row)
        }
        put(
          'diffNote',
          (diff.providers ? tr('未展开提供器。', 'Providers are excluded. ') : '') +
            tr(
              '应用时替换配置内容，保留本地覆写。预览 5 分钟内有效。',
              'Applying replaces the source and keeps local overrides. Preview valid for 5 minutes.',
            ) +
            (key
              ? tr(
                  '回退保留最新流量信息，定时更新仍按原计划执行。',
                  ' Rollback keeps current usage data and update interval.',
                )
              : '') +
            (state.running && state.current === p.id && !diff.same
              ? tr('现有连接会断开。', ' Active connections will close.')
              : ''),
        )
        text('applyVersion', key ? '确认回退' : '应用更新')
        if (p.mixed) put('diffNote', tr('恢复历史组合和节点快照，保留本地覆写。当前组合生效时可能断开连接。','Restore past sources and group settings. Local overrides stay. Active connections may close.'))
        message(diff.blocked?tr('本地规则目标已失效，请先调整规则或恢复原组名。','Restore the original group name or edit orphaned local rules first.'):'',!!diff.blocked)
        sheet.scrollTop = 0
      } catch (e) {
        if (ticket === versionTicket) message(t(e.message), true)
      } finally {
        if (ticket === versionTicket) $('versionBrowse').inert = false
      }
    }
    $('fetchPreview').onclick = () => review()
  }
  $('cancelVersion').onclick = browse
  $('applyVersion').onclick = async () => {
    if (!preview || busy || !viewing) return
    const ticket = versionTicket,
      wasRollback = preview.rollback
    sheet.inert = true
    try {
      const ok = await perform(
        'applyVersion',
        { id: viewing.id, value: preview.token },
        wasRollback ? tr('已回退订阅', 'Subscription restored') : '订阅已更新',
      )
      if (ticket !== versionTicket) return
      if (ok) sheet.close()
      else message(tr('未应用，请返回重新预览。', 'Not applied. Go back and preview again.'), true)
    } finally {
      sheet.inert = false
    }
  }
  return { update, versions, warning, clearExit }
}
