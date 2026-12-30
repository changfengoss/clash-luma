'use strict'

function createComposer() {
  const tr = (zh, en) => (language === 'en' ? en : zh)
  const dialog = $('mixDialog'),
    compare = $('compareDialog')
  const make = (tag, cls, value) => {
    const el = elem(tag, cls)
    el.textContent = value
    return el
  }
  const notice = (id, v) => {
    const el = $(id)
    el.hidden = !v
    el.textContent = v
  }
  const error = (v) => notice('mixError', v)
  const tag = (slot) => (slot === 1 ? '' : 'S' + slot + ' · ')
  const input = (title, checked, handler, cls = '') => {
    const row = elem('label', 'mixCheck ' + cls),
      box = elem('input')
    box.type = 'checkbox'
    box.checked = checked
    box.onchange = () => handler(box.checked)
    row.append(box, make('span', '', title))
    return row
  }
  const button = (label, action, cls = 'link') => {
    const b = make('button', cls, label)
    b.type = 'button'
    b.onclick = action
    return b
  }
  function impact(el, d) {
    el.replaceChildren()
    if (!d) return
    const row = (label, value, warn = false) => {
      const line = elem('div', 'impactLine' + (warn ? ' mixWarn' : ''))
      line.append(make('strong', '', label), make('span', '', value))
      el.append(line)
    }
    const list = (delta) =>
      delta.count +
      (delta.names?.length
        ? ' · ' + delta.names.join('、') + (delta.names.length < delta.count ? ' …' : '')
        : '')
    for (const [key, zh, en] of [
      ['added', '新增策略组', 'New groups'],
      ['removed', '移除策略组', 'Removed groups'],
      ['changed', '修改策略组', 'Changed groups'],
    ]) {
      if (d[key]?.count) row(tr(zh, en), list(d[key]), key === 'removed')
    }
    if (!d.added.count && !d.changed.count && !d.removed.count)
      row(tr('策略组', 'Groups'), tr('无变化', 'Unchanged'))
    row(
      tr('生效规则', 'Effective rules'),
      d.before +
        ' → ' +
        d.after +
        '  (+' +
        d.newRules +
        ' / −' +
        d.lostRules +
        ')' +
        (d.order ? tr(' · 顺序变化', ' · reordered') : ''),
    )
    const changed = (b) => (b ? tr('有变化', 'Changed') : tr('无变化', 'Unchanged'))
    row(
      tr('DNS 与 Hosts', 'DNS & hosts'),
      changed(d.dns) + (d.overrides ? tr(' · 存在本地覆写', ' · local override') : ''),
    )
    row(tr('资源提供者', 'Providers'), changed(d.providers))
    if (d.subRules) row(tr('子规则', 'Sub-rules'), changed(true))
    for (const [key, zh, en] of [
      ['stars', '收藏节点缺失', 'Missing favorites'],
      ['choices', '需复查的节点选择', 'Selections to check'],
      ['watches', '需复查的选路组', 'Smart groups to check'],
      ['orphans', '目标失效的本地规则或规则集', 'Local rules or sets missing a target'],
    ]) {
      if (d[key]) row(tr(zh, en), String(d[key]), true)
    }
  }
  function delta(el, d) {
    el.replaceChildren(
      make('strong', '', tr('内置节点 ', 'Inline nodes ') + d.before + ' → ' + d.after),
    )
    for (const [key, zh, en] of [
      ['added', '新增', 'Added'],
      ['removed', '移除', 'Removed'],
      ['changed', '修改', 'Changed'],
    ]) {
      const stat = d[key],
        row = elem('div', 'diffRow ' + key)
      row.append(make('strong', '', tr(zh, en) + ' ' + stat.count))
      if (stat.names?.length)
        row.append(
          make('small', '', stat.names.join(' · ') + (stat.count > stat.names.length ? ' …' : '')),
        )
      el.append(row)
    }
    const part = elem('div')
    impact(part, d.impact)
    el.append(part)
    if (d.blocked)
      el.append(
        make(
          'small',
          'mixWarn',
          tr(
            '本地规则仍指向已移除的目标，请先调整规则或恢复原组名。',
            'Restore the group name or edit local rules before applying.',
          ),
        ),
      )
  }
  let comparison = 0
  async function compareNow() {
    const ticket = ++comparison,
      box = $('compareDelta')
    const id = $('compareA').value,
      value = $('compareB').value
    if (id === value) {
      box.textContent = tr('请选择两份不同的配置', 'Select two different profiles')
      return
    }
    box.textContent = tr('正在对比…', 'Comparing…')
    try {
      const doc = await call('compareProfiles', { id, value })
      if (compare.open && comparison === ticket) delta(box, doc)
    } catch (e) {
      if (comparison === ticket) box.textContent = t(e.message)
    }
  }
  $('compareA').onchange = $('compareB').onchange = compareNow
  compare.onclose = () => {
    comparison++
    $('compareDelta').replaceChildren()
  }
  $('compareProfiles').onclick = () => compareWith(state.current)
  function compareWith(profileID) {
    if (state.profiles.length < 2)
      return toast(tr('请先添加第二份配置', 'Add a second profile first'))
    for (const id of ['compareA', 'compareB'])
      $(id).replaceChildren(...state.profiles.map((p) => new Option(p.name, p.id)))
    $('compareA').value = state.current
    $('compareB').value = profileID === state.current
      ? state.profiles.find((p) => p.id !== state.current).id
      : profileID
    compare.showModal()
    compareNow()
  }
  let id = '',
    plan = null,
    catalog = [],
    current = 0,
    nodePage = 0,
    epoch = 0,
    token = '',
    loading = false,
    cache = new Map()
  const eligible = () => catalog.filter((p) => !p.mixed)
  const srcName = (s) =>
    tag(s.slot) + (catalog.find((p) => p.id === s.id)?.name || tr('来源已删除', 'Source missing'))
  const active = () => plan.groups[current]
  const setLoading = (value) => {
    loading = value
    $('mixForm').inert = value
    $('mixReview').inert = value
  }
  const groupName = (i) => tr('线路组 ', 'Route ') + i
  function updateTabs() {
    $('mixTabs').replaceChildren(
      ...plan.groups.map((g, i) => {
        const b = button(
          g.name || groupName(i + 1),
          () => {
            current = i
            drawGroup()
          },
          'regionChip',
        )
        b.setAttribute('aria-pressed', String(i === current))
        return b
      }),
    )
    $('addMixGroup').disabled = plan.groups.length >= 16
    $('removeMixGroup').disabled = plan.groups.length === 1
    $('mixDefault').replaceChildren(
      new Option(tr('沿用主来源', 'Keep primary rules'), ''),
      ...plan.groups.map((g) => new Option(g.name, g.name)),
    )
    $('mixDefault').value = plan.default || ''
    const name = active().name
    notice(
      'mixReplace',
      cache.get(plan.inputs[0]?.id)?.groups?.includes(name)
        ? tr(
            '同名策略组会在组合内被替换，原订阅不变。',
            'This replaces the group only inside this snapshot.',
          )
        : '',
    )
  }
  function drawMembers() {
    const g = active()
    const entries = [],
      owned = new Set()
    const groupSources = []
    for (const s of plan.inputs) {
      const data = cache.get(s.id)
      if (!data) continue
      const possible = data.nodes.length + data.providers
      const label =
        srcName(s) +
        ' · ' +
        data.nodes.length +
        tr(' 个节点', ' nodes') +
        (data.providers ? ' + ' + data.providers + tr(' 个提供者', ' providers') : '')
      const all = g.sources.includes(s.id)
      const check = input(label, all, (on) => {
        if (on) {
          g.sources.push(s.id)
          const full = new Set(data.nodes.map((n) => tag(s.slot) + n))
          g.members = g.members.filter((n) => !full.has(n))
        } else g.sources = g.sources.filter((key) => key !== s.id)
        nodePage = 0
        drawMembers()
      })
      check.firstChild.disabled = !possible && !all
      groupSources.push(check)
      for (const n of data.nodes) {
        const name = tag(s.slot) + n
        owned.add(name)
        if (!all) entries.push(name)
      }
    }
    $('mixAll').replaceChildren(...groupSources)
    const picks = new Set(g.members)
    const drop = (n) => {
      g.members = g.members.filter((v) => v !== n)
      drawMembers()
    }
    $('mixPicks').replaceChildren(
      ...g.members.map((n) =>
        button(
          (owned.has(n) ? '' : tr('已失效 · ', 'Missing · ')) + n + ' ×',
          () => drop(n),
          'regionChip' + (owned.has(n) ? '' : ' mixWarn'),
        ),
      ),
    )
    $('clearMixPicks').disabled = !g.members.length
    const q = $('mixSearch').value.toLowerCase().trim()
    const rows = entries.filter((n) => n.toLowerCase().includes(q))
    const pages = Math.max(1, Math.ceil(rows.length / 40))
    nodePage = Math.max(0, Math.min(pages - 1, nodePage))
    $('mixPage').textContent =
      tr('手选 ', 'Picked ') + g.members.length + ' · ' + (nodePage + 1) + ' / ' + pages
    $('mixPrev').disabled = !nodePage
    $('mixNext').disabled = nodePage >= pages - 1
    const list = $('mixNodes')
    const top = list.scrollTop
    list.replaceChildren(
      ...rows.slice(nodePage * 40, nodePage * 40 + 40).map((n) =>
        input(n, picks.has(n), (on) => {
          if (on) {
            g.members.push(n)
            drawMembers()
          } else drop(n)
        }),
      ),
    )
    if (!rows.length)
      list.append(
        make(
          'small',
          '',
          entries.length
            ? tr('没有匹配的节点', 'No matching nodes')
            : tr(
                '取消上方的全选后，可单独选择内置节点。',
                'Uncheck a source above to pick individual inline nodes.',
              ),
        ),
      )
    list.scrollTop = top
  }
  function kindHint() {
    notice(
      'mixKindNote',
      active().kind === 'select'
        ? tr(
            '手动组可在启动后单独配置智能选路。',
            'Configure smart routing for this group after connecting.',
          )
        : tr(
            '由内核按需每 5 分钟检测 www.gstatic.com，可能消耗流量。',
            'The core checks www.gstatic.com on demand every 5 minutes. This uses data.',
          ),
    )
  }
  function drawGroup() {
    const g = active()
    $('mixGroupName').value = g.name
    $('mixKind').value = g.kind
    $('mixSearch').value = ''
    nodePage = 0
    updateTabs()
    kindHint()
    drawMembers()
  }
  $('mixPrev').onclick = () => {
    nodePage--
    drawMembers()
    $('mixNodes').scrollTop = 0
  }
  $('mixNext').onclick = () => {
    nodePage++
    drawMembers()
    $('mixNodes').scrollTop = 0
  }
  $('mixSearch').oninput = () => {
    nodePage = 0
    drawMembers()
  }
  $('clearMixPicks').onclick = () => {
    active().members = []
    drawMembers()
  }
  $('mixGroupName').oninput = () => {
    const g = active(),
      v = $('mixGroupName').value.trim()
    if (g.name && plan.default === g.name) plan.default = v
    g.name = v
    updateTabs()
  }
  $('mixKind').onchange = () => {
    active().kind = $('mixKind').value
    kindHint()
  }
  $('mixDefault').onchange = () => (plan.default = $('mixDefault').value)
  $('addMixGroup').onclick = () => {
    let i = 1
    while (plan.groups.some((g) => g.name === groupName(i))) i++
    current = plan.groups.length
    plan.groups.push({ name: groupName(i), kind: 'select', members: [], sources: [] })
    drawGroup()
    $('mixGroupName').focus()
    $('mixGroupName').select()
  }
  $('removeMixGroup').onclick = () => {
    if (plan.groups.length <= 1) return
    if (plan.default === active().name) plan.default = ''
    plan.groups.splice(current, 1)
    current = Math.max(0, current - 1)
    drawGroup()
  }

  function drawSources() {
    const main = plan.inputs[0],
      options = eligible()
    $('mixPrimary').replaceChildren(...options.map((p) => new Option(p.name, p.id)))
    if (!cache.has(main.id))
      $('mixPrimary').add(new Option(tr('请更换主来源', 'Replace missing primary'), main.id))
    $('mixPrimary').value = main.id
    $('mixCount').textContent = plan.inputs.length + ' / 8'
    const rest = options.filter((p) => p.id !== main.id)
    for (const s of plan.inputs.slice(1))
      if (!rest.some((p) => p.id === s.id))
        rest.push({
          id: s.id,
          name: tr('来源已删除，请取消勾选', 'Missing source. Uncheck to remove.'),
        })
    $('mixSources').replaceChildren(
      ...rest.map((p) => {
        const selected = plan.inputs.find((s) => s.id === p.id)
        const row = input(
          selected ? srcName(selected) : p.name,
          !!selected,
          (on) => changeSource(p.id, on),
          selected && !cache.has(p.id) ? 'mixWarn' : '',
        )
        row.firstChild.disabled = !selected && plan.inputs.length >= 8
        return row
      }),
    )
    if (!rest.length)
      $('mixSources').append(
        make(
          'small',
          '',
          tr('可用一份配置创建自定义策略组。', 'One source is enough to create custom groups.'),
        ),
      )
  }
  function removeSource(key) {
    const s = plan.inputs.find((v) => v.id === key)
    if (!s) return
    plan.inputs = plan.inputs.filter((v) => v.id !== key)
    for (const g of plan.groups) {
      g.sources = g.sources.filter((k) => k !== key)
      g.members = g.members.filter((n) =>
        s.slot === 1
          ? plan.inputs.some((i) => i.slot !== 1 && n.startsWith(tag(i.slot)))
          : !n.startsWith(tag(s.slot)),
      )
    }
  }
  async function changeSource(key, on, primary = false) {
    if (loading) return
    const ticket = epoch
    setLoading(true)
    error('')
    try {
      const data = on ? await call('mixMembers', { id: key }) : null
      if (ticket !== epoch) return
      if (!on) removeSource(key)
      else {
        cache.set(key, data)
        const allBefore = plan.inputs.every((s) => active().sources.includes(s.id))
        if (primary) {
          const old = plan.inputs[0].id
          const keep = plan.groups.map((g) => g.sources.includes(old) || g.sources.includes(key))
          removeSource(key)
          removeSource(old)
          plan.inputs.unshift({ id: key, slot: 1, revision: data.revision })
          plan.groups.forEach((g, i) => {
            if (keep[i]) g.sources.unshift(key)
          })
        } else {
          let slot = 2
          while (plan.inputs.some((s) => s.slot === slot)) slot++
          plan.inputs.push({ id: key, slot, revision: data.revision })
          if (allBefore || (!active().members.length && !active().sources.length))
            active().sources.push(key)
        }
      }
    } catch (e) {
      if (ticket === epoch) error(t(e.message))
    } finally {
      if (ticket === epoch) {
        setLoading(false)
        drawSources()
        drawGroup()
      }
    }
  }
  $('mixPrimary').onchange = () => changeSource($('mixPrimary').value, true, true)
  let folderID = ''
  async function open(profile, folder = '') {
    if (ios && state.running) return toast('请先断开 VPN')
    folderID = folder
    catalog = state.profiles.filter(p => !folder || (p.folder === folder && !p.sample))
    if (!eligible().length) return toast(tr('请先添加一份普通配置', 'Add a regular profile first'))
    const ticket = ++epoch
    id = profile?.id || ''
    current = 0
    cache = new Map()
    token = ''
    $('mixTitle').textContent = id
      ? tr('编辑组合', 'Edit composition')
      : tr('组合配置', 'Compose profile')
    $('mixReview').hidden = $('mixForm').hidden = true
    dialog.showModal()
    setLoading(true)
    error(tr('正在读取本地配置…', 'Reading local profiles…'))
    try {
      const base = eligible().find((p) => p.id === state.current) || eligible()[0]
      const sources = [base,...eligible().filter(p => p.id !== base.id)]
      const value = id
        ? await call('mixPlan', { id })
        : {
            name: folder ? folderTools.name(folder) + tr('组合',' mix') : tr('我的组合', 'My composition'),
            dedup: !!folder,
            inputs: sources.slice(0,folder ? 8 : 1).map((p,i) => ({id:p.id,slot:i+1})),
            groups: [{ name: groupName(1), kind: 'select', sources: [], members: [] }],
            default: groupName(1),
          }
      if (ticket !== epoch) return
      plan = value
      for (const g of plan.groups) {
        g.sources ??= []
        g.members ??= []
      }
      for (const s of plan.inputs) {
        if (!eligible().some((p) => p.id === s.id)) continue
        const data = await call('mixMembers', { id: s.id })
        if (ticket !== epoch) return
        cache.set(s.id, data)
        s.revision = data.revision
        if (!id && (data.nodes.length || data.providers)) active().sources.push(s.id)
      }
      $('mixName').value = plan.name
      drawSources()
      drawGroup()
      error(folder && sources.length > 8 ? tr('最多选择 8 份来源，已预选前 8 份。','Up to 8 sources. The first 8 are selected.') : '')
      $('mixForm').hidden = false
      dialog.scrollTop = 0
    } catch (e) {
      if (ticket === epoch) error(t(e.message))
    } finally {
      if (ticket === epoch) setLoading(false)
    }
  }
  $('newMix').onclick = () => open(null)
  $('reviewMix').onclick = async () => {
    const ticket = epoch
    plan.name = $('mixName').value.trim()
    if (plan.inputs.some((s) => !cache.has(s.id)))
      return error(tr('请先更换或删除失效来源', 'Replace or remove missing sources first'))
    if (
      !plan.name ||
      plan.groups.some((g) => !g.name || (!g.members.length && !g.sources.length)) ||
      new Set(plan.groups.map((g) => g.name)).size !== plan.groups.length
    )
      return error(
        tr(
          '请填写组合名称，各组名称不能重复且至少需要一个成员。',
          'Enter a name, unique group names and members for every group.',
        ),
      )
    setLoading(true)
    error('')
    try {
      const d = await call('previewMix', { id, mix: plan })
      if (ticket !== epoch) return
      token = d.token
      $('mixHeading').textContent =
        (id ? catalog.find((p) => p.id === id)?.name : srcName(plan.inputs[0])) + ' → ' + plan.name
      $('mixContext').textContent =
        tr('预览 5 分钟内有效。', 'Preview valid for 5 minutes. ') +
        (id && state.current === id && state.running
          ? tr(
              '应用会重载当前配置并断开连接。',
              'Applying reloads the active profile and closes connections.',
            )
          : tr('保存不会自动切换配置。', 'Saving will not switch profiles.'))
      delta($('mixDelta'), d)
      $('mixForm').hidden = true
      $('mixReview').hidden = false
      $('applyMix').disabled = !token || d.blocked
      $('applyMix').textContent = id
        ? tr('应用变更', 'Apply changes')
        : tr('保存组合', 'Save profile')
      dialog.scrollTop = 0
    } catch (e) {
      if (ticket === epoch) error(t(e.message))
    } finally {
      if (ticket === epoch) setLoading(false)
    }
  }
  $('mixBack').onclick = () => {
    token = ''
    error('')
    $('mixReview').hidden = true
    $('mixForm').hidden = false
  }
  $('applyMix').onclick = async () => {
    if (!token || loading) return
    const ticket = epoch
    setLoading(true)
    error('')
    try {
      const s = await call('applyMix', { token, id, enabled: true, folder:folderID || undefined })
      if (ticket !== epoch) return
      resetProfiles()
      show(s)
      dialog.close()
      toast(tr('组合配置已保存', 'Composition saved'))
    } catch (e) {
      if (ticket === epoch) error(t(e.message))
    } finally {
      if (ticket === epoch) setLoading(false)
    }
  }
  dialog.onclose = () => {
    epoch++
    plan = null
    cache.clear()
    catalog = []
    token = ''
    for (const field of [
      'mixSources',
      'mixNodes',
      'mixPicks',
      'mixAll',
      'mixTabs',
      'mixDelta',
      'mixPrimary',
      'mixDefault',
    ])
      $(field).replaceChildren()
  }
  return { open, impact, compareWith }
}

