'use strict'

// Keep one draft and one save path for both the preview and the full editor.
function createMobileFlow() {
  const tr = (zh, en) => language === 'en' ? en : zh
  const review = $('profilePreview')
  const nameAnchor = document.createComment('profile name')
  $('name').parentElement.before(nameAnchor)
  const picker = $('routePicker')
  let reviewState = '', reviewFailure = null
  const reviewing = () => !!reviewState
  const canSave = () => !reviewing() || reviewState === 'ready'

  function reviewLabels() {
    if (!reviewing() || $('save').disabled) return
    text('saveStart', '保存并连接')
    text('save', '仅保存')
    text('cancelEdit', '重新选择')
  }
  function drawReview(phase, result, info, retry = false) {
    reviewState = phase
    if (phase !== 'error') reviewFailure = null
    $('editor').classList.add('guidedImport')
    review.hidden = false
    review.dataset.phase = phase
    $('reviewLocation').textContent = t('导入预览') + (editorFolder ? ' · ' + folderTools.name(editorFolder) : '')
    $('reviewName').append($('name').parentElement)
    $('name').disabled = phase === 'pending'
    icon($('reviewSymbol'), phase === 'ready' ? 'check' : phase === 'error' ? 'alert' : 'refresh')
    text('profileCheckResult', result)
    text('reviewInfo', info)
    $('reviewRetry').hidden = !retry
    $('reviewNodes').hidden = true
    $('editRaw').hidden = phase === 'pending'
    reviewLabels()
  }
  function beginReview() {
    $('toast').hidden = true
    document.querySelector('main').scrollTop = 0
    drawReview('pending', '正在读取订阅…', '尚未保存任何更改。')
  }
  function endReview() {
    if (!reviewing()) return
    reviewState = ''
    reviewFailure = null
    review.hidden = true
    $('reviewNodes').hidden = true
    $('editor').classList.remove('guidedImport')
    $('name').disabled = false
    nameAnchor.after($('name').parentElement)
    $('reviewInfo').textContent = ''
    text('save', '校验并保存')
    text('cancelEdit', '取消')
    text('saveStart', '保存并启动 VPN')
  }
  function reviewError(e, retry) {
    reviewFailure = { error: e, target: retry ? 'url' : 'yaml' }
    const {title, hint} = profileEditor.describe(e)
    drawReview('error', retry ? '读取失败' : '配置未通过校验', [title, hint].filter(Boolean).join(' · '), retry)
  }
  function copyNotice({skipped, unverified}) {
    return certificateNotice(unverified) + tr((skipped ? '跳过 ' + skipped + ' 个节点。' : '') + '仅保存为本地配置，不保留原规则、DNS 和订阅更新。',
      (skipped ? 'Skipped ' + skipped + '. ' : '') + 'Local copy only. Original rules, DNS and subscription updates are excluded.')
  }
  function offerStoreNodes(error, draft, version) {
    reviewFailure = { error, target: 'yaml', draft, version }
    const {title, hint} = profileEditor.describe(error)
    drawReview('error', tr('可导入 ' + draft.count + ' 个节点',
      draft.count + (draft.count === 1 ? ' node can be imported' : ' nodes can be imported')),
      [title, hint, copyNotice(draft)].filter(Boolean).join(' · '))
    $('reviewNodes').textContent = tr('仅导入通过校验的 ' + draft.count + ' 个节点',
      'Import ' + draft.count + (draft.count === 1 ? ' validated node' : ' validated nodes'))
    $('reviewNodes').hidden = false
  }
  $('reviewNodes').onclick = () => {
    if (busy || !reviewFailure?.draft || reviewFailure.version !== profileEditor.version() || editID) return
    const {draft} = reviewFailure
    fill({name: t('本地配置'), port: $('port').value, yaml: draft.yaml})
    drawReview('ready', tr(draft.count + ' 个节点', draft.count + (draft.count === 1 ? ' node' : ' nodes')) +
      ' · ' + t('本地校验通过'), copyNotice(draft))
  }
  async function validate(ticket,format) {
    drawReview('pending', '正在本机校验…', '尚未保存任何更改。')
    const version = profileEditor.version()
    const current = () => editorEpoch === ticket && reviewState === 'pending' && page === 'config' && version === profileEditor.version()
    try {
      const result = await call('previewImport', { value: $('yaml').value })
      if (!current()) return
      if (!Number.isInteger(result.count)) throw Error('无法读取配置')
      const count = tr(result.count + ' 个节点', result.count + (result.count === 1 ? ' node' : ' nodes'))
      drawReview('ready', count + ' · ' + t('本地校验通过'),
        certificateNotice(result.unverified) + (nodeImportNotice(format) || t(state.store ? '已检查加密节点和默认线路。连接后可检测节点是否可用。'
          : result.count ? '连接后可检测节点是否可用。' : '没有内置节点，请检查配置内容和直连规则。')))
    } catch (e) {
      if (!current()) return
      if (state.store && !editID && e.issue?.section === 'proxies') {
        const draft = await call('previewStoreNodes', { value: $('yaml').value }).catch(() => null)
        if (!current()) return
        if (draft?.yaml && Number.isInteger(draft.count) && draft.count > 0) return offerStoreNodes(e, draft, version)
      }
      reviewError(e, false)
    }
  }
  $('editRaw').onclick = () => {
    const failure = reviewFailure
    endReview()
    profileEditor.reset()
    if (failure) profileEditor.report(failure.error, failure.target)
    else $('name').focus()
  }
  $('reviewRetry').onclick = () => {
    if (busy || $('pull').disabled || !reviewing()) return
    beginReview()
    $('pull').click()
  }

  // The source sheet and the empty home screen dispatch the same commands.
  for (const button of document.querySelectorAll('[data-source]')) {
    button.onclick = () => {
      $('sourceDialog').close()
      if (!(ios && state.running) && !editing) $(button.dataset.source).click()
    }
  }
  $('trySample').onclick = () => {
    if (state?.sample && !state.store && !state.running) $('switch').click()
  }
  $('pasteFile').hidden = mobileApp
  let fileFolder = ''
  function pickSource(folder) {
    if (mobileApp) return importSourceFile(null,folder)
    fileFolder = folder
    $('sourceFile').click()
  }
  $('pasteFile').onclick = () => pickSource(workbench.importFolder())
  $('sourceFile').onchange = () => {
    const file = $('sourceFile').files[0]
    $('sourceFile').value = ''
    if (!file) return
    $('incomingDialog').close()
    importSourceFile(file,fileFolder)
    fileFolder = ''
  }
  $('setupFile').onclick = () => importSourceFile()
  async function importSourceFile(localFile, folder = '') {
    if (busy || editing || (ios && state.running)) return
    const ticket = editorEpoch
    const origin = page
    const active = () => ticket === editorEpoch && page === origin && !editing && !(ios && state.running) && !document.querySelector('dialog[open]')
    try {
      if (localFile?.size > 2097152) throw Error('文件超过 2 MiB')
      const file = localFile ? { yaml: await readProfileFile(localFile) } : await call('openConfigFile')
      if (!active() || file.yaml === undefined) return
      // Normalize link lists and Base64 locally. Files never authorize a fetch.
      let draft
      try {
        draft = await call('parseImport', { value: file.yaml })
      } catch (e) {
        if (!active()) return
        navigate('config')
        if (page !== 'config' || !(await loadEditor('', false, folder))) return
        $('name').value = suggestedName(t('本地配置'))
        $('yaml').value = file.yaml
        profileEditor.reset()
        if (mobileApp) reviewError(e, false)
        else profileEditor.report(e)
        return
      }
      if (!active()) return
      if (workbench.offerNodes(draft,false,folder)) return
      if (draft.url) {
        workbench.openImport(folder,draft.url)
        return
      }
      navigate('config')
      if (page !== 'config' || !(await loadEditor('', false, folder))) return
      $('name').value = suggestedName(draft.name || localFile?.name || t('本地配置'))
      $('yaml').value = draft.yaml || file.yaml
      profileEditor.reset()
      if (mobileApp) await validate(editorEpoch,draft.format)
      else await profileEditor.check(draft.format)
    } catch (e) {
      if (active()) toast(e.message)
    }
  }

  const time = date => date.toLocaleTimeString(language === 'en' ? 'en' : 'zh-CN',
    { hour: '2-digit', minute: '2-digit', hour12: false })
  let lastCheck, routeKey, selection, recent = [], recentProfile, suspended = false
  const route = s => healthPanel.routeGroup(s)
  const usable = n => n.eligible && !['DIRECT','REJECT','REJECT-DROP','PASS','COMPATIBLE'].includes(n.name)
  const manual = (s, group) => !suspended && s.running && s.nodeVersion &&
    group?.kind === 'Selector' && group.selectable && group.nodes?.some(n => usable(n) && n.name !== group.current)
  function checkKey(s, req) {
    return JSON.stringify([req, s.vpnRoute, s.mode, s.nodeVersion, s.guard, s.session?.starts,
      s.session?.refreshes, s.session?.reloads, s.repairs, s.refreshes,
      s.profiles?.find(p => p.id === s.current)?.updated])
  }
  function dismissPicker() {
    if (picker.open) picker.close()
    selection = null
    $('pickerList').replaceChildren()
  }
  function suspend() {
    suspended = true
    lastCheck = null
    routeKey = null
    dismissPicker()
    $('dashRoute').classList.remove('canSwitch')
    $('routeAction').hidden = $('routeWarning').hidden = true
    $('dashRoute').disabled = true
    text('routeQuality', '正在等待系统 VPN')
    text('routeValue', '—')
    healthPanel.resetDiagnosis()
  }
  function renderRoute(s) {
    const req = healthPanel.target(s)
    const group = route(s)
    const key = checkKey(s, req)
    if (key !== routeKey || (selection && selection.target !== group?.current)) {
      routeKey = key
      lastCheck = null
      dismissPicker()
    }
    $('routeWarning').hidden = !lastCheck?.failed
    $('dashRoute').disabled = false
    const canSwitch = req.enabled && manual(s, group)
    $('dashRoute').classList.toggle('canSwitch', !!canSwitch)
    $('routeAction').hidden = !canSwitch
    text('routeAction', '切换节点')
    text('switchRoute', canSwitch ? '换个节点' : '查看全部节点')
    if (!s.running) {
      text('routeGroup', '当前订阅')
      if ($('routeValue').textContent !== s.name) $('routeValue').textContent = s.name || '—'
      text('routeQuality', '连接后切换节点')
      return
    }
    if (!req.enabled || s.mode === 'direct') {
      text('routeQuality', !req.enabled ? tr('等待网络恢复', 'Waiting for network') : '查看策略组')
      return
    }
    if (lastCheck) {
      text('routeQuality', lastCheck.failed ? '' : lastCheck.summary)
      if (lastCheck.failed) text('routeFailure', lastCheck.summary)
    } else if (canSwitch) {
      text('routeQuality', '')
    } else if (group?.kind && group.kind !== 'Selector') {
      text('routeQuality', tr('自动选路 · 查看策略组', 'Automatic · View groups'))
    } else text('routeQuality', '查看策略组')
  }
  function recordCheck(d, req) {
    if (!mobileApp || suspended || !req.value || !req.enabled || checkKey(state, req) !== routeKey) return
    if (!['ok', 'failed'].includes(d.node) || d.link === 'offline' || d.core === 'stopped' ||
        d.port === 'failed' || Object.values(d.geo || {}).some(code => code !== 'ok')) {
      lastCheck = null
      renderRoute(state)
      return
    }
    const failed = d.node === 'failed'
    const result = failed ? t('节点检测失败') : t('节点检测通过') + (d.delay ? ' · ' + d.delay + ' ms' : '')
    lastCheck = { failed, summary: result + ' · ' + time(new Date()) }
    renderRoute(state)
  }
  function checkPicker(s) {
    if (!s.running || recentProfile !== s.current) {
      recent = []
      recentProfile = s.current
    }
    if (!selection) return
    const group = route(s)
    if (selection.id !== s.current || selection.nodeVersion !== s.nodeVersion || group?.name !== selection.group ||
        group?.current !== selection.target || !healthPanel.target(s).enabled || s.tunRetry ||
        selectionKey !== checkKey(s,healthPanel.target(s))) dismissPicker()
  }
  function pickerScope(s, group) {
    const chain = s.vpnRoute && s.vpnRoute !== group.name ? s.vpnRoute + ' → ' + group.name : group.name
    return (s.mode === 'rule' ? tr('默认出口 · ', 'Default route · ') : '') + chain
  }
  let selectionKey = ''
  function openPicker() {
    if (busy || suspended || picker.open || !nativeVisible || document.hidden) return
    if (!state.running) return navigate('config')
    const group = route(state)
    if (!healthPanel.target(state).enabled || !manual(state, group)) return navigate('nodes')
    selectionKey = checkKey(state,healthPanel.target(state))
    const params = selection = { id: state.current, group: group.name, target: group.current,
      nodeVersion: state.nodeVersion }
    const favorites = new Set(state.favorites || [])
    const nodes = group.nodes.filter(usable)
    const byName = new Map(nodes.map(n => [n.name, n]))
    const picks = [...new Set([group.current, ...recent, ...nodes.filter(n => favorites.has(n.name)).map(n => n.name),
      ...byName.keys()])].filter(name => byName.has(name)).slice(0, 8)
    const smart = (state.monitors || [state.monitor]).some(m => m?.group === group.name && (m.strategy || m.region))
    const scope = pickerScope(state,group)
    $('pickerGroup').textContent = scope + (smart ? tr(' · 手动切换会停止本组智能选路', ' · Switching stops smart routing for this group') : '')
    $('pickerMessage').textContent = ''
    $('toast').hidden = true
    const metrics = new Map()
    $('pickerList').replaceChildren()
    for (const name of picks) {
      const selected = name === group.current
      const button = elem('button', selected ? 'picked' : '')
      button.disabled = selected
      const copy = elem('span')
      const label = elem('strong')
      const alias = organizer.label(name).alias
      label.textContent = alias || name
      const note = elem('small')
      const tags = [selected ? t('当前节点') : recent.includes(name) ? t('最近使用') : '',
        favorites.has(name) ? t('收藏') : '', alias ? name : byName.get(name).kind].filter(Boolean)
      note.textContent = tags.join(' · ')
      copy.append(label, note)
      const metric = elem('small')
      metrics.set(name, metric)
      const glyph = elem('i')
      icon(glyph, selected ? 'check' : 'right')
      button.append(copy, metric, glyph)
      button.onclick = async () => {
        if (busy || params !== selection || !picker.open || !nativeVisible || document.hidden) return
        picker.inert = true
        text('pickerMessage', '正在切换…')
        let ok
        try {
          ok = await perform('select', { ...params, value: name })
        } finally {
          picker.inert = false
        }
        if (ok && state.current === params.id && route(state)?.current === name) {
          recent = [...new Set([name, group.current, ...recent])].slice(0, 4)
          dismissPicker()
          $('toast').hidden = true
        } else if (selection === params) {
          text('pickerMessage', '切换未完成，请重试或查看全部节点。')
          picker.scrollTop = 0
        }
      }
      $('pickerList').append(button)
    }
    picker.showModal()
    picker.scrollTop = 0
    // Read existing measurements only. Opening this sheet never starts a probe.
    call('nodeSummary', { id: state.current }).then(rows => {
      if (!picker.open || selection !== params) return
      for (const [name, el] of metrics) {
        const m = rows?.[name]
        if (!m?.measuredAt) continue
        const date = new Date(m.measuredAt * 1000)
        const stamp = date.toDateString() === new Date().toDateString() ? time(date) :
          date.toLocaleDateString(language === 'en' ? 'en' : 'zh-CN')
        el.textContent = (m.delay > 0 ? m.delay + ' ms' : t('检测失败')) + '\n' + stamp
      }
    }).catch(() => {})
  }
  picker.onclose = () => { if (!picker.open) dismissPicker() }
  $('allNodes').onclick = () => {
    dismissPicker()
    navigate('nodes')
  }
  $('switchRoute').onclick = openPicker
  $('retryDiagnosis').onclick = () => {
    if (!lastCheck?.failed || busy) return
    $('health').click()
    $('runDiagnosis').click()
  }

  function collapseModes() {
    $('modeToggle').setAttribute('aria-expanded', 'false')
    $('modes').classList.remove('expanded')
  }
  $('modeToggle').onclick = () => {
    const expanded = $('modes').classList.toggle('expanded')
    $('modeToggle').setAttribute('aria-expanded', String(expanded))
  }
  $('expandChart').onclick = () => {
    const expanded = $('traffic').classList.toggle('expanded')
    $('expandChart').setAttribute('aria-expanded', String(expanded))
    text('expandChart', expanded ? '收起曲线' : '查看曲线')
    if (expanded) chart()
  }
  $('moreAssets').onclick = () => $('openAssets').click()
  $('morePrivacy').onclick = () => $('openPrivacy').click()

  function update(s) {
    const setup = !$('setupActions').hidden
    $('home').classList.toggle('onboarding', setup)
    if (setup) $('connection').classList.remove('withDetail')
    $('moreAssets').hidden = $('morePrivacy').hidden = !s.current
    const add = $('newProfile').querySelector('span')
    if (add.textContent !== t('导入配置')) add.textContent = t('导入配置')
    if (ios && s.running && $('sourceDialog').open) $('sourceDialog').close()
    $('modes').classList.toggle('pinned', !!s.layout?.pinModes)
    $('modes').classList.toggle('storeModes', !!s.store)
    text('modeName', s.mode === 'direct' ? '直连' : s.mode === 'global' ? '全局' : '规则')
    const combined = compactNav.matches && !s.layout?.hidden?.some(k => k === 'charts' || k === 'dashboard')
    if (combined && $('dashUsage').parentElement !== $('traffic')) $('traffic').prepend($('dashUsage'))
    else if (!combined && $('dashUsage').parentElement === $('traffic')) $('dashRoute').after($('dashUsage'))
    if (reviewing()) reviewLabels()
    if (suspended) suspend()
    else renderRoute(s)
  }
  compactNav.addEventListener('change', () => {
    if (state && mobileApp) update(state)
  })
  function resume() { suspended = false }
  return { pickSource, update, resume, checkPicker, closePicker:dismissPicker, openPicker, route, manual, recordCheck, suspend, collapseModes, beginReview,
    endReview, reviewing, canSave, reviewError, reviewLabels, validate }
}

