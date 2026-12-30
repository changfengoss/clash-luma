'use strict'

// Connection data stays in the current view until a user explicitly saves a rule.
function createWorkbench() {
  const tr = (zh, en) => (language === 'en' ? en : zh)
  const flow = $('flowDialog'),
    resources = $('resourceDialog'),
    incoming = $('incomingDialog'),
    vault = $('vaultDialog')
  let selected = null,
    source = null,
    editingFlow = null
  const hint = (id, message) => {
    $(id).textContent = message
    $(id).hidden = !message
  }
  function inspect(id) {
    const c = streams.find((item) => item.id === id)
    if (!c) return
    const chain = c.chain?.length ? c.chain : [c.route || '—']
    const data = [
      [tr('目标', 'Destination'), c.target],
      [
        tr('协议与来源', 'Protocol and inbound'),
        [c.network, c.inbound, c.owner].filter(Boolean).join(' · '),
      ],
      [
        tr('命中条件', 'Matched condition'),
        [c.rule || '—', c.condition].filter(Boolean).join(' · '),
      ],
      [tr('策略路径', 'Route'), chain.join('  →  ')],
      [tr('实际出口', 'Exit'), chain.at(-1)],
      [
        tr('传输与时长', 'Transfer and time'),
        '↑ ' +
          size(c.up).join(' ') +
          '   ↓ ' +
          size(c.down).join(' ') +
          '   ·   ' +
          duration(Math.max(0, Math.floor((Date.now() - c.started) / 1000))),
      ],
    ]
    $('flowInfo').replaceChildren(
      ...data.map(([key, value]) => {
        const box = elem('div', 'routeBox')
        box.append(elem('small', '', key), elem('strong', '', value))
        return box
      }),
    )
    const opts = []
    if (c.host && !/[\s,/:?#@\\]/.test(c.host)) {
      opts.push(['DOMAIN', c.host, tr('仅此域名', 'Exact domain')])
      opts.push(['DOMAIN-SUFFIX', c.host, tr('域名及其子域名', 'Include subdomains')])
    }
    if (c.ip)
      opts.push([
        'IP-CIDR',
        c.ip + (c.ip.includes(':') ? '/128' : '/32'),
        tr('仅此 IP', 'Exact IP'),
      ])
    if (c.port)
      opts.push([
        'DST-PORT',
        String(c.port),
        tr('所有使用此端口的目标', 'All destinations on this port'),
      ])
    selected = { ...c, current: state.current, opts }
    $('flowKind').replaceChildren(
      ...opts.map(([kind, v, label], i) => new Option(label + ' · ' + v, String(i))),
    )
    $('flowRule').disabled = !opts.length
    $('flowRule').textContent =
      ios && state.running
        ? tr('断开 VPN 并创建规则', 'Disconnect VPN and create rule')
        : t('创建分流规则')
    hint(
      'flowHint',
      opts.length
        ? tr(
            '仅创建本机草稿。应用规则可能断开现有连接。',
            'Creates a draft only. Applying rules may interrupt connections.',
          )
        : tr('没有可靠的匹配信息', 'No reliable match available'),
    )
    flow.showModal()
  }
  flow.onclose = () => {
    selected = null
    $('flowInfo').replaceChildren()
    $('flowKind').replaceChildren()
  }
  $('flowRule').onclick = async () => {
    const item = selected
    if (!item || item.current !== state.current) return flow.close()
    const [kind, value] = item.opts[+$('flowKind').value]
    flow.close()
    if (ios && state.running && !(await perform('stop'))) return
    if (item.current !== state.current || page !== 'streams') return
    source = { ...item, kind, value }
    navigate('policy')
  }
  function resetFlow() {
    source = editingFlow = null
    hint('ruleFromFlow', '')
  }
  function policyReady() {
    if (!source || source.current !== draft.id) return resetFlow()
    const item = source
    policyTab('extraRules')
    editRule(-1)
    editingFlow = item
    $('ruleKind').value = item.kind
    $('ruleMatch').value = item.value
    const existing = draft.policy.extra.find((r) =>
      r.text.startsWith(item.kind + ',' + item.value + ','),
    )
    const target =
      existing?.text.split(',')[2] || item.chain?.find((name) => draft.targets.includes(name))
    if (target && draft.targets.includes(target)) $('ruleTarget').value = target
    hint(
      'ruleFromFlow',
      existing
        ? tr(
            '已存在同条件规则。确认后将替换首条并置顶。',
            'The first matching rule will be replaced and moved to the top.',
          )
        : tr(
            '确认后放在草稿首位，自动打开离线检查。',
            'This rule goes first in the draft. Review it offline next.',
          ),
    )
    previewRule()
  }
  function stageRule(line) {
    if (!editingFlow) return false
    const item = editingFlow
    const next = draft.policy.extra.slice()
    const prefix = $('ruleKind').value + ',' + $('ruleMatch').value.trim() + ','
    const same = next.findIndex((r) => r.text.startsWith(prefix))
    if (same >= 0) {
      if (prefix !== item.kind + ',' + item.value + ',') {
        text(
          'ruleExample',
          tr(
            '该条件已存在，请在列表中编辑原规则',
            'This condition exists. Edit the existing rule.',
          ),
        )
        return true
      }
      next.splice(same, 1)
    }
    if (next.length >= 500) {
      text('ruleExample', tr('本地规则已达 500 条', 'Limit of 500 rules reached'))
      return true
    }
    syncTools.changeBatch([{ text: line }, ...next])
    $('ruleEditor').close()
    resetFlow()
    $('inspectRules').click()
    $('traceHost').value = (item.kind === 'IP-CIDR' ? item.ip : item.host || item.ip) || ''
    $('tracePort').value = String(item.port || 443)
    $('traceNetwork').value = item.network === 'UDP' ? 'udp' : 'tcp'
    return true
  }

  let link = '',
    reviewed = null,
    reading = false,
    requestID = 0,
    checking = false
  let checkTimer
  function result(phase,title,message) {
    $('importResult').dataset.phase = phase
    icon($('importSymbol'), phase === 'error' ? 'alert' : phase === 'ready' ? 'check' : 'shield')
    $('incomingHost').textContent = title
    $('incomingHint').textContent = message
  }
  const target = $('importTarget')
  let addition = null, importFolder = ''
  function destination(folder) {
    importFolder = folder
    $('importFolder').hidden = !folder
    $('importFolder').textContent = folder ? t('添加到') + ' · ' + folderTools.name(folder) : ''
  }
  const countLabel = count => tr(count + ' 个节点',count + (count === 1 ? ' node' : ' nodes'))
  const skipped = n => n ? tr('已跳过 ' + n + ' 个重复节点。', 'Skipped ' + n + ' duplicate' + (n === 1 ? '. ' : 's. ')) : ''

  // All four entry points use the same target picker. A scan or file inside
  // the editor can only change the current draft, never the saved profile.
  function offerNodes(doc, pasted = false, folder = '') {
    if (!doc.nodesOnly || !doc.yaml || !state.current || (ios && state.running)) return false
    const draft = editing && !!$('yaml').value.trim()
    if (editing && (!draft || (state.profiles.some(p=>p.id===editID && p.sample) && !profileChanged()))) return false
    const choices = state.profiles.filter(p => !p.sample && !p.mixed && (!folder || p.folder === folder))
    if (!draft && !folder && !choices.length) return false
    destination(folder)
    if (!pasted) {
      resetLink()
      $('manualLink').value = ''
      $('manualSource').hidden = $('importAlternatives').hidden = true
    }
    target.replaceChildren()
    if (draft) {
      target.add(new Option(tr('当前草稿', 'Current draft'), 'draft'))
    } else {
      const inbox = choices.find(p => p.inbox)
      if (folder && !inbox) target.add(new Option(tr('本地节点（自动归集）','Local nodes (auto-collect)'), 'inbox'))
      for (const p of choices) {
        const prefix = !folder && p.folder ? folderTools.name(p.folder) + ' / ' : ''
        const label = prefix + p.name + (p.id === state.current ? tr('（当前）',' (current)') : '')
        const updated = p.updated ? new Date(p.updated * 1000).toLocaleString(language === 'en' ? 'en' : 'zh-CN',
          { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false }) : ''
        target.add(new Option(updated ? label + ' · ' + updated : label, p.id))
      }
      target.add(new Option(tr('单独新建配置','Create a new profile'), ''))
      target.value = folder ? (inbox?.id || 'inbox') :
        choices.some(p => p.id === state.current) ? state.current : choices.length === 1 ? choices[0].id : ''
    }
    target.disabled = draft
    $('nodeDestination').hidden = false
    reviewed = doc
    if (!incoming.open) incoming.showModal()
    checkDestination()
    return true
  }

  async function checkDestination() {
    const doc = reviewed
    if (!doc?.nodesOnly || !incoming.open) return
    const ticket = ++requestID
    const id = target.value
    const current = () => ticket === requestID && incoming.open && target.value === id
    const title = n => t(doc.format) + ' · ' + countLabel(n)
    addition = null
    $('confirmLink').disabled = true
    text('confirmLink','预览配置')
    result('checking',tr('正在检查重复节点…','Checking for duplicates…'),'')
    try {
      if (id === 'inbox') {
        const checked = await call('previewImport', {value:doc.yaml})
        if (!current()) return
        addition = {id, plan:{added:checked.count}}
        result('ready',title(checked.count),certificateNotice(checked.unverified) + skipped(doc.duplicates) +
          tr('首次添加会在此分组创建「本地节点」。以后导入时自动去重。','Creates Local nodes in this folder. Future imports skip duplicates.'))
        text('confirmLink',tr('添加 ' + countLabel(checked.count),'Add ' + countLabel(checked.count)))
      } else if (!id) {
        const checked = await call('previewImport', {value:doc.yaml})
        if (!current()) return
        result('ready',title(checked.count), certificateNotice(checked.unverified) + skipped(doc.duplicates) + (nodeImportNotice(doc.format) ||
          tr('预览后可保存为独立配置。','Review and save as a separate profile.')))
      } else {
        const draft = id === 'draft'
        const version = profileEditor.version()
        const plan = draft
          ? await call('mergeDraft',{value:doc.yaml,profile:{
              yaml:$('yaml').value, port:Number($('port').value), url:doc.fromAddress ? loadedURL : $('url').value.trim(), localNodes,
            }})
          : await call('previewAppend',{id,value:doc.yaml,folder:importFolder || undefined})
        if (!current()) return
        if (!Number.isInteger(plan.added) || !Number.isInteger(plan.revision)) throw Error('无法读取配置')
        addition = {id,plan,version,draft}
        const duplicates = (doc.duplicates || 0) + plan.duplicates
        if (!plan.added) {
          result('ready',tr('节点已存在','Already added'),tr('已自动跳过重复节点，原配置保持不变。','Duplicates skipped. No changes made.'))
          text('confirmLink',tr('完成','Done'))
        } else {
          const profile = state.profiles.find(p=>p.id===id)
          let note = certificateNotice(plan.unverified) + skipped(duplicates)
          if (nodeImportNotice(doc.format)) note += tr('仅提取代理节点。','Only proxy nodes are imported. ')
          if (plan.renamed) note += tr('同名节点已自动编号。','Name conflicts have been numbered. ')
          if (draft) note += tr('加入草稿后，保存配置才会生效。','Save the draft to apply changes.')
          else if (profile?.remote) note += tr('新节点会保留在本机，更新订阅时仍可使用。','Added nodes stay local across subscription updates.')
          else note += tr('保留原有节点和规则。','Existing nodes and rules will be kept.')
          if (!draft && state.running && id===state.current) note+=tr('添加后将重载当前配置。',' The active profile will reload.')
          result('ready',title(plan.added),note)
          text('confirmLink',draft ? tr('加入草稿','Add to draft') :
            tr('添加 ' + countLabel(plan.added), 'Add ' + countLabel(plan.added)))
        }
      }
      $('confirmLink').disabled = false
    } catch (e) {
      if (!current()) return
      const {title,hint} = profileEditor.describe(e)
      result('error',title,hint || (id==='draft' ? tr('请检查原草稿。','Check your draft.') :
        tr('可选择其他配置或单独新建。','Choose another profile or create a new one.')))
    }
  }
  target.onchange = checkDestination
  async function addReviewed(doc) {
    const {id,plan,version,draft} = addition
    if (!plan.added) {
      if (draft && doc.fromAddress && version===profileEditor.version()) {
        $('url').value = loadedURL
        updateSchedule()
      }
      return incoming.close()
    }
    if (draft) {
      if (!editing || version !== profileEditor.version()) return checkDestination()
      if (doc.fromAddress) {
        $('url').value = loadedURL
        updateSchedule()
      }
      $('yaml').value = plan.yaml
      localNodes = plan.localNodes || []
      profileEditor.reset()
      incoming.close()
      return toast(tr('已加入草稿，保存后生效','Added to draft. Save to apply.'))
    }
    if (editing || dirty) return hint('incomingHint',tr('请先保存或关闭草稿','Save or close your draft first'))
    const ticket = requestID
    incoming.inert = true
    try {
      const ok = id === 'inbox'
        ? await perform('createInbox',{folder:importFolder, target:language, value:doc.yaml})
        : await perform('appendNodes',{id,revision:plan.revision,value:doc.yaml,folder:importFolder || undefined})
      if (!ok || !incoming.open || ticket !== requestID) return
      const name = id === 'inbox' ? folderTools.name(importFolder) : state.profiles.find(p=>p.id===id)?.name || ''
      if (importFolder) { resetProfiles(); renderLibrary() }
      incoming.close()
      toast(tr('已添加 ' + countLabel(plan.added) + ' 到「' + name + '」', 'Added ' + countLabel(plan.added) + ' to ' + name))
    } catch (e) {
      if (!incoming.open || ticket !== requestID) return
      addition = null
      result('error',t(e.message),tr('重新检查后再添加。','Review the profile again before adding.'))
      text('confirmLink',tr('重新检查','Check again'))
    } finally { incoming.inert = false }
  }
  const resetLink = () => {
    addition = null
    target.replaceChildren()
    $('nodeDestination').hidden = true
    clearTimeout(checkTimer)
    reviewed = null
    requestID++
    $('confirmLink').disabled = true
    text('confirmLink','预览配置')
    result('idle',tr('本机识别','On-device detection'),
      tr('粘贴后自动识别，确认前不会下载。','Paste to identify the format. Downloads require confirmation.'))
  }
  function openLink(value, folder = '') {
    destination(folder)
    resetLink()
    $('manualLink').value = ''
    $('manualSource').hidden = $('importAlternatives').hidden = !!value
    incoming.showModal()
    if (value) checkLink(value)
    else $('manualLink').focus()
  }
  async function checkLink(value) {
    resetLink()
    const ticket = requestID
    const current = () => ticket === requestID && incoming.open
    result('checking',tr('正在本机识别…','Checking locally…'),'')
    try {
      if (new TextEncoder().encode(value).length > 2097152) throw Error('文件超过 2 MiB')
      const address = /^(https?|clash|luma):\/\//i.test(value.trim())
      let doc = !address ? await call('parseImport', {value}) : null
      if (!current()) return
      if (address || doc.url) {
        doc = await call('matchImport', {value:doc?.url || value})
        if (!current()) return
        result('ready', doc.host, doc.duplicates
          ? tr('已有相同订阅，继续会创建独立副本。','Already subscribed. Continuing creates a separate copy.')
          : tr('确认后将从此地址读取订阅，再预览节点。','Confirm to fetch this subscription and review its nodes.'))
        text('confirmLink','确认并读取')
      } else {
        if (!doc.yaml) throw Error('导入内容为空')
        if (offerNodes(doc,true,importFolder)) return
        const checked = await call('previewImport', {value:doc.yaml})
        if (!current()) return
        const count = checked.count
        if (!Number.isInteger(count)) throw Error('无法读取配置')
        const label = count ? tr(count + ' 个节点',count + (count === 1 ? ' node' : ' nodes')) : tr('本地配置','Local profile')
        result('ready', t(doc.format) + ' · ' + label, certificateNotice(checked.unverified) + skipped(doc.duplicates) + (nodeImportNotice(doc.format) ||
          tr('本地校验通过，预览后可选择保存。','Validated locally. Review before saving.')))
      }
      reviewed = doc
      $('confirmLink').disabled = false
    } catch (e) {
      if (!current()) return
      const {title,hint} = profileEditor.describe(e)
      result('error',hint ? title : tr('请检查导入内容','Check the input'), hint || title)
    }
  }
  $('manualLink').oninput = () => {
    resetLink()
    const value = $('manualLink').value.trim()
    if (value) checkTimer = setTimeout(() => checkLink(value), 240)
  }
  $('ignoreLink').onclick = () => incoming.close()
  incoming.onclose = () => {
    if (incoming.open) return
    destination('')
    resetLink()
    $('manualLink').value = ''
  }
  async function acceptImport(raw) {
    const doc = raw && !reviewed?.url ? {yaml:$('manualLink').value} : reviewed
    if (!doc || busy || !nativeVisible || document.hidden) return
    if (ios && state.running) return hint('incomingHint',t('请先断开 VPN'))
    if (!raw && !$('nodeDestination').hidden && target.value) {
      if (!addition || addition.id !== target.value) return checkDestination()
      return addReviewed(doc)
    }
    if (editing || dirty)
      return hint('incomingHint',tr('请先保存或关闭草稿','Save or close your draft first'))
    incoming.close()
    navigate('config')
    if (page !== 'config' || !(await loadEditor('',false,importFolder))) return
    if (doc.url) {
      $('url').value = doc.url
      $('name').value = suggestedName(doc.host)
      updateSchedule()
      if (raw) return $('pull').focus()
      if (mobileApp) mobileFlow.beginReview()
      $('pull').click()
      return
    }
    if (doc.yaml) {
      $('name').value = suggestedName(doc.name || t(doc.count ? '导入的节点' : '本地配置'))
      $('yaml').value = doc.yaml
      profileEditor.reset()
    }
    if (raw) return $('yaml').focus()
    if (mobileApp) await mobileFlow.validate(editorEpoch,doc.format)
    else await profileEditor.check(doc.format)
  }
  $('setupManual').onclick = () => acceptImport(true)
  $('confirmLink').onclick = () => acceptImport(false)
  window.lumaReceive = (value) => {
    if (typeof value === 'string' && value.length <= 32768 && !link) {
      link = value
      reading = false
      // Native quick switch may arrive just as a suspended WebView resumes.
      // Wait for a fresh state snapshot before presenting its current group.
      if (value === 'luma://quick/route') {
        if (authorized && state && nativeVisible && !document.hidden) resumePolling()
      } else consume()
    }
  }
  function shortcut(panel) {
    if (!authorized || !state || busy || !nativeVisible || document.hidden || document.querySelector('dialog[open]')) return
    if (panel === 'health') return $('health').click()
    if (panel !== 'route') return
    if (editing || dirty) return toast(tr('请先保存或关闭草稿', 'Save or close your draft first'))
    if (!state.running) {
      navigate('home')
      return toast(tr('连接后即可切换节点', 'Connect first to switch nodes'))
    }
    if (state.linkDown || state.tunRetry || ['connecting','recovering','refreshing','offline'].includes(state.vpnPhase))
      return toast(tr('等待网络恢复后再切换节点', 'Wait for the network before switching nodes'))
    mobileFlow.openPicker()
  }
  let takingPanel = false
  async function takePanel() {
    takingPanel = true
    try {
      const data = await call('takePanel')
      shortcut(data.panel)
    } catch (e) { toast(e.message) }
    finally { takingPanel = false }
  }
  document.addEventListener('keydown', event => {
    if (mobileApp || event.isComposing || event.repeat || event.altKey || !event.shiftKey ||
        !(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== 'k' ||
        event.target.closest?.('input,textarea,select,[contenteditable=true]')) return
    event.preventDefault()
    shortcut('route')
  })
  function consume(fresh = false) {
    if (
      !authorized ||
      !state ||
      !nativeVisible ||
      document.hidden ||
      checking ||
      busy ||
      document.querySelector('dialog[open]')
    )
      return
    if (link === 'luma://quick/route') {
      if (!fresh) return
      link = ''
      queueMicrotask(() => shortcut('route'))
      return
    }
    // A launcher URL can navigate only. No parameters or commands are accepted.
    if (/^luma:\/\/quick\/(actions|dns|scenes)$/.test(link)) {
      const target = link.slice('luma://quick/'.length)
      link = ''
      networkTools.open(target)
      return
    }
    if (link && (!ios || !state.running) && !dirty && !editing) {
      const value = link
      link = ''
      openLink(value)
    } else if (link && !reading) {
      reading = true
      toast(
        ios && state.running
          ? t('请先断开 VPN')
          : tr(
              '有待导入的订阅，请先关闭草稿',
              'Incoming subscription. Close your draft to review.',
            ),
      )
    }
  }
  async function take() {
    checking = true
    try {
      const data = await call('takeImport')
      if (data.value) link = data.value
    } catch (e) {
      toast(e.message)
    } finally {
      checking = false
      consume()
    }
  }
  function forget() {
    link = ''
    resetLink()
    if (incoming.open) incoming.close()
    resetFlow()
  }

  const kinds = {
    subscription: ['主订阅', 'Profile'],
    set: ['本地规则集', 'Local ruleset'],
    proxy: ['节点提供者', 'Proxy provider'],
    rule: ['规则提供者', 'Rule provider'],
  }
  const phases = {
    local: ['本地', 'Local'],
    ready: ['可用', 'Ready'],
    fetching: ['下载中', 'Downloading'],
    checking: ['校验中', 'Validating'],
    network: ['网络异常', 'Network error'],
    invalid: ['格式错误', 'Invalid format'],
    failed: ['更新失败', 'Update failed'],
    empty: ['内容为空', 'Empty'],
    disabled: ['已停用', 'Disabled'],
    standby: ['连接后可用', 'Connect to check'],
    inline: ['内置', 'Inline'],
  }
  const failed = (r) => ['network', 'invalid', 'failed', 'empty'].includes(r.phase)
  const stamp = (v) =>
    new Date(v * 1000).toLocaleString(language === 'en' ? 'en-GB' : 'zh-CN', {
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    })
  let serial = 0,
    updating = false
  function render(doc) {
    const p = state.profiles.find((p) => p.id === doc.id)
    if (!p || doc.id !== state.current) return resources.close()
    const retry = doc.items.filter((r) => r.refresh && failed(r))
    $('resTitle').textContent = p.name
    const n = doc.items.filter(failed).length
    $('resourceSummary').textContent = tr(
      doc.items.length + ' 项资源 · ' + n + ' 项需检查',
      doc.items.length + ' resources · ' + n + ' to check',
    )
    $('resourceRows').replaceChildren(
      ...doc.items.map((r) => {
        const row = elem('div', 'resourceRow'),
          box = elem('div', 'resourceInfo')
        const meta = [tr(...kinds[r.kind]), tr(...(phases[r.phase] || phases.standby))]
        if (r.count >= 0)
          meta.push(
            r.count +
              tr(
                r.kind === 'subscription' ? ' 个内置节点' : ' 条',
                r.kind === 'subscription' ? ' inline nodes' : ' entries',
              ),
          )
        box.append(
          elem('strong', '', r.name),
          elem('small', failed(r) ? 'resourceWarn' : '', meta.join(' · ')),
        )
        if (r.updated) box.append(elem('small', '', tr('更新 ', 'Updated ') + stamp(r.updated)))
        if (r.next) box.append(elem('small', '', tr('计划 ', 'Due ') + stamp(r.next)))
        row.append(box)
        const main = r.kind === 'subscription' && p.remote && !(ios && state.running)
        if (main || r.refresh) {
          const action = elem(
            'button',
            'secondary',
            main ? tr('版本', 'Versions') : failed(r) ? tr('重试', 'Retry') : tr('更新', 'Update'),
          )
          action.disabled = ['fetching', 'checking'].includes(r.phase)
          action.onclick = () => {
            if (main) {
              resources.close()
              dashboard.versions(p)
            } else refresh(doc, [r])
          }
          row.append(action)
        }
        return row
      }),
    )
    $('retryResources').hidden = !retry.length
    $('retryResources').onclick = () => refresh(doc, retry)
  }
  async function list(note = '') {
    const ticket = ++serial
    $('resourceReload').disabled = true
    hint('resourceNote', tr('正在读取…', 'Loading…'))
    try {
      const doc = await call('resourceList')
      if (ticket !== serial || !resources.open) return
      render(doc)
      hint('resourceNote', note)
    } catch (e) {
      if (ticket === serial) {
        $('resourceRows').replaceChildren()
        $('retryResources').hidden = true
        hint('resourceNote', t(e.message))
      }
    } finally {
      if (ticket === serial) $('resourceReload').disabled = false
    }
  }
  async function refresh(doc, items) {
    if (updating || state.current !== doc.id || !resources.open) return
    let revision = doc.revision,
      done = 0,
      problem = ''
    const ticket = serial
    updating = true
    $('resourceRows').inert = true
    $('retryResources').disabled = $('resourceReload').disabled = true
    try {
      for (const r of items) {
        if (!resources.open || serial !== ticket || state.current !== doc.id) break
        hint('resourceNote', tr('正在更新 ', 'Updating ') + r.name)
        try {
          const result = await call('resourceUpdate', {
            id: doc.id,
            revision,
            group: r.kind,
            value: r.name,
            enabled: true,
          })
          revision = result.revision ?? revision
          done++
        } catch (e) {
          problem = t(e.message)
        }
      }
      if (ticket === serial && resources.open)
        await list(tr('已更新 ', 'Updated ') + done + ' / ' + items.length + '  ' + problem)
    } finally {
      updating = false
      $('resourceRows').inert = false
      $('retryResources').disabled = false
    }
  }
  $('liveResources').onclick = () => $('openResources').click()
  $('openResources').onclick = () => {
    if (updating) return toast(tr('资源更新中，请稍后再试', 'An update is in progress'))
    $('resTitle').textContent = state.name
    resources.dataset.id = state.current
    $('resourceSummary').textContent = ''
    $('retryResources').hidden = true
    resources.showModal()
    list()
  }
  $('resourceReload').onclick = () => list()
  resources.onclose = () => {
    serial++
    $('resourceRows').replaceChildren()
  }
  $('resourceGeo').onclick = () => {
    resources.close()
    $('openAssets').click()
  }

  let migrating = false
  function vaultButtons() {
    $('vaultAgreeLine').hidden = $('enableVault').hidden = !!state.protected
    $('enableVault').disabled =
      migrating || !$('vaultAgree').checked || state.running || state.protected
    if (state.running && !state.protected)
      hint('vaultError', tr('请先停止代理', 'Stop the proxy first'))
  }
  $('vaultTools').onclick = () => {
    $('vaultAgree').checked = false
    const store = {
      windows: 'Windows DPAPI',
      darwin: tr('macOS 钥匙串', 'macOS Keychain'),
      linux: 'Linux Secret Service (secret-tool)',
    }[state.platform]
    $('vaultDesc').textContent =
      store +
      ' · ' +
      (state.protected
        ? tr('已启用 AES-256-GCM 加密', 'AES-256-GCM enabled')
        : tr(
            '密钥由当前系统账户保护。启用前请备份。',
            'Your OS account protects the key. Back up first.',
          ))
    hint('vaultError', '')
    vaultButtons()
    vault.showModal()
  }
  $('vaultAgree').onchange = vaultButtons
  $('enableVault').onclick = async () => {
    if (migrating || state.running || !$('vaultAgree').checked) return
    migrating = true
    vaultButtons()
    hint('vaultError', tr('正在验证系统密钥…', 'Verifying system key…'))
    try {
      show(await call('enableVault', { enabled: true }))
      vault.close()
      toast(tr('已启用本机加密', 'Device encryption enabled'))
    } catch (e) {
      hint('vaultError', t(e.message))
    } finally {
      migrating = false
      vaultButtons()
    }
  }
  function update(s, fresh) {
    if (flow.open && selected?.current !== s.current) flow.close()
    if (resources.open && resources.dataset.id !== s.current) resources.close()
    $('liveResources').hidden = !(ios && s.current && s.running)
    $('vaultTools').hidden = !!(android || ios)
    $('vaultStatus').textContent = s.protected ? tr('已启用', 'Enabled') : tr('未启用', 'Off')
    if (vault.open) vaultButtons()
    if (s.importReady && !checking && !link) take()
    else if (!mobileApp && fresh && s.panelReady && !link && !checking && !takingPanel &&
        !busy && !document.querySelector('dialog[open]')) takePanel()
    else consume(fresh)
  }
  return { offerNodes, openImport: (folder = '', value = '') => openLink(value,folder), importFolder: () => importFolder, update, inspect, policyReady, stageRule, resetFlow, forget }
}
