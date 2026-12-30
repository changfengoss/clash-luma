'use strict'

function createSyncTools() {
  const tr = (zh, en) => (language === 'en' ? en : zh)
  const dialog = $('davDialog')
  const credentials = () => ({
    directory: $('davDir').value.trim(),
    user: $('davUser').value.trim(),
    secret: $('davSecret').value,
  })
  const badge = $('davBadge')
  let plan = null,
    working = false,
    watch = null,
    timer = null
  const note = (s = '', error = false) => {
    $('davMessage').classList.toggle('sheetError', error)
    sheetMessage('davMessage', s)
  }
  function clearWatch() {
    watch = null
    clearInterval(timer)
    timer = null
    $('davWatch').checked = false
    text('davBadge', '加密同步多台设备的配置')
    $('librarySync').classList.remove('hasUpdate')
    $('customize').classList.remove('hasUpdate')
  }
  async function checkUpdates() {
    if (
      !watch ||
      !authorized ||
      !nativeVisible ||
      document.hidden ||
      working ||
      dialog.open ||
      (ios && state?.running)
    )
      return
    const current = watch
    try {
      const info = await call('davStatus', { dav: current })
      if (current !== watch) return
      badge.textContent = info.changed
        ? tr('云端已变化，点击对比', 'Remote changes · Review')
        : tr('已检查 · 云端无变化', 'Checked · No remote changes')
      $('librarySync').classList.toggle('hasUpdate', info.changed)
      $('customize').classList.toggle('hasUpdate', info.changed)
    } catch {
      if (current === watch) {
        clearWatch()
        badge.textContent = tr('检查暂停，请重新连接', 'Checks paused · Reconnect')
      }
    }
  }
  $('davWatch').onchange = () => {
    if (!$('davWatch').checked) {
      clearWatch()
      return
    }
    watch = credentials()
    clearInterval(timer)
    timer = setInterval(checkUpdates, 15 * 60 * 1000)
    badge.textContent = tr('前台检查已开启', 'Foreground checks on')
  }
  function resetPlan() {
    plan = null
    $('davRows').replaceChildren()
    $('davLogin').hidden = false
    $('davIdentity').hidden = $('davPreview').hidden = true
    $('davRepeat').value = ''
    $('davAgree').checked = false
    note()
  }
  function openDAV() {
    if (!state?.current) return
    if (ios && state.running && !watch) return toast('请先断开 VPN')
    if ((page === 'policy' && dirty) || (page === 'config' && editing))
      return toast(tr('请先保存或关闭正在编辑的草稿', 'Save or close the open draft first'))
    resetPlan()
    $('davFollow').hidden = !watch
    if (watch) {
      $('davDir').value = watch.directory
      $('davUser').value = watch.user
      $('davSecret').value = watch.secret
    }
    dialog.showModal()
    dialog.scrollTop = 0
  }
  $('quickSync').onclick = () => {
    $('layoutDialog').close()
    openDAV()
  }
  $('librarySync').onclick = $('syncTools').onclick = openDAV
  $('davBack').onclick = resetPlan
  for (const id of ['davDir', 'davUser', 'davSecret'])
    $(id).oninput = () => {
      clearWatch()
      $('davFollow').hidden = true
      resetPlan()
    }
  $('davKey').oninput = resetPlan
  dialog.oncancel = (e) => {
    if (working) e.preventDefault()
  }
  dialog.onclose = () => {
    for (const id of ['davDir', 'davUser', 'davSecret', 'davKey', 'davRepeat']) $(id).value = ''
    $('davHost').textContent = ''
    resetPlan()
  }
  const values = () => [...$('davRows').querySelectorAll('select')].map((s) => s.value)
  function summarize(reset) {
    if (reset) $('davAgree').checked = false
    const opts = values()
    const counts = (v) => opts.filter((o) => o === v).length
    const risky = opts.some((v, i) => v !== 'skip' && plan.rows[i].name && plan.rows[i].remote)
    $('davAgreeLine').hidden = !risky
    const up = counts('push') + counts('merge'),
      down = counts('pull') + counts('merge')
    $('davApply').disabled =
      (risky && !$('davAgree').checked) ||
      (!up && !down && !plan.rows.some((r) => r.status === 'same'))
    $('davApply').textContent =
      up + down
        ? tr('确认同步', 'Sync selected') + '  ·  ↑ ' + up + '  ↓ ' + down
        : tr('记录一致的配置', 'Remember identical profiles')
  }
  $('davAgree').onchange = () => summarize(false)
  $('davSkip').onclick = () => {
    for (const item of $('davRows').querySelectorAll('select')) item.value = 'skip'
    summarize(true)
  }
  function renderPlan(result, dav) {
    plan = result
    $('davHost').textContent = new URL(dav.directory).host
    $('davIdentity').hidden = $('davPreview').hidden = false
    $('davLogin').hidden = true
    $('davRepeatLabel').hidden = plan.exists
    $('davLast').textContent = plan.last
      ? tr('上次同步 · ', 'Last sync · ') + new Date(plan.last).toLocaleString()
      : tr('此设备尚未记录同步', 'No sync recorded on this device')
    const statuses = {
      localOnly: tr('仅本机', 'Local only'),
      remoteOnly: tr('仅云端', 'Cloud only'),
      localChanged: tr('本机已改', 'Local changes'),
      remoteChanged: tr('云端已改', 'Cloud changes'),
      same: tr('一致', 'Identical'),
      duplicate: tr('同源重复 · 跳过', 'Ambiguous · Skipped'),
      conflict: tr('冲突 · 需选择', 'Conflict · Review'),
    }
    const operations = {
      skip: tr('跳过', 'Skip'),
      push: tr('上传至云端', 'Upload'),
      pull: tr('下载至本机', 'Download'),
      merge: tr('双向合并', 'Merge both'),
    }
    $('davRows').replaceChildren(
      ...plan.rows.map((r, i) => {
        const box = elem('div', 'syncProfile'),
          title = elem('div', 'cap')
        title.append(
          elem('strong', '', r.name || r.remote),
          elem('span', 'syncPill ' + r.status, statuses[r.status]),
        )
        box.append(title)
        if (r.remote && r.name && r.remote !== r.name)
          box.append(elem('small', '', tr('云端名称 · ', 'Cloud name · ') + r.remote))
        const stats = (n, m) => tr('规则 ', 'Rules ') + n + ' · ' + tr('收藏 ', 'Stars ') + m
        const detail = [
          r.name && tr('本机 ', 'Local ') + (r.localFolder ? r.localFolder + ' · ' : '') + stats(r.localRules, r.localStars),
          r.remote && tr('云端 ', 'Cloud ') + (r.remoteFolder ? r.remoteFolder + ' · ' : '') + stats(r.remoteRules, r.remoteStars),
        ]
        box.append(elem('small', '', detail.filter(Boolean).join('  /  ')))
        const sel = elem('select')
        sel.setAttribute(
          'aria-label',
          tr('同步方向 ', 'Direction ') + (i + 1) + ' ' + (r.name || r.remote),
        )
        sel.append(new Option(operations.skip, 'skip'))
        if (!['duplicate', 'same'].includes(r.status)) {
          if (r.name && plan.writable) sel.append(new Option(operations.push, 'push'))
          if (r.remote && !state.running) sel.append(new Option(operations.pull, 'pull'))
          if (r.name && r.remote && plan.writable && !state.running)
            sel.append(new Option(operations.merge, 'merge'))
          if (r.status === 'remoteChanged' && !state.running) sel.value = 'pull'
          if (r.status === 'localChanged' && plan.writable) sel.value = 'push'
        }
        sel.hidden = sel.options.length === 1
        sel.onchange = () => summarize(true)
        box.append(sel)
        return box
      }),
    )
    const lines = []
    if (!plan.exists)
      lines.push(
        tr(
          '首次同步，请选择需要上传的配置并再次确认密码。',
          'First sync. Choose profiles to upload and confirm your password.',
        ),
      )
    if (!plan.writable) lines.push(t('服务器未提供强 ETag，仅支持下载'))
    if (state.running)
      lines.push(tr('下载或合并前请先断开代理。', 'Disconnect before downloading or merging.'))
    if (plan.rows.some((r) => r.status === 'conflict'))
      lines.push(tr('存在不同版本。覆盖前建议先备份。', 'Versions differ. Back up before replacing.'))
    note(lines.join(' '))
    summarize(true)
    dialog.scrollTop = 0
  }
  async function davCall(action) {
    if (working) return
    const dav = credentials(),
      password = $('davKey').value
    if (!dav.directory || !dav.user || !dav.secret)
      return note(
        tr('请填写目录、用户名和应用密码', 'Enter a directory, username and app password.'),
        true,
      )
    if (action !== 'davTest' && ([...password].length < 8 || password === dav.secret))
      return note(t('请设置独立的同步密码，至少 8 个字符，不能与应用密码相同'), true)
    if (action === 'davApply' && !plan.exists && $('davRepeat').value !== password) {
      note(t('两次输入的密码不一致'), true)
      $('davRepeat').focus()
      return
    }
    working = dialog.inert = true
    note(tr('正在连接 WebDAV…', 'Connecting to WebDAV…'))
    try {
      if (action === 'davTest') {
        await call(action, { dav })
        note(
          tr(
            '目录可访问，写入权限将在同步时验证。',
            'Directory is accessible. Write permissions are checked on sync.',
          ),
        )
      } else if (action === 'davCompare') {
        renderPlan(await call(action, { dav, password }), dav)
      } else {
        const result = await call(action, {
          dav,
          password,
          token: plan.token,
          enabled: true,
          choices: values(),
        })
        epoch++
        resetPlan()
        $('davKey').value = ''
        $('davFollow').hidden = false
        $('davHost').textContent = ''
        $('librarySync').classList.remove('hasUpdate')
        $('customize').classList.remove('hasUpdate')
        badge.textContent = tr('已同步 · ', 'Synced · ') + new Date(result.saved).toLocaleString()
        note(
          tr('已完成 · 上传 ', 'Complete · Uploaded ') +
            result.sent +
            tr('，下载 ', ', downloaded ') +
            result.received,
        )
        show(result.state)
        if (page === 'policy' && !dirty) loadPolicy()
        dialog.scrollTop = 0
      }
    } catch (e) {
      if (action === 'davApply') resetPlan()
      note(e.message, true)
    } finally {
      working = dialog.inert = false
      if (!$('davMessage').hidden) $('davMessage').scrollIntoView({ block: 'nearest' })
    }
  }
  for (const name of ['davTest', 'davCompare', 'davApply']) $(name).onclick = () => davCall(name)

  // Rule tools operate on a revision-bound draft. Only the existing Apply
  // action can change routing. Keep one undo snapshot for bulk operations.
  let undo,
    incoming,
    request = 0
  const extra = () => draft.policy.extra
  function resetRules() {
    undo = incoming = null
    request++
    $('undoRuleBatch').hidden = true
  }
  const otherSettings = () => JSON.stringify({ ...draft.policy, extra: undefined })
  function changeBatch(next) {
    undo = { rules: extra(), dirty, other: otherSettings(), after: JSON.stringify(next) }
    draft.policy.extra = next
    $('undoRuleBatch').hidden = false
    dirtyPolicy()
    drawRules()
  }
  $('undoRuleBatch').onclick = () => {
    if (!undo || !draft) return
    if (JSON.stringify(extra()) !== undo.after)
      return toast(
        tr('规则已再次修改，无法撤销此批次', 'Rules were edited again. Undo is unavailable.'),
      )
    draft.policy.extra = undo.rules
    dirty = undo.dirty || undo.other !== otherSettings()
    $('savePolicy').disabled = !dirty
    text('policyHint', dirty ? '有未应用的修改' : '按顺序匹配，本地规则优先')
    resetRules()
    drawRules()
  }
  const ruleCall = (action, opts = {}) =>
    call(action, {
      id: draft.id,
      revision: draft.revision ?? 0,
      ...opts,
      profile: { policy: draft.policy, port: opts.port || 0 },
    })
  const entries = (issues) =>
    issues.slice(0, 80).map((x) => {
      const label = {
        duplicate: tr('重复', 'Duplicate'),
        conflict: tr('相同条件，策略不同', 'Conflicting targets'),
        shadow: tr('被前面的规则覆盖', 'Shadowed'),
      }[x.kind]
      return elem(
        'small',
        'ruleIssue',
        '#' + x.line + '  ' + label + ' · ' + tr('参见 ', 'See ') + '#' + x.earlier,
      )
    })
  $('inspectRules').onclick = async () => {
    if (!draft) return
    const ticket = ++request
    $('reviewDialog').showModal()
    $('reviewResult').textContent = tr('正在校验…', 'Validating…')
    $('reviewIssues').replaceChildren()
    $('ruleTraceResult').hidden = $('ruleSimulator').hidden = true
    try {
      const info = await ruleCall('inspectRules')
      if (ticket !== request) return
      $('reviewResult').textContent =
        tr('校验通过 · 生效规则 ', 'Valid · Effective rules ') +
        info.total +
        ' · ' +
        tr('本地规则提示 ', 'Local warnings ') +
        info.notices.length
      $('reviewIssues').replaceChildren(...entries(info.notices))
      if (info.notices.length > 80)
        $('reviewIssues').append(elem('small', '', tr('仅列出前 80 条', 'First 80 shown')))
      $('ruleSimulator').hidden = false
    } catch (e) {
      if (ticket === request) $('reviewResult').textContent = t(e.message)
    }
  }
  $('runTrace').onclick = async () => {
    const ticket = ++request
    const result = $('ruleTraceResult')
    result.hidden = false
    result.textContent = tr('正在检查…', 'Checking…')
    try {
      const info = await ruleCall('traceRules', {
        target: $('traceNetwork').value,
        port: +$('tracePort').value,
        value: $('traceHost').value,
      })
      if (ticket !== request) return
      result.replaceChildren()
      if (info.unknown)
        result.append(
          elem(
            'small',
            'ruleIssue',
            tr('结果不确定 · 无法判断 ', 'Provisional · Unknown rules ') +
              info.unknown +
              tr(' 条，首条为 #', ' · First #') +
              info.firstUnknown,
          ),
        )
      if (info.matched) {
        result.append(
          elem(
            'strong',
            '',
            (info.unknown ? tr('候选策略', 'Possible route') : tr('命中策略', 'Matched route')) +
              ' · ' +
              info.target,
          ),
          elem('code', '', '#' + info.matched + '  ' + info.line),
        )
      } else result.append(elem('span', '', tr('未发现确定匹配', 'No definite match')))
      result.append(
        elem(
          'small',
          '',
          tr('已检查 ', 'Evaluated ') + info.checked + tr(' 条生效规则', ' effective rules'),
        ),
      )
    } catch (e) {
      if (ticket === request) result.textContent = t(e.message)
    }
    if (ticket === request) result.scrollIntoView({ block: 'nearest' })
  }
  $('reviewDialog').onclose = () => {
    request++
    $('traceHost').value = ''
    $('ruleTraceResult').replaceChildren()
  }
  function resetImport() {
    request++
    incoming = null
    $('previewImport').hidden = false
    $('addImported').hidden = $('importReview').hidden = true
    $('importReview').replaceChildren()
  }
  $('importRules').onclick = () => {
    if (!draft) return
    resetImport()
    $('importRuleDialog').showModal()
  }
  $('importText').oninput = resetImport
  $('importRuleDialog').onclose = () => {
    resetImport()
    $('importText').value = $('ruleFile').value = ''
  }
  $('openRuleFile').onclick = async () => {
    if (!android) {
      $('ruleFile').value = ''
      $('ruleFile').click()
      return
    }
    // Android WebView opens user-selected documents via the native picker.
    resetImport()
    const ticket = request
    try {
      const file = await call('openConfigFile')
      if (ticket === request && file.yaml !== undefined) $('importText').value = file.yaml
    } catch (e) {
      if (ticket === request) sheetMessage('importReview', e.message)
    }
  }
  $('ruleFile').onchange = async () => {
    const file = $('ruleFile').files[0]
    if (!file) return
    resetImport()
    const ticket = request
    try {
      if (file.size > 2097152) throw Error(t('文件超过 2 MiB'))
      const rules = await file.text()
      if (ticket === request) $('importText').value = rules
    } catch (e) {
      if (ticket === request) sheetMessage('importReview', e.message)
    }
  }
  $('copyLocalRules').onclick = async () => {
    const data = extra()
      .filter((r) => !r.disabled)
      .map((r) => r.text)
      .join('\n')
    if (!data)
      return sheetMessage('importReview', tr('暂无已启用的本地规则', 'No enabled local rules'))
    try {
      if (!navigator.clipboard?.writeText) throw Error()
      await navigator.clipboard.writeText(data)
      sheetMessage('importReview', tr('规则已复制', 'Rules copied'))
    } catch {
      const field = elem('textarea')
      field.value = data
      field.readOnly = true
      $('importReview').replaceChildren(
        elem('small', '', tr('请选择并复制规则', 'Select and copy rules')),
        field,
      )
      $('importReview').hidden = false
      field.select()
    }
  }
  $('previewImport').onclick = async () => {
    resetImport()
    const ticket = request
    const panel = $('importReview')
    panel.hidden = false
    panel.textContent = tr('正在校验…', 'Validating…')
    try {
      const info = await ruleCall('importRules', { value: $('importText').value })
      if (ticket !== request) return
      incoming = info.extra || []
      panel.replaceChildren(
        elem(
          'strong',
          '',
          tr('新增 ', 'New ') +
            info.added +
            tr(' · 跳过重复 ', ' · Skipped duplicates ') +
            info.repeated,
        ),
        ...entries(info.notices),
      )
      for (const item of incoming.slice(0, 30)) panel.append(elem('code', '', item.text))
      if (incoming.length > 30)
        panel.append(elem('small', '', tr('仅预览前 30 条', 'First 30 shown')))
      $('previewImport').hidden = !!incoming.length
      $('addImported').hidden = !incoming.length
    } catch (e) {
      if (ticket === request) panel.textContent = t(e.message)
    }
  }
  $('addImported').onclick = () => {
    if (!incoming?.length) return
    changeBatch([...extra(), ...incoming])
    $('importRuleDialog').close()
    policyTab('extraRules')
  }
  let choices = new Set(),
    filtered = []
  function recount() {
    const n = choices.size
    $('selectedRuleCount').textContent = tr('已选 ', 'Selected ') + n + ' / ' + extra().length
    for (const id of ['enableSelected', 'disableSelected', 'removeSelected', 'raiseSelected'])
      $(id).disabled = !n
    $('selectRules').textContent =
      filtered.length && filtered.every((i) => choices.has(i))
        ? tr('取消选择筛选结果', 'Clear filtered')
        : tr('选择筛选结果', 'Select filtered')
  }
  function filterLocal() {
    const term = $('findLocalRule').value.trim().toLowerCase()
    filtered = []
    const rows = []
    extra().forEach((r, i) => {
      if (!r.text.toLowerCase().includes(term)) return
      filtered.push(i)
      const line = elem('label', 'tick'),
        box = elem('input')
      box.type = 'checkbox'
      box.checked = choices.has(i)
      box.onchange = () => {
        if (box.checked) choices.add(i)
        else choices.delete(i)
        recount()
      }
      line.append(
        box,
        elem('small', '', '#' + (i + 1)),
        elem('code', r.disabled ? 'pausedRule' : '', r.text),
      )
      rows.push(line)
    })
    $('ruleSelection').replaceChildren(
      ...(rows.length
        ? rows
        : [elem('small', '', tr('没有匹配的本地规则', 'No matching local rules'))]),
    )
    recount()
  }
  $('manageRules').onclick = () => {
    if (!draft) return
    choices.clear()
    $('findLocalRule').value = ''
    filterLocal()
    $('manageRuleDialog').showModal()
  }
  $('findLocalRule').oninput = filterLocal
  $('selectRules').onclick = () => {
    const clear = filtered.every((i) => choices.has(i))
    for (const i of filtered)
      if (clear) choices.delete(i)
      else choices.add(i)
    filterLocal()
  }
  for (const id of ['enableSelected', 'disableSelected', 'removeSelected', 'raiseSelected']) {
    $(id).onclick = () => {
      const items = extra()
      if (id === 'removeSelected') changeBatch(items.filter((r, i) => !choices.has(i)))
      else if (id === 'raiseSelected')
        changeBatch([
          ...items.filter((r, i) => choices.has(i)),
          ...items.filter((r, i) => !choices.has(i)),
        ])
      else
        changeBatch(
          items.map((r, i) => (choices.has(i) ? { ...r, disabled: id === 'disableSelected' } : r)),
        )
      $('manageRuleDialog').close()
      policyTab('extraRules')
    }
  }
  $('manageRuleDialog').onclose = () => {
    $('ruleSelection').replaceChildren()
    choices.clear()
  }
  return { resetRules, clearWatch, changeBatch }
}