function drawWatchList(watches) {
  const tr = (zh, en) => (language === 'en' ? en : zh)
  const list = $('watchList')
  list.hidden = watches.length < 2
  $('stopMonitor').textContent =
    watches.length > 1 ? tr('全部关闭', 'Stop all') : tr('关闭', 'Stop')
  list.replaceChildren()
  if (watches.length < 2) return
  $('monitorGroup').textContent = tr('智能选路 · ', 'Smart routing · ') + watches.length + ' / 6'
  $('monitorStatus').textContent = tr(
    '各组依次检测，手动切换只影响本组。',
    'Checks run in turn. Manual selection affects one group.',
  )
  for (const w of watches) {
    const row = elem('div', 'watchLine'),
      info = elem('div')
    const mode =
      { quality: '综合评分', fastest: '最低延迟', stable: '稳定优先' }[w.strategy] || '故障切换'
    const status = state.linkDown
      ? t('等待网络恢复')
      : w.queued
        ? tr('排队中', 'Queued')
        : w.running
          ? t('正在检测')
          : w.recheck
            ? w.recheck + tr(' 秒后复测', 's to retry')
            : t(w.message || '等待复测')
    const meta = [
      t(mode),
      w.minutes + tr(' 分钟', ' min'),
      w.region &&
        [w.region, ...(w.extraRegions || [])].map((c) => LumaRegions.label(c)).join(' / '),
      tr('上限 ', 'Limit ') + (w.probeLimit || 24),
    ]
    info.append(
      elem('strong', '', w.group),
      elem('small', '', meta.filter(Boolean).join(' · ')),
      elem('small', '', status),
    )
    row.append(
      info,
      profileAction('link stopWatch', '关闭', '', () =>
        perform('monitor', { id: state.current, group: w.group, enabled: false }, '已关闭智能选路'),
      ),
    )
    list.append(row)
  }
}
