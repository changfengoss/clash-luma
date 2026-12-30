'use strict'

function createOrganizer() {
  const tr = (zh, en) => (language === 'en' ? en : zh)
  const cards = {
    dashboard: $('dashboard'),
    access: $('access'),
    charts: $('home').querySelector('.row'),
    current: $('home').querySelector('.current'),
    assets: $('openAssets'),
  }
  const titles = {
    dashboard: '概览仪表盘',
    access: '系统代理与 TUN',
    charts: '流量和代理模式',
    current: '当前配置',
    assets: '地区库管理',
  }
  const tones = {
    violet: ['紫罗兰', '#6052d6'],
    blue: ['海蓝', '#2265c9'],
    jade: ['青绿', '#087966'],
    rose: ['玫红', '#b23c6c'],
    amber: ['琥珀', '#a25b12'],
  }
  let layoutKey = '',
    chosen,
    order,
    hidden
  function editCards() {
    $('homeCards').replaceChildren(
      ...order
        .filter((k) => !state.vpn || k !== 'access')
        .map((k, i, visible) => {
          const row = elem('div', 'cardChoice'),
            label = elem('label', 'tick'),
            box = elem('input')
          box.type = 'checkbox'
          box.checked = !hidden.has(k)
          box.onchange = () => (box.checked ? hidden.delete(k) : hidden.add(k))
          label.append(box, elem('span', '', t(titles[k])))
          row.append(label)
          for (const dir of [-1, 1]) {
            const btn = profileAction('icon', dir === -1 ? '上移' : '下移', '', () => {
              const from = order.indexOf(k),
                to = order.indexOf(visible[i + dir])
              order.splice(to, 0, ...order.splice(from, 1))
              editCards()
            })
            btn.textContent = dir === -1 ? '↑' : '↓'
            btn.disabled = !visible[i + dir]
            row.append(btn)
          }
          return row
        }),
    )
  }
  function editLayout(l, theme) {
    $('layoutTheme').value = theme || 'system'
    $('pinModesRow').hidden = !mobileApp
    $('pinModes').checked = !!l.pinModes
    $('compactMode').checked = !!l.compact
    chosen = l.accent || 'violet'
    order = l.order?.length ? [...l.order] : Object.keys(cards)
    hidden = new Set(l.hidden)
    $('swatches').replaceChildren(
      ...Object.entries(tones).map(([k, [name, color]]) => {
        const b = profileAction('', name, '', () => {
          chosen = k
          for (const item of $('swatches').children) item.setAttribute('aria-pressed', item === b)
        })
        b.style.setProperty('--tone', color)
        b.setAttribute('aria-pressed', k === chosen)
        return b
      }),
    )
    editCards()
  }
  $('customize').onclick = () => {
    editLayout(state.layout || {}, state.theme)
    $('quickUsage').disabled = $('quickBackup').disabled = !state.current
    $('layoutDialog').showModal()
  }
  $('resetLayout').onclick = () => editLayout({}, 'system')
  $('saveLayout').onclick = async () => {
    const layout = {
      ...state.layout,
      accent: chosen,
      compact: $('compactMode').checked,
      pinModes: $('pinModes').checked,
      order,
      hidden: [...hidden],
    }
    if (await perform('layout', { layout, value: $('layoutTheme').value })) {
      $('layoutDialog').close()
      chart()
    }
  }
  $('quickBackup').onclick = () => {
    $('layoutDialog').close()
    $('backupTools').click()
  }
  $('quickUsage').onclick = () => {
    $('layoutDialog').close()
    openHistory(state.current)
  }
  $('budgetAlert').onclick = $('dashUsage').onclick = () => openHistory(state.current)
  function update(s) {
    const l = s.layout || {},
      key = JSON.stringify(l)
    $('customize').disabled = false
    $('dashUsage').disabled = !s.current
    if (layoutKey !== key) {
      layoutKey = key
      document.documentElement.dataset.accent = l.accent || 'violet'
      document.body.classList.toggle('dense', !!l.compact)
      $('nodeSort').value = l.sort || 'default'
      $('pinStars').checked = !!l.pin
      for (const k of l.order?.length ? l.order : Object.keys(cards)) {
        cards[k].classList.toggle('homeOmitted', !!l.hidden?.includes(k))
        $('home').append(cards[k])
      }
    }
    if (!s.running || scoreProfile !== s.current) {
      scoreProfile = s.current
      metricKey = ''
      scores = {}
    }
    checkLimit(s)
  }

  // Count calendar dates in UTC to avoid DST artefacts. The keys already
  // represent local days, including the profile's current partial day.
  function span(rows, key, day = 1) {
    if (!rows.length) return 1
    const [y, m, d] = rows[rows.length - 1].date.split('-').map(Number)
    const now = Date.UTC(y, m - 1, d)
    if (key === 'today') return 1
    if (key === 'month') return d
    if (key === 'week') return ((new Date(now).getUTCDay() + 6) % 7) + 1
    const end = (month) => new Date(Date.UTC(y, month, 0)).getUTCDate()
    const month = d >= Math.min(day, end(m)) ? m : m - 1
    return 1 + Math.round((now - Date.UTC(y, month - 1, Math.min(day, end(month)))) / 86400000)
  }
  const cycle = (rows, b) =>
    rows.slice(-span(rows, 'cycle', b.day || 1)).reduce((v, r) => v + r.up + r.down, 0)
  const ratio = (n, b) => (100 * n) / (b.limit * 1048576)
  let limitKey = ''
  function checkLimit(s) {
    const b = s.profiles?.find((p) => p.id === s.current)?.budget
    const k = b?.limit ? JSON.stringify([s.current, b, Math.floor(Date.now() / 60000)]) : ''
    if (k === limitKey) return
    limitKey = k
    $('budgetAlert').hidden = true
    if (!k) return
    call('usageReport', { id: s.current })
      .then(({ days }) => {
        if (k !== limitKey) return
        const value = ratio(cycle(days, b), b)
        if (value < 80) return
        $('budgetAlert').textContent =
          tr('本周期已用 ', 'Cycle usage ') +
          Math.floor(value) +
          '% · ' +
          tr('查看本机流量', 'View usage')
        $('budgetAlert').hidden = false
      })
      .catch(() => {})
  }
  let range = '',
    budget = {}
  function selectRange(key, n) {
    range = key
    period = key ? span(days, key, budget.day || 1) : n
    drawHistory()
    for (const b of $('calRanges').children) b.setAttribute('aria-pressed', range === b.dataset.range)
    for (const b of [$('week'), $('month')]) if (range) b.setAttribute('aria-pressed', false)
    $('csvResult').hidden = true
  }
  for (const b of $('calRanges').children) b.onclick = () => selectRange(b.dataset.range)
  $('saveBudget').onclick = async () => {
    const id = $('historyProfile').value
    for (const f of [$('resetDay'), $('budgetMiB')])
      if (!f.value || !f.checkValidity()) {
        f.focus()
        f.reportValidity()
        return
      }
    if (
      await perform(
        'budget',
        { id, day: +$('resetDay').value, limit: +$('budgetMiB').value },
        '已保存',
      )
    )
      readHistory()
  }
  $('appMeter').onclick = async () => {
    if (await perform('appMeter', { enabled: !state.appMeter })) readHistory()
  }
  $('saveCSV').onclick = async () => {
    $('saveCSV').disabled = true
    try {
      const r = await call('exportUsage', {
        id: $('historyProfile').value,
        day: Math.min(period, days.length),
      })
      if (!r.cancelled) sheetMessage('csvResult', r.path || tr('统计已导出', 'Report saved'))
    } catch (e) {
      sheetMessage('csvResult', e.message)
    } finally {
      $('saveCSV').disabled = false
    }
  }
  function report(data) {
    budget = data.budget || {}
    selectRange(range, period)
    $('budgetMiB').value = budget.limit || 0
    $('resetDay').value = budget.day || 1
    $('budgetInfo').hidden = !budget.limit
    if (budget.limit) {
      const amount = cycle(days, budget),
        pct = ratio(amount, budget)
      $('budgetUsed').textContent =
        tr('本周期 ', 'This cycle ') +
        bytes(amount) +
        ' / ' +
        bytes(budget.limit * 1048576) +
        ' · ' +
        Math.floor(pct) +
        '%'
      $('budgetBar').value = Math.min(pct, 100)
      $('budgetInfo').classList.toggle('over', pct >= 80)
    }
    $('saveCSV').disabled = $('saveBudget').disabled = false
    const list = $('sessionRanks')
    list.replaceChildren()
    for (const [title, rows] of [
      [tr('本次连接 · 节点', 'Session · Nodes'), data.nodes],
      [tr('本次连接 · 应用', 'Session · Apps'), data.apps],
    ]) {
      if (!rows?.length) continue
      list.append(elem('h3', '', title))
      const max = rows[0].up + rows[0].down || 1
      for (const r of rows) {
        const line = elem('div', 'rankLine'),
          total = r.up + r.down
        line.append(
          elem('span', '', r.name || tr('未识别', 'Unknown')),
          elem('strong', '', bytes(total)),
        )
        line.style.setProperty('--usage', (100 * total) / max + '%')
        list.append(line)
      }
    }
    if (list.childElementCount)
      list.append(
        elem(
          'small',
          '',
          tr(
            '各列出用量最高的 12 项，仅保存在本次连接的内存中。',
            'Top 12 in each category, held in memory for this session.',
          ),
        ),
      )
    list.hidden = !list.childElementCount
    $('appMeter').hidden = !state.canMeter
    $('appMeter').disabled = !!state.running
    $('appMeter').textContent =
      tr(
        state.appMeter ? '关闭应用统计' : '开启应用统计',
        state.appMeter ? 'Disable app totals' : 'Enable app totals',
      ) + (state.running ? tr(' · 请先断开 VPN', ' · Disconnect first') : '')
  }

  let scoreProfile,
    metricKey = '',
    scores = {}
  function prepareNodes(s) {
    if (!s.current) return
    const key = JSON.stringify([s.current, s.measureSerial, s.groups.map((g) => g.nodes.length)])
    if (key === metricKey) return
    metricKey = key
    call('nodeSummary', { id: s.current })
      .then((result) => {
        if (key !== metricKey || !state.running || s.current !== state.current) return
        scores = result || {}
        groupKey = ''
        if (page === 'nodes') renderGroups()
      })
      .catch(() => {})
  }
  const mark = (name) => (Object.prototype.hasOwnProperty.call(scores, name) ? scores[name] : {})
  const label = (name) =>
    state.labels && Object.prototype.hasOwnProperty.call(state.labels, name) ? state.labels[name] : {}
  function matches(node) {
    const f = $('nodeFilter').value,
      m = mark(node.name)
    return !f || (f === 'similar' ? m.similar : m.failures >= 3)
  }
  function sort(rows, codes, stars) {
    const { pin, sort } = state.layout || {}
    if (!pin && (!sort || sort === 'default')) return
    const value = (n) => {
      const m = mark(n.name)
      switch (sort) {
        case 'region':
          return codes.get(n.name)
        case 'name':
          return label(n.name).alias || n.name
        case 'kind':
          return n.kind
        case 'delay':
          return m.delay > 0 ? m.delay : Infinity
        case 'speed':
          return -(m.rate || 0)
        case 'failures':
          return -(m.failures || 0)
        default:
          return 0
      }
    }
    rows.sort((a, b) => {
      if (pin && stars.has(b.name) !== stars.has(a.name)) return stars.has(a.name) ? -1 : 1
      const x = value(a),
        y = value(b)
      return typeof x === 'string' ? x.localeCompare(y) : x - y
    })
  }
  $('nodeFilter').onchange = () => renderGroups()
  $('nodeSort').onchange = $('pinStars').onchange = async () => {
    const layout = { ...state.layout, pin: $('pinStars').checked, sort: $('nodeSort').value }
    if (!(await perform('layout', { layout }))) {
      $('nodeSort').value = state.layout?.sort || 'default'
      $('pinStars').checked = !!state.layout?.pin
    }
  }
  function annotate(pick, node) {
    const l = label(node.name),
      m = mark(node.name),
      details = []
    if (l.alias) details.push(node.name)
    if (l.note) details.push(l.note)
    if (m.rate) details.push(bytes(m.rate) + '/s')
    if (m.similar) details.push(t('疑似重复'))
    if (m.failures >= 3) details.push(tr('连续失败 ', 'Consecutive failures ') + m.failures)
    if (details.length) pick.append(elem('small', 'nodeMeta', details.join(' · ')))
  }
  async function edit(group, node) {
    const params = { id: state.current, group: group.name, value: node.name }
    try {
      const { samples, labels, metric } = await call('nodeInfo', params)
      if (state.current !== params.id || !state.running) return
      $('labelName').textContent = node.name
      $('labelMetric').textContent = [
        node.kind,
        group.name,
        metric.rate ? bytes(metric.rate) + '/s' : '',
        mark(node.name).similar ? t('疑似重复') : '',
      ]
        .filter(Boolean)
        .join(' · ')
      $('nodeAlias').value = labels.alias || ''
      $('nodeNote').value = labels.note || ''
      for (const [id, counter] of [['nodeAlias', 'aliasCount'], ['nodeNote', 'noteCount']]) {
        const input = $(id)
        input.oninput = () => { $(counter).textContent = input.value.length + ' / ' + input.maxLength }
        input.oninput()
      }
      const max = Math.max(1, ...samples)
      $('sampleBars').replaceChildren(
        ...samples.map((v) => {
          const b = elem('span', v <= 0 ? 'unavailable' : '')
          b.style.height = Math.max(8, (v * 100) / max) + '%'
          b.title = v > 0 ? v + ' ms' : t('失败')
          return b
        }),
      )
      $('sampleBars').hidden = !samples.length
      $('sampleText').textContent = samples.length
        ? tr('最近延迟 (ms) · ', 'Recent latency (ms) · ') +
          samples.map((v) => (v > 0 ? v : '×')).join(' / ')
        : tr('本次连接暂无延迟样本', 'No latency samples this session')
      $('labelExit').hidden = healthPanel.target(state).value !== node.name
      $('labelExit').onclick = () => {
        if (healthPanel.target(state).value !== node.name) return
        $('labelDialog').close()
        navigate('home')
        $('openPrivacy').click()
      }
      $('saveLabel').onclick = async () => {
        if (
          await perform('nodeLabel', {
            ...params,
            labels: { alias: $('nodeAlias').value, note: $('nodeNote').value },
          })
        )
          $('labelDialog').close()
      }
      $('editNodeParams').onclick = async () => {
        if (ios && state.running) return toast(t('请先断开 VPN 再编辑配置。'))
        if ($('nodeAlias').value !== (labels.alias || '') || $('nodeNote').value !== (labels.note || ''))
          return toast(t('请先保存或取消别名与备注的修改'))
        $('labelDialog').close()
        navigate('config')
        if (page === 'config' && await loadEditor(state.current, false)) workshop.open(node.name)
      }
      $('labelDialog').showModal()
    } catch (e) {
      toast(e.message)
    }
  }
  function bulk(group, rows) {
    const id = state.current,
      selected = new Set()
    const list = $('bulkList')
    function refresh() {
      $('bulkCount').textContent = tr('已选 ', 'Selected ') + selected.size + ' / ' + rows.length
      text('bulkAll', selected.size ? '清空选择' : '全选')
      $('bulkStar').disabled = $('bulkUnstar').disabled = !selected.size
      $('bulkProbe').disabled =
        !selected.size ||
        !!(state.monitor || state.batch?.running || state.batch?.auto || state.linkDown)
      for (const box of list.querySelectorAll('input')) {
        box.checked = selected.has(box.value)
        box.disabled = !box.checked && selected.size >= 256
      }
    }
    list.replaceChildren(
      ...rows.map((n) => {
        const el = elem('label', 'tick'),
          box = elem('input')
        box.type = 'checkbox'
        box.value = n.name
        box.onchange = () => {
          if (box.checked) selected.add(n.name)
          else selected.delete(n.name)
          refresh()
        }
        el.append(box, elem('span', '', label(n.name).alias || n.name), elem('small', '', n.kind))
        return el
      }),
    )
    $('bulkAll').onclick = () => {
      if (selected.size) selected.clear()
      else for (const n of rows.slice(0, 256)) selected.add(n.name)
      refresh()
    }
    async function apply(action, enabled) {
      if (await perform(action, { id, group: group.name, names: [...selected], enabled }))
        $('bulkDialog').close()
    }
    $('bulkStar').onclick = () => apply('bulkFavorite', true)
    $('bulkUnstar').onclick = () => apply('bulkFavorite', false)
    $('bulkProbe').onclick = () => apply('subsetBatch', false)
    refresh()
    $('bulkDialog').showModal()
  }
  return {
    update,
    prepareNodes,
    sort,
    matches,
    label,
    mark,
    annotate,
    edit,
    bulk,
    report,
    selectRange,
  }
}
