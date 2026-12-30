'use strict'

// This controller owns the temporary copy, never the saved profile. Serialize
// writes so a pending autosave cannot resurrect a discarded draft.
function createNodeWorkshop() {
  const tr = (zh, en) => language === 'en' ? en : zh
  const area = $('yaml'), dialog = $('nodeWorkshop'), batch = $('batchDialog')
  const subscribed = () => !!loadedURL && $('url').value.trim() === loadedURL
  let session = {}, timer, writes = Promise.resolve(), pendingDrop = 0
  let form = null, rows = [], shown = 50, sourceVersion = 0, opening = 0
  const valid = () => editing && page === 'config' && sourceVersion === profileEditor.version()
  function confirmWork(title, detail, label, proceed) {
    const modal = $('workConfirm')
    text('workConfirmTitle', title)
    text('workConfirmDetail', detail)
    text('workProceed', label)
    $('workProceed').onclick = () => {
      modal.close()
      proceed()
    }
    modal.onclose = () => { $('workProceed').onclick = null }
    modal.showModal()
  }
  function sync(s) {
    const storage = s.drafts || {}
    $('sample').hidden = !!s.store
    $('draftNotice').hidden = !storage.pending || pendingDrop > 0 || (editing && !singleProfile(s)) ||
      !!session.token || (ios && s.running)
    $('enableDraft').hidden = storage.mode !== 'optIn'
    const blocked = storage.pending && !pendingDrop && !session.token
    text('draftStatus', session.status || (blocked ?
      tr('另有待恢复草稿，暂不自动保存。', 'Another draft awaits recovery. Autosave paused.') :
      storage.mode === 'on' ? tr('草稿在本机加密暂存 24 小时。', 'Encrypted autosave on this device for 24 hours.') : ''))
  }
  function status(message) {
    session.status = message
    text('draftStatus', message)
  }
  function drop(owner) {
    ++pendingDrop
    writes = writes.then(async () => {
      if (owner.token) {
        const result = await call('draftDrop', {token: owner.token})
        owner.token = ''
        state.drafts = result
      }
    }).catch(() => toast(tr('删除草稿失败，请返回订阅页重试。', 'Draft deletion failed. Retry in Profiles.')))
      .finally(() => { --pendingDrop; sync(state) })
  }
  function finish() {
    clearTimeout(timer)
    ++opening
    if (dialog.open) dialog.close()
    if (batch.open) batch.close()
    clearForm()
    if (session.token || session.writing) drop(session)
    session = {}
  }
  function flush() {
    clearTimeout(timer)
    if (!editing || mobileFlow.reviewing() || state?.drafts?.mode !== 'on' || session.restoring ||
        (state.drafts.pending && !session.token && !pendingDrop)) return
    if (!profileChanged() && !form?.dirty) {
      if (session.token || session.writing) drop(session)
      session = {}
      sync(state)
      return
    }
    const owner = session
    const draft = {
      id: editID, revision: editRevision, loadedURL,
      profile: { name: $('name').value, port: Number($('port').value), yaml: area.value, url: $('url').value,
        folder: editorFolder || undefined,
        hours: Number($('hours').value), usage: loadedUsage, localNodes: [...localNodes] },
      form: form?.dirty ? { index: form.index, op: form.op, fields: fields() } : undefined,
    }
    owner.writing = (owner.writing || 0) + 1
    writes = writes.then(async () => {
      if (owner !== session) return
      const result = await call('draftWrite', {token: owner.token || '', draft})
      owner.token = result.token
      if (owner === session) status(tr('已加密暂存 · 24 小时内可恢复', 'Encrypted draft saved · recover within 24 hours'))
    }).catch(() => {
      if (owner === session) status(tr('暂存失败，请及时手动保存。', 'Autosave failed. Save manually.'))
    }).finally(() => { --owner.writing })
  }
  function changed() {
    if (!editing) return
    $('manageNodes').hidden = !area.value.trim()
    if (mobileFlow.reviewing() || session.restoring) return
    if (state?.drafts?.mode === 'on' && !state.drafts.pending && !session.token && profileChanged())
      status(tr('等待加密暂存…','Waiting for encrypted autosave…'))
    clearTimeout(timer)
    if (state?.drafts?.mode === 'on') timer = setTimeout(flush, 650)
  }
  $('editor').addEventListener('input', changed)
  window.addEventListener('pagehide', flush)
  function background() {
    for (const input of dialog.querySelectorAll('[data-secret]')) mask(input, true)
    flush()
  }
  document.addEventListener('visibilitychange', () => { if (document.hidden) background() })
  $('enableDraft').onclick = async () => {
    try {
      state.drafts = await call('draftEnable', {enabled:true})
      sync(state)
      changed()
    } catch (e) { status(t(e.message)) }
  }
  $('discardOldDraft').onclick = () => confirmWork('删除草稿', tr('永久删除上次未保存的内容，已保存的配置不受影响。',
    'Permanently discard unsaved edits. Saved profiles will stay intact.'), '删除草稿', async () => {
    try {
      await writes
      state.drafts = await call('draftDrop', {enabled:true})
      sync(state)
    } catch (e) { toast(e.message) }
  })
  $('recoverDraft').onclick = async () => {
    if (busy || profileChanged()) return
    $('recoverDraft').disabled = true
    const ticket = editorEpoch
    try {
      const saved = await call('draftRead')
      if (ticket !== editorEpoch || page !== 'config' || profileChanged()) return
      const folder = !saved.id && saved.profile.folder || ''
      const missing = folder && !folderTools.name(folder)
      if (!(await loadEditor(saved.id || '', false, missing ? '' : folder))) return
      if (saved.id && editRevision !== saved.revision) {
        closeEditor()
        show(state)
        return toast(tr('配置已更新，请重新恢复草稿。', 'Profile updated. Retry recovery.'))
      }
      session = {token:saved.token, restoring:true}
      fill(saved.profile)
      loadedURL = saved.loadedURL || ''
      session.restoring = false
      sync(state)
      status(missing ? tr('原分组已删除。保存后配置将归入「未分组」。', 'Folder deleted. Saving will put this profile in Ungrouped.') :
        saved.detached ? tr('原配置有变，已恢复为本地副本。', 'Original changed. Restored as a local copy.') :
        tr('草稿已恢复，尚未保存。', 'Draft restored. Changes are unsaved.'))
      changed()
      if (saved.form) await open('', saved.form)
    } catch (e) { toast(e.message) }
    finally { $('recoverDraft').disabled = false }
  }

  function replaceSource(yaml, standalone = false) {
    if (standalone) {
      localNodes = []
      loadedURL = $('url').value = ''
      loadedUsage = null
      $('hours').value = '0'
      updateSchedule()
    }
    if (!$('name').value.trim() && yaml) $('name').value = t('导入的节点')
    area.value = yaml
    profileEditor.reset()
    changed()
  }
  const edit = (op, index, values) => call('editNodes', {value: area.value, node: {op, index, fields: values}})
  async function open(name = '', saved) {
    if (!editing || $('pull').disabled || $('save').disabled) return
    const ticket = ++opening
    sourceVersion = profileEditor.version()
    $('manageNodes').disabled = true
    try {
      const list = await edit('list', -1)
      if (!valid() || ticket !== opening) return
      rows = list
      $('workFilter').value = ''
      shown = 50
      const i = name ? rows.findIndex(row => row.name === name) : -1
      if (name && i < 0) return toast(tr('未找到内置节点，请检查订阅来源。', 'No inline node found. Check the source profile.'))
      if (saved) await startForm(saved.index, saved.op, saved.fields)
      else if (name) await startForm(i)
      else if (!rows.length) toast(tr('没有内置节点，请先导入配置', 'Import a profile with inline nodes first'))
      else browse()
    } catch (e) {
      if (valid() && ticket === opening) profileEditor.report(e)
    } finally { $('manageNodes').disabled = false }
  }
  $('manageNodes').onclick = () => open()
  function showWork(title, info, editingForm) {
    text('workTitle', title)
    text('workInfo', info)
    $('workBrowse').hidden = editingForm
    $('workEdit').hidden = $('formActions').hidden = !editingForm
    sheetMessage('workResult')
    $('editor').classList.add('concealSource')
    if (!dialog.open) dialog.showModal()
    dialog.scrollTop = 0
  }
  function clearForm() {
    form = null
    rows = []
    $('nodeForm').replaceChildren()
    $('extraFields').replaceChildren()
    $('workRows').replaceChildren()
    $('workFilter').value = ''
  }
  function leave() {
    if (form?.dirty) {
      confirmWork(tr('放弃本次节点修改？', 'Discard node changes?'), tr('未写入配置草稿的字段会被清除。',
        'Fields you have not applied to the profile draft will be cleared.'), tr('放弃修改', 'Discard'), () => dialog.close())
    } else dialog.close()
  }
  $('closeWorkshop').onclick = leave
  dialog.oncancel = e => { e.preventDefault(); leave() }
  dialog.onclose = () => {
    if (dialog.open) return
    ++opening
    $('editor').classList.remove('concealSource')
    clearForm()
    changed()
  }
  function action(label, fn) {
    const button = elem('button', 'link', label)
    button.onclick = fn
    return button
  }
  function browse() {
    const query = $('workFilter').value.trim().toLowerCase()
    const results = rows.map((row,i) => ({...row, i})).filter(row =>
      [row.name, row.type].some(v => v.toLowerCase().includes(query)))
    $('workRows').replaceChildren()
    for (const {name,type,line,editable,i} of results.slice(0, shown)) {
      const row = elem('div','workRow')
      const main = elem('button','workName')
      const keep = localNodes.includes(name)
      main.append(elem('strong','',name || '—'), elem('small','',[
        type.toUpperCase(), tr('第 ' + line + ' 行','Line ' + line), keep && tr('本地保留','Local'),
        !editable && tr('查看原文','View source')].filter(Boolean).join(' · ')))
      main.onclick = () => startForm(i)
      row.append(main)
      if (editable) row.append(action(tr('复制','Clone'), () => startForm(i, 'copy')))
      row.append(action(tr('删除','Delete'), () => remove(i)))
      if (keep) row.append(action(tr('跟随订阅','Use provider'), () => release(name)))
      $('workRows').append(row)
    }
    if (!results.length) $('workRows').append(elem('small','',tr('没有匹配的节点','No matching nodes')))
    $('moreEndpoints').hidden = results.length <= shown
    $('releaseNodes').hidden = !localNodes.length
    showWork('节点管理', tr(rows.length + ' 个节点 · 点名称编辑',rows.length + ' nodes · Select a name to edit'), false)
  }
  $('workFilter').oninput = () => { shown = 50; browse() }
  $('moreEndpoints').onclick = () => { const y = dialog.scrollTop; shown += 50; browse(); dialog.scrollTop = y }
  $('releaseNodes').onclick = () => release()
  function release(name) {
    confirmWork(name || t('全部跟随订阅'), tr('下次更新将使用订阅中的节点参数，本地修改可能丢失。保存配置后生效。',
      'At the next update the provider may replace local settings. Save the profile to confirm.'), tr('跟随订阅','Use provider'), () => {
      if (!valid()) return
      localNodes = name ? localNodes.filter(n => n !== name) : []
      changed()
      browse()
    })
  }
  function remove(i) {
    confirmWork(tr('从草稿删除节点？','Remove node from draft?'), rows[i].name + (subscribed() ?
      tr(' · 下次更新时可能重新出现。',' · May return on the next update.') : ''), tr('删除','Delete'), async () => {
      if (!valid()) return
      try {
        const result = await edit('remove', i)
        if (!valid() || !dialog.open) return
        localNodes = localNodes.filter(n => n !== rows[i].name)
        dialog.close()
        replaceSource(result.yaml)
      } catch (e) { workError(e) }
    })
  }


  const protocols = ['trojan','ss','vless','vmess','hysteria2','anytls','tuic','http','socks5']
  const captions = {trojan:'Trojan',ss:'Shadowsocks',vless:'VLESS',vmess:'VMess',
    hysteria2:'Hysteria 2', anytls:'AnyTLS',tuic:'TUIC v5', http:'HTTP',socks5:'SOCKS5'}
  const ciphers = ['aes-256-gcm','aes-128-gcm','aes-192-gcm','chacha20-ietf-poly1305',
    '2022-blake3-aes-128-gcm','2022-blake3-aes-256-gcm','2022-blake3-chacha20-poly1305']
  const idFor = key => 'node' + key[0].toUpperCase() + key.slice(1)
  function mask(input, hidden) {
    input.type = hidden ? 'password' : 'text'
    const toggle = input.nextElementSibling
    toggle.textContent = hidden ? tr('显示','Show') : tr('隐藏','Hide')
    toggle.setAttribute('aria-pressed',String(!hidden))
  }
  function field(key, caption, value, options = {}) {
    const root = elem('div', 'workField field-' + key)
    const label = elem('label','',caption)
    const input = elem(options.items ? 'select' : 'input')
    input.id = label.htmlFor = idFor(key)
    input.dataset.key = key
    input.disabled = !!options.lock
    input.autocomplete = 'off'
    root.append(label, input)
    if (options.items) {
      const list = [...options.items]
      if (value && !list.includes(value)) list.push(value)
      for (const item of list) {
        const opt = elem('option','', options.labels?.[item] || item)
        opt.value = item
        input.append(opt)
      }
    } else {
      input.autocapitalize = 'off'
      input.spellcheck = false
      input.setAttribute('autocorrect','off')
      input.type = 'text'
      input.maxLength = key === 'port' ? 6 : 8192
      if (key === 'port') input.inputMode = 'numeric'
      if (options.hint) input.placeholder = options.hint
      if (options.secret) {
        input.dataset.secret = ''
        input.autocomplete = 'new-password'
        root.append(action('', () => mask(input, input.type === 'text')))
        mask(input, true)
      }
    }
    input.value = value ?? ''
    $(options.extra ? 'extraFields' : 'nodeForm').append(root)
    return input
  }
  function fields() {
    const result = {}
    for (const input of $('workEdit').querySelectorAll('[data-key]')) {
      const k = input.dataset.key
      result[k] = k === 'password' ? input.value : input.value.trim()
    }
    return result
  }
  function renderForm(v) {
    $('nodeForm').replaceChildren()
    $('extraFields').replaceChildren()
    $('nodeExtraOptions').open = false
    const type = v.type
    const fixed = form.index >= 0
    const userAuth = ['http','socks5'].includes(type)
    const vm = ['vmess','vless'].includes(type)
    const selector = field('type',tr('协议','Protocol'),type,{items:protocols,labels:captions,lock:fixed})
    selector.onchange = () => {
      const prev = fields()
      renderForm({...prev,cipher:undefined,tls:'true'})
      $(idFor('type')).focus({preventScroll:true})
    }
    field('name',tr('节点名称','Name'),v.name,{lock:fixed && subscribed() && form.op !== 'copy',hint:tr('例如，常用线路','My connection')})
    field('server',tr('服务器','Server'),v.server,{hint:tr('域名或 IP 地址','Hostname or IP')})
    field('port',tr('端口','Port'),v.port,{hint:'443'})
    if (vm || type === 'tuic') field('uuid','UUID',v.uuid,{secret:true})
    if (userAuth) field('username',tr('用户名','Username'),v.username,{hint:tr('可选','Optional')})
    if (type === 'ss' || type === 'vmess') {
      const items = type === 'ss' ? ciphers : ['auto','aes-128-gcm','chacha20-poly1305','none','zero']
      field('cipher',tr('加密方式','Cipher'),v.cipher || items[0],{items})
    }
    if (!vm) field('password',tr('密码','Password'),v.password,
      {secret:true,hint:userAuth ? tr('可选','Optional') : tr('填写服务商提供的密码','Password from provider')})
    const labels = {'true':tr('开启','On'),'false':tr('关闭','Off'),'':tr('默认','Default')}
    if (vm || userAuth) field('tls','TLS',v.tls ?? (fixed ? 'false' : 'true'),
      {items:['true','false'],labels})
    if (!['ss','socks5'].includes(type)) {
      const sni = vm ? 'servername' : 'sni'
      field(sni,'SNI',v[sni],{extra:true,hint:tr('可选','Optional')})
    }
    if (!['http','hysteria2','tuic'].includes(type))
      field('udp','UDP',v.udp,{extra:true,items:['','true','false'],labels})
    $('nodeExtraOptions').hidden = !$('extraFields').childElementCount
    text('workNote', subscribed() ?
      tr('保存后会完整保留此节点，订阅更新时沿用本地参数。可在节点管理中恢复跟随订阅。',
        'Saving pins this entire node across updates. Choose Use provider in Nodes to undo.') :
      tr('写入后可在原文调整高级参数。保存配置后生效。',
        'Edit advanced settings in the source. Save the profile to apply.'))
  }
  async function startForm(index, op = 'apply', saved) {
    if (!valid()) return
    if (index >= 0 && !rows[index]?.editable) {
      dialog.close()
      if (rows[index]) profileEditor.go(rows[index].line)
      return
    }
    const ticket = ++opening
    try {
      const initial = index < 0 ? {type:'trojan',port:'443'} : await edit('read',index)
      if (!valid() || ticket !== opening) return
      const values = {...initial, ...saved}
      if (op === 'copy' && !saved) {
        const taken = new Set(rows.map(r => r.name))
        let n = 2
        do { values.name = initial.name + '-' + n++ } while (taken.has(values.name))
      }
      form = {index,op,initial,dirty:!!saved,version:0}
      renderForm(initial)
      form.before = fields()
      if (saved || op === 'copy') renderForm(values)
      $('testNode').disabled = $('applyNode').disabled = false
      showWork(index < 0 ? tr('恢复节点草稿','Restore node draft') : op === 'copy' ? tr('复制节点','Clone node') : tr('编辑节点','Edit node'),
        subscribed() ? tr('订阅 · 本地保留','Subscription · Local copy') : tr('本地配置 · 未保存','Local profile · Unsaved'),true)
      if (saved) changed()
    } catch (e) { if (ticket === opening) workError(e) }
  }
  $('workEdit').oninput = () => {
    if (!form) return
    form.dirty = true
    ++form.version
    for (const field of dialog.querySelectorAll('[aria-invalid]')) field.removeAttribute('aria-invalid')
    sheetMessage('workResult')
    changed()
  }
  function invalid(key, msg) {
    const el = $(idFor(key))
    $('workResult').classList.remove('workSuccess')
    sheetMessage('workResult',msg)
    if (el && !el.disabled) {
      if (el.closest('details')) $('nodeExtraOptions').open = true
      el.setAttribute('aria-invalid','true')
      el.setAttribute('aria-describedby','workResult')
      el.focus()
    }
    $('workResult').scrollIntoView({block:'nearest'})
  }
  function workError(e) {
    if (!dialog.open) return profileEditor.report(e)
    const d = e.issue || {}
    const hint = editorAdvice[d.code]
    invalid(d.field || '',hint ? tr(...hint) : t(e.message))
  }
  async function apply(test) {
    if (!form || !valid() || $('applyNode').disabled) return
    const data = fields()
    for (const k of ['name','server','port','uuid','password']) {
      if (!(k in data) || data[k] || (k === 'password' && ['http','socks5'].includes(data.type))) continue
      return invalid(k, tr('请填写','Enter ') + $(idFor(k)).labels[0].textContent)
    }
    if (data.name.includes(',') || rows.some((r,i) => r.name === data.name && (i !== form.index || form.op === 'copy')))
      return invalid('name',tr('使用唯一名称，不能包含英文逗号。','Use a unique name without commas.'))
    if (!/^\d+$/.test(data.port) || +data.port < 1 || +data.port > 65535) return invalid('port',tr(...editorAdvice.port))
    if (/[\s/@?#]/.test(data.server) || /^[^:]+:[^:]+$/.test(data.server))
      return invalid('server', t('仅填写域名或 IP，不含协议、路径与端口'))
    const ticket = form, version = form.version
    const patch = {}
    for (const [key,value] of Object.entries(data)) {
      // Preserve original scalar types, optional keys and all advanced settings.
      if (form.index < 0 || value !== form.before[key]) {
        if (value || Object.prototype.hasOwnProperty.call(form.initial,key)) patch[key] = value
      }
    }
    $('applyNode').disabled = $('testNode').disabled = true
    $('workResult').classList.remove('workSuccess')
    sheetMessage('workResult', test ? tr('正在测试连接…','Testing connection…') : tr('正在本机校验…','Validating locally…'))
    try {
      const result = await edit(test ? 'test' : form.op,form.index,patch)
      if (!valid() || form !== ticket || form.version !== version || !dialog.open) return
      if (test) {
        $('workResult').classList.add('workSuccess')
        sheetMessage('workResult',tr('连接成功','Connected') + ' · ' + result.delay + ' ms')
        $('workResult').scrollIntoView({block:'nearest'})
        return
      }
      if (subscribed() && !localNodes.includes(data.name)) localNodes = [...localNodes,data.name]
      dialog.close()
      replaceSource(result.yaml)
      toast(tr('已写入草稿，请保存配置。','Draft updated. Save the profile to apply.'))
    } catch (e) {
      if (form === ticket && form.version === version && dialog.open) workError(e)
    } finally {
      if (form === ticket) $('applyNode').disabled = $('testNode').disabled = false
    }
  }
  $('testNode').onclick = () => apply(true)
  $('applyNode').onclick = () => apply(false)


  // Reports contain only codes, locations and built-in advice. Do not copy
  // the parser message, field contents or text from the profile.
  function diagnostic(d) {
    const safe = {code:d.code, decoded:!!d.decoded}
    for (const key of ['line','item']) if (Number.isInteger(d[key])) safe[key] = d[key]
    if (['links','rules','proxies','proxy-groups','dns','proxy-providers'].includes(d.section)) safe.section = d.section
    const where = profileEditor.describe({issue:safe,message:''}).title
    const advice = Object.prototype.hasOwnProperty.call(editorAdvice,d.code) ? editorAdvice[d.code] : editorAdvice.config
    return [where,tr(...advice)].filter(Boolean).join(' · ')
  }
  async function copyReport(value, target) {
    const input = elem('textarea','reportCopy')
    input.readOnly = true
    input.value = value
    const host = target.closest('dialog') || $('errorTools')
    let ok = false
    try {
      if (!navigator.clipboard?.writeText) throw Error()
      await navigator.clipboard.writeText(value)
      ok = true
    } catch {
      host.append(input)
      input.focus()
      input.select()
      try { ok = document.execCommand('copy') } catch {}
      input.remove()
    }
    const msg = ok ? tr('已复制脱敏提示','Redacted report copied') : tr('复制失败，请检查剪贴板权限。','Check clipboard permission.')
    if (host === batch) sheetMessage('batchMessage',msg)
    else toast(msg)
  }
  function issue(d, target) {
    const known = Object.prototype.hasOwnProperty.call(editorAdvice,d.code)
    const local = target === 'yaml'
    $('errorTools').hidden = !known
    $('repairIndent').hidden = !local || d.code !== 'tab' || !!d.decoded
    $('reviewBatch').hidden = !local || !(d.section === 'links' || d.code === 'link' ||
      /^(?:ss|ssr|socks5?|trojan|vmess|vless|tuic|anytls|hy2|hysteria2?):\/\//im.test(area.value))
    $('copyEditorError').onclick = () => copyReport(diagnostic(d),$('copyEditorError'))
  }
  $('repairIndent').onclick = async () => {
    const version = profileEditor.version()
    try {
      const result = await call('repairIndent',{value:area.value})
      if (!editing || version !== profileEditor.version()) return
      const numbers = result.lines.slice(0,16).join(', ') + (result.lines.length > 16 ? '…' : '')
      confirmWork(t('预览缩进修复'),tr('将以下行的缩进 Tab 替换成两个空格，修复后已通过本机校验。行号 ',
        'Replace each leading tab with two spaces. The result passed local validation. Lines ') + numbers,
        tr('应用修复','Apply fix'), () => {
          if (!editing || version !== profileEditor.version()) return
          replaceSource(result.yaml)
          profileEditor.check()
        })
    } catch (e) {
      if (version === profileEditor.version()) toast(tr('无法安全修复，请手动检查缩进和多行内容。','Review indentation and multiline fields manually.'))
    }
  }
  async function review(auto = false) {
    const value = area.value
    const version = profileEditor.version()
    const current = () => editing && page === 'config' && version === profileEditor.version() && area.value === value
    if (auto && (value.includes(':') && (!value.includes('://') || !value.trim().includes('\n')) || !value.trim())) return false
    let result
    $('parseLinks').disabled = $('reviewBatch').disabled = true
    try {
      result = await call('reviewLinks',{value})
    } catch (e) {
      if (auto) return false
      if (current()) toast(e.message)
      return true
    } finally { $('parseLinks').disabled = $('reviewBatch').disabled = false }
    if (!current()) return true
    if (auto && result.total <= 1) return false
    const issues = result.issues
    const unsupported = issues.filter(d => ['scheme','protocol','secure'].includes(d.code)).length
    const counts = [
      [tr('通过','Valid'),result.passed],
      [tr('重复','Duplicate'),result.duplicates],
      [tr('不支持','Unsupported'),unsupported],
      [tr('有误','Invalid'),issues.length - result.duplicates - unsupported],
    ]
    $('batchCounts').replaceChildren(...counts.map(([label,count]) => {
      const box = elem('div')
      box.append(elem('strong','',count),elem('small','',label))
      return box
    }))
    text('batchHelp',result.passed ?
      certificateNotice(result.unverified) + tr('只将通过检查的节点写入本地草稿，替换当前内容并清空订阅地址。关闭可保留原文。',
         'Replace the draft with valid nodes and clear its URL. Close to keep the original text.') :
      tr('没有通过检查的节点，请返回原文修改。','No valid nodes. Return to the source to edit.'))
    let next = 0
    $('batchIssues').replaceChildren()
    function more() {
      for (const d of issues.slice(next,next + 40)) {
        const desc = profileEditor.describe({issue:d,message:''})
        const row = elem('div','issueRow')
        const info = elem('div')
        info.append(elem('strong','',desc.title),elem('small','',desc.hint))
        row.append(info)
        if (!result.decoded && d.line) row.append(action(tr('定位','Locate'), () => {
          batch.close()
          if (current()) profileEditor.go(d.line)
        }))
        $('batchIssues').append(row)
      }
      next += 40
      $('moreIssues').hidden = next >= issues.length
    }
    $('moreIssues').onclick = more
    more()
    $('copyBatch').onclick = () => copyReport([counts.map(([k,n]) => k + ' ' + n).join(' · '),
      ...issues.map(diagnostic)].join('\n'),$('copyBatch'))
    sheetMessage('batchMessage')
    $('acceptBatch').disabled = !result.passed
    text('acceptBatch',result.passed ? tr('写入 ' + result.passed + ' 个节点','Use ' + result.passed + ' valid') : t('写入草稿'))
    $('acceptBatch').onclick = async () => {
      if (!current()) return
      $('acceptBatch').disabled = true
      try {
        const data = await call('reviewLinks',{value,enabled:true})
        if (!current() || !batch.open || !data.yaml || data.passed !== result.passed) return
        batch.close()
        replaceSource(data.yaml,true)
        profileEditor.check()
      } catch (e) {
        if (current() && batch.open) sheetMessage('batchMessage',profileEditor.describe(e).hint || t(e.message))
      } finally { $('acceptBatch').disabled = false }
    }
    $('editor').classList.add('concealSource')
    batch.onclose = () => {
      $('editor').classList.remove('concealSource')
      $('acceptBatch').onclick = $('moreIssues').onclick = $('copyBatch').onclick = null
      $('batchIssues').replaceChildren()
    }
    batch.showModal()
    batch.scrollTop = 0
    return true
  }
  $('reviewBatch').onclick = () => review()
  return {sync,changed,finish,open,issue,review,background,settled: () => writes}
}
