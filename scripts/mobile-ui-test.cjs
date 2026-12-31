const { expandProfile } = require('./profile-test-helpers.cjs')
// Exercise the shared UI with deterministic native bridge replies, without a VPN or network.
const { chromium, webkit } = require('playwright')
const fs = require('node:fs')
const assert = require('node:assert/strict')
async function check(browser, platform, width, height, shots = '') {
  const android = platform === 'android'
  const page = await browser.newPage({
    viewport: { width, height },
    isMobile: true,
    hasTouch: true,
    // WebKit's network-offline mode rejects even the intercepted local page.
    offline: browser.browserType().name() !== 'webkit',
    deviceScaleFactor: shots ? 3 : 1,
  })
  page.setDefaultTimeout(18000)
  const errors = []
  page.on('pageerror', (err) => errors.push(err.message))
  await page.addInitScript(
    ({ platform, image, shots, community }) => {
      const android = platform === 'android'
      const p = {
        name: shots === 'en' ? 'Personal' : '个人订阅',
        id: 'a',
        port: 7890,
        remote: true,
        url: 'https://example.org/fixture',
        yaml: 'rules: [MATCH,DIRECT]',
        hours: android ? 6 : 0,
        updated: Date.now() / 1000 - 3600,
        usage: { total: 107374182400, download: 34359738368, expire: 1924992000 },
      }
      const state = {
        platform,
        vpn: true,
        protected: true,
        store: !android || !!shots,
        guard: !android || !!shots,
        version: 'v1.19.35',
        name: p.name,
        mode: 'rule',
        port: 7890,
        running: false,
        vpnPhase: 'idle',
        vpnAuthorized: false,
        recoveryEnabled: false,
        rules: 8,
        seconds: 50,
        groups: [],
        up: 0,
        down: 0,
        uploaded: 0,
        downloaded: 0,
        connections: 0,
        today: {up: 41943040, down: 637534208},
        theme: 'light',
        current: p.id,
        profiles: [
          p,
          {
            ...p,
            id: 'b',
            name: shots === 'en' ? 'Work' : '第二份订阅',
            usage: { ...p.usage, expire: Math.floor(Date.now() / 1000) + 2 * 86400 },
            updated: p.updated + 10,
          },
        ],
      }
      const logs = Array.from({ length: 300 }, (_, i) => ({
        id: 300 - i,
        when: Date.now() - i * 1000,
        source: '客户端',
        text: '保存配置成功',
        level: 'info',
      }))
      const responses = {
        updateInfo: { url: 'https://api.github.com/repos/changfengoss/clash-luma/releases', auto: false },
        checkUpdate: { available: true, version: '9.9.9' },
        downloadUpdate: { verified: true }, saveUpdate: { saved: true },
        autoEnable: { auto: true }, autoDisable: { auto: false }, openSupport: {},
        state,
        edit: p,
        scopeInfo: { mode: 'allow', count: 3 },
        privacyCheck: {dns:'mixed', mode:'fake-ip', ipv6:true, dns6:true, revision:1},
        exitCheck: {v4:{ip:'192.0.2.5',country:'JP',ms:92}, v6:{ip:'2001:db8::5',country:'JP',ms:98}},
        versions: [{key:'a1',updated:1747882000,nodes:4}],
        previewRefresh: {before:4,after:5,token:'new',added:{count:2,names:['Tokyo 01','Tokyo 02']},removed:{count:1,names:['大阪 03']},changed:{count:1,names:['HK 01']}},
        previewRollback: {before:5,after:4,token:'old',added:{count:1,names:['大阪 03']},removed:{count:2,names:['Tokyo 01','Tokyo 02']},changed:{count:1,names:['HK 01']}},
        applyVersion: state,
        listApps: {
          mode: 'allow',
          apps: Array.from({ length: 85 }, (_, i) => ({
            name:
              [
                '日历',
                '浏览器',
                '地图',
                '云盘',
                '音乐',
                '邮件',
                '视频播放器',
                '阅读器',
                '笔记',
                '天气',
              ][i] || '其他应用 ' + i,
            pkg:
              'org.example.' +
              ([
                'calendar',
                'browser',
                'maps',
                'drive',
                'music',
                'mail',
                'player',
                'reader',
                'notes',
                'weather',
              ][i] || 'fixture.longname.application.' + i),
            selected: i === 1 || i === 3 || i === 5,
          })),
        },
        saveApps: {},
        history: Array.from({ length: 30 }, (_, i) => ({
          date: '2026-11-' + String(i + 1).padStart(2, '0'),
          up: [231, 152, 389, 554, 97, 326, 204][i % 7] * 1048576,
          down: [534, 920, 1420, 681, 464, 1110, 2190][i % 7] * 1048576,
        })),
        pickQR: { image },
        scanQR: { code: 'https://sub.example.org/profile?token=offline-token' },
        vpnSettings: {},
        previewImport: {count: 3},
        download: {yaml: 'Fixture YAML'},
        parseImport: { yaml: 'QR-local', count: 1, format: '节点链接' },
        clearBackup: {},
        openConfigFile: { yaml: 'rules: [MATCH,REJECT]' },
        logs,
        connections: [{id:'current', target:'news.example.org:443',host:'news.example.org',ip:'192.0.2.22',port:443,
          chain:['自动选择','Tokyo 01'],route:'自动选择',network:'TCP',inbound:'TUN',rule:'DomainSuffix',
          condition:'example.org',up:23042,down:4729182,started:Date.now()-23000}],
        matchImport:{url:p.url,host:'example.org',duplicates:1},
        resourceList:{id:'a',revision:1,items:[
          {kind:'subscription',name:p.name,count:3,phase:'ready',updated:p.updated},
          {kind:'proxy',name:'Asia Pacific',phase:'ready',count:48,refresh:true,updated:p.updated},
          {kind:'rule',name:'Media',phase:'network',count:120,refresh:true,updated:p.updated},
          {kind:'set',name:'工作站点',phase:'local',count:5}
        ]},
        resourceUpdate:{ok:true},
        start: { error: '未获得 VPN 授权' },
        policy: { id: p.id, policy: {}, rules: ['MATCH,DIRECT'], targets: ['DIRECT', 'REJECT'] },
      }
      const zero = {count:0}
      responses.mixMembers = {revision:3, nodes:['Tokyo 01','Hong Kong 02','Singapore 03'],providers:0,groups:['业务']}
      responses.previewMix = {before:3,after:6,added:{count:3,names:['S2 · Tokyo 01','S2 · Hong Kong 02','S2 · Singapore 03']},removed:zero,changed:zero,
        token:'local-test',impact:{added:{count:2,names:['常用线路','办公']},removed:zero,changed:zero,before:12,after:12,newRules:1,lostRules:1}}
      responses.compareProfiles = responses.previewMix
      responses.davTest = { ok: true }
      responses.davCompare = { rows: [
        { name:'个人订阅', remote:'个人订阅', status:'conflict', localRules:4, remoteRules:3, localStars:2, remoteStars:1 },
        { name:'', remote:'工作订阅', status:'remoteOnly', localRules:0, remoteRules:5, localStars:0, remoteStars:2 }
      ], token:'opaque', writable:true, exists:true, last:0 }
      responses.davApply = { state, sent:1, received:1, saved:Date.now() }
      responses.inspectRules = { total:4, notices:[{ line:2, earlier:1, kind:'shadow' }] }
      responses.traceRules = { matched:1, target:'REJECT', line:'DOMAIN-SUFFIX,example.org,REJECT', checked:1, unknown:0 }
      responses.nodeInfo = { samples: [55, 67, 74, 88, 80, 56, 58], labels: {}, metric: {} }
      responses.nodeSummary = { 'Tokyo 01': { delay: 58, measuredAt: Math.floor(Date.now()/1000) } }
      responses.archiveList = []
      responses.usageReport = {days:responses.history, budget:{day:15,limit:24576},nodes:[{name:'Tokyo 01',up:120000000,down:760400000},{name:'Hong Kong 02',up:400000,down:510000000}]}
      window.setLink = (vpnPhase, running, extra = {}) => {
        Object.assign(state, { vpnPhase, running }, extra)
        // Trigger the application's foreground refresh, as a real WebView would.
        document.dispatchEvent(new Event('visibilitychange'))
      }
      window.issue = () => {
        if (android)
          Object.assign(state.profiles[1], {
            failures: 2,
            failedAt: Math.floor(Date.now() / 1000),
            retry: Math.floor(Date.now() / 1000) + 1800,
            updated: Math.floor(Date.now() / 1000) - 86400,
            failure: 'timeout',
          })
        window.setLink('online', true, {
          session: {
            starts: 2,
            stops: 1,
            reloads: shots ? 1 : 'fixture-secret',
            refreshes: 3,
            opaque: 'fixture-secret',
          },
          pathStatus: android ? 'validated' : undefined,
          vpnRoute: 'Private-Group',
          groups: [
            {
              name: 'Private-Group',
              selectable: true,
              current: 'Tokyo 01',
              nodes: [{ name: 'Tokyo 01', eligible: true }],
            },
          ],
        })
      }
      window.calls = []
      const privacy = {
        revision: 3,
        language: localStorage.getItem('lang') || shots || 'zh',
        accepted: localStorage.getItem('accepted') === 'yes',
      }
      responses.privacyStatus = responses.privacyConsent = responses.language = privacy
      window.unhandled = []
      function request(id, data) {
        const { action, enabled, revision, value } = JSON.parse(data)
        window.calls.push(action)
        if (action === 'searchProfiles') responses.searchProfiles = []
        if (action === 'addTile') responses.addTile = {tile: window.tileResult || 'manual'}
        if (action === 'editNodes') {
          const n = JSON.parse(data).node
          responses.editNodes = n.op === 'list' ? [] : n.op === 'test' ? {delay:42} : {yaml:'proxies: []'}
        }
        if (action === 'draftRead') responses.draftRead = window.draftFixture
        if (action === 'draftWrite' || action === 'draftDrop') {
          const req = JSON.parse(data)
          if (!req.enabled && req.token !== (window.draftFixture?.token || '')) throw Error('Stale draft token')
          const token = 'mock' + window.calls.length
          window.draftFixture = req.draft ? {...req.draft,token} : null
          state.drafts = {mode:'on',pending:!!window.draftFixture}
          responses[action] = req.draft ? {token} : state.drafts
        }
        if (action === 'sceneSave') {
          state.scenes.push({...JSON.parse(data).scene,id:'added'})
          responses.sceneSave=state
        }
        if(action==='dnsQuery')responses.dnsQuery={name:value,kind:'A',status:'NOERROR',count:1,elapsed:24,ttl:600,answers:['192.0.2.33']}
        if(action==='dnsCapture'){
          state.capturing=enabled
          state.testRows=enabled?['media.example.org','cdn.example.org','example.org'].map((name,i)=>({at:Math.floor(Date.now()/1000)-20*i,name,kind:i===1?'AAAA':'A',status:i===1?'NXDOMAIN':'NOERROR',elapsed:12+i*5,count:i===1?0:1,ttl:300})):[]
        }
        if(action==='dnsClear')state.testRows=[]
        if(['dnsCapture','dnsClear','dnsLog'].includes(action))responses[action]={enabled:state.capturing,rows:state.testRows||[]}
        if (action === 'applyVersion') window.applied = value
        if (action === 'layout') {
          state.layout = JSON.parse(data).layout
          responses.layout = state
        }
        if (action === 'download') {
          if (window.holdDownload) {
            window.finishDownload = () => window.lumaReply(id, JSON.stringify({yaml:'stale'}))
            return
          }
          responses.download = window.failFetch ? { error: '读取失败' } : { yaml: 'Fixture YAML' }
        }
        if (action === 'previewStoreNodes') {
          responses.previewStoreNodes = value === 'Fixture YAML'
            ? { yaml:'Only validated nodes',count:18,skipped:2,unverified:7 } : { error:'Invalid source' }
        }
        if (action === 'previewImport') {
          if (window.holdPreview) {
            window.finishPreview = () => window.lumaReply(id, JSON.stringify({error: 'stale'}))
            return
          }
          responses.previewImport = window.importCheck ? {count:1,unverified:1} : window.previewError || (window.badProfile ? { error: '加密线路校验失败' } : { count: 3 })
        }
        if (action === 'matchImport' && window.checkPaste) {
          const valid = value.startsWith('https://')
          const result = valid ? { host: new URL(value).host, url: value, duplicates: 1 } : { error: '请输入 HTTPS 地址' }
          if (value.includes('slow.example')) {
            window.finishCheck = () => window.lumaReply(id, JSON.stringify(result))
            return
          }
          responses.matchImport = result
        }
        if (action === 'select') {
          const r = window.selectedRequest = JSON.parse(data)
          const group = state.groups.find(g => g.name === r.group)
          if (window.failSwitch || !group || r.target !== group.current || r.nodeVersion !== state.nodeVersion)
            responses.select = { error: '线路已变化，请重新选择节点' }
          else {
            group.current = r.value
            responses.select = state
          }
        }
        if (action === 'diagnose') {
          window.diagnosisRequest = JSON.parse(data)
          responses.diagnose = { link: 'ok', core: 'ok', port: 'skip', dns: 'ok',
            node: window.testOK ? 'ok' : 'failed', geo: { GeoIP: 'ok', GeoSite: 'ok', ASN: 'ok' } }
        }
        if (action === 'monitor') {
          const req = JSON.parse(data)
          window.monitorRequest = req
          state.monitor = enabled ? req : null
          state.batch = enabled ? { group: req.group, minutes: req.minutes, times: {}, total: 1, running: true } : null
          responses.monitor = state
        }
        if (action === 'geoList') responses.geoList = {
          id:state.current,revision:5,nodes:['Tokyo 01','HK 02'],direct:true,
          job:window.managedJob, policy:window.updateGeo,
          assets:[
            {name:'GeoIP',format:'MMDB',ready:true,required:true,size:11234567,updated:1772500000},
            {name:'GeoSite',format:'DAT',required:true,saved:7340032,total:10485760},
            {name:'ASN',format:'MMDB',ready:false}
          ]
        }
        if (action === 'geoFetch') {
          window.managedReq=JSON.parse(data)
          responses.geoFetch=window.managedJob={id:'managed',file:'GeoSite',phase:'downloading',received:8388608,total:10485760,offset:7340032,count:1,index:1}
        }
        if (action === 'geoPolicy') {
          window.updateGeo=enabled ? JSON.parse(data) : null
          responses.geoPolicy=enabled
        }
        if (action === 'geoPause') responses.geoPause=window.managedJob={...window.managedJob,phase:'paused'}
        if (action === 'geoPlan') {
          responses.geoPlan = {
            id: state.current, revision: 5, files: window.needGeo ? ['GeoIP', 'GeoSite', 'ASN'] : [],
            partial: { GeoIP: 7340032 },
            direct: !window.mockGeoGuard, preferred: 'Tokyo 02',
            nodes: window.mockGeoWithoutNodes ? [] : Array.from({length: 12}, (_, i) => 'Tokyo ' + String(i + 1).padStart(2, '0')),
          }
        }
        if (action === 'geoBegin') {
          window.geoRequest = JSON.parse(data)
          responses.geoBegin = { id: 'job', phase: 'downloading', file: 'GeoIP', index: 1, count: 3, total: 10485760, offset: 7340032, received: 7864320 }
        }
        if (action === 'geoStatus') {
          const partial = { ...responses.geoBegin, received: 8388608 }
          responses.geoStatus = window.geoError ? { ...partial, phase: 'failed', message: '连续 45 秒未收到地区数据，请重试或更换线路' }
            : window.geoWait ? partial : { phase: 'done' }
        }
        if (action === 'geoStatus' && JSON.parse(data).id==='managed') responses.geoStatus=window.managedJob
        if (action === 'geoCancel') responses.geoCancel = { phase: 'cancelled' }
        if (action === 'privacyConsent' && revision === 3) {
          privacy.accepted = enabled
          localStorage.setItem('accepted', enabled ? 'yes' : 'no')
        }
        if (action === 'refreshPolicy') {
          if (value) localStorage.setItem('refreshPolicy', value)
          responses.refreshPolicy = {
            policy: localStorage.getItem('refreshPolicy') || 'auto',
            lowPower: !!window.testLowPower,
          }
        }
        if (action === 'language') {
          privacy.language = value
          localStorage.setItem('lang', value)
        }
        if (action === 'scanQR' && window.cameraCodes) {
          queueMicrotask(() => window.lumaReply(id, JSON.stringify({codes:window.cameraCodes})))
          return
        }
        if (action === 'scanQR' && window.cancelCamera) {
          queueMicrotask(() => window.lumaReply(id, '{}'))
          return
        }
        if (action === 'scanQR' && window.rejectCamera) {
          queueMicrotask(() => window.lumaReply(id, JSON.stringify({ error: '未获得相机权限，可改用选图' })))
          return
        }
        if (action === 'previewAppend') {
          const target = JSON.parse(data).id
          responses.previewAppend = { revision: 7, unverified: 1, added: target === 'a' ? 1 : 0, duplicates: target === 'a' ? 0 : 1 }
        }
        if (action === 'appendNodes') {
          window.appendRequest = JSON.parse(data)
          responses.appendNodes = state
        }
        if (action === 'scanQR' && window.importCheck) responses.scanQR = {code:'trojan://my-secret@example.org:443#Tokyo'}
        if (action === 'parseImport') {
          window.scanned = value
          responses.parseImport = window.importCheck ?
            { yaml:'converted-node',nodesOnly:true,count:1,format:value.startsWith('{')?'sing-box JSON':'节点链接',name:'Tokyo' } :
            value.startsWith('https://') ?
            { url: value, format: 'HTTPS 订阅' } : { yaml: 'QR-local', count: 1, format: '节点链接' }
        }
        if (action === 'saveApps') window.savedScope = JSON.parse(data)
        if (action === 'add' || action === 'save') {
          const req = JSON.parse(data)
          window.saveRequest = req
          if (req.profile.yaml === 'invalid') {
            responses[action] = { error: 'YAML 格式有误，请检查缩进、模式和字段类型' }
          } else {
            const item = { ...p, id: req.id || 'third', name: req.profile.name }
            if (action === 'add') state.profiles.push(item)
            if (req.useAfterSave) {
              state.sample = false
              state.vpnIssue = ''
              state.current = item.id
              state.name = item.name
            }
            responses[action] = state
          }
        }
        if (action === 'start' && window.allowStart) {
          state.running = true
          state.vpnPhase = 'online'
          responses.start = state
        }
        if (action === 'vpnRecovery' && android) {
          state.recoveryEnabled = enabled
          responses.vpnRecovery = state
        }
        if (action === 'batch') {
          window.batchRequest = JSON.parse(data)
          const inline = window.batchRequest.target === 'inline' ? ['香港 01','东京 02','新加坡 01'] : undefined
          state.batch = {all:true, running:true, total:inline ? 3 : 6, inline, times:{'香港 01':38}}
          responses.batch = state
        }
        if (action === 'cancelBatch') {
          state.batch = null
          responses.cancelBatch = state
        }
        if (action === 'delay') {
          window.checked = JSON.parse(data).value
          responses.delay = 46
        }
        if (action === 'activate') {
          state.current = JSON.parse(data).id
          state.name = state.profiles.find((p) => p.id === state.current).name
          responses.activate = state
        }
        if (action === 'unmeteredUpdates' && android) {
          state.unmeteredOnly = state.waitingForUnmetered = enabled
          responses.unmeteredUpdates = state
        }
        if (action === 'refresh') {
          const item = state.profiles.find((x) => x.id === JSON.parse(data).id)
          if (!item?.remote) throw Error('bad refresh id')
          window.refreshID = item.id
          if (window.holdRefresh) {
            window.finishRefresh = changed => {
              if (changed === null) {
                item.failure = 'timeout'
                window.lumaReply(id, JSON.stringify({ error: '下载超时' }))
              } else {
                delete item.failure
                item.updated = Math.floor(Date.now() / 1000)
                window.lumaReply(id, JSON.stringify({ ...state, refreshChanged: changed }))
              }
            }
            return
          }
          item.updated = Math.floor(Date.now() / 1000)
          delete item.failure
          delete item.retry
          responses.refresh = state
        }
        if (action === 'updateAlerts' && android) {
          state.alertsEnabled = enabled
          state.alertsBlocked = enabled
          responses.updateAlerts = { enabled, blocked: enabled }
        }
        if (action === 'notificationSettings') responses.notificationSettings = {}
        if (action === 'stop') {
          state.running = false
          state.vpnPhase = 'idle'
          responses.stop = state
        }
        if (action === 'startupMode') {
          state.startup = JSON.parse(data).value
          responses.startupMode = state
        }
        if (!(action in responses)) window.unhandled.push(action)
        queueMicrotask(() =>
          window.lumaReply(id, JSON.stringify(responses[action] || { error: 'Unexpected call' })),
        )
      }
      if (android) window.LumaNative = { request, communityBuild: () => community }
      else
        window.webkit = {
          messageHandlers: { luma: { postMessage: ({ id, data }) => request(id, data) } },
        }
    },
    { platform, image: require('./qr-fixture.cjs'), shots, community: !!process.env.LUMA_COMMUNITY_TEST },
  )
  // Only the explicit local fixtures below may load, including on WebKit.
  await page.route('**/*', route => route.abort())
  // Use an isolated origin so file-scheme behavior doesn't depend on the host browser.
  for (const name of [
    'index.html',
    'app.css',
    'regions.js',
    'jsQR.js',
    'locale.js',
    'legal.js',
    'health.js',
    'dashboard.js',
    'organizer.js',
    'sync.js',
    'composer.js',
    'automation.js',
    'workbench.js',
    'profile-editor.js',
    'node-workshop.js',
    'mobile-flow.js',
    'folders.js',
    'app.js',
    'qr.js',
    'mark.svg',
  ]) {
    await page.route('http://127.0.0.1/' + name, (route) =>
      route.fulfill({ path: 'cmd/luma/ui/' + name }),
    )
  }
  await page.goto('http://127.0.0.1/index.html')
  await page.waitForSelector('#welcome')
  async function checkHistory(count) {
    assert.equal(await page.locator('#historyPlot .dayBar').count(), count)
    const layout = await page.locator('#historyAxis').evaluate((axis) => {
      const dialog = axis.closest('dialog')
      const bounds = axis.getBoundingClientRect()
      // Measure the rendered text, including overflow outside a narrow grid cell.
      const labels = [...axis.children].filter(el => el.textContent).map(el => {
        const range = document.createRange()
        range.selectNodeContents(el)
        const { left, right } = range.getBoundingClientRect()
        return { left, right, text: el.textContent }
      })
      const dates = [...document.querySelectorAll('#historyPlot .dayBar')].map(
        bar => bar.title.slice(5, 10).replace('-', '/'))
      return {
        fits: dialog.scrollWidth <= dialog.clientWidth + 1 &&
          dialog.getBoundingClientRect().height <= innerHeight &&
          labels.every((label, i) => label.left >= bounds.left - 1 &&
            label.right <= bounds.right + 1 && (!i || label.left >= labels[i-1].right)),
        endpoints: labels[0]?.text === dates[0] && labels.at(-1)?.text === dates.at(-1),
        labels,
      }
    })
    assert(layout.fits && layout.endpoints, [platform, width, count, JSON.stringify(layout)].join(' '))
  }
  const shot = async (name) =>
    page.screenshot({ path: 'build/Luma-' + platform + '-' + shots + '-' + name + '.png' })
  const fits = async (name) =>
    assert(
      await page.evaluate(
        () =>
          document.documentElement.scrollWidth <= innerWidth &&
          document.querySelector('#welcome').scrollWidth <= innerWidth,
      ),
      name + ' ' + width,
    )
  await fits('welcome')
  assert.deepEqual(await page.evaluate(() => window.calls), ['privacyStatus'])
  if (shots) await shot('privacy')
  await page.click('#welcome [data-legal=privacy]')
  await page.waitForSelector('#legalDialog')
  await page.click('#legalClose')
  await page.click('#decline')
  assert(await page.isHidden('#switch'))
  await page.waitForTimeout(1100)
  assert.deepEqual(await page.evaluate(() => window.calls), ['privacyStatus'])
  await page.click('#agree')
  if (!shots) {
    await page.click('#welcomeLanguage')
    await page.waitForFunction(() => document.documentElement.lang === 'en')
    assert.equal(await page.textContent('#agree'), 'Agree and continue')
    await page.click('#welcomeLanguage')
    await page.waitForFunction(() => document.documentElement.lang === 'zh-CN')
  }
  await page.click('#agree')
  await page.waitForSelector('body:not(.initializing) #switch:enabled')
  const viaMore = async (selector) => {
    await page.click('#moreButton')
    await page.click('#moreSheet ' + selector)
    assert(await page.isHidden('#moreSheet'))
  }
  const go = async (view) => {
    const selector = '[data-page=' + view + ']'
    const secondary = !['home', 'nodes', 'config'].includes(view)
    if (secondary) await viaMore(selector)
    else await page.click(selector)
    assert.equal(await page.getAttribute(selector, 'aria-current'), 'page')
    assert.equal(await page.isVisible('#moreButton.active'), secondary)
  }
  const checkTabs = async (labels) => {
    const tabs = page.locator('nav button:visible')
    assert.deepEqual(await tabs.evaluateAll(buttons => buttons.map(b => b.getAttribute('aria-label') || b.innerText)), labels)
    assert(await tabs.evaluateAll(buttons => buttons.every((b, i) => {
      const box = b.getBoundingClientRect()
      return box.left >= 0 && box.right <= innerWidth + 1 && box.bottom <= innerHeight + 1 &&
        box.width >= 48 && box.height >= 48 && b.scrollWidth <= b.clientWidth + 1 &&
        (!i || box.left >= buttons[i-1].getBoundingClientRect().right - 1)
    })), 'four usable non-overlapping navigation targets')
  }
  if (!shots) await checkTabs(['首页', '节点', '订阅', '更多'])
  if (process.env.LUMA_COMMUNITY_TEST) {
    if (android) await go('preferences')
    else await viaMore('#help')
    assert.equal(await page.isVisible('#updater'), android)
    assert(!await page.evaluate(() => window.calls.some(op => ['autoCheck', 'checkUpdate', 'downloadUpdate', 'openSupport'].includes(op))))
    if (android) {
      assert(await page.isHidden('#customChannel'))
      await page.click('#autoUpdate')
      await page.waitForSelector('#autoUpdate[aria-checked=true]')
      await page.click('#autoUpdate')
      await page.waitForSelector('#autoUpdate[aria-checked=false]')
      await page.click('#checkUpdate')
      await page.click('#downloadUpdate')
      assert(await page.isHidden('#installUpdate'))
      await page.click('#saveUpdate')
      await page.waitForFunction(() => document.querySelector('#updateStatus').textContent.includes('已保存 APK'))
      assert(await page.isHidden('#saveUpdate'))
    }
    await page.click('#supportProject')
    await page.waitForSelector('#supportDialog[open]')
    assert.equal(await page.inputValue('#supportAddress'), 'https://github.com/changfengoss/clash-luma/blob/main/SPONSORS.md')
    assert(!await page.evaluate(() => window.calls.includes('openSupport')))
    assert(await page.evaluate(() => document.querySelector('#supportDialog').scrollWidth <= document.querySelector('#supportDialog').clientWidth))
    await page.click('#openSupport')
    await page.waitForFunction(() => window.calls.includes('openSupport'))
    await page.click('#supportDialog [data-dismiss]')
    assert(await page.isHidden('#supportDialog'))
    assert.deepEqual(errors, [])
    assert.deepEqual(await page.evaluate(() => window.unhandled), [])
    await page.close()
    console.log(platform, width, 'community controls and sponsorship OK')
    return
  }
  if (process.env.LUMA_LANGUAGE_TEST) {
    const openLanguage = async (selected) => {
      await page.click('#moreButton')
      await page.waitForSelector('#moreSheet [data-language='+selected+'][aria-pressed=true]')
      assert(await page.locator('#languageSetting').evaluate(row =>
        row.scrollWidth <= row.clientWidth + 1 && [...row.querySelectorAll('button')].every(button => {
          const box = button.getBoundingClientRect()
          return box.height >= 44 && box.right <= innerWidth && box.bottom <= innerHeight
        })))
      if (width === 393) await shot('language-' + selected)
    }
    await openLanguage('zh')
    await page.click('[data-language=en]')
    await page.waitForSelector('html[lang=en] #switch:enabled')
    assert.equal(await page.textContent('#profileName'), '个人订阅')
    assert.equal(await page.evaluate(()=>localStorage.getItem('lang')), 'en')
    if (width === 393) {
      await page.setViewportSize({width:1024, height:768})
      await page.click('#customize')
      await page.waitForSelector('#layoutDialog [data-language=en][aria-pressed=true]')
      await page.click('#layoutDialog .cap [data-dismiss]')
      await page.setViewportSize({width,height})
      await page.waitForSelector('#moreButton')
    }
    if (platform === 'android') {
      await go('preferences')
      await page.waitForSelector('#preferences [data-language=en][aria-pressed=true]')
      assert.equal(await page.textContent('#languageLabel'), 'Language')
    }
    await page.evaluate(()=>{window.rejectCamera=true})
    await go('config')
    assert.equal(await page.textContent('#quickQR span'), 'Image')
    await page.click('#quickScan')
    await page.waitForFunction(()=>!qrPending)
    assert.match(await page.textContent('#toast'), /camera/i)
    await openLanguage('en')
    await page.click('[data-language=zh]')
    await page.waitForSelector('html[lang=zh-CN] #config:not([hidden]) .profileCard')
    await expandProfile(page)
    await page.click('.currentProfile .edit')
    await page.fill('#name','未保存的草稿')
    await viaMore('[data-language=en]')
    await page.waitForSelector('#toast:not([hidden])')
    assert.match(await page.textContent('#toast'),/保存.*切换语言/)
    assert.equal(await page.inputValue('#name'),'未保存的草稿')
    assert(!await page.evaluate(()=>window.calls.includes('language')))
    assert.deepEqual(errors,[])
    await page.close()
    console.log(platform,width,'language settings, camera errors, navigation and drafts OK')
    return
  }
  if (process.env.LUMA_LIST_TEST) {
    const capture = async name => {
      await fits(name)
      if (width === 393)
        await page.screenshot({path: 'build/Luma-' + platform + '-' + name + '.png', animations: 'disabled'})
    }
    await go('nodes')
    const testButton = page.locator('#testAll')
    const assertIcon = async label => {
      assert.equal(await testButton.getAttribute('aria-label'), label)
      assert.equal((await testButton.textContent()).trim(), '')
      assert(await testButton.locator('svg').isVisible())
      const hitArea = await testButton.boundingBox()
      assert(hitArea.width >= 44 && hitArea.height >= 44)
      return testButton.locator('svg path').getAttribute('d')
    }
    const bolt = await assertIcon('测试全部节点延迟')
    await page.click('#testAll')
    assert.deepEqual(await page.evaluate(() => window.batchRequest), {action:'batch', id:'a', target:'inline'})
    await page.waitForSelector('#latencyReport[open] .latencyRow')
    assert.notEqual(await assertIcon('取消测速'), bolt)
    assert.equal(await page.locator('.latencyRow').count(), 3)
    assert.equal(await page.locator('#latencyProgress').evaluate(e => e.value), 1)
    await page.click('#testAll')
    await page.waitForSelector('#latencyReport', { state:'hidden' })
    assert.equal(await assertIcon('测试全部节点延迟'), bolt)
    await page.evaluate(() => {
      const names = ['香港 01', '东京 02', '新加坡 01', '洛杉矶 02', '法兰克福 01', '伦敦 03']
      const nodes = names.map(name => ({name, eligible:true, kind:'Trojan'}))
      const groups = ['默认线路', '广告过滤', 'AI 服务', 'Google', 'Telegram', '视频与音乐', '社交网络', '境外流量', '全球加速', '其他流量'].map((name,i) => ({
        name, kind:'Selector', selectable:true, current: i === 1 ? '默认线路' : names[i % names.length],
        nodes: i === 1 ? [{name:'默认线路',kind:'Selector'}, {name:'REJECT',kind:'Reject'}] : nodes,
      }))
      window.setLink('online', true, {nodeVersion:'list', groups, vpnRoute:'默认线路'})
    })
    await page.waitForSelector('.groupLine')
    assert.equal(await page.locator('.groupLine[aria-expanded=true]').count(), 1)
    await page.click('#testAll')
    await page.waitForSelector('#latencyProgress')
    assert.deepEqual(await page.evaluate(() => window.batchRequest), {action:'batch', id:'a', target:'all'})
    await page.evaluate(() => window.setLink('online',true, {batch: {
      all:true, running:false, total:6, fastest:'香港 01',
      times:{'香港 01':38,'东京 02':92,'新加坡 01':73,'洛杉矶 02':171,'法兰克福 01':246,'伦敦 03':-1},
    }}))
    await page.waitForSelector('#latencyProgress', {state:'hidden'})
    assert.equal(await assertIcon('测试全部节点延迟'), bolt)
    assert.match(await page.textContent('#latencyStatus'), /5 可用.*1 失败.*38 ms/)
    assert.equal(await page.locator('.groupLine .delayValue').nth(1).textContent(), '38 ms')
    await capture('groups')
    await page.click('#latencyReport summary')
    await page.waitForSelector('.latencyRow')
    assert.deepEqual(await page.locator('.latencyRow .delayValue').allTextContents(), ['38 ms','73 ms','92 ms','171 ms','246 ms','失败'])
    await page.click('#latencyReport summary')
    await page.waitForSelector('.node .test.fast')
    await fits('expanded group')
    await page.locator('.groupLine').first().click()
    assert(!await page.evaluate(() => window.calls.some(a => ['start','select','delay'].includes(a))))
    await page.evaluate(() => {
      const profiles = ['个人订阅','工作专线','亚洲优选','影音线路','全球网络','旅行备用','家庭网络','办公备用','很长的配置名称'.repeat(12)].map((name,i) => ({
        name,id:i === 0 ? 'a' : String(i), remote:true, port:7890, hours:0, updated:1780392000,
        usage: {download: [32,18,53,86,45,11,9,3,24][i]*2**30, total:(i%2 ? 200 : 100)*2**30, expire: i===2 ? Math.floor(Date.now()/1000)+3*86400 : 1924992000},
      }))
      window.setLink('idle',false,{groups:[],batch:null,profiles})
    })
    await go('config')
    await page.waitForSelector('.profileCard:nth-child(9)')
    const heights = await page.locator('.profileCard').evaluateAll(els => els.map(e => e.getBoundingClientRect().height))
    assert(heights.every(h => h >= 52 && h <= 76), heights.join(','))
    await capture('subscriptions')
    const second = page.locator('.profileCard').nth(1)
    const menu = page.locator('#profileMenu')
    const action = key => menu.locator('[data-action=' + key + ']')
    assert(await page.locator('.profileLine').evaluateAll(lines => lines.every(line => {
      const targets = [...line.querySelectorAll('button')].map(b => b.getBoundingClientRect())
      return targets.every((r, i) => r.height >= 44 && r.width >= 44 &&
        r.right <= innerWidth && (!i || r.left >= targets[i - 1].right - 1))
    })), 'separate tap targets for details, activation, refresh and more')
    await second.locator('.profileMore').tap()
    await menu.waitFor()
    assert.equal(await page.textContent('#profileMenuName'), '工作专线')
    assert.equal(await action('history').isVisible(), android)
    assert(await action('refresh').isVisible())
    assert(await menu.evaluate(d => d.scrollWidth <= d.clientWidth + 1 &&
      Math.abs(d.getBoundingClientRect().bottom - innerHeight) < 2))
    await capture('profile-menu')
    await action('compare').click()
    await page.waitForSelector('#compareDialog[open]')
    assert.equal(await page.inputValue('#compareB'), '1')
    await page.click('#compareDialog [data-dismiss]')
    const toggle = second.locator('.profileToggle')
    await toggle.scrollIntoViewIfNeeded()
    const touch = { pointerType: 'touch', isPrimary: true, clientX: 12, clientY: 10 }
    await toggle.dispatchEvent('pointerdown', touch)
    await toggle.dispatchEvent('pointermove', { ...touch, clientY: 34 })
    await page.waitForTimeout(550)
    assert(await menu.isHidden(), 'a scroll must not open the menu')
    if (browser.browserType().name() === 'chromium') {
      const session = await page.context().newCDPSession(page)
      const box = await toggle.boundingBox()
      const point = { x: box.x + box.width / 2, y: box.y + box.height / 2 }
      await session.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [point] })
      await menu.waitFor()
      await session.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
      await session.detach()
    } else {
      await toggle.dispatchEvent('pointerdown', touch)
      await menu.waitFor()
      await toggle.dispatchEvent('pointerup', touch)
    }
    assert(await action('remove').isVisible())
    if (android) assert(await page.evaluate(() => window.lumaBack()))
    else await menu.locator('[data-dismiss]').tap()
    assert.equal(await toggle.getAttribute('aria-expanded'), 'false')
    assert(!await page.evaluate(() => window.calls.some(a => ['refresh','activate','delete'].includes(a))))
    await page.evaluate(() => { window.holdRefresh = true })
    const refresh = second.locator('.profileRefresh')
    await refresh.tap()
    await second.locator('.profileRefresh.spinning:disabled').waitFor()
    await refresh.evaluate(btn => btn.click())
    assert.equal(await page.evaluate(() => window.calls.filter(a => a === 'refresh').length), 1)
    assert.equal(await page.evaluate(() => window.refreshID), '1')
    await page.evaluate(() => window.finishRefresh(true))
    await page.waitForFunction(() => document.querySelector('#toast').textContent === '订阅已更新')
    await second.locator('.profileMore').tap()
    await action('refresh').tap()
    await page.evaluate(() => window.finishRefresh(false))
    await page.waitForFunction(() => document.querySelector('#toast').textContent === '订阅已是最新')
    await refresh.tap()
    await page.evaluate(() => window.finishRefresh(null))
    await second.locator('.profileAlert').waitFor()
    assert.match(await page.textContent('#toast'), /保留原配置.*下载超时/)
    assert.equal(await page.textContent('.currentProfile strong'), '个人订阅')
    await refresh.tap()
    await page.evaluate(() => window.finishRefresh(true))
    await second.locator('.profileAlert').waitFor({ state: 'hidden' })
    assert.equal(await page.locator('.profileDetails:visible').count(), 0)
    await expandProfile(page)
    await page.waitForSelector('.currentProfile .versionBtn')
    await page.locator('.profileToggle').last().click()
    assert.equal(await page.locator('.profileDetails:visible').count(),1)
    await fits('long profile')
    await page.locator('.activate').first().click()
    await page.waitForFunction(() => document.querySelector('.currentProfile strong').textContent === '工作专线')
    assert.deepEqual(errors, [])
    assert.deepEqual(await page.evaluate(() => window.unhandled), [])
    await page.close()
    console.log(platform, width, height, 'all-node latency and compact lists OK')
    return
  }
  if (process.env.LUMA_IMPORT_TEST) {
    await page.evaluate(()=>{ window.importCheck = true })
    await go('config')
    await page.click('#newProfile')
    assert.equal(await page.locator('[data-source=setupManual],#addEndpoint').count(),0)
    await page.click('[data-source=setupLink]')
    assert.equal(await page.getAttribute('#url','type'),'text')
    for (const field of ['#manualLink','#url']) {
      assert.equal(await page.locator(field).evaluate(el=>getComputedStyle(el).webkitTextSecurity || 'none'),'none')
      assert.equal(await page.getAttribute(field,'autocomplete'),'off')
    }
    await page.fill('#manualLink',JSON.stringify({type:'trojan',server:'private.invalid',server_port:443,password:'my-secret'}))
    await page.waitForSelector('#confirmLink:enabled')
    assert.match(await page.textContent('#incomingHost'),/sing-box JSON.*1 个节点/)
    assert.doesNotMatch(await page.innerText('#incomingDialog'),/my-secret|private.invalid/)
    assert(await page.locator('#incomingDialog').evaluate(d=>d.scrollWidth<=d.clientWidth+1))
    assert.equal(await page.inputValue('#importTarget'),'a')
    assert.match(await page.textContent('#confirmLink'),/添加 1 个节点/)
    if (width===393 || width===320) await page.screenshot({path:'build/Luma-append-'+platform+'-'+width+'.png',animations:'disabled'})
    await page.selectOption('#importTarget','b')
    await page.waitForFunction(()=>document.querySelector('#incomingHost').textContent==='节点已存在')
    assert.equal(await page.textContent('#confirmLink'),'完成')
    await page.click('#confirmLink')
    assert(!await page.evaluate(()=>window.appendRequest))
    const beforeCancel = await page.evaluate(()=> {
      window.cancelCamera = true
      return window.calls.length
    })
    for (let i = 0; i < 2; i++) {
      await page.click('#quickScan')
      await page.waitForFunction(()=> !qrPending)
      assert(await page.isVisible('#quickScan'))
      assert.equal(await page.locator('dialog[open]').count(),0)
    }
    const actions = await page.evaluate(index=> {
      window.cancelCamera = false
      return window.calls.slice(index)
    },beforeCancel)
    assert.equal(actions.filter(a=>a==='scanQR').length,2)
    assert(!actions.some(a=>['add','save','appendNodes','download','previewImport'].includes(a)))
    const grid = await require('./qr-grid.cjs')(page, false)
    // Exercise the real photo decoder on WebKit and the rotated, square YUV
    // camera format on Android, with the same two distinct test symbols.
    await page.evaluate(src => {
      receiveQR(async ticket => {
        if (!window.lumaDecodeQR) return scanCode(src, ticket)
        const img = new Image()
        img.src = src
        await img.decode()
        const canvas = document.createElement('canvas')
        const side = canvas.width = canvas.height = img.width
        const ctx = canvas.getContext('2d')
        ctx.drawImage(img,0,0)
        const rgba = ctx.getImageData(0,0,side,side).data
        let gray = ''
        for (let i=0;i<rgba.length;i+=4) gray += String.fromCharCode(rgba[i])
        return window.lumaDecodeQR(btoa(gray),side,90)
      })
    },grid)
    await page.waitForSelector('#qrChoices[open]')
    assert.deepEqual(await page.locator('.qrOptionText small').allTextContents(),android?['右上','右下']:['左上','右上'])
    await page.click('#qrChoices [data-dismiss]')
    await page.waitForFunction(()=>!qrPending)
    const choiceStart = await page.evaluate(()=> {
      window.cameraCodes=[
        {code:'trojan://my-secret@example.org:443#Tokyo',x:0.5,y:0.78},
        {code:'https://sub.example.org/b?token=private-b',x:0.75,y:0.24},
        {code:'https://sub.example.org/a?token=private-a',x:0.22,y:0.24},
        {code:'https://sub.example.org/a?token=private-a',x:0.15,y:0.8},
      ]
      return window.calls.length
    })
    await page.click('#quickScan')
    await page.waitForSelector('#qrChoices[open]')
    assert.equal(await page.locator('.qrOption').count(),3)
    assert.doesNotMatch(await page.locator('#qrChoices').evaluate(el=>el.outerHTML),/private-|my-secret|token=|Tokyo/)
    assert(await page.locator('#qrChoices').evaluate(el=>el.scrollWidth<=el.clientWidth+1))
    if (width===393) await page.screenshot({path:'build/QR-choices-'+platform+'.png',animations:'disabled'})
    assert(await page.evaluate(()=>window.lumaBack()))
    await page.waitForFunction(()=>!qrPending)
    assert(!await page.evaluate(index=>window.calls.slice(index).some(a=>['parseImport','add','save','download','appendNodes'].includes(a)),choiceStart))
    await page.click('#quickScan')
    await page.locator(height>500?'.qrPin':'.qrOption').nth(1).click()
    await page.waitForSelector('#confirmLink:enabled')
    assert.equal(await page.evaluate(()=>window.scanned),'https://sub.example.org/b?token=private-b')
    await page.click('#incomingDialog [data-dismiss]')
    await page.waitForFunction(()=>!qrPending)
    await page.click('#quickScan')
    await page.locator('.qrOption').nth(2).click()
    await page.waitForSelector('#confirmLink:enabled')
    assert.equal(await page.evaluate(()=>window.scanned),'trojan://my-secret@example.org:443#Tokyo')
    await page.evaluate(()=>{delete window.cameraCodes})
    assert(await page.isHidden('#manualSource'))
    assert.equal(await page.inputValue('#importTarget'),'a')
    await page.click('#confirmLink')
    await page.waitForSelector('#incomingDialog',{state:'hidden'})
    assert.deepEqual(await page.evaluate(()=>window.appendRequest),{action:'appendNodes',id:'a',revision:7,value:'converted-node'})
    assert(await page.isHidden('#editor'))
    await page.click('#newProfile')
    await page.click('[data-source=setupLink]')
    assert.equal(await page.inputValue('#manualLink'),'')
    const node='trojan://my-secret@example.org:443?allowInsecure=1#Tokyo'
    await page.fill('#manualLink',node)
    assert.equal(await page.inputValue('#manualLink'),node)
    await page.waitForSelector('#confirmLink:enabled')
    await page.selectOption('#importTarget','')
    await page.waitForSelector('#confirmLink:enabled')
    await page.click('#confirmLink')
    await page.waitForSelector('#profilePreview[data-phase=ready]')
    assert.equal(await page.inputValue('#url'),'')
    assert.equal(await page.inputValue('#name'),'Tokyo')
    assert.match(await page.textContent('#reviewInfo'),/1 个节点会跳过证书验证/)
    assert.equal(await page.inputValue('#yaml'),'converted-node')
    assert.equal(await page.inputValue('#reviewName input'), 'Tokyo')
    await page.fill('#reviewName input','Tokyo Office')
    assert(!await page.evaluate(()=>window.calls.some(c=>['start','download','delay','add','save','select'].includes(c))))
    await page.click('#save')
    await page.waitForFunction(()=>window.saveRequest?.profile.yaml==='converted-node')
    assert.equal(await page.evaluate(()=>window.saveRequest.profile.name),'Tokyo Office')
    assert.equal(await page.evaluate(()=>window.saveRequest.profile.url),'')
    assert.deepEqual(errors,[])
    await page.close()
    console.log(platform,width,'paste, destination, duplicate, scan to subscription and separate profile OK')
    return
  }
  if (process.env.LUMA_PLATFORM_TEST) {
    const request = () => page.evaluate(()=>window.lumaReceive('luma://quick/route'))
    const picker = page.locator('#routePicker')
    if (android) {
      await viaMore('[data-page=preferences]')
      for(const [key, label] of [['added','已添加'],['present','已在系统'],['cancelled','已取消'],['manual','下拉系统']]) {
        await page.evaluate(v=>{window.tileResult=v},key)
        await page.click('#quickTile')
        await page.waitForFunction(v=>document.querySelector('#tileHint').textContent.includes(v),label)
        assert(await page.locator('#quickTile').evaluate(b=>b.scrollWidth<=b.clientWidth+1))
      }
      if(width===393) await page.screenshot({path:'build/Luma-tile-android.png'})
      await go('home')
    } else {
      assert(await page.isHidden('#quickTile'))
      const count = await page.evaluate(()=>{
        const n=window.calls.filter(v=>v==='state').length
        for(let i=0;i<8;i++) window.lumaVPNChanged()
        return n
      })
      await page.waitForFunction(n=>window.calls.filter(v=>v==='state').length>n,count)
      assert.equal(await page.evaluate(()=>window.calls.filter(v=>v==='state').length),count+1)
    }
    await request()
    await page.waitForFunction(()=>document.querySelector('#toast').textContent.includes('连接后即可'))
    assert(!await picker.isVisible())
    await page.evaluate(()=>{
      window.lumaVisibility(false)
      window.setLink('online',true,{nodeVersion:'v24',vpnRoute:'默认线路',groups:[
        {name:'默认线路',kind:'Selector',current:'Tokyo',selectable:true,nodes:[
          {name:'Tokyo',eligible:true,kind:'Trojan'},{name:'Singapore',eligible:true,kind:'Trojan'},
          {name:'DIRECT',eligible:true,kind:'Direct'}]}
      ]})
    })
    await request()
    assert(!await picker.isVisible())
    await page.evaluate(()=>window.lumaVisibility(true))
    await picker.waitFor()
    assert.deepEqual(await picker.locator('strong').allTextContents(),['Tokyo','Singapore'])
    assert(!await page.evaluate(()=>window.calls.some(a=>['start','stop','select','diagnose','delay','download'].includes(a))))
    if (width===393) await page.screenshot({path:'build/Luma-switch-'+platform+'.png',animations:'disabled'})
    await page.evaluate(()=>window.lumaVisibility(false))
    await picker.waitFor({state:'hidden'})
    await request()
    await page.evaluate(()=>window.lumaVisibility(true))
    await picker.waitFor()
    await page.evaluate(()=>window.setLink('offline',true,{linkDown:true}))
    await picker.waitFor({state:'hidden'})
    await page.evaluate(()=>window.setLink('online',true,{linkDown:false,nodeVersion:'v25'}))
    await page.waitForFunction(()=>state.nodeVersion==='v25')
    await request()
    await picker.waitFor()
    await picker.locator('button:has-text("Singapore")').click()
    await picker.waitFor({state:'hidden'})
    assert.equal(await page.evaluate(()=>window.selectedRequest.nodeVersion),'v25')
    assert.equal(await page.evaluate(()=>window.selectedRequest.value),'Singapore')
    assert.deepEqual(errors,[])
    await page.close()
    console.log(platform,width,'native shortcut, resume, stale route and switch OK')
    return
  }
  if (process.env.LUMA_BETA20_TEST) {
    await page.evaluate(() => {
      window.draftFixture = {token:'initial',profile:{name:'常用配置',yaml:'',port:7890},
        form:{index:-1,op:'apply',fields:{name:'新加坡 · 日常',server:'example.org',type:'trojan',port:'443',password:'fixture-only'}}}
      window.setLink('idle',false,{drafts:{mode:'on',pending:true},theme:window.LumaNative ? 'dark' : 'light'})
    })
    await go('config')
    await page.click('#recoverDraft')
    await page.waitForSelector('#nodePassword')
    assert.equal(await page.inputValue('#nodePassword'),'fixture-only')
    assert.equal(await page.getAttribute('#nodePassword','type'),'password')
    assert.equal(await page.inputValue('#name'),'常用配置')
    assert.equal(await page.inputValue('#yaml'),'')
    const fits = () => page.evaluate(() => [...document.querySelectorAll('#nodeWorkshop,#nodeForm,#formActions,#extraFields')]
      .every(el=>el.scrollWidth<=el.clientWidth+1))
    assert(await fits())
    if(width===393) await page.screenshot({path:'build/Luma-node-'+platform+'.png',animations:'disabled'})
    await page.fill('#nodePort','8443')
    await page.waitForFunction(() => window.draftFixture?.form?.fields.port==='8443')
    await page.click('#testNode')
    await page.waitForSelector('#workResult.workSuccess')
    assert.match(await page.textContent('#workResult'),/42 ms/)
    await page.click('#nodeExtraOptions summary')
    assert(await fits())
    await page.click('#applyNode')
    await page.waitForSelector('#nodeWorkshop',{state:'hidden'})
    await page.waitForFunction(() => window.draftFixture && !window.draftFixture.form && window.draftFixture.profile.yaml==='proxies: []')
    await page.click('#cancelEdit')
    await page.click('#dropDraft')
    await page.waitForFunction(() => !window.draftFixture)
    assert(!await page.evaluate(() => window.calls.some(a=>['add','save','download','start'].includes(a))))
    assert.deepEqual(errors,[])
    await page.close()
    console.log(platform,width,'recovery, form, explicit probe and discard OK')
    return
  }
  if (process.env.LUMA_EDITOR_TEST) {
    await go('config')
    await page.click('#newProfile')
    await page.click('[data-source=setupLink]')
    await page.click('#setupManual')
    await page.waitForSelector('#editor')
    const source = ['proxies:', '  - name: Tokyo', '    type: trojan', '    server: example.org',
      '    port: wrong', '    password: example', 'rules:', '  - MATCH,Tokyo'].join('\n')
    const failure = { error: '内核校验失败', issue: { code: 'port', field: 'port', section: 'proxies', item: 1, line: 5 } }
    await page.fill('#name', '旅行线路')
    await page.fill('#yaml', source)
    await page.evaluate(e => { window.previewError = e }, failure)
    await page.click('#checkDraft')
    await page.waitForSelector('#editorFeedback[data-state=error]')
    await page.waitForSelector('#lineNumbers .badLine')
    assert.match(await page.textContent('#feedbackTitle'), /第 5 行.*port/)
    assert.equal(await page.inputValue('#yaml'), source)
    assert(!await page.evaluate(() => window.calls.some(a => ['add','save','download','start'].includes(a))))
    assert(await page.evaluate(() => [...document.querySelectorAll('#editor, .codeFrame, .codeFooter, .editorLayout, #editorFeedback')].every(el => el.scrollWidth <= el.clientWidth+1)))
    assert(await page.evaluate(() => document.querySelector('#locateIssue').getBoundingClientRect().bottom <=
      document.querySelector('nav').getBoundingClientRect().top), 'navigation must not obscure the jump button')
    if (width === 393) {
      if (android) {
        await page.evaluate(() => window.setLink('idle', false, {theme:'dark'}))
        await page.waitForSelector('html.dark')
      }
      await page.screenshot({ path: 'build/Luma-editor-' + platform + '.png', animations:'disabled' })
    }
    await page.click('#wrapDraft')
    assert(await page.isHidden('#lineNumbers'))
    assert.equal(await page.inputValue('#yaml'), source)
    await page.click('#locateIssue')
    assert(await page.isVisible('#lineNumbers'))
    const selected = () => page.evaluate(() => {
      const area = document.querySelector('#yaml')
      return area.value.slice(area.selectionStart, area.selectionEnd)
    })
    assert.equal(await selected(), '    port: wrong')
    await page.locator('#yaml').evaluate((el, doc) => {
      el.value = '# Line\n'.repeat(5000) + doc
      el.dispatchEvent(new Event('input', { bubbles: true }))
    }, source)
    assert(await page.isHidden('#editorFeedback'))
    await page.evaluate(() => { window.previewError.issue.line = 5005 })
    await page.click('#checkDraft')
    await page.click('#locateIssue')
    assert.equal(await selected(), '    port: wrong')
    await page.waitForFunction(() => document.querySelector('#lineNumbers .badLine')?.textContent === '5005')
    assert(await page.locator('#lineNumbers div').count() < 35)
    await page.evaluate(() => { window.previewError = null; window.holdPreview = true })
    await page.click('#checkDraft')
    await page.waitForFunction(() => window.finishPreview !== undefined)
    await page.fill('#yaml', source.replace('wrong','443'))
    await page.evaluate(() => { window.holdPreview = false; window.finishPreview() })
    assert(await page.isHidden('#editorFeedback'))
    await page.click('#checkDraft')
    await page.waitForSelector('#editorFeedback[data-state=valid]')
    await page.click('#cancelEdit')
    await page.click('#dropDraft')
    // A failed guided import must offer the same repair as the full editor.
    await page.evaluate(() => { window.previewError = {error: 'YAML', issue: {code: 'tab', line: 1}} })
    await page.click('#newProfile')
    await page.click('[data-source=setupFile]')
    await page.waitForSelector('#profilePreview[data-phase=error]')
    assert.match(await page.textContent('#reviewInfo'), /第 1 行.*Tab/)
    assert(await page.isHidden('#saveStart'))
    await page.click('#editRaw')
    await page.click('#locateIssue')
    assert.equal(await selected(), 'QR-local')
    await page.click('#cancelEdit')
    await page.click('#dropDraft')
    await page.evaluate(() => window.issue())
    await go('nodes')
    await page.locator('.editNode').first().click()
    await page.waitForSelector('#labelDialog[open]')
    await page.fill('#nodeAlias','主力线路')
    await page.fill('#nodeNote','适合视频会议')
    assert.equal(await page.textContent('#aliasCount'), '4 / 48')
    assert.equal(await page.textContent('#noteCount'), '6 / 200')
    assert(await page.locator('#labelDialog').evaluate(el => el.scrollWidth <= el.clientWidth + 1))
    if (width === 393) await page.screenshot({path: 'build/Luma-label-' + platform + '.png'})
    await page.click('#labelDialog [data-dismiss]')
    assert.deepEqual(errors, [])
    await page.close()
    console.log(platform, width, 'editor, local validation, stale response and line navigation OK')
    return
  }
  if (process.env.LUMA_GLASS_TEST) {
    if (android) {
      assert(await page.locator('body:not(.iosGlass)').count())
      await go('nodes')
      assert.deepEqual(errors, [])
      await page.close()
      console.log(platform, width, 'standard navigation OK')
      return
    }
    const nav = page.locator('.iosGlass nav')
    const tabs = nav.locator('button')
    const center = async i => {
      const b = await tabs.nth(i).boundingBox()
      return [b.x + b.width / 2, b.y + b.height / 2]
    }
    const lens = async (i) => {
      await page.waitForFunction(i => {
        const bar = document.querySelector('nav')
        const button = bar.children[i]
        const style = getComputedStyle(bar, '::before')
        const offset = new DOMMatrixReadOnly(style.transform).m41
        return button.classList.contains('lensTarget') &&
          Math.abs(offset - (button.getBoundingClientRect().left - bar.getBoundingClientRect().left)) < 1
      }, i)
    }
    const drag = async (start, end, finish = true) => {
      await page.mouse.move(...await center(start))
      await page.mouse.down()
      await page.mouse.move(...await center(end), {steps: 9})
      assert(await nav.evaluate(el => el.classList.contains('sliding')))
      if (finish) await page.mouse.up()
    }
    await lens(0)
    assert(await page.locator('aside').evaluate(el => {
      const css = getComputedStyle(el)
      return /blur/.test(css.backdropFilter || css.webkitBackdropFilter)
    }))
    await page.touchscreen.tap(...await center(1))
    await lens(1)
    assert(await page.isVisible('#nodes'))
    await drag(1, 2, false)
    assert(await page.isVisible('#nodes') && await page.isHidden('#config'))
    await lens(2)
    await page.mouse.up()
    await lens(2)
    assert(await page.isVisible('#config'))
    await expandProfile(page)
    await page.click('.currentProfile .edit')
    await page.fill('#name', '草稿内容')
    await drag(2, 0)
    await page.waitForSelector('#leaveEditor[open]')
    await page.click('#keepEditing')
    await lens(2)
    assert.equal(await page.inputValue('#name'), '草稿内容')
    await drag(2, 0)
    await page.click('#dropDraft')
    await lens(0)
    await drag(0, 3)
    await page.waitForSelector('#moreSheet[open]')
    await lens(3)
    await page.click('#moreSheet [data-dismiss]')
    await lens(0)
    await viaMore('[data-page=streams]')
    await lens(3)
    await go('home')
    await lens(0)
    await drag(0, 2, false)
    const [x, y] = await center(2)
    await page.mouse.move(x, y - 90)
    await page.mouse.up()
    await lens(0)
    assert(await page.isVisible('#home'))
    await drag(0, 1, false)
    await page.evaluate(() => window.lumaVisibility(false))
    await page.mouse.up()
    await page.evaluate(() => window.lumaVisibility(true))
    await lens(0)
    assert(await page.isVisible('#home'))
    if (browser.browserType().name() === 'chromium') {
      const client = await page.context().newCDPSession(page)
      const touch = async (type, i) => {
        const [x, y] = await center(i)
        await client.send('Input.dispatchTouchEvent', {
          type, touchPoints: type === 'touchEnd' || type === 'touchCancel' ? [] : [{x, y}]
        })
      }
      await touch('touchStart', 0)
      await touch('touchMove', 1)
      await touch('touchMove', 2)
      await lens(2)
      await touch('touchCancel', 2)
      await lens(0)
      await touch('touchStart', 0)
      await touch('touchMove', 1)
      await touch('touchMove', 2)
      await touch('touchEnd', 2)
      await lens(2)
      assert(await page.isVisible('#config'))
      await go('home')
      await lens(0)
      await client.detach()
    }
    await page.emulateMedia({reducedMotion:'reduce'})
    assert.equal(await nav.evaluate(el => getComputedStyle(el,'::before').transitionDuration), '0s')
    await drag(0, 2, false)
    await lens(0)
    await page.mouse.up()
    await lens(2)
    await page.evaluate(() => window.setLink('idle', false, {theme:'dark'}))
    await page.waitForSelector('html.dark')
    await go('home')
    await lens(0)
    if (width === 393)
      await page.screenshot({path: 'build/iOS-dark-' + browser.browserType().name() + '.png'})
    await page.setViewportSize({width: 1024, height: 768})
    await page.waitForSelector('#moreButton', {state:'hidden'})
    assert.equal(await nav.evaluate(el => getComputedStyle(el,'::before').content), 'none')
    await go('config')
    await page.setViewportSize({width, height})
    await page.waitForSelector('#moreButton')
    await lens(2)
    await checkTabs(['首页', '节点', '订阅', '更多'])
    assert.deepEqual(errors, [])
    assert.deepEqual(await page.evaluate(() => window.unhandled), [])
    await page.close()
    console.log(platform, width, height, 'glass slide, draft, cancel, More, reduced motion and resize OK')
    return
  }
  if (process.env.LUMA_STORE_TEST) {
    const simulate = async (phase, running, extra = {}) =>
      page.evaluate(([phase, running, extra]) => window.setLink(phase, running, extra), [phase, running, extra])
    const waitText = (selector, value) =>
      page.waitForFunction(([sel, v]) => document.querySelector(sel).textContent === v, [selector, value])
    const capture = async (name) => {
      assert(await page.evaluate(() => {
        const controls = ['#hero', '#switch', '#vpnDetail', '#powerText', '#vpnScope']
        return controls.every(sel => {
          const el = document.querySelector(sel), rect = el.getBoundingClientRect()
          return el.scrollWidth <= el.clientWidth + 1 && rect.left >= -1 && rect.right <= innerWidth + 1
        })
      }), [name, width].join(' '))
      if (width === 320 || width === 393)
        await page.screenshot({path:'build/Luma-ui-' + platform + '-' + name + '-' + width + '.png', animations:'disabled'})
    }
    await simulate('idle', false, {store:true, guard:true, vpnIssue:'missing', sample:true, name:'直连示例', mode:'rule', profiles:[{id:'a',name:'直连示例'}]})
    await waitText('#powerText','导入配置')
    assert(await page.isHidden('#vpnOptions'))
    await capture('import')
    await page.click('#setupLink')
    assert(await page.isVisible('#incomingDialog'))
    assert(await page.isDisabled('#confirmLink'))
    await page.click('#ignoreLink')
    if (android) await page.click('#setupImage')
    else {
      const chooser = page.waitForEvent('filechooser')
      await page.click('#setupImage')
      await (await chooser).setFiles({
        name: 'code.gif', mimeType: 'image/gif',
        buffer: Buffer.from(require('./qr-fixture.cjs').split(',')[1], 'base64'),
      })
    }
    await page.waitForSelector('#qrDialog[open]')
    await page.click('#qrDialog [data-dismiss]')
    await go('home')
    await page.evaluate(()=>{ window.cancelCamera=true })
    await page.click('#setupScan')
    await page.waitForFunction(()=> !qrPending)
    assert(await page.isVisible('#setupScan'))
    assert(await page.isHidden('#config'))
    await page.evaluate(()=>{
      window.cancelCamera=false
      window.cameraCodes=['https://first.example/a','https://second.example/b']
    })
    await page.click('#setupScan')
    await page.waitForSelector('#qrChoices[open]')
    assert(await page.isHidden('#qrMap'))
    await page.click('#qrChoices [data-dismiss]')
    await page.waitForFunction(()=> !qrPending)
    assert(await page.isVisible('#setupScan'))
    assert(await page.isHidden('#config'))
    await page.evaluate(()=>{ delete window.cameraCodes })
    await page.click('#setupScan')
    await page.waitForSelector('#qrDialog[open]')
    await page.click('#qrDialog [data-dismiss]')
    await go('home')
    assert(await page.isDisabled('[data-mode=direct]'))
    assert(await page.isDisabled('#guard'))
    await viaMore('#netActions')
    await waitText('#actToggle span','导入配置')
    await page.click('#networkDialog [data-dismiss]')
    await page.click('#setupLink')
    await page.click('#setupManual')
    await page.waitForSelector('#editor:not([hidden])')
    assert.equal(await page.inputValue('#yaml'),'')
    assert(!(await page.evaluate(() => window.calls)).some(v => ['start','geoPlan','download'].includes(v)))
    await page.click('#cancelEdit')
    await page.click('[data-page=home]')
    await page.click('#setupFile')
    await page.waitForSelector('#profilePreview[data-phase=ready]')
    assert.equal(await page.inputValue('#url'), '')
    assert.equal(await page.evaluate(() => window.calls.includes('download')), false)
    await page.click('#cancelEdit')
    await page.click('#sourceDialog [data-dismiss]')
    await go('home')
    await page.evaluate(() => { window.checkPaste = true })
    const paste = async () => {
      await page.click('#setupLink')
      await page.fill('#manualLink','https://example.org/fixture?token=private')
      await page.waitForSelector('#confirmLink:enabled')
      assert.equal(await page.textContent('#incomingHost'), 'example.org')
      assert(!/private/.test(await page.innerText('#incomingDialog')))
      assert.match(await page.textContent('#incomingHint'), /相同订阅/)
    }
    await paste()
    await page.fill('#manualLink','https://slow.example/old')
    await page.waitForFunction(() => !!window.finishCheck)
    await page.fill('#manualLink','http://invalid')
    await page.evaluate(() => window.finishCheck())
    assert(await page.isDisabled('#confirmLink'))
    await waitText('#incomingHint','请输入 HTTPS 地址')
    assert.equal(await page.evaluate(() => window.calls.includes('download')), false)
    await page.fill('#manualLink','https://example.org/fixture')
    await page.evaluate(() => { window.failFetch = true })
    await page.click('#confirmLink')
    await page.waitForSelector('#reviewRetry')
    assert(await page.isHidden('#reviewNodes'))
    await page.evaluate(() => {
      window.failFetch = false
      window.previewError = {error:'加密线路校验失败',issue:{code:'wireguard',section:'proxies',item:5,line:99,field:'type'}}
    })
    await page.click('#reviewRetry')
    await waitText('#profileCheckResult','可导入 18 个节点')
    assert(await page.isHidden('#saveStart') && await page.isHidden('#save'))
    await page.waitForSelector('#reviewNodes')
    assert.match(await page.textContent('#reviewInfo'),/第 99 行.*WireGuard.*7 个节点会跳过证书验证.*跳过 2 个节点/)
    assert.match(await page.textContent('#reviewNodes'),/18 个节点/)
    assert.equal(await page.inputValue('#yaml'),'Fixture YAML')
    assert.equal(await page.inputValue('#url'),'https://example.org/fixture')
    await page.click('#reviewNodes')
    await page.waitForSelector('#profilePreview[data-phase=ready]')
    assert(await page.isHidden('#reviewNodes'))
    assert.match(await page.textContent('#reviewInfo'),/7 个节点会跳过证书验证.*本地配置.*订阅更新/)
    assert.equal(await page.inputValue('#url'),'')
    assert.equal(await page.inputValue('#hours'),'0')
    assert.equal(await page.inputValue('#yaml'),'Only validated nodes')
    assert(await page.isVisible('#save'))
    assert.equal(await page.evaluate(() => window.calls.includes('add')), false)
    await page.evaluate(() => { window.previewError = null })
    await page.click('#cancelEdit')
    await page.click('#sourceDialog [data-dismiss]')
    await go('home')
    await page.evaluate(() => { window.badProfile = false; window.holdDownload = true })
    await paste()
    await page.click('#confirmLink')
    await page.waitForFunction(() => !!window.finishDownload)
    await page.click('#cancelEdit')
    await page.click('#sourceDialog [data-dismiss]')
    await go('home')
    await page.evaluate(() => { window.holdDownload = false; window.beforePaste = window.calls.length })
    await paste()
    await page.click('#confirmLink')
    await page.waitForSelector('#profilePreview[data-phase=ready]')
    await page.evaluate(() => window.finishDownload())
    assert.equal(await page.inputValue('#yaml'), 'Fixture YAML')
    assert.match(await page.textContent('#profileCheckResult'), /3 个节点/)
    assert(!/private/.test(await page.innerText('#editor')))
    assert(await page.isHidden('#yaml'))
    if (height > 400) assert(await page.evaluate(() => {
      const cta = document.querySelector('#saveStart').getBoundingClientRect()
      return cta.top >= 0 && cta.height >= 44 && cta.bottom <= document.querySelector('nav').getBoundingClientRect().top
    }), 'save without scrolling')
    await capture('preview')
    await page.click('#saveStart')
    await page.waitForSelector('#startNotice button')
    assert.equal(await page.evaluate(() => window.saveRequest.useAfterSave), true)
    assert.deepEqual(await page.evaluate(() => window.calls.slice(window.beforePaste)
      .filter(v => ['download','previewImport','add','geoPlan','start'].includes(v))),
      ['download','previewImport','add','geoPlan','start'])
    await page.evaluate(() => { window.allowStart = true })
    await page.click('#startNotice button')
    await waitText('#status','VPN 已连接')
    assert(await page.isHidden('#toast'))
    assert.equal(await page.evaluate(() => window.calls.filter(v => v === 'add').length), 1)
    await simulate('idle', false, {sample:false, vpnIssue:'route',name:'个人订阅'})
    await waitText('#powerText','检查配置')
    assert((await page.textContent('#vpnScope')).includes('MATCH'))
    await page.click('#switch')
    await page.waitForSelector('#library:not([hidden])')
    await page.click('[data-page=home]')
    await simulate('idle', false, {vpnIssue:''})
    await waitText('#powerText','连接 VPN')
    await simulate('connecting', false)
    await waitText('#status','连接中')
    assert(await page.isDisabled('#switch'))
    await waitText('#routeValue','个人订阅')
    await simulate('online', true, {vpnRoute:'日常线路',hasDNS:true,nodeVersion:'v1',favorites:['HK 02'],
      batch:{group:'日常线路', times:{'Tokyo 01':58}, total:1}, groups:[
      {name:'其他组',current:'Other',selectable:true,nodes:[{name:'Other',eligible:true}]},
      {name:'日常线路',kind:'Selector',current:'Tokyo 01',selectable:true,nodes:[
        {name:'Tokyo 01',kind:'Trojan',eligible:true},{name:'Singapore 03',kind:'Trojan',eligible:true},
        {name:'HK 02',kind:'Trojan',eligible:true},{name:'DIRECT',kind:'Direct'},
        {name:'Other group',kind:'Selector'},{name:'REJECT',kind:'Reject'}]}
    ]})
    await waitText('#status','VPN 已连接')
    await waitText('#powerText','断开 VPN')
    assert((await page.textContent('#vpnPolicy')).includes('阻止内核直连'))
    assert((await page.textContent('#vpnScope')).includes('不代表远端可用'))
    assert.equal(await page.textContent('#routeValue'),'Tokyo 01')
    await capture('connected')
    assert(await page.isHidden('#setupActions'))
    assert(await page.isHidden('#openPrivacy'))
    await page.click('#moreButton')
    assert.equal(await page.locator('#morePages button:visible').count(), android ? 4 : 2)
    assert(await page.locator('#moreSheet').evaluate(el => el.scrollWidth <= el.clientWidth + 1 && el.offsetHeight <= innerHeight))
    await capture('more')
    assert.equal(await page.getAttribute('#moreButton', 'aria-expanded'), 'true')
    assert(await page.evaluate(() => window.lumaBack()))
    assert(await page.isHidden('#moreSheet'))
    await page.waitForSelector('#moreButton[aria-expanded=false]')
    if (width <= 850) {
      assert(await page.isHidden('[data-mode=direct]'))
      await page.click('#modeToggle')
      assert(await page.isVisible('[data-mode=rule]') && await page.isHidden('[data-mode=direct]'))
      await page.click('#modeToggle')
      await viaMore('#customize')
      await page.check('#pinModes')
      await page.click('#saveLayout')
      await page.waitForSelector('#modes.pinned')
      assert(await page.isHidden('#modeToggle'))
      assert(await page.isVisible('[data-mode=rule]') && await page.isHidden('[data-mode=direct]'))
      await viaMore('#customize')
      await page.uncheck('#pinModes')
      await page.click('#saveLayout')
      await page.waitForSelector('#modeToggle')
      await page.click('#expandChart')
      assert(await page.isVisible('#plot'))
      await page.click('#expandChart')
      assert(await page.isHidden('#plot'))
      await page.evaluate(() => { document.querySelector('main').scrollTop = 0; window.scrollTo(0,0) })
    }
    const choices = page.locator('#pickerList button')
    await page.click('#dashRoute')
    await page.waitForSelector('#routePicker[open]')
    assert.deepEqual(await choices.locator('strong').allTextContents(), ['Tokyo 01','HK 02','Singapore 03'])
    assert(await choices.first().isDisabled())
    assert.equal(await page.evaluate(() => window.calls.some(v => ['delay','diagnose','select'].includes(v))), false)
    assert.match(await choices.first().innerText(), /58 ms/)
    await capture('picker')
    await page.evaluate(() => { window.failSwitch = true })
    await choices.nth(1).click()
    await page.waitForFunction(() => document.querySelector('#pickerMessage').textContent.includes('未完成'))
    assert.equal(await page.textContent('#routeValue'),'Tokyo 01')
    assert(await page.isVisible('#routePicker'))
    await page.evaluate(() => { window.failSwitch = false })
    await choices.nth(1).click()
    await waitText('#routeValue','HK 02')
    assert(await page.isVisible('#home') && await page.isHidden('#routePicker'))
    assert.equal(await page.evaluate(() => window.selectedRequest.group), '日常线路')
    assert.equal(await page.evaluate(() => window.selectedRequest.nodeVersion), 'v1')
    await page.click('#health')
    await page.click('#runDiagnosis')
    await page.waitForSelector('#diagnosisAction')
    assert(await page.locator('#diagnosisAction').evaluate(b => {
      const r = b.getBoundingClientRect(), box = b.closest('#healthScroll').getBoundingClientRect()
      return r.top >= box.top - 1 && r.bottom <= box.bottom + 1
    }), 'diagnosis remedy immediately visible')
    await page.click('#healthDialog [data-dismiss]')
    await page.waitForSelector('#routeWarning')
    await capture('recovery')
    await page.evaluate(() => { window.testOK = true })
    await page.click('#retryDiagnosis')
    await page.waitForSelector('#diagnosisResult')
    assert(await page.isHidden('#routeWarning'))
    await page.click('#healthDialog [data-dismiss]')
    assert.match(await page.textContent('#routeQuality'), /检测通过/)
    await page.evaluate(() => { window.testOK = false })
    await page.click('#health')
    await page.click('#runDiagnosis')
    await page.click('#diagnosisAction')
    await page.waitForSelector('#routePicker')
    await choices.filter({hasText:'Tokyo 01'}).click()
    await waitText('#routeValue','Tokyo 01')
    assert(await page.isHidden('#routeWarning'))
    assert.equal(await page.textContent('#routeAction'), '切换节点')
    await page.click('#dashRoute')
    await simulate('online', true, {nodeVersion:'v2'})
    await page.waitForSelector('#routePicker',{state:'hidden'})
    await page.click('#dashRoute')
    await page.click('#allNodes')
    await page.waitForSelector('#nodes:not([hidden])')
    assert(!(await page.innerText('#nodes')).includes('undefined'))
    assert.equal(await page.textContent('#routeAction'), '切换节点')
    assert(await page.isHidden('#regionFilter'))
    await page.click('#nodeOptions')
    await page.selectOption('#regionFilter', 'JP')
    await page.click('#nodeOptions')
    assert(await page.isVisible('#nodeOptions.filtered'))
    await page.click('#nodeOptions')
    await page.selectOption('#regionFilter', '')
    await page.click('#nodeOptions')
    await go('home')
    await page.click('#vpnOptions')
    await page.waitForSelector('#privacyDialog[open]')
    await page.waitForFunction(() => document.querySelector('#traceTitle').textContent.includes('Tokyo 01'))
    assert(!await page.evaluate(() => window.calls.includes('exitCheck')))
    assert(await page.isDisabled('#privacyGuard'))
    await page.click('#privacyDialog [data-dismiss]')
    await viaMore('#netDNS')
    await page.waitForSelector('#dnsDomain')
    assert(await page.isDisabled('#dnsGo'))
    assert((await page.textContent('#dnsHint')).includes('直连保护'))
    assert(!await page.evaluate(() => window.calls.includes('dnsQuery')))
    await page.click('#networkDialog [data-dismiss]')
    await page.click('[data-page=nodes]')
    const blocked = page.locator('.pick').filter({hasText:'DIRECT'}).first()
    assert(await blocked.isDisabled())
    await page.click('[data-page=home]')
    if (!android) {
      for (const [vpnTransition,label] of [['disconnecting','断开中…'],['connecting','连接中…'],['reasserting','正在重连']]) {
        await simulate('online',true,{vpnTransition})
        await waitText('#status',label)
        assert(await page.isDisabled('#switch'))
      }
    }
    await simulate('online', true, {vpnTransition:'', groups:[{name:'日常线路',kind:'URLTest',
      selectable:true,current:'Tokyo 01',nodes:[{name:'Tokyo 01',eligible:true},{name:'HK 02',eligible:true}]}]})
    await waitText('#routeQuality','自动选路 · 查看策略组')
    await page.click('#dashRoute')
    assert(await page.isVisible('#nodes') && await page.isHidden('#routePicker'))
    await go('home')
    // No MATCH, or a fixed node, cannot be switched via an unrelated group.
    await simulate('online', true, {vpnRoute:'', groups:[{name:'A-Special', kind:'Selector',
      selectable:true, current:'Tokyo 01', nodes:[{name:'Tokyo 01',eligible:true},{name:'HK 02',eligible:true}]}]})
    await waitText('#routeValue','按规则分流')
    assert(await page.isHidden('#routeAction'))
    await simulate('online', true, {vpnRoute:'Tokyo 01'})
    await waitText('#routeValue','Tokyo 01')
    assert(await page.isHidden('#routeAction'))
    await simulate('online', true, {vpnRoute:'Main', groups:[
      {name:'Main',kind:'Selector',selectable:true,current:'Z-Default',nodes:[{name:'Z-Default'}]},
      {name:'Z-Default',kind:'Selector',selectable:true,current:'HK 02',nodes:[{name:'Tokyo 01',eligible:true},{name:'HK 02',eligible:true}]}]})
    await waitText('#routeValue','HK 02')
    await page.click('#dashRoute')
    await page.waitForSelector('#routePicker[open]')
    assert.match(await page.textContent('#pickerGroup'), /Main → Z-Default/)
    await page.click('#routePicker [data-dismiss]')
    await simulate('offline',true,{vpnTransition:''})
    await waitText('#status','等待网络')
    assert(await page.isHidden('#vpnDetail'))
    await simulate('idle',false,{vpnRoute:''})
    await waitText('#status','VPN 未连接')
    await viaMore('#help')
    await page.click('#changeLanguage')
    await waitText('#status','VPN disconnected')
    await simulate('idle', false, {store:true, guard:true, vpnIssue:'missing',sample:true,profiles:[{id:'a', name:'Sample'}]})
    await waitText('#powerText','Import profile')
    await capture('import-en')
    await simulate('online', true, {sample:false,vpnIssue:'',mode:'rule',nodeVersion:'english',vpnRoute:'Default',
      groups:[{name:'Default',kind:'Selector',selectable:true,current:'Tokyo 01',nodes:[
        {name:'Tokyo 01',kind:'Trojan',eligible:true},{name:'HK 02',kind:'Trojan',eligible:true}]}]})
    await waitText('#powerText','Disconnect VPN')
    assert((await page.textContent('#vpnPolicy')).startsWith('Rule routing'))
    assert(!/[\u4e00-\u9fff]/u.test(await page.textContent('#vpnDetail')))
    await capture('connected-en')
    assert(await page.evaluate(() => ['#powerText','#vpnOptions'].every(selector => {
      const el = document.querySelector(selector)
      const original = el.style.fontSize
      el.style.fontSize = '17px'
      const box = el.getBoundingClientRect()
      const parent = el.closest('#hero, #vpnDetail').getBoundingClientRect()
      const fits = getComputedStyle(el).fontSize === '17px' &&
        el.scrollWidth <= el.clientWidth + 1 && el.scrollHeight <= el.clientHeight + 1 &&
        box.top >= parent.top - 1 && box.bottom <= parent.bottom + 1
      el.style.fontSize = original
      return fits
    })), 'large English actions stay inside their cards')
    await page.click('#dashRoute')
    await page.waitForSelector('#routePicker[open]')
    assert(!/[\u4e00-\u9fff]/u.test(await page.innerText('#routePicker')))
    await page.click('#routePicker [data-dismiss]')
    await checkTabs(['Home', 'Nodes', 'Profiles', 'More'])
    await page.click('#moreButton')
    assert.equal(await page.innerText('#moreSheet [data-language=zh]'), '简体中文')
    assert(!/[\u4e00-\u9fff]/u.test((await page.innerText('#moreSheet')).replace('简体中文','')))
    await page.keyboard.press('Escape')
    await page.waitForSelector('#moreSheet', {state:'hidden'})
    assert.deepEqual(errors,[])
    assert.deepEqual(await page.evaluate(()=>window.unhandled),[])
    await page.close()
    console.log(platform,width,height,'store onboarding, guard and VPN states OK')
    return
  }
  if (process.env.LUMA_QUICK_TEST) {
    await page.evaluate(() => {
      window.setLink('online',true,{hasDNS:true,automation:{kind:'wifi'},scenes:[
        {id:'work',name:'日常上网',trigger:'wifi',mode:'rule',group:'日常线路',node:'Tokyo 01'},
        {id:'media',name:'视频模式',trigger:'manual',mode:'global'}
      ],groups:[{name:'日常线路',kind:'Selector',selectable:true,current:'Tokyo 01',nodes:[{name:'Tokyo 01',eligible:true}]}]})
    })
    await page.waitForFunction(()=>state.running && state.hasDNS)
    const fit = async key => {
      await fits(key)
      assert(await page.evaluate(()=>{const d=document.querySelector('#networkDialog');return d.scrollWidth<=d.clientWidth+1 && d.offsetHeight<=innerHeight}),key)
      if(width===393)await page.screenshot({path:'build/'+platform+'-'+key+'14.png'})
    }
    await page.evaluate(()=>window.lumaReceive('luma://quick/scenes'))
    await page.waitForSelector('#sceneList .netCard')
    await fit('scenes')
    await page.click('#newScene')
    await page.fill('#sceneName','旅途')
    await page.selectOption('#sceneWhen','cellular')
    await page.selectOption('#sceneGroup','日常线路')
    await page.check('#sceneApprove')
    await fit('editor')
    await page.click('#sceneSave')
    await page.waitForFunction(()=>state.scenes.length===3)
    await page.click('#networkDialog [data-dismiss]')
    await page.evaluate(()=>window.lumaReceive('luma://quick/dns'))
    await page.waitForSelector('#dnsDomain')
    assert.equal(await page.evaluate(()=>window.calls.includes('dnsQuery')||window.calls.includes('dnsCapture')),false)
    await page.fill('#dnsDomain','example.org')
    if (android) {
      // The standalone APK fixture has an optional guard, off for this test.
      await page.click('#dnsGo')
      await page.waitForSelector('#dnsResult code')
    } else {
      assert(await page.isDisabled('#dnsGo'))
      assert((await page.textContent('#dnsHint')).includes('直连保护'))
      assert(!await page.evaluate(() => window.calls.includes('dnsQuery')))
    }
    await page.click('#dnsCapture')
    await page.waitForSelector('#dnsRows .dnsRow')
    assert(await page.locator('#moreButton.recording').count())
    assert.match(await page.getAttribute('#moreButton', 'aria-label'), /DNS/)
    await fit('dns')
    await page.fill('#dnsFilter','NXDOMAIN')
    assert.equal(await page.locator('.dnsRow').count(),1)
    await page.click('#dnsClear')
    await page.waitForFunction(()=>document.querySelectorAll('.dnsRow').length===0)
    await page.click('#dnsCapture')
    await page.waitForSelector('#dnsLive',{state:'hidden'})
    assert.equal(await page.locator('#moreButton.recording').count(), 0)
    await page.click('#networkDialog [data-dismiss]')
    await page.evaluate(()=>window.lumaReceive('luma://quick/actions'))
    await page.waitForSelector('#pinList .pinScene')
    await fit('actions')
    assert.deepEqual(errors,[])
    assert.deepEqual(await page.evaluate(()=>window.unhandled),[])
    await page.close()
    console.log(platform,width,height,'widget routes, consent, scene creation, DNS controls OK')
    return
  }
  if (!shots && !process.env.LUMA_POLL_TEST) {
    await viaMore('#customize')
    assert.equal(await page.locator('#homeCards .cardChoice').count(),4)
    await page.click('#swatches button:nth-child(2)')
    await page.check('#compactMode')
    assert(await page.locator('#layoutDialog').evaluate(el=>el.scrollWidth<=el.clientWidth+1))
    if(width===393) await page.screenshot({path:'build/'+platform+'-layout10.png'})
    await page.click('#quickUsage')
    await page.waitForSelector('.dayBar')
    await checkHistory(7)
    await page.click('#month')
    await checkHistory(30)
    await page.click('[data-range=cycle]')
    await checkHistory(16)
    assert.equal(await page.locator('.rankLine').count(),2)
    await page.click('[data-range=today]')
    await checkHistory(1)
    await page.click('#week')
    await page.click('#historyDialog [data-dismiss]')
    await viaMore('#customize')
    await page.click('#quickSync')
    await page.fill('#davDir', 'https://dav.example.org/Luma/')
    await page.fill('#davUser', 'example')
    await page.fill('#davSecret', 'application-password')
    await page.fill('#davKey', 'sync-password')
    await page.click('#davCompare')
    const conflict = page.locator('#davRows select').first()
    assert.equal(await conflict.inputValue(), 'skip')
    await conflict.selectOption('merge')
    assert(await page.isDisabled('#davApply'))
    await page.check('#davAgree')
    await page.locator('#davDialog').evaluate(el => el.scrollTop = 0)
    assert(await page.locator('#davDialog').evaluate(el => el.scrollWidth <= el.clientWidth + 1))
    if (width === 393) await page.screenshot({path:'build/'+platform+'-dav11.png'})
    await page.click('#davApply')
    await page.waitForSelector('#davFollow')
    await page.click('#davDialog [data-dismiss]')
    await page.waitForFunction(() => !document.querySelector('#davSecret').value)
    await viaMore('[data-page=policy]')
    await page.waitForSelector('#policy:not(.loading)')
    await page.click('#importRules')
    if (android) {
      await page.click('#openRuleFile')
    } else {
      const picker = page.waitForEvent('filechooser')
      await page.click('#openRuleFile')
      await (await picker).setFiles({
        name:'rules.yaml', mimeType:'text/plain', buffer:Buffer.from('rules: [MATCH,REJECT]'),
      })
    }
    await page.waitForFunction(() => document.querySelector('#importText').value === 'rules: [MATCH,REJECT]')
    await page.click('#importRuleDialog [data-dismiss]')
    await page.click('#inspectRules')
    await page.fill('#traceHost', 'sub.example.org')
    await page.click('#runTrace')
    await page.waitForSelector('#ruleTraceResult code')
    assert(await page.locator('#reviewDialog').evaluate(el => el.scrollWidth <= el.clientWidth + 1))
    if (width === 393) await page.screenshot({path:'build/'+platform+'-trace11.png'})
    await page.click('#reviewDialog [data-dismiss]')
    await page.click('[data-page=config]')
    assert(await page.isHidden('#newMix'))
    await page.click('#profileOptions')
    await page.click('#newMix')
    await page.waitForSelector('#mixForm:not([hidden])')
    await page.fill('#mixName','日常与办公')
    await page.fill('#mixGroupName','常用线路')
    await page.check('#mixSources input')
    await page.waitForFunction(()=>document.querySelectorAll('#mixAll input:checked').length===2)
    await page.click('#addMixGroup')
    await page.fill('#mixGroupName','办公')
    await page.locator('#mixNodes input').first().check()
    await page.locator('#mixNodes input').last().check()
    assert(await page.locator('#mixDialog').evaluate(el=>el.scrollWidth<=el.clientWidth+1))
    if(width===393){
      await page.locator('#mixDialog').evaluate(el=>el.scrollTop=0)
      await page.screenshot({path:'build/'+platform+'-mix13.png'})
    }
    await page.click('#reviewMix')
    await page.waitForSelector('#applyMix:enabled')
    assert((await page.textContent('#mixDelta')).includes('办公'))
    assert(await page.locator('#mixDialog').evaluate(el=>el.scrollWidth<=el.clientWidth+1))
    if(width===393)await page.screenshot({path:'build/'+platform+'-diff13.png'})
    await page.click('#mixBack')
    assert.equal(await page.inputValue('#mixGroupName'),'办公')
    await page.click('#mixDialog [data-dismiss]')
    await page.click('#compareProfiles')
    await page.waitForSelector('#compareDelta .impactLine')
    await page.click('#compareDialog [data-dismiss]')
    await page.click('#openResources')
    await page.waitForSelector('#retryResources')
    assert(await page.locator('#resourceDialog').evaluate(el=>el.scrollWidth<=el.clientWidth+1))
    if(width===393) await page.screenshot({path:'build/'+platform+'-resources12.png'})
    await page.click('#retryResources')
    await page.waitForFunction(()=>window.calls.includes('resourceUpdate'))
    await page.click('#resourceDialog [data-dismiss]')
    await page.click('#profileOptions')
    assert(await page.isHidden('#profileFilter'))
    await page.evaluate(()=>window.lumaReceive('clash://install-config?url=https%3A%2F%2Fexample.org%2Ffixture'))
    await page.waitForSelector('#confirmLink:enabled')
    assert.equal(await page.textContent('#incomingHost'),'example.org')
    assert((await page.textContent('#incomingHint')).includes('相同订阅'))
    await page.click('#ignoreLink')
    await viaMore('[data-page=streams]')
    await page.click('.flowTarget')
    assert(await page.locator('#flowDialog').evaluate(el=>el.scrollWidth<=el.clientWidth+1))
    if(width===393) await page.screenshot({path:'build/'+platform+'-flow12.png'})
    await page.click('#flowRule')
    await page.waitForSelector('#ruleEditor[open]')
    assert.equal(await page.inputValue('#ruleKind'),'DOMAIN')
    await page.click('#keepRule')
    assert.equal(await page.inputValue('#traceHost'),'news.example.org')
    await page.click('#runTrace')
    await page.waitForSelector('#ruleTraceResult code')
    await page.click('#reviewDialog [data-dismiss]')
    await page.click('#undoRuleBatch')
    await page.click('[data-page=home]')
  }
  if (process.env.LUMA_POLL_TEST) {
    // Count actual state calls through the WebView bridge using a virtual minute.
    // A native pause can arrive before document.hidden, or without it.
    await page.evaluate(() => window.lumaVisibility(false))
    const start = new Date('2026-01-01T00:00:00Z')
    await page.clock.install({ time: start })
    await page.clock.pauseAt(new Date(start.getTime() + 60000))
    const count = () => page.evaluate(() => window.calls.filter((c) => c === 'state').length)
    const measure = async () => {
      const from = await count()
      await page.clock.runFor(60000)
      return (await count()) - from
    }
    await page.evaluate(() => window.lumaVisibility(true))
    const idle = await measure()
    await page.evaluate(() => window.setLink('online', true))
    const connected = await measure()
    await page.evaluate(() => {
      window.testLowPower = true
      window.lumaPowerSaving(true)
    })
    const reduced = await measure()
    await page.evaluate(() => window.setLink('idle', false))
    const reducedIdle = await measure()
    await page.evaluate(() => window.setLink('connecting', false))
    const transition = await measure()
    await page.evaluate(() => window.setLink('online', true))
    await page.evaluate(() => changeRefresh('normal'))
    const standardOverride = await measure()
    await page.evaluate(() => {
      window.testLowPower = false
      window.lumaPowerSaving(false)
    })
    await page.evaluate(() => changeRefresh('reduced'))
    const manualReduced = await measure()
    await page.evaluate(() => window.lumaVisibility(false))
    const suspended = await measure()
    const before = await count()
    await page.evaluate(() => window.lumaVisibility(true))
    assert.equal(await count(), before + 1)
    console.log(platform, {
      idle,
      connected,
      reduced,
      reducedIdle,
      transition,
      standardOverride,
      manualReduced,
      suspended,
    })
    assert.deepEqual(
      [reduced, reducedIdle, transition, standardOverride, manualReduced],
      [20, 6, 60, 60, 20],
    )
    assert.deepEqual([idle, connected, suspended], [12, 60, 0])
    assert.deepEqual(errors, [])
    await page.close()
    return
  }
  if (!shots) {
    await viaMore(android ? '[data-page=preferences]' : '#help')
    await page.waitForSelector('#refreshPolicy:enabled')
    assert.equal(await page.inputValue('#refreshPolicy'), 'auto')
    await page.selectOption('#refreshPolicy', 'reduced')
    await page.waitForFunction(() =>
      document.querySelector('#refreshHint').textContent.includes('3 秒'),
    )
    await fits('refresh-policy')
    await page.selectOption('#refreshPolicy', 'auto')
    await page.waitForFunction(() =>
      document.querySelector('#refreshHint').textContent.includes('每秒'),
    )
    await page.click(android ? '[data-page=home]' : '#closeHelp')
  }
  const diagnose = async () => {
    await page.evaluate(() => window.issue())
    await page.waitForFunction(() => document.querySelector('#hero').dataset.link === 'online')
    if (!shots) {
      assert.equal(await page.textContent('#routeValue'),'Tokyo 01')
      assert.equal(await page.isVisible('#quotaBar'), true)
      if (width===393) await page.screenshot({path:'build/'+platform+'-overview9.png'})
      await page.click('#vpnOptions')
      await page.waitForFunction(() => document.querySelector('#auditDNS').textContent.includes('明文'))
      assert.equal(await page.evaluate(()=>window.calls.includes('exitCheck')),false)
      await page.click('#traceRun')
      await page.waitForSelector('#traceResult .traceLine')
      assert.match(await page.textContent('#traceResult'), /192\.0\.2\.5/)
      if(width===393) await page.screenshot({path:'build/'+platform+'-privacy9.png'})
      assert(await page.evaluate(()=>{const d=document.querySelector('#privacyDialog');return d.scrollWidth<=d.clientWidth && d.clientHeight<=innerHeight}))
      await page.evaluate(()=>window.lumaVisibility(false))
      assert.equal(await page.textContent('#traceResult'),'')
      await page.evaluate(()=>window.lumaVisibility(true))
      await page.click('#privacyDialog [data-dismiss]')
      assert(await page.evaluate(() => {
        const route = document.querySelector('#routeValue')
        const saved = route.textContent
        route.textContent = 'LongSubscriptionNode'.repeat(30)
        const fits = route.scrollWidth > route.clientWidth && document.querySelector('main').scrollWidth <= innerWidth
        route.textContent = saved
        return fits
      }), 'long route name')
    }
    if (android) await page.waitForSelector('#updateAlert')
    if (shots && android) await shot('update-alert')
    await page.click(android ? '#updateAlert' : '#health')
    await page.waitForSelector('#healthDialog')
    assert.equal(await page.evaluate(() => window.calls.includes('delay')), false)
    assert.equal(await page.evaluate(() => window.calls.includes('diagnose')), false)
    await page.click('#runDiagnosis')
    await page.waitForSelector('#diagnosisAction')
    assert.equal(await page.evaluate(() => window.diagnosisRequest.value), 'Tokyo 01')
    assert.equal(await page.evaluate(() => window.diagnosisRequest.backupProbe),true)
    assert.equal(await page.locator('#diagnosisResult .warn').count(), 1)
    if (width === 393) await page.screenshot({ path: 'build/' + platform + '-diagnose.png' })
    await page.click('#runCheck')
    await page.waitForFunction(() =>
      document.querySelector('#probeResult').textContent.includes('46 ms'),
    )
    assert.equal(await page.evaluate(() => window.checked), 'Tokyo 01')
    if (shots) {
      await page.evaluate(() => (document.querySelector('#healthScroll').scrollTop = 0))
      await shot('diagnostics')
    }
    await page.click('#copyReport')
    const summary = await page.inputValue('#safeReport')
    assert(summary.includes('Luma ' + require('../release.json').version + ' (' + require('../release.json').build + ')'))
    assert(
      summary.includes(
        'uptime=50 starts=2 stops=1 reloads=' + (shots ? 1 : 'unknown') + ' refreshes=3',
      ),
    )
    const metrics = await page.locator('#sessionStats dd').allTextContents()
    assert.deepEqual(metrics, ['00:00:50', shots ? '1' : '—', '2 / 1', '3'])
    for (const secret of [
      'Tokyo 01',
      'Private-Group',
      'example.org',
      '个人订阅',
      'Personal',
      '第二份订阅',
      'Work',
      'DIRECT',
      'MATCH',
      'fixture',
      '保存配置成功',
    ])
      assert(!summary.includes(secret), secret)
    assert(
      await page.evaluate(() =>
        ['healthScroll', 'healthDialog'].every((id) => {
          const box = document.getElementById(id)
          return (
            box.scrollWidth <= box.clientWidth + 1 &&
            box.getBoundingClientRect().height <= innerHeight
          )
        }),
      ),
    )
    if (android) {
      assert(summary.includes('timeout'))
      await page.click('#failedList button')
      await page.waitForSelector('#updateAlert', { state: 'hidden' })
      assert(await page.isHidden('#failedUpdates'))
      assert(await page.evaluate(() => window.lumaBack()))
    } else await page.click('#healthDialog [data-dismiss]')
    await page.waitForSelector('#healthDialog', { state: 'hidden' })
    await page.evaluate(() => window.setLink('idle', false, { groups: [] }))
    await page.waitForFunction(() => document.querySelector('#hero').dataset.link === 'idle')
  }
  if (shots) {
    await page.waitForTimeout(200)
    await shot('home')
    await diagnose()
    if (android) {
      await page.evaluate(() =>
        window.setLink('recovering', false, { recoveryAttempt: 2, recoveryEnabled: true }),
      )
      await page.waitForSelector('#vpnNotice')
      await shot('recovery')
      await page.evaluate(() => window.setLink('idle', false))
      await page.waitForSelector('#vpnNotice', { state: 'hidden' })
    }
    const views = android ? ['config', 'preferences', 'policy'] : ['config']
    for (const view of views) {
      await go(view)
      await page.waitForTimeout(200)
      await fits(view)
      if (view === 'config') assert.equal(await page.locator('#profiles .profileCard').count(), 2)
      await shot(view)
    }
    await viaMore('#help')
    await page.click('#withdraw')
    await page.waitForSelector('#welcome')
    assert.deepEqual(await page.evaluate(() => window.calls), ['privacyStatus'])
    assert.deepEqual(errors, [])
    await page.close()
    return
  }
  await page.waitForFunction(() => document.querySelector('#status').textContent === 'VPN 未连接')
  assert.equal(await page.textContent('#address'), '连接时需授权 VPN')
  await page.evaluate(() => window.setLink('idle',false,{vpnAuthorized:true}))
  await page.waitForFunction(() => document.querySelector('#address').textContent === '点按连接 VPN')
  await page.click('#moreButton')
  assert.equal(await page.locator('#morePages button:visible').count(), android ? 4 : 2)
  await page.click('#moreSheet [data-dismiss]')
  if (android && width === 393)
    await page.screenshot({ path: 'build/Luma-Android-preview.png', fullPage: true })
  assert(await page.evaluate(() => {
    const main = document.querySelector('main')
    main.scrollTop = main.scrollHeight
    const ok = main.scrollTop > 0 && document.documentElement.scrollHeight <= innerHeight + 1
    main.scrollTop = 0
    return ok
  }), 'independent overview scroll')
  await page.click('[data-page=config]')
  await expandProfile(page, '.profileCard:has(.versionBtn)')
  await page.locator('.versionBtn').first().click()
  await page.waitForSelector('#versionItems .rollbackBtn')
  await page.click('#fetchPreview')
  await page.waitForSelector('#diffTitle')
  assert.equal(await page.evaluate(()=>window.calls.includes('applyVersion')),false)
  assert.match(await page.textContent('#diffNodes'),/Tokyo 02/)
  if (width===393) await page.screenshot({path:'build/'+platform+'-versions9.png'})
  await page.click('#cancelVersion')
  await page.click('#versionItems .rollbackBtn')
  await page.waitForSelector('#diffTitle')
  assert.match(await page.textContent('#applyVersion'),/确认回退/)
  await page.click('#applyVersion')
  await page.waitForSelector('#versionsDialog',{state:'hidden'})
  assert.equal(await page.evaluate(()=>window.applied),'old')
  await page.click('[data-page=home]')
  await diagnose()
  await viaMore('#moreAssets')
  await page.waitForSelector('#assetItems .dbRow')
  assert.equal(await page.locator('#assetItems .dbRow').count(),3)
  assert.equal(await page.evaluate(()=>window.calls.includes('geoFetch')),false)
  await page.selectOption('#assetRoute','1')
  await page.click('#assetAuto')
  await page.waitForSelector('#assetAuto[aria-checked=true]')
  await page.click('#assetItems .dbRow:nth-child(2) button')
  await page.waitForSelector('#assetMeter')
  assert.equal(await page.evaluate(()=>window.managedReq.value),'HK 02')
  assert.equal(await page.evaluate(()=>window.managedReq.asset),'GeoSite')
  assert(await page.locator('#assetDialog').evaluate(d=>d.scrollWidth<=d.clientWidth+1))
  if(width===393) await page.screenshot({path:'build/'+platform+'-assets.png'})
  await page.click('#assetDialog [data-dismiss]')
  await viaMore('#moreAssets')
  await page.click('#pauseAsset')
  await page.waitForSelector('#assetResult')
  assert((await page.textContent('#assetResult')).includes('已暂停'))
  await page.click('#assetDialog [data-dismiss]')
  await page.evaluate(() => window.setLink('online', true, { groups: [{
    name: 'Test', selectable: true, kind: 'Selector', current: 'Tokyo 01',
    nodes: [{name: 'Tokyo 01', kind: 'Trojan', eligible: true}, {name: 'HK 02', kind: 'Trojan', eligible: true}],
  }] }))
  await page.waitForFunction(() => document.querySelector('#status').textContent === 'VPN 已连接')
  await page.click('[data-page=nodes]')
  await page.click('.groupMore')
  await page.click('.watchProbe')
  await page.selectOption('#monitorRegion', 'JP')
  assert.equal(await page.inputValue('#monitorStrategy'), 'quality')
  await page.click('.regionChip[data-code=HK]')
  await page.selectOption('#monitorTarget','microsoft')
  await fits('smart selection')
  if (width === 393) await page.screenshot({ path: 'build/' + platform + '-smart.png' })
  await page.click('#confirmMonitor')
  await page.waitForSelector('#monitorNote')
  assert.equal(await page.evaluate(() => window.monitorRequest.region), 'JP')
  assert.equal(await page.evaluate(() => window.monitorRequest.strategy), 'quality')
  assert.equal(await page.evaluate(()=>window.monitorRequest.target),'microsoft')
  assert.equal(await page.evaluate(()=>window.monitorRequest.backupProbe),true)
  assert.deepEqual(await page.evaluate(()=>window.monitorRequest.extraRegions),['HK'])
  await page.click('#stopMonitor')
  await page.waitForSelector('#monitorNote', { state: 'hidden' })
  await page.click('[data-page=home]')
  await page.evaluate(() => window.setLink('idle', false, { groups: [] }))
  await page.waitForFunction(() => document.querySelector('#status').textContent === 'VPN 未连接')
  // Native lifecycle and document visibility can fire independently.
  const pausedCount = await page.evaluate(() => {
    window.lumaVisibility(false)
    window.setLink('online', true)
    return window.calls.length
  })
  await page.waitForTimeout(1150)
  assert.equal(await page.evaluate(() => window.calls.length), pausedCount)
  await page.evaluate(() => window.lumaVisibility(true))
  await page.waitForFunction(() => document.querySelector('#status').textContent === 'VPN 已连接')
  if (!android) {
    await page.click('[data-page=config]')
    assert(await page.isVisible('#locked'))
    assert(await page.isHidden('#library'))
    await page.click('#stopFirst')
    await page.waitForSelector('#library')
    await page.click('[data-page=home]')
  }
  await page.evaluate(() => window.setLink('idle', false))
  await page.waitForFunction(() => document.querySelector('#status').textContent === 'VPN 未连接')
  if (android) {
    await page.evaluate(() => window.setLink('idle', false, { pathStatus: 'portal' }))
    await page.click('#health')
    await page.waitForFunction(
      () => document.querySelector('#summaryTitle').textContent === '需要登录网络',
    )
    assert(await page.isHidden('#testSelector'))
    await page.click('#healthDialog [data-dismiss]')
    await page.evaluate(() => window.setLink('idle', false, { pathStatus: 'validated' }))
  }
  {
    await page.evaluate(() => { window.needGeo = window.geoWait = true })
    await page.click('#switch')
    await page.waitForSelector('#geoDialog')
    assert.equal(await page.inputValue('#geoNode'), 'Tokyo 02')
    assert.equal(await page.locator('#geoFiles span').count(), 3)
    assert((await page.textContent('#geoFiles')).includes('可续传'))
    assert(await page.locator('#geoDialog').evaluate((d) => d.scrollWidth <= d.clientWidth + 1))
    assert(!(await page.evaluate(() => window.calls)).includes('geoBegin'))
    if (width === 393) await page.screenshot({path: 'build/' + platform + '-geo-preview.png'})
    await page.fill('#geoFilter', '11')
    await page.click('#geoConfirm')
    await page.waitForFunction(() => document.querySelector('#geoBar').value === 8388608)
    assert((await page.textContent('#geoProgress')).includes('80%'))
    assert((await page.textContent('#geoProgress')).includes('已从断点继续'))
    await page.waitForFunction(() => document.querySelector('#geoTransfer').textContent.includes('/s'))
    if (width === 393) {
      await page.screenshot({path: 'build/' + platform + '-geo-progress.png'})
      await page.waitForFunction(() => document.querySelector('#geoTransfer').textContent.includes('秒未收到数据'))
    }
    assert.equal(await page.evaluate(() => window.geoRequest.value), 'Tokyo 11')
    assert.equal(await page.evaluate(() => window.geoRequest.group), 'node')
    await page.click('#geoCancel')
    await page.waitForSelector('#switch:enabled')
    assert((await page.evaluate(() => window.calls)).includes('geoCancel'))
    assert(!(await page.evaluate(() => window.calls)).includes('start'))
    await page.evaluate(() => { window.mockGeoWithoutNodes = window.mockGeoGuard = true })
    await page.click('#switch')
    await page.waitForSelector('#geoDialog')
    assert(await page.isDisabled('#geoConfirm'))
    assert(await page.isDisabled('#geoDirect'))
    await page.evaluate(() => window.lumaBack())
    await page.waitForSelector('#switch:enabled')
    await page.evaluate(() => { window.mockGeoWithoutNodes = window.mockGeoGuard = window.geoWait = false; window.geoError = true })
    await page.click('#switch')
    await page.click('#geoConfirm')
    await page.waitForSelector('#geoIssue')
    assert((await page.textContent('#geoIssue')).includes('GeoIP · 80%'))
    assert((await page.textContent('#geoIssue')).includes('连续 45 秒未收到地区数据'))
    assert.equal(await page.getAttribute('#geoViaNode', 'aria-pressed'), 'true')
    assert(!(await page.evaluate(() => window.calls)).includes('start'))
    await page.evaluate(() => { window.geoError = window.needGeo = false })
    await page.click('#geoDirect')
    await page.click('#geoConfirm')
    await page.waitForSelector('#geoDialog', {state: 'hidden'})
    assert.equal(await page.evaluate(() => window.geoRequest.group), 'direct')
    assert.equal(await page.evaluate(() => window.geoRequest.value), '')
  }
  await page.waitForSelector('#startNotice button')
  assert.match(await page.textContent('#startNotice'), /未获得 VPN 授权/)
  assert.equal(await page.textContent('#startNotice button'), '重试连接')
  assert(await page.isHidden('#toast'))
  assert.equal(await page.textContent('#status'), 'VPN 未连接')
  const expectStatus = async (expected) =>
    page.waitForFunction(
      (title) => document.querySelector('#status').textContent === title,
      expected,
    )
  await page.evaluate(() => window.setLink('offline', true))
  await expectStatus('等待网络')
  assert(await page.isVisible('#vpnNotice'))
  await page.evaluate(() => window.setLink('refreshing', true))
  await expectStatus('切换网络中')
  await page.evaluate(() => window.setLink('online', true, { refreshes: 1 }))
  await expectStatus('VPN 已连接')
  assert(!await page.isVisible('#vpnNotice'))
  assert((await page.textContent('#vpnActivity')).includes('网络刷新 1 次'))
  if (android) {
    await page.evaluate(() => window.setLink('recovering', false, { recoveryAttempt: 2 }))
    await expectStatus('正在重连')
    assert.equal(await page.textContent('#powerText'), '取消重连')
    assert(await page.isDisabled('#vpnRecovery'))
    await page.click('#switch')
    await expectStatus('VPN 未连接')
    assert((await page.evaluate(() => window.calls)).includes('stop'))
    await page.evaluate(() => window.setLink('failed', false))
    await expectStatus('连接中断')
    assert(await page.isEnabled('#switch'))
  }
  await page.evaluate(() => window.setLink('idle', false))
  await expectStatus('VPN 未连接')
  const pages = android
    ? ['home', 'nodes', 'config', 'policy', 'streams', 'journal', 'preferences']
    : ['home', 'nodes', 'config','policy', 'streams']
  for (const view of pages) {
    await go(view)
    await page.waitForSelector('#' + view)
    if (view === 'config') {
      await fits('qr shortcuts')
      if (width === 393) {
        await page.waitForSelector('#toast', { state: 'hidden' })
        await shot('qr-list')
      }
      assert(await page.isVisible('#quickScan'))
      assert(await page.isVisible('#quickQR'))
      await page.evaluate(() => { window.rejectCamera = true })
      await page.click('#quickScan')
      await page.waitForFunction(() => document.querySelector('#toast').textContent.includes('选图'))
      assert(await page.isVisible('#library'))
      await page.evaluate(() => { window.rejectCamera = false })
      if (android && width === 393) {
        // Exercise the real decoder with the same square, grayscale byte layout
        // sent by Android's YUV camera reader. Also check a 90° sensor rotation.
        const fixture = require('./qr-subscription.cjs')
        await page.evaluate(async ({image, link}) => {
          const img = new Image()
          img.src = image
          await img.decode()
          const canvas = document.createElement('canvas')
          const size = canvas.width = canvas.height = 720
          const ctx = canvas.getContext('2d')
          ctx.translate(size, 0)
          ctx.rotate(Math.PI / 2)
          ctx.drawImage(img, 0, 0, size, size)
          const rgba = ctx.getImageData(0, 0, size, size).data
          let gray = ''
          for (let i = 0; i < rgba.length; i += 4) gray += String.fromCharCode(rgba[i])
          const pixels = btoa(gray)
          if (window.lumaDecodeQR(pixels, size) !== null) throw Error('Decoded outside scan')
          await receiveQR(async () => {
            const codes = window.lumaDecodeQR(pixels, size, 0)
            window.verifiedFrame = codes?.length === 1 && qrSource(codes[0].code) === link
          })
        }, fixture)
        assert(await page.evaluate(() => window.verifiedFrame))
      }
      if (android) await page.click('#quickQR')
      else {
        const chooser = page.waitForEvent('filechooser')
        await page.click('#quickQR')
        await (await chooser).setFiles({
          name: 'code.gif', mimeType: 'image/gif',
          buffer: Buffer.from(require('./qr-fixture.cjs').split(',')[1], 'base64'),
        })
      }
      await page.waitForSelector('#qrDialog')
      await page.click('#qrDialog [data-dismiss]')
      assert(await page.isVisible('#library'))
      await page.click('#quickScan')
      await page.waitForSelector('#qrDialog')
      assert.equal(await page.textContent('#qrSummary'), 'HTTPS 订阅 · sub.example.org')
      assert(!(await page.textContent('#qrDialog')).includes('offline-token'))
      assert.equal(await page.inputValue('#url'), '')
      if (width === 393) await shot('qr-confirm')
      await page.click('#useQR')
      await page.waitForSelector('#profilePreview[data-phase=ready]')
      assert(!(await page.innerText('#profilePreview')).includes('offline-token'))
      assert(await page.isVisible('#saveStart'))
      await page.click('#editRaw')
      assert.equal(await page.inputValue('#url'), 'https://sub.example.org/profile?token=offline-token')
      assert(await page.isVisible('#scanQR'))
      assert(await page.isVisible('#saveStart'))
      assert.equal(await page.isHidden('#storeRules'), android)
      assert.equal((await page.textContent('#privacy')).includes('兼容模式'), android)
      await fits('qr editor')
      assert(!(await page.evaluate(() => window.calls)).some((a) => ['add', 'save'].includes(a)))
      assert.equal(await page.evaluate(() => window.calls.filter(a => a === 'download').length), 1)
      await page.click('#cancelEdit')
      await page.click('#dropDraft')
      await page.waitForSelector('#library')
      await page.fill('#profileSearch', '第二份')
      assert.equal(await page.locator('.profileCard').count(), 1)
      assert.equal(await page.getAttribute('#profileOptions', 'aria-expanded'), 'false')
      await page.click('#profileOptions')
      await page.selectOption('#profileFilter', 'local')
      assert(await page.isVisible('#noProfiles'))
      await page.click('#resetProfiles')
      await page.selectOption('#profileFilter', 'expiring')
      assert.equal(await page.locator('.profileCard').count(), 1)
      await page.selectOption('#profileFilter', '')
      for (const value of ['expires', 'updated']) {
        await page.selectOption('#profileOrder', value)
        assert.equal(await page.locator('.profileAbout strong').first().textContent(), '第二份订阅')
      }
      await page.selectOption('#profileOrder', 'default')
      await page.click('.activate')
      await page.waitForFunction(
        () => document.querySelector('.currentProfile strong').textContent === '第二份订阅',
      )
      await page.click('.activate')
      await page.waitForFunction(
        () => document.querySelector('.currentProfile strong').textContent === '个人订阅',
      )
      if (android) {
        assert.equal(await page.locator('#profiles .usageBar').count(), 2)
        await expandProfile(page)
        await page.click('.currentProfile .edit')
        await page.waitForSelector('#scheduleField')
        await page.click('#fileLabel')
        await page.waitForFunction(
          () => document.querySelector('#yaml').value === 'rules: [MATCH,REJECT]',
        )
        assert.equal(await page.inputValue('#url'), '')
        await page.click('#chooseQR')
        await page.click('#qrDialog [data-dismiss]')
        assert.equal(await page.inputValue('#yaml'), 'rules: [MATCH,REJECT]')
        await page.click('#chooseQR')
        await page.click('#useQR')
        await page.waitForFunction(() => document.querySelector('#yaml').value === 'QR-local')
        assert.equal(await page.evaluate(() => window.scanned), 'socks5://127.0.0.1:31090#QR-local')
        assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
        assert(await page.evaluate(() => window.lumaBack()))
      } else {
        assert.equal(await page.locator('.historyBtn').count(), 0)
        await expandProfile(page)
        await page.click('.currentProfile .edit')
        await page.waitForSelector('#editor')
        assert.equal(await page.inputValue('#yaml'), 'rules: [MATCH,DIRECT]')
        assert(await page.isHidden('#scheduleField'))
        await page.click('#fileLabel')
        await page.waitForFunction(() => document.querySelector('#yaml').value === 'rules: [MATCH,REJECT]')
        assert.equal(await page.inputValue('#url'), '')
        await page.fill('#name', '临时草稿')
        await page.click('[data-page=home]')
      }
      await page.waitForSelector('#leaveEditor')
      await page.click('#keepEditing')
      assert(await page.isVisible('#editor'))
      await page.click('#cancelEdit')
      await page.click('#dropDraft')
      await page.waitForSelector('#library')
      assert.equal(await page.inputValue('#yaml'), '')
      if (android) {
        const actions = () => page.evaluate(() =>
          window.calls.filter((a) => ['save', 'add', 'activate', 'start', 'download'].includes(a)))
        const before = (await actions()).length
        await page.click('#newProfile')
        await page.click('[data-source=setupLink]')
        await page.click('#setupManual')
        await page.fill('#name', '本地测试')
        await page.fill('#yaml', 'invalid')
        await page.click('#saveStart')
        await page.waitForSelector('#saveStart:enabled')
        assert.equal(await page.inputValue('#yaml'), 'invalid')
        assert.deepEqual((await actions()).slice(before), ['add'])
        await page.fill('#yaml', 'rules: ["MATCH,DIRECT"]')
        await page.click('#saveStart')
        await page.waitForSelector('#home #startNotice')
        await page.waitForFunction(() => document.querySelector('#startNotice').textContent.includes('未获得 VPN 授权'))
        assert((await page.textContent('#startNotice')).includes('配置已保存'))
        assert.equal(await page.textContent('#profileName'), '本地测试')
        assert.equal(await page.evaluate(() => window.saveRequest.useAfterSave), true)
        assert.deepEqual((await actions()).slice(before), ['add', 'add', 'start'])
        await page.click('[data-page=config]')
        await expandProfile(page)
        await page.click('.currentProfile .edit')
        await page.click('#save')
        await page.waitForSelector('#library')
        assert.equal(await page.evaluate(() => window.saveRequest.useAfterSave), undefined)
        assert.deepEqual((await actions()).slice(before), ['add', 'add', 'start', 'save'])
        await page.evaluate(() => { window.allowStart = window.needGeo = window.mockGeoGuard = true })
        await expandProfile(page)
        await page.click('.currentProfile .edit')
        await page.click('#saveStart')
        await page.waitForSelector('#geoDialog')
        assert(await page.isDisabled('#geoDirect'))
        await page.click('#geoConfirm')
        await expectStatus('VPN 已连接')
        assert.equal(await page.evaluate(() => window.geoRequest.group), 'node')
        assert.equal(await page.evaluate(() => window.geoRequest.value), 'Tokyo 02')
        await page.evaluate(() => { window.needGeo = window.mockGeoGuard = false })
        assert(await page.isHidden('#startNotice'))
        assert.deepEqual((await actions()).slice(before), ['add', 'add', 'start', 'save', 'save', 'start'])
        await page.click('[data-page=config]')
        await expandProfile(page)
        await page.click('.currentProfile .edit')
        assert(await page.isHidden('#saveStart'))
        await page.click('#cancelEdit')
        await page.click('[data-page=home]')
        await page.click('#switch')
        await expectStatus('VPN 未连接')
        await page.click('[data-page=config]')
        await page.click('.activate')
        await page.waitForFunction(() => document.querySelector('.currentProfile strong').textContent === '个人订阅')
      } else {
        await page.evaluate(() => { window.needGeo = true })
        const starts = () => page.evaluate(() => window.calls.filter((a) => a === 'start').length)
        const before = await starts()
        await expandProfile(page)
        await page.click('.currentProfile .edit')
        await page.click('#saveStart')
        await page.waitForSelector('#geoDialog')
        assert.equal(await page.evaluate(() => window.saveRequest.useAfterSave), true)
        assert.equal(await starts(), before)
        await page.click('#geoConfirm')
        await page.waitForFunction(() => document.querySelector('#startNotice').textContent.includes('未获得 VPN 授权'))
        assert.equal(await starts(), before + 1)
        assert((await page.textContent('#startNotice')).includes('配置已保存'))
        await page.evaluate(() => { window.needGeo = false })
        await page.click('[data-page=config]')
      }
    }
    if (view === 'preferences') {
      assert.equal(await page.getAttribute('#vpnRecovery', 'aria-checked'), 'false')
      await page.click('#unmeteredUpdates')
      await page.waitForSelector('#unmeteredUpdates[aria-checked=true]')
      assert((await page.textContent('#unmeteredHint')).includes('暂停'))
      await page.click('#unmeteredUpdates')
      await page.waitForSelector('#unmeteredUpdates[aria-checked=false]')
      await page.click('#vpnRecovery')
      await page.waitForSelector('#vpnRecovery[aria-checked=true]')
      await page.click('#updateAlerts')
      await page.waitForSelector('#notificationSettings')
      await page.click('#notificationSettings')
      await page.click('#updateAlerts')
      await page.waitForSelector('#notificationSettings', { state: 'hidden' })
      await page.click('#vpnSettings')
      await page.click('#guard')
      await page.waitForSelector('#guardDialog')
      await page.click('#guardDialog [data-dismiss]')
      const fits = async (dialog) =>
        assert(
          await page
            .locator(dialog)
            .evaluate(
              (el) =>
                el.scrollWidth <= el.clientWidth + 1 &&
                el.getBoundingClientRect().height <= innerHeight,
            ),
          dialog + ' ' + width,
        )
      await page.click('#appScope')
      await page.waitForSelector('#appList input')
      await fits('#scopeDialog')
      if (width === 393) await page.screenshot({ path: 'build/Luma-apps.png' })
      assert(await page.locator('#appList').evaluate((el) => el.scrollHeight > el.clientHeight))
      await page.fill('#searchApps', 'org.example.music')
      assert.equal(await page.locator('#appList input').count(), 1)
      await page.click('#appList input')
      await page.selectOption('#scopeMode', 'exclude')
      await page.click('#saveScope')
      await page.waitForSelector('#scopeDialog', { state: 'hidden' })
      const saved = await page.evaluate(() => window.savedScope)
      assert.equal(saved.mode, 'exclude')
      assert.equal(saved.selected.length, 4)
      await page.click('#viewHistory')
      await page.waitForSelector('.dayBar')
      await fits('#historyDialog')
      if (width === 393) await page.screenshot({ path: 'build/Luma-mobile-history.png' })
      await page.click('#month')
      assert.equal(await page.locator('.dayBar').count(), 30)
      await fits('#historyDialog')
      await page.click('#historyDialog [data-dismiss]')
      await page.click('#backupTools')
      await page.click('#restoreTab')
      await fits('#backupDialog')
      await page.click('#backupDialog [data-dismiss]')
      assert.equal(await page.locator('#autoMode option').count(), 2)
      await page.selectOption('#autoMode', 'vpn')
      await page.waitForFunction(() =>
        document.querySelector('#autoHint').textContent.includes('冷启动'),
      )
    }
    if (view === 'policy') await page.waitForSelector('#policy:not(.loading)')
    if (view === 'journal') {
      await page.waitForSelector('#logRows .logRow')
      assert(
        await page.locator('#logRows').evaluate((el) => {
          const list = el.parentElement
          list.scrollTop = 500
          return list.scrollTop === 500 && document.documentElement.scrollHeight <= innerHeight + 1
        }),
      )
    }
    for (const id of ['access', 'login', 'updater', 'portField', 'serviceCard'])
      assert(await page.isHidden('#' + id), id)
    const layout = await page.evaluate(() => [document.documentElement.scrollWidth, innerWidth])
    assert(layout[0] <= width && layout[1] === width, [platform, width, view, layout].join(' '))
  }
  await viaMore('#help')
  await page.click('#changeLanguage')
  await page.waitForFunction(
    () => document.querySelector('#status').textContent === 'VPN disconnected',
  )
  assert.equal(await page.textContent('#profileName'), '个人订阅')
  for (const view of pages) {
    await go(view)
    await fits('English ' + view)
    if (view === 'config' && android) {
      await page.waitForSelector('.profileCard')
      assert.equal(
        await page.locator('.profileCard .profileAbout strong').first().textContent(),
        '个人订阅',
      )
      assert(!/[\u4e00-\u9fff]/u.test(await page.locator('.usageLabel').first().textContent()))
    }
    if (view === 'policy')
      await page.waitForFunction(
        () => document.querySelector('#extraCount').textContent === 'Match first · 0',
      )
    if (view === 'config' && !android) {
      assert.equal(await page.locator('.profileCard').count(), 2)
      assert((await page.textContent('#manualUpdates')).includes('manual updates'))
    }
  }
  await viaMore('#help')
  await page.click('#withdraw')
  await page.waitForSelector('#welcome')
  assert.deepEqual(await page.evaluate(() => window.calls), ['privacyStatus'])
  assert.deepEqual(await page.evaluate(() => window.unhandled), [])
  assert.deepEqual(errors, [])
  await page.close()
  console.log(platform, width, height, 'bridge layout OK')
}
;(async () => {
  fs.mkdirSync('build', { recursive: true })
  const browser = process.env.LUMA_WEBKIT_PATH
    ? await webkit.launch({ executablePath: process.env.LUMA_WEBKIT_PATH, headless: true })
    : await chromium.launch({ executablePath: process.env.CHROME, headless: true })
  try {
    for (const platform of ['android', 'ios']) {
      if(process.env.LUMA_TEST_OS && process.env.LUMA_TEST_OS !== platform) continue
      if (process.env.LUMA_POLL_TEST) {
        await check(browser, platform, 393, 852)
        continue
      }
      if (process.env.STORE_SHOTS) {
        for (const lang of ['zh', 'en'])
          await check(
            browser,
            platform,
            platform === 'android' ? 432 : 440,
            platform === 'android' ? 768 : 956,
            lang,
          )
        continue
      }
      for (const [w, h] of [
        [320, 568],
        [393, 852],
        [844, 390],
        ...(process.env.LUMA_WIDE_PHONE ? [[952, 426]] : []),
      ])
        await check(browser, platform, w, h)
    }
  } finally {
    await browser.close()
  }
})()