// Use the native iOS bridge as the platform signal. Only the compact four-item
// bar is draggable. A gesture previews a destination but never changes pages
// before release, and all commits go through the existing guarded buttons.
function createGlassNav() {
  const nav = document.querySelector('aside nav')
  const more = $('moreButton')
  const items = [...nav.querySelectorAll('[data-page=home], [data-page=nodes], [data-page=config]'), more]
  const reduceMotion = matchMedia('(prefers-reduced-motion: reduce)')
  let gesture = null, suppressClick = false
  document.body.classList.add('iosGlass')

  function position(index) {
    nav.style.setProperty('--tab-offset', (100 * index) + '%')
    const target = items[Math.round(index)]
    for (const item of items) item.classList.toggle('lensTarget', item === target)
  }
  function sync() {
    if (gesture) {
      suppressClick = true
      gesture = null
    }
    nav.classList.remove('sliding')
    if (compactNav.matches) {
      const current = $('moreSheet').open ? more : nav.querySelector('button.active')
      position(Math.max(0, items.indexOf(current)))
    }
  }
  function cancel() {
    if (gesture) sync()
  }
  function indexAt(x) {
    const { left, width } = gesture.box
    return Math.max(0, Math.min(items.length - 1, (x - left) * items.length / width - 0.5))
  }
  nav.addEventListener('pointerdown', event => {
    if (!event.isPrimary || event.button !== 0) return
    suppressClick = false
    if (!compactNav.matches) return
    const button = event.target.closest('button')
    if (!items.includes(button)) return
    gesture = { id: event.pointerId, x: event.clientX, y: event.clientY, box: nav.getBoundingClientRect(), moved: false }
    button.setPointerCapture(event.pointerId)
  })
  nav.addEventListener('pointermove', event => {
    if (gesture?.id !== event.pointerId) return
    const dx = Math.abs(event.clientX - gesture.x)
    const dy = Math.abs(event.clientY - gesture.y)
    const { top, bottom } = gesture.box
    if (event.clientY < top - 16 || event.clientY > bottom + 16) return cancel()
    if (!gesture.moved) {
      if (Math.max(dx, dy) < 7) return
      if (dy >= dx) return cancel()
      gesture.moved = true
      nav.classList.add('sliding')
    }
    if (!reduceMotion.matches) position(indexAt(event.clientX))
  })
  nav.addEventListener('pointerup', event => {
    if (gesture?.id !== event.pointerId) return
    if (!gesture.moved) {
      gesture = null
      return // Leave regular taps, keyboard and assistive activation alone.
    }
    const item = items[Math.round(indexAt(event.clientX))]
    const { top, bottom } = gesture.box
    gesture = null
    suppressClick = true
    if (event.clientY >= top - 16 && event.clientY <= bottom + 16) item.click()
    sync()
  })
  // Pointer capture can generate a compatibility click on the starting button.
  nav.addEventListener('click', event => {
    if (!suppressClick || !event.isTrusted || !event.detail) return
    suppressClick = false
    event.preventDefault()
    event.stopImmediatePropagation()
  }, true)
  for (const type of ['pointercancel', 'lostpointercapture']) {
    nav.addEventListener(type, event => {
      if (gesture?.id === event.pointerId) cancel()
    })
  }
  window.addEventListener('resize', cancel)
  window.addEventListener('blur', cancel)
  document.addEventListener('visibilitychange', cancel)
  return { sync, cancel }
}
