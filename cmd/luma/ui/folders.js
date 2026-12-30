'use strict'

// One library across desktop, Android and iOS. Only IDs cross an import
// boundary; cancelling a picker must never change the next import's target.
function createFolders() {
  const tr = (zh, en) => language === 'en' ? en : zh
  const dialog = $('folderDialog'), field = $('folderName'), choices = $('folderChoices')
  const all = () => state.folders || []
  const name = id => id ? all().find(f => f.id === id)?.name || '' : t('未分组')
  const members = id => state.profiles.filter(p => (p.folder || '') === id)
  const sorted = () => [...all()].sort((a,b) => Number(!!b.pinned) - Number(!!a.pinned))
  let searchKey = '', searchTimer, matches = new Set(), dragID = '', refreshing
  const foldedMatches = new Set()
  let filterKey = ''
  function search(query) {
    const key = query && JSON.stringify([query, state.profiles.map(p => [p.id, p.updated, p.revision])])
    if (key === searchKey) return matches
    searchKey = key
    matches = new Set()
    clearTimeout(searchTimer)
    if (query) searchTimer = setTimeout(async () => {
      try {
        const ids = await call('searchProfiles', {value:query})
        if (searchKey !== key || page !== 'config' || editing) return
        matches = new Set(ids)
        renderLibrary()
      } catch (e) {
        if (searchKey === key) toast(e.message)
      }
    }, 220)
    return matches
  }
  function suspend() {
    if (dialog.open) dialog.close()
    clearTimeout(searchTimer)
    searchKey = dragID = ''
    matches.clear()
    if (refreshing) refreshing.stop = true
  }
  async function change(strategy, folder, params = {}, message = '') {
    if (busy) return
    try {
      if (!await perform('folder', {strategy, folder, ...params}, message)) return
      if (dialog.open) dialog.close()
      if (strategy === 'move' || strategy === 'create') {
        resetProfiles()
        renderLibrary()
        const id = strategy === 'create' ? all().at(-1)?.id : folder
        const row = [...$('profiles').children].find(el => el.dataset.folder === id)
        row?.scrollIntoView({block:'nearest'})
      }
    } catch (e) {
      if (dialog.open) sheetMessage('folderError', e.message)
      else toast(e.message)
    }
  }
  function form(title, label, submit, note = '', input = null) {
    text('folderTitle',title)
    text('folderSubmit',label)
    sheetMessage('folderNote',note)
    sheetMessage('folderError')
    field.hidden = input === null
    field.value = input || ''
    choices.replaceChildren()
    $('folderSubmit').classList.toggle('danger', label === '删除分组')
    $('folderSubmit').disabled = false
    $('folderForm').onsubmit = e => {
      e.preventDefault()
      if (!busy) submit()
    }
    dialog.showModal()
    if (!field.hidden) { field.focus(); field.select() }
  }
  function edit(f, names = []) {
    form(f ? '重命名分组' : '新建分组', f ? '保存' : '创建', () => {
      const value = field.value.trim()
      if (!value || [...value].length > 40) return sheetMessage('folderError','请使用 1 至 40 个字符的分组名称')
      change(f ? 'rename' : 'create', f?.id || '', {value, names})
    }, '', f?.name || '')
  }
  $('newFolder').onclick = () => edit()
  function remove(f) {
    form('删除分组', '删除分组', () => change('delete', f.id, {}, '分组已删除'),
      tr('删除「' + f.name + '」后，组内配置会移至「未分组」。订阅和节点都会保留。',
        'Delete “' + f.name + '”? All profiles will move to Ungrouped. Subscriptions and nodes will be kept.'))
  }
  function move(p) {
    const send = folder => change('move',folder,{names:[p.id]},'已移动配置')
    if (!all().length) return edit(null, [p.id])
    form('移动到分组', '移动', () => send(choices.querySelector('select').value), p.name)
    const list = elem('select')
    list.setAttribute('aria-label',t('移动到分组'))
    for (const f of [...sorted(), {id:'',name:t('未分组')}])
      if (f.id !== (p.folder || '')) list.add(new Option(f.name,f.id))
    choices.append(list, profileAction('link', '新建分组', '', () => {
      dialog.close()
      edit(null,[p.id])
    }))
  }
  function moveHere(f) {
    const checked = () => [...choices.querySelectorAll('input:checked')].map(el => el.value)
    form('移入已有配置','移动',() => change('move',f.id,{names:checked()},'已移动配置'),
      tr('移入「' + f.name + '」','Move into “' + f.name + '”'))
    $('folderSubmit').disabled = true
    for (const p of state.profiles) {
      if ((p.folder || '') === f.id) continue
      const row = elem('label','folderChoice'), box = elem('input')
      box.type = 'checkbox'
      box.value = p.id
      box.onchange = () => { $('folderSubmit').disabled = !checked().length }
      const label = elem('span')
      label.append(elem('strong','',p.name),elem('small','',name(p.folder)))
      row.append(box,label)
      choices.append(row)
    }
  }
  function draggable(toggle,p) {
    if (mobileApp || !all().length) return
    toggle.draggable = true
    toggle.ondragstart = e => {
      dragID = p.id
      e.dataTransfer.setData('application/x-luma-profile','move')
      e.dataTransfer.effectAllowed = 'move'
    }
    toggle.ondragend = () => { dragID = '' }
  }
  function dropTarget(el, id) {
    if (mobileApp) return
    el.ondragover = e => {
      if (!dragID || members(id).some(p => p.id === dragID)) return
      e.preventDefault()
      e.dataTransfer.dropEffect = 'move'
      el.classList.add('dropTarget')
    }
    el.ondragleave = () => el.classList.remove('dropTarget')
    el.ondrop = e => {
      el.classList.remove('dropTarget')
      if (!dragID) return
      e.preventDefault()
      change('move',id,{names:[dragID]},'已移动配置')
      dragID = ''
    }
  }
  $('stopFolderRefresh').onclick = () => {
    if (refreshing) refreshing.stop = true
    $('stopFolderRefresh').disabled = true
  }
  async function refresh(f) {
    if (busy || refreshing) return
    const remote = members(f.id).filter(p => p.remote && !p.fetching)
    if (!remote.length) return toast('没有可刷新的订阅')
    const run = refreshing = {stop:false}
    let done = 0, updated = 0, failed = 0
    $('folderProgress').hidden = false
    $('stopFolderRefresh').disabled = false
    try {
      for (const p of remote) {
        if (run.stop || page !== 'config' || (ios && state.running)) break
        if (!members(f.id).some(q => q.id === p.id && q.remote)) continue
        $('folderStatus').textContent = f.name + ' · ' + t('更新中…') + ' ' + (done + 1) + '/' + remote.length
        const ok = await refreshSubscription(p.id, f.id)
        done++
        if (!ok) failed++
        else if (state.refreshChanged !== false) updated++
      }
    } finally {
      refreshing = null
      $('folderProgress').hidden = true
    }
    toast(tr('已检查 ' + done + '/' + remote.length + ' · 更新 ' + updated + ' · 失败 ' + failed,
      'Checked ' + done + '/' + remote.length + ' · ' + updated + ' updated · ' + failed + ' failed'))
  }
  async function test(f) {
    if (await perform('batch',{target:'folder', id:state.current, folder:f.id})) {
      navigate('nodes')
      $('latencyReport').open = true
    }
  }
  function actions(f,anchor,point,adding) {
    const list = members(f.id)
    const peers = all().filter(x => !!x.pinned === !!f.pinned)
    const idx = peers.findIndex(x => x.id === f.id)
    const commands = {
      paste: () => workbench.openImport(f.id),
      scan: () => scanCamera(f.id),
      picture: () => chooseQRCode(f.id),
      file: () => mobileFlow.pickSource(f.id),
      move: () => moveHere(f),
      mix: () => composer.open(null,f.id),
      refresh: () => refresh(f),
      test: () => test(f),
      create: () => edit(),
      rename: () => edit(f),
      pin: () => change('pin',f.id,{enabled:!f.pinned}),
      up: () => change('up',f.id),
      down: () => change('down',f.id),
      remove: () => remove(f),
    }
    openLibraryMenu(f.name,commands,anchor,point,add => {
      if (adding) {
        add('paste','粘贴订阅或节点','link')
        if (mobileApp) add('scan','扫一扫','scan')
        add('picture','识别二维码','picture')
        add('file','导入文件','file')
      } else {
        if (list.some(p => p.remote)) add('refresh','刷新组内订阅','refresh',list.every(p => !p.remote || p.fetching))
        if (f.id && list.some(p => !p.sample)) add('test','测试组内独立节点','bolt')
      }
      if (list.length < state.profiles.length) add('move','移入已有配置','folder')
      if (f.id && list.some(p => !p.sample && !p.mixed)) add('mix','创建组合配置','layers')
      if (!adding && !f.id) add('create','新建分组','folderPlus')
      if (adding || !f.id) return
      add('rename','重命名分组','edit')
      add('pin',f.pinned ? '取消置顶' : '置顶分组','pin')
      if (idx > 0) add('up','上移分组','up')
      if (idx < peers.length - 1) add('down','下移分组','down')
      add('remove','删除分组','trash')
    })
  }
  function reopen(id) {
    const f = all().find(x => x.id === id)
    const box = [...$('profiles').children].find(el => el.dataset.folder === id)
    if (!f || !box) return toast('分组已变化，请重新选择')
    actions(f,box.querySelector('.folderAdd'),null,true)
  }
  function render(items,query,filter) {
    const key = JSON.stringify([query,filter])
    if (filterKey !== key) foldedMatches.clear()
    filterKey = key
    const root = $('profiles'), targets = new Map()
    root.classList.toggle('grouped', !!all().length)
    if (!all().length) return targets.set('',root)
    const groups = sorted()
    if (state.profiles.some(p => !p.folder)) groups.push({id:'',name:t('未分组'),collapsed:state.looseClosed})
    const counts = new Map()
    for (const p of items) counts.set(p.folder || '',(counts.get(p.folder || '') || 0) + 1)
    for (const f of groups) {
      const count = counts.get(f.id) || 0
      if (!count && (filter || (query && !f.name.toLowerCase().includes(query)))) continue
      const box = elem('div','libraryFolder')
      box.dataset.folder = f.id
      const line = elem('div','folderLine'), toggle = elem('button','folderToggle')
      const expanded = query || filter ? !foldedMatches.has(f.id) : !f.collapsed
      toggle.setAttribute('aria-expanded', String(expanded))
      const arrow = elem('i'), glyph = elem('i')
      icon(arrow,'right')
      icon(glyph,'folder')
      toggle.append(arrow,glyph,elem('strong','',f.name),elem('small','',String(count)))
      if (f.pinned) {
        const pin = elem('i','folderPin')
        icon(pin,'pin')
        pin.title = t('已置顶')
        toggle.append(pin)
      }
      line.append(toggle)
      const add = profileAction('folderAdd','添加到分组','plus',() => actions(f,add,null,true))
      const more = profileAction('folderMore','更多操作','more',() => actions(f,more,null,false))
      for (const btn of [add,more]) {
        btn.setAttribute('aria-label',btn.title + ' · ' + f.name)
        btn.setAttribute('aria-haspopup','dialog')
        btn.disabled = !!refreshingProfile
      }
      line.append(add,more)
      bindRowMenu(line,toggle,point => actions(f,more,point,false),() => {
        if (query || filter) {
          if (expanded) foldedMatches.add(f.id)
          else foldedMatches.delete(f.id)
          libraryKey = ''
          renderLibrary()
          return
        }
        change('collapse',f.id,{enabled:expanded})
      })
      dropTarget(box,f.id)
      root.append(box)
      box.append(line)
      if (expanded) {
        const body = elem('div','folderContents')
        box.append(body)
        targets.set(f.id,body)
        if (!count) body.append(profileAction('folderEmpty','添加订阅或节点','',() => actions(f,add,null,true)))
      }
    }
    return targets
  }
  return { search, name, render, move, draggable, suspend, reopen }
}
