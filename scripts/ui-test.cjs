const { expandProfile } = require('./profile-test-helpers.cjs')
const { chromium } = require('playwright'),
  { spawn } = require('child_process'),
  fs = require('fs'),
  assert = require('assert')
;(async () => {
  fs.mkdirSync('build', { recursive: true })
  const tmp = fs.mkdtempSync('build/ui-test-')
  // An offline fixture is migrated from v0.1. No network download is scheduled during this test.
  fs.writeFileSync(
    tmp + '/profile.json',
    JSON.stringify({
      name: '直连示例',
      url: 'https://example.org/fixture',
      usage: { upload: 4294967296, download: 30064771072, total: 107374182400, expire: 1924992000 },
      mode: 'rule',
      yaml: fs.readFileSync('internal/engine/sample.yaml', 'utf8'),
      port: 7890,
    }),
  )
  const child = spawn(process.env.LUMA_BIN || './build/luma', ['-no-open', '-dir', tmp, '-import', 'luma://install-config?url=https%3A%2F%2Fexample.org%2Ffixture'])
  child.on('exit', () => fs.rmSync(tmp, { force: true, recursive: true }))
  child.stderr.pipe(process.stderr)
  let browser
  try {
    const url = await new Promise((resolve, reject) => {
      child.once('error', reject)
      child.stdout.on('data', (d) => {
        const found = d.toString().match(/http:\/\/127[^\s]+/)
        if (found) resolve(found[0])
      })
      child.on('exit', () => reject(Error('closed')))
    })
    browser = await chromium.launch({
      executablePath: process.env.CHROME,
      headless: true,
      ignoreDefaultArgs: ['--hide-scrollbars'],
    })
    const p = await browser.newPage({ viewport: { width: 1240, height: 885 } })
    const errors = []
    p.on('pageerror', (e) => errors.push(e.message))
    p.setDefaultTimeout(15000)
    await p.goto(url)
    await p.waitForFunction(() => document.querySelector('#status').textContent === '代理未启动')
    await p.waitForSelector('#confirmLink:enabled')
    assert.equal(await p.textContent('#incomingHost'), 'example.org')
    assert((await p.textContent('#incomingHint')).includes('相同订阅'))
    await p.click('#ignoreLink')
    require('child_process').execFileSync(process.env.LUMA_BIN || './build/luma',
      ['-no-open', '-dir', tmp, '-import', 'clash://install-config?url=https%3A%2F%2Fnew.example.org%2Fprivate'],
      { timeout: 7000 })
    await p.waitForFunction(() => document.querySelector('#incomingHost').textContent === 'new.example.org')
    assert(!(await p.textContent('#incomingDialog')).includes('private'))
    await p.screenshot({path:'build/Luma-link12.png'})
    await p.click('#ignoreLink')
    await p.click('[data-page=preferences]')
    await p.waitForSelector('#preferences [data-language=zh][aria-pressed=true]')
    await p.click('[data-language=en]')
    await p.waitForSelector('html[lang=en] #preferences:not([hidden]) [data-language=en][aria-pressed=true]')
    assert.equal(await p.innerText('#heading'), 'Settings')
    assert.equal(fs.readFileSync(tmp + '/ui-language','utf8'), 'en')
    assert.equal(await p.evaluate(()=>sessionStorage.getItem('lumaLanguage')), null)
    await p.screenshot({path: 'build/Luma-desktop-language-en.png', animations: 'disabled'})
    await p.click('[data-language=zh]')
    await p.waitForSelector('html[lang=zh-CN] #preferences:not([hidden]) [data-language=zh][aria-pressed=true]')
    assert.equal(fs.readFileSync(tmp + '/ui-language','utf8'), 'zh')
    await p.click('[data-page=home]')
    assert(await p.evaluate(() => {
      const main = document.querySelector('main')
      main.scrollTop = main.scrollHeight
      const ok = main.scrollTop > 0 && document.documentElement.scrollHeight <= innerHeight + 1
      main.scrollTop = 0
      return ok
    }), 'overview should scroll independently')
    await p.screenshot({ path: 'build/Luma-desktop.png', fullPage: true })
    await p.click('#customize')
    await p.click('#swatches button:nth-child(3)')
    await p.check('#compactMode')
    await p.click('#homeCards .cardChoice:first-child button:last-child')
    await p.uncheck('#homeCards .cardChoice:last-child input')
    await p.screenshot({path:'build/Luma-layout10.png'})
    await p.click('#saveLayout')
    await p.waitForSelector('html[data-accent=jade] body.dense')
    assert(await p.isHidden('#openAssets'))
    await p.click('#customize')
    await p.click('#resetLayout')
    await p.click('#saveLayout')
    await p.waitForSelector('#openAssets')
    await p.click('#openPrivacy')
    await p.waitForFunction(()=>document.querySelector('#auditDNS').textContent.includes('系统解析'))
    assert(await p.isHidden('#traceRun'))
    await p.screenshot({path:'build/Luma-privacy9.png'})
    await p.click('#privacyDialog [data-dismiss]')
    await p.click('#openAssets')
    await p.waitForSelector('#assetItems .dbRow')
    assert.equal(await p.locator('#assetItems .dbRow').count(), 3)
    assert.equal(await p.isVisible('#assetMeter'), false)
    await p.screenshot({path:'build/desktop-assets.png'})
    await p.click('#assetDialog [data-dismiss]')
    await p.click('#health')
    await p.waitForSelector('#healthDialog')
    assert(await p.isHidden('#testSelector'))
    // The headless launcher skips native network controls on Linux only.
    const nativeNetwork = ['darwin', 'win32'].includes(process.platform)
    assert.deepEqual(await p.locator('#sessionStats dd').allTextContents(), [
      '—', '0', '0', '0',
      ...(nativeNetwork ? ['0', '0', '0', '0'] : []),
    ])
    await p.click('#copyReport')
    const summary = await p.inputValue('#safeReport')
    assert(
      summary.includes('Luma ' + require('../release.json').version + ' (' + require('../release.json').build + ')') &&
        summary.includes('uptime=0 starts=0 stops=0 reloads=0') &&
        (nativeNetwork
          ? summary.includes('refreshes=0 wakes=0 tunDrops=0 tunRestores=0')
          : !summary.includes('refreshes=')) &&
        !summary.includes('example.org') &&
        !summary.includes('直连示例'),
    )
    await p.click('#healthDialog [data-dismiss]')
    await p.setViewportSize({ width: 393, height: 852 })
    await p.screenshot({ path: 'build/Luma-small.png', fullPage: true })
    await p.click('#moreButton')
    await p.setViewportSize({ width: 1220, height: 852 })
    await p.waitForSelector('#moreSheet', { state: 'hidden' })
    assert.equal(await p.locator('nav button:visible').count(), 7)
    assert(await p.isVisible('#quickStrip'))
    await p.setViewportSize({ width: 393, height: 852 })
    await p.waitForSelector('#moreButton')
    assert.equal(await p.locator('nav button:visible').count(), 4)
    assert(await p.isHidden('#quickStrip'))
    await p.click('#switch')
    await p.waitForFunction(() => document.querySelector('#status').textContent === '代理已启动')
    await p.click('#health')
    assert.equal(await p.locator('#sessionStats dd').nth(2).textContent(), '1')
    await p.click('#healthDialog [data-dismiss]')
    await p.click('[data-page=nodes]')
    await p.locator('.pick').filter({ hasText: 'REJECT' }).first().click()
    await p.waitForFunction(() =>
      document.querySelector('.node.selected').textContent.includes('REJECT'),
    )
    await p.click('[data-page=config]')
    assert((await p.locator('.usageLabel').textContent()).includes('32.0 GB'))
    assert.equal(await p.locator('.profileRefresh').count(), 1)
    await p.click('.currentProfile .profileToggle', { button: 'right' })
    await p.waitForSelector('#profileMenu[open]')
    assert(await p.isVisible('#profileMenu [data-action=policy]'))
    assert(await p.isVisible('#profileMenu [data-action=preview]'))
    assert.equal(await p.locator('#profileMenu [data-action=remove]').count(), 0)
    await p.keyboard.press('End')
    assert.equal(await p.evaluate(() => document.activeElement.dataset.action), 'details')
    await p.keyboard.press('Escape')
    await p.waitForSelector('#profileMenu', { state: 'hidden' })
    assert(await p.isHidden('.currentProfile .profileDetails'))
    await expandProfile(p)
    await p.click('.currentProfile .edit')
    assert.equal(await p.inputValue('#hours'), '0')
    await p.selectOption('#hours', '6')
    await p.click('#save')
    await p.waitForSelector('.currentProfile .scheduleNote')
    await p.waitForFunction(() =>
      document.querySelector('.currentProfile .scheduleNote').textContent.includes('6 小时'),
    )
    assert.equal(JSON.parse(fs.readFileSync(tmp + '/profiles.json', 'utf8')).entries[0].hours, 6)
    assert(await p.isHidden('#openResources'))
    await p.click('#profileOptions')
    await p.click('#openResources')
    await p.waitForSelector('.resourceRow')
    await p.screenshot({path:'build/Luma-resources12.png'})
    await p.click('#resourceDialog [data-dismiss]')
    await p.click('#newProfile')
    await p.click('#setupManual')
    await p.fill('#name', '示例二')
    await p.fill('#yaml', 'rules: [bad')
    await p.click('#save')
    await p.waitForSelector('#editorFeedback[data-state=error]')
    assert.match(await p.textContent('#editorFeedback'), /YAML/)
    assert.equal(await p.inputValue('#yaml'), 'rules: [bad')
    await p.click('#locateIssue')
    assert.equal(await p.evaluate(() => document.activeElement.id), 'yaml')
    await p.setViewportSize({ width: 1240, height: 885 })
    const broken = ['proxies:', '  - name: Tokyo', '    type: trojan', '    server: example.org',
      '    port: wrong', '    password: example', 'rules:', '  - MATCH,Tokyo'].join('\n')
    await p.setInputFiles('#file', {name: 'invalid.yaml', mimeType: 'text/plain', buffer: Buffer.from([0xff, 0xfe, 0])})
    await p.waitForFunction(() => document.querySelector('#feedbackTitle').textContent.includes('UTF-8'))
    assert.equal(await p.inputValue('#yaml'), 'rules: [bad')
    await p.fill('#yaml', broken)
    await p.click('#help')
    await p.click('#changeLanguage')
    assert.match(await p.textContent('#guideError'), /保存.*切换语言/)
    await p.click('#closeHelp')
    assert.equal(await p.inputValue('#yaml'), broken)
    assert(await p.isHidden('#editorFeedback'))
    await p.click('#checkDraft')
    await p.waitForSelector('#editorFeedback[data-state=error]')
    assert.match(await p.textContent('#feedbackTitle'), /第 5 行.*port/)
    await p.waitForSelector('#lineNumbers .badLine')
    await p.screenshot({ path: 'build/Luma-editor-desktop.png' })
    await p.click('#locateIssue')
    assert.equal(await p.evaluate(() => {
      const area = document.querySelector('#yaml')
      return area.value.substring(area.selectionStart, area.selectionEnd)
    }), '    port: wrong')
    await p.fill('#yaml', 'rules:\n  - MATCH,DIRECT')
    await p.click('#checkDraft')
    await p.waitForSelector('#editorFeedback[data-state=valid]')
    await p.setViewportSize({ width: 393, height: 852 })
    await p.click('#save')
    await p.waitForSelector('.activate')
    await p.click('.activate')
    await p.waitForFunction(
      () => document.querySelector('.currentProfile strong').textContent === '示例二',
    )
    await expandProfile(p)
    await p.click('.currentProfile .edit')
    await p.fill('#name', '家庭网络')
    await p.click('#save')
    await p.waitForFunction(
      () => document.querySelector('.currentProfile strong').textContent === '家庭网络',
    )
    await expandProfile(p, '.profileCard:has(.remove)')
    await p.click('.remove')
    await p.click('#cancelDelete')
    assert.equal(await p.locator('.profileCard').count(), 2)
    await p.selectOption('#profileFilter', 'local')
    assert.equal(await p.locator('.profileCard').count(), 1)
    await p.fill('#profileSearch', 'NoSuchProfile')
    assert(await p.isVisible('#noProfiles'))
    await p.click('#resetProfiles')
    assert.equal(await p.locator('.profileCard').count(), 2)
    await p.setViewportSize({ width: 1240, height: 885 })
    await p.waitForSelector('#toast', { state: 'hidden' })
    await p.evaluate(() => window.scrollTo(0, 0))
    await p.screenshot({ path: 'build/Luma-profiles.png', fullPage: true })
    assert.equal(await p.locator('.currentProfile .profileRefresh').count(), 0)
    await p.locator('.currentProfile .profileMore').press('Shift+F10')
    assert.equal(await p.textContent('#profileMenuName'), '家庭网络')
    assert.equal(await p.locator('#profileMenu [data-action=refresh]').count(), 0)
    assert(await p.isVisible('#profileMenu [data-action=nodes]'))
    await p.mouse.click(12, 12)
    await p.waitForSelector('#profileMenu', { state: 'hidden' })
    const subscription = p.locator('.profileCard:has(.profileRefresh)')
    if (await subscription.locator('.profileDetails').isVisible()) await subscription.locator('.profileToggle').click()
    await subscription.locator('.profileToggle').click({ button: 'right' })
    await p.waitForSelector('#profileMenu [data-action=refresh]')
    assert(await p.isVisible('#profileMenu [data-action=activate]'))
    assert(await p.isVisible('#profileMenu [data-action=versions]'))
    assert(!(await p.textContent('#profileMenu')).includes('example.org'))
    await p.screenshot({ path: 'build/Luma-profile-menu.png' })
    await p.click('#profileMenu [data-action=compare]')
    await p.waitForSelector('#compareDialog[open]')
    assert.notEqual(await p.inputValue('#compareA'), await p.inputValue('#compareB'))
    await p.click('#compareDialog [data-dismiss]')
    await subscription.locator('.profileMore').click({ button: 'right' })
    assert(await p.locator('#profileMenu').evaluate(el => {
      const r = el.getBoundingClientRect()
      return r.right <= innerWidth && r.bottom <= innerHeight && r.top >= 0 && r.left >= 0
    }))
    await p.click('#profileMenu [data-action=remove]')
    assert.match(await p.textContent('#removeLabel'), /直连示例/)
    await p.click('#cancelDelete')
    assert.equal(await p.locator('.profileCard').count(), 2)
    await expandProfile(p, '.profileCard:has(.remove)')
    await p.click('.remove')
    await p.click('#confirmDelete')
    await p.waitForFunction(() => document.querySelectorAll('.profileCard').length === 1)
    await p.click('[data-page=home]')
    assert.equal(await p.locator('#status').textContent(), '代理已启动')
    await p.click('#switch')
    await p.waitForFunction(() => document.querySelector('#status').textContent === '代理未启动')
    await p.click('[data-mode=direct]')
    await p.waitForSelector('[data-mode=direct].chosen')
    await p.reload()
    await p.waitForSelector('[data-mode=direct].chosen')
    assert.equal(await p.locator('#profileName').textContent(), '家庭网络')
    for (const width of [320, 375, 600, 700, 851, 1000, 1240]) {
      await p.setViewportSize({ width, height: 855 })
      await p.waitForTimeout(80)
      assert(
        await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
        'overflow at ' + width,
      )
    }
    await p.setViewportSize({ width: 1240, height: 885 })
    const nav = async (name) => {
      const selector = '[data-page="' + name + '"]'
      // Wait for the first state response to enable desktop-only pages.
      await p.waitForSelector('body:not(.initializing) ' + selector + ':not([hidden])', {state: 'attached'})
      if (await p.isHidden(selector)) await p.click('#moreButton')
      await p.click(selector)
    }
    const capture = async (name) => {
      await p.waitForSelector('#toast', { state: 'hidden' })
      await p.waitForTimeout(250)
      await p.screenshot({ path: 'build/Luma-' + name + '.png', fullPage: true })
    }
    await nav('preferences')
    await p.waitForFunction(() => document.querySelector('#updateURL').value.endsWith('/changfengoss/clash-luma/releases'))
    assert.equal(await p.getAttribute('#autoUpdate','aria-checked'), 'false')
    await p.click('#supportProject')
    await p.waitForSelector('#supportDialog[open]')
    assert((await p.inputValue('#supportAddress')).endsWith('/blob/main/SPONSORS.md'))
    await p.click('#supportDialog [data-dismiss]')
    await p.waitForSelector('[data-theme="system"][aria-pressed="true"]')
    await p.emulateMedia({ colorScheme: 'dark' })
    await p.waitForSelector('html.dark')
    await p.click('[data-theme="light"]')
    await p.waitForSelector('html:not(.dark)')
    await p.click('[data-theme="dark"]')
    await p.waitForSelector('html.dark')
    await p.emulateMedia({ colorScheme: 'light' })
    await p.reload()
    await p.waitForSelector('html.dark')
    await capture('dark')
    await nav('preferences')
    await capture('settings')
    await p.click('#vaultTools')
    assert(await p.isDisabled('#enableVault'))
    await capture('vault12')
    await p.click('#vaultDialog [data-dismiss]')
    await p.click('#guard')
    await p.click('#confirmGuard')
    await p.waitForSelector('#guard[aria-checked=true]')
    assert(await p.isDisabled('[data-mode=direct]'))
    await p.click('#guard')
    await p.waitForSelector('#guard[aria-checked=false]')
    await p.locator('#customChannel').evaluate(node => {node.open = true})
    await p.fill('#updateURL', 'http://example.org/latest.json')
    await p.click('#checkUpdate')
    await p.waitForFunction(() =>
      document.querySelector('#updateStatus').textContent.includes('HTTPS 更新清单地址'),
    )
    assert(await p.isHidden('#downloadUpdate'))
    await p.click('#defaultChannel')
    await p.waitForFunction(() => document.querySelector('#updateURL').value.endsWith('/changfengoss/clash-luma/releases'))
    await p.click('#autoUpdate')
    await p.waitForSelector('#autoUpdate[aria-checked=true]')
    await p.locator('#customChannel').evaluate(node => {node.open = true})
    assert(await p.locator('#updateURL').evaluate(node => node.readOnly))
    await p.click('#defaultChannel')
    await p.waitForSelector('#autoUpdate[aria-checked=false]')
    await p.click('#showSubs')
    await p.click('#newProfile')
    await p.click('#setupManual')
    assert(await p.isHidden('#scheduleField'))
    await p.setInputFiles('#qrFile', {
      name: 'code.gif',
      mimeType: 'image/gif',
      buffer: Buffer.from(require('./qr-fixture.cjs').split(',')[1], 'base64'),
    })
    await p.waitForSelector('#qrDialog')
    assert.equal(await p.inputValue('#yaml'), '')
    await p.click('#useQR')
    await p.waitForFunction(() => document.querySelector('#yaml').value.includes('QR-local'))
    assert.equal(await p.inputValue('#url'), '')
    await capture('import')
    await p.fill('#yaml', Buffer.from('socks5://127.0.0.1:31080#Local2').toString('base64'))
    await p.click('#parseLinks')
    await p.waitForFunction(() => document.querySelector('#yaml').value.includes('Local2'))
    await p.fill('#yaml', 'https://example.org/fixture')
    await p.click('#parseLinks')
    await p.waitForFunction(
      () => document.querySelector('#url').value === 'https://example.org/fixture',
    )
    assert.equal(await p.inputValue('#yaml'), '')
    await p.selectOption('#hours', '6')
    assert(await p.isVisible('#scheduleField'))
    await p.fill('#url', '')
    assert(await p.isHidden('#scheduleField'))
    await p.click('#cancelEdit')
    await p.waitForSelector('#leaveEditor')
    await p.click('#keepEditing')
    await p.click('#cancelEdit')
    await p.click('#dropDraft')
    await nav('policy')
    await p.waitForSelector('#policy:not(.loading)')
    await p.click('#importRules')
    await p.fill('#importText', 'DOMAIN-SUFFIX,example.org,REJECT\nDOMAIN,sub.example.org,DIRECT\nDOMAIN-SUFFIX,example.org,REJECT')
    await p.click('#previewImport')
    await p.click('#addImported')
    assert.equal(await p.locator('#extraList .ruleRow').count(), 2)
    await p.click('#inspectRules')
    await p.fill('#traceHost', 'sub.example.org')
    await p.click('#runTrace')
    await p.waitForSelector('#ruleTraceResult code')
    assert((await p.textContent('#ruleTraceResult')).includes('REJECT'))
    assert.equal(await p.locator('#reviewIssues .ruleIssue').count(), 1)
    await p.screenshot({path: 'build/Luma-check11.png'})
    await p.click('#reviewDialog [data-dismiss]')
    await p.click('[data-policy=overrides]')
    await p.fill('#overrideDNS', 'https://1.1.1.1/dns-query')
    await p.click('[data-policy=extraRules]')
    await p.click('#undoRuleBatch')
    assert(await p.isEnabled('#savePolicy'))
    await p.click('[data-policy=overrides]')
    assert.equal(await p.inputValue('#overrideDNS'), 'https://1.1.1.1/dns-query')
    await p.click('#resetOverrides')
    await p.click('[data-policy=extraRules]')
    assert.equal(await p.locator('#extraList .ruleRow').count(), 0)
    for (const domain of ['example.org', 'example.net']) {
      await p.click('#addRule')
      await p.fill('#ruleMatch', domain)
      if (domain === 'example.net') await p.selectOption('#ruleTarget', 'REJECT')
      await p.click('#keepRule')
    }
    await p.click('#manageRules')
    await p.click('#selectRules')
    await p.screenshot({path: 'build/Luma-rules11.png'})
    await p.click('#disableSelected')
    assert.equal(await p.locator('#extraList input:checked').count(), 0)
    await p.click('#undoRuleBatch')
    assert.equal(await p.locator('#extraList input:checked').count(), 2)
    await p.locator('#extraList button[title="上移"]').last().click()
    assert((await p.locator('#extraList code').first().textContent()).includes('example.net'))
    await p.click('[data-policy=baseRules]')
    await p.fill('#searchRule', 'MATCH')
    assert.equal(await p.locator('#baseList .ruleRow').count(), 1)
    await p.click('#baseList input')
    await p.click('#enableRules')
    await p.click('[data-policy=ruleSets]')
    for (const [name, kind, body, target] of [
      ['常用网站', 'domain', '+.example.net\nexample.org', 'DIRECT'],
      ['内部网段', 'ipcidr', '192.0.2.0/24\n2001:db8::/32', 'DIRECT'],
      ['测试分流', 'classical', 'DOMAIN-SUFFIX,unused.test', 'REJECT'],
    ]) {
      await p.click('#newSet')
      await p.fill('#setName', name)
      await p.selectOption('#setKind', kind)
      await p.selectOption('#setTarget', target)
      await p.fill('#setBody', body)
      if (kind === 'domain') {
        await p.fill('#setURL', 'http://example.org/blocked')
        await p.selectOption('#setHours', '6')
        await p.click('#readSet')
        await p.waitForSelector('#setError')
        assert.equal(await p.inputValue('#setBody'), body)
        const mockSet = async (route) => {
          const req = route.request().postDataJSON()
          if (req.action === 'fetchSet')
            return route.fulfill({
              json: {
                url: req.value,
                entries: body.split('\n'),
                updated: Math.floor(Date.now() / 1000),
              },
            })
          return route.continue()
        }
        await p.route('**/api', mockSet)
        await p.fill('#setURL', 'https://example.org/rules')
        await p.click('#readSet')
        await p.waitForFunction(
          () =>
            !document.querySelector('#readSet').disabled &&
            document.querySelector('#setError').hidden,
        )
        await p.unroute('**/api', mockSet)
      }
      await p.click('#keepSet')
    }
    await p.locator('#setList [title="上移"]').last().click()
    await p.locator('#setList input').nth(1).click()
    await p.click('[data-policy=overrides]')
    await p.selectOption('#dnsMode', 'fake-ip')
    await p.click('#strictDNS')
    assert.equal(await p.inputValue('#overrideDNS'), 'https://1.1.1.1/dns-query')
    await p.fill('#overrideFallback', 'tls://1.0.0.1')
    await p.evaluate(() => window.scrollTo(0, 0))
    await capture('dns')
    await p.click('#resetOverrides')
    assert.equal(await p.inputValue('#dnsMode'), '')
    assert.equal(await p.inputValue('#overrideFallback'), '')
    assert.equal(await p.getAttribute('#strictDNS', 'aria-checked'), 'false')
    await p.selectOption('#override-concurrent', 'true')
    await p.selectOption('#override-ipv6', 'false')
    await p.click('#savePolicy')
    await p.waitForFunction(() =>
      document.querySelector('#toast').textContent.includes('规则和覆写已应用'),
    )
    await capture('overrides')
    await p.click('[data-policy=ruleSets]')
    await capture('sets')
    for (const width of [320, 393, 700, 1240]) {
      await p.setViewportSize({ width, height: 885 })
      assert(
        await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
        'set width ' + width,
      )
    }
    await p.reload()
    await nav('policy')
    await p.waitForSelector('#policy:not(.loading)')
    await p.click('[data-policy=ruleSets]')
    assert.equal(await p.locator('#setList .setRow').count(), 3)
    assert.equal(await p.locator('#setList input').nth(1).isChecked(), false)
    assert.equal(await p.locator('#setList strong').nth(1).textContent(), '测试分流')
    await p.locator('#setList button[title="编辑规则集"]').first().click()
    assert.equal(await p.inputValue('#setName'), '常用网站')
    assert.equal(await p.inputValue('#setHours'), '6')
    await p.click('#discardSet')
    await p.click('[data-policy=extraRules]')
    await capture('rules')
    await nav('config')
    await nav('policy')
    await p.waitForSelector('#policy:not(.loading)')
    assert.equal(await p.locator('#extraList .ruleRow').count(), 2)
    assert.equal(await p.locator('#override-concurrent').inputValue(), 'true')
    await p.locator('#extraList input').first().click()
    await nav('home')
    await p.click('#keepEditing')
    await nav('home')
    await p.click('#dropDraft')
    await p.click('#switch')
    await p.waitForFunction(() => document.querySelector('#status').textContent === '代理已启动')
    const http = require('node:http')
    const proxy = Number((await p.locator('#address').textContent()).match(/:(\d+)/)[1])
    const sockets = new Set()
    const target = http.createServer((req, res) => {
      sockets.add(res)
      res.on('close', () => sockets.delete(res))
      res.writeHead(200, { 'Content-Type': 'application/octet-stream' })
      res.write(Buffer.alloc(14500))
    })
    await new Promise((resolve) => target.listen(0, '127.0.0.1', resolve))
    const host = '127.0.0.1:' + target.address().port
    function openStream() {
      return new Promise((resolve, reject) => {
        const request = http.get(
          {
            host: '127.0.0.1',
            port: proxy,
            headers: { Host: host },
            path: 'http://' + host + '/private?secret=hidden-test',
            agent: false,
            timeout: 12000,
          },
          (res) => {
            res.on('error', () => {})
            res.once('data', () => resolve())
            res.resume()
          },
        )
        request.on('timeout', () => request.destroy(new Error('local proxy timeout')))
        request.on('error', reject)
      })
    }
    try {
      await Promise.all([openStream(), openStream(), openStream()])
      await p.click('#connections')
      const rows = async (n) =>
        p.waitForFunction(
          (expected) => document.querySelectorAll('.streamRow').length === expected,
          n,
        )
      await rows(3)
      assert.equal(sockets.size, 3)
      await capture('streams')
      await p.locator('.flowTarget').first().click()
      await p.waitForSelector('#flowRule:enabled')
      assert((await p.textContent('#flowInfo')).includes('127.0.0.1'))
      await capture('flow12')
      await p.click('#flowDialog [data-dismiss]')
      await p.fill('#findStream', 'nomatch')
      await rows(0)
      await p.fill('#findStream', '127.0.0.1')
      await rows(3)
      await p.selectOption('#protocol', 'UDP')
      await rows(0)
      await p.selectOption('#protocol', 'TCP')
      await rows(3)
      await p.locator('.streamRow .icon').first().click()
      await rows(2)
      await p.click('#endAll')
      await p.click('#cancelEnd')
      await rows(2)
      await p.click('#endAll')
      await p.click('#confirmEnd')
      await rows(0)
      for (let i = 0; i < 20 && sockets.size; i++) await p.waitForTimeout(80)
      assert.equal(sockets.size, 0)
      await nav('journal')
      await p.waitForSelector('.logRow')
      assert((await p.locator('#logRows').textContent()).includes('mihomo'))
      assert(!(await p.locator('#logRows').textContent()).includes('hidden-test'))
      await capture('journal')
      const scrollCheck = await p.evaluate(() => {
        const box = document.querySelector('#logRows').parentElement
        const top = document.querySelector('.logHead').getBoundingClientRect().top
        box.scrollTop = box.scrollHeight
        const result =
          box.scrollTop > 0 &&
          document.documentElement.scrollHeight <= innerHeight + 1 &&
          document.querySelector('.logHead').getBoundingClientRect().top === top
        box.scrollTop = 0
        return result
      })
      assert(scrollCheck, 'the log list must scroll inside the viewport')
      for (const [width, height] of [
        [393, 852],
        [700, 520],
        [1024, 640],
        [1240, 885],
      ]) {
        await p.setViewportSize({ width, height })
        await p.waitForTimeout(100)
        assert(
          await p.evaluate(
            () =>
              document.documentElement.scrollHeight <= innerHeight + 1 &&
              document.querySelector('#logRows').parentElement.scrollHeight >
                document.querySelector('#logRows').parentElement.clientHeight,
          ),
          'scroll regression ' + width,
        )
      }
      await p.fill('#findLog', 'mihomo')
      assert((await p.locator('.logRow').count()) >= 3)
      await p.fill('#findLog', '')
      await p.selectOption('#severity', 'warn')
      assert.equal(await p.locator('.logRow .level.info').count(), 0)
      await p.selectOption('#severity', '')
      await p.click('#pauseLog')
      const frozen = await p.locator('.logRow').count()
      await openStream()
      await p.waitForTimeout(1400)
      assert.equal(await p.locator('.logRow').count(), frozen)
      await p.click('#pauseLog')
      await p.waitForFunction((n) => document.querySelectorAll('.logRow').length > n, frozen)
      await p.click('#clearLog')
      await p.waitForSelector('#noLogs')
      for (const width of [320, 393, 670, 875, 1150]) {
        await p.setViewportSize({ width, height: 795 })
        await p.waitForFunction(n => document.querySelectorAll('nav button:not([hidden])').length === n, width <= 850 ? 4 : 7)
        for (const name of ['preferences', 'streams', 'journal', 'config', 'policy', 'home']) {
          await nav(name)
          assert(
            await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
            'overflow ' + name + ' at ' + width,
          )
        }
      }
      await p.click('#switch')
      await p.waitForFunction(() => document.querySelector('#status').textContent === '代理未启动')
    } finally {
      target.closeAllConnections()
      target.close()
    }
    // Real engine. Each SOCKS fixture closes the handshake on loopback,
    // so the all-node probe can never reach an external destination.
    await p.setViewportSize({ width: 1240, height: 885 })
    await nav('config')
    await p.click('#newProfile')
    await p.click('#setupManual')
    const nodes = [
      '香港 01 · 九龙',
      '香港 02 · 中环',
      'HK 03 · 沙田',
      'JP · 东京 01',
      '日本 · 大阪 02',
      '新加坡 01',
      'US · Seattle',
      '美国 · 洛杉矶',
      '未命名节点',
    ]
    let attempts = 0
    const fixtures = await Promise.all(nodes.map(() => new Promise((resolve, reject) => {
      const server = require('node:net').createServer(socket => {
        attempts++
        socket.destroy()
      })
      server.once('error', reject).listen(0, '127.0.0.1', () => resolve(server.unref()))
    })))
    const routing = {
      mode: 'rule',
      proxies: nodes.map((name, i) => ({
        name,
        type: 'socks5',
        server: '127.0.0.1',
        port: fixtures[i].address().port,
      })),
      'proxy-groups': [{ name: '手动选择', type: 'select', proxies: [...nodes, 'DIRECT'] }],
      rules: ['MATCH,手动选择'],
    }
    await p.fill('#name', '地区测试')
    await p.fill('#yaml', JSON.stringify(routing))
    await p.click('#save')
    await p.click('.activate')
    await p.waitForFunction(
      () => document.querySelector('.currentProfile strong').textContent === '地区测试',
    )
    await nav('nodes')
    await p.click('#testAll')
    await p.waitForFunction(() => document.querySelector('#latencyStatus').textContent.includes('9 失败'))
    assert.equal(await p.locator('#latencyResults .slow').count(), nodes.length)
    assert.equal(attempts, nodes.length)
    await nav('home')
    await p.click('#switch')
    await p.waitForFunction(() => document.querySelector('#status').textContent === '代理已启动')
    await nav('nodes')
    await p.fill('#searchNodes', '九龙')
    await p.click('#testAll')
    await p.waitForFunction(() => document.querySelector('#latencyStatus').textContent.includes('9 失败') &&
      !document.querySelector('#latencyReport').hidden)
    assert.equal(attempts, 2 * nodes.length)
    assert.equal(await p.locator('.groupLine .delayValue.slow').first().textContent(), '失败')
    await p.fill('#searchNodes', '')
    for (const server of fixtures) server.close()
    const group = p.locator('#groups article').first()
    await group.locator('summary').first().waitFor()
    assert.equal(await group.locator('.regionBlock').count(), 6)
    await group.locator('summary').first().click()
    assert.equal(await group.locator('details[open]').count(), 5)
    await group.locator('.pick').filter({ hasText: '日本 · 大阪' }).click()
    await p.waitForFunction(() =>
      document.querySelector('#groups article .selected').textContent.includes('大阪'),
    )
    assert.equal(await group.locator('details[open]').count(), 5)
    await group.locator('summary').first().click()
    await p.waitForSelector('#toast', { state: 'hidden' })
    await p.evaluate(() => window.scrollTo(0, 0))
    await group.locator('.markNode').first().click()
    await p.waitForFunction(
      () => document.querySelector('#onlyStars span').textContent === '收藏 1',
    )
    await group.locator('.selected .markNode').click()
    await p.waitForFunction(
      () => document.querySelector('#onlyStars span').textContent === '收藏 2',
    )
    await p.screenshot({ path: 'build/Luma-regions.png' })
    await group.locator('.selected .editNode').click()
    await p.fill('#nodeAlias','主力线路')
    await p.fill('#nodeNote','低延迟 · 视频会议')
    await p.screenshot({path:'build/Luma-label10.png'})
    await p.click('#saveLabel')
    await p.fill('#searchNodes','视频会议')
    await p.waitForSelector('.pick .nodeMeta')
    assert((await group.locator('.selected .pick').textContent()).includes('主力线路'))
    await p.fill('#searchNodes','')
    assert(!await group.locator('.bulkNodes').isVisible())
    await group.locator('.groupMore').click()
    await group.locator('.bulkNodes').click()
    await p.click('#bulkAll')
    assert.equal(await p.locator('#bulkList input:checked').count(),9)
    await p.screenshot({path:'build/Luma-bulk10.png'})
    await p.click('#bulkDialog [data-dismiss]')
    await group.locator('.speedProbe').click()
    assert.equal(await p.inputValue('#speedNode'), '日本 · 大阪 02')
    assert.equal(await p.locator('#speedNode option').count(), 9)
    await p.selectOption('#speedSize', '5')
    await p.screenshot({ path: 'build/Luma-speed.png' })
    await p.click('#startSpeed')
    await p.waitForSelector('#speedNote')
    await p.waitForFunction(() =>
      document.querySelector('#speedStatus').textContent.includes('失败'),
    )
    assert((await group.locator('.selected').textContent()).includes('大阪'))
    await p.click('#stopSpeed')
    await p.waitForSelector('#speedNote', { state: 'hidden' })
    await group.locator('.watchProbe').click()
    assert.equal(await p.inputValue('#monitorStrategy'), 'quality')
    await p.selectOption('#monitorRegion', 'JP')
    assert((await p.textContent('#regionHint')).includes('名称推测'))
    await p.selectOption('#monitorTarget', 'custom')
    await p.fill('#probeURL', 'http://localhost/invalid')
    await p.click('#confirmMonitor')
    await p.waitForSelector('#probeError')
    await p.selectOption('#monitorTarget', 'cloudflare')
    assert((await p.textContent('#probeNote')).includes('www.gstatic.com'))
    await p.selectOption('#monitorStrategy', 'fastest')
    assert((await p.textContent('#strategyHint')).includes('最低'))
    await p.selectOption('#monitorInterval', '10')
    await p.waitForSelector('#monitorDialog')
    await p.selectOption('#monitorStrategy', 'quality')
    await p.screenshot({ path: 'build/Luma-failover.png' })
    await p.click('#monitorDialog [data-dismiss]')
    await p.click('#onlyStars')
    assert.equal(await group.locator('.pick').count(), 2)
    await p.selectOption('#regionFilter', 'JP')
    assert.equal(await group.locator('.pick').count(), 1)
    await p.click('#onlyStars')
    await p.reload()
    await nav('nodes')
    await p.waitForFunction(
      () => document.querySelector('#onlyStars span').textContent === '收藏 2',
    )
    await p.selectOption('#regionFilter', 'HK')
    assert.equal(await group.locator('.pick').count(), 3)
    await p.fill('#searchNodes', '沙田')
    assert.equal(await group.locator('.pick').count(), 1)
    await p.fill('#searchNodes', '不存在')
    await p.click('#clearNodes')
    await p.click('#bySource')
    const display = nodes.map(n => n === '日本 · 大阪 02' ? '主力线路' : n)
    assert.deepEqual(await group.locator('.pick span').allTextContents(), [...display, 'DIRECT'])
    assert((await group.locator('.selected .nodeMeta').textContent()).includes('日本 · 大阪 02'))
    await group.locator('.selected .editNode').click()
    await p.waitForSelector('#labelDialog[open]')
    assert.equal(await p.inputValue('#nodeNote'), '低延迟 · 视频会议')
    await p.fill('#nodeAlias','')
    await p.fill('#nodeNote','')
    await p.click('#saveLabel')
    await p.waitForSelector('#labelDialog',{state:'hidden'})
    assert.deepEqual(await group.locator('.pick span').allTextContents(), [...nodes, 'DIRECT'])
    await p.click('#byRegion')
    for (const width of [320, 393, 700, 880, 1240]) {
      await p.setViewportSize({ width, height: 885 })
      assert(
        await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
        'region overflow ' + width,
      )
    }
    await nav('home')
    await p.click('#switch')
    await p.waitForFunction(() => document.querySelector('#status').textContent === '代理未启动')
    await nav('config')
    await expandProfile(p)
    await p.locator('.currentProfile .historyBtn').click()
    await p.waitForSelector('#noTraffic')
    await p.click('#month')
    assert.equal(await p.locator('.dayBar').count(), 30)
    await p.click('#historyDialog [data-dismiss]')
    await nav('preferences')
    await p.click('#backupTools')
    await p.fill('#backupPassword', 'test-local-only')
    await p.fill('#repeatPassword', 'test-local-only')
    await p.click('#confirmBackup')
    // The race-instrumented core can take longer to process a backup on a shared runner.
    const backupWait = { timeout: 45000 }
    await p.waitForSelector('#backupResult', backupWait)
    const archive = tmp + '/backups/' + fs.readdirSync(tmp + '/backups')[0]
    assert(fs.readFileSync(archive, 'utf8').startsWith('LUMA1.'))
    await p.click('#restoreTab')
    await p.setInputFiles('#backupFile', archive)
    await p.waitForFunction(() => document.querySelector('#backupFilename').textContent.length > 0)
    await p.fill('#backupPassword', 'test-local-only')
    await p.click('#confirmBackup')
    await p.waitForSelector('#backupPreview', backupWait)
    assert(!(await p.textContent('#restoreNames')).includes('有差异'),'backing up the current catalog should produce no conflicts')
    await p.selectOption('#restoreMode','replace')
    assert(await p.isDisabled('#confirmBackup'))
    await p.check('#replaceAgree')
    assert(await p.isEnabled('#confirmBackup'))
    await p.selectOption('#restoreMode','merge')
    await p.screenshot({ path: 'build/Luma-backup.png' })
    await p.selectOption('#restoreMode','append')
    await p.click('#confirmBackup')
    await p.waitForSelector('#config', backupWait)
    assert.equal(await p.locator('.profileCard').count(), 4)
    // Simulate OS dialogs, updates and a month of traffic. Never launch an installer.
    let wakeStatus = null,
      refreshCalls = 0
    let recovery = false
    let startup = ''
    let installed = false,
      changes = 0
    await p.route('**/api', async (route) => {
      const { action, enabled } = route.request().postDataJSON()
      if (wakeStatus && (action === 'state' || action === 'refreshNetwork')) {
        if (action === 'refreshNetwork') {
          refreshCalls++
          wakeStatus = 'matched'
        }
        const response = await route.fetch({ postData: { action: 'state' } })
        return route.fulfill({
          json: {
            ...(await response.json()),
            desktop: true,
            platform: 'darwin',
            running: true,
            systemProxy: true,
            proxyCheck: wakeStatus,
            seconds: 432,
            session: { starts: 1, stops: 0, reloads: 0, wakes: 1, refreshes: 2 + refreshCalls },
          },
        })
      }
      if (['installService', 'removeService', 'tunService'].includes(action)) {
        if (action !== 'tunService') {
          assert.equal(enabled, true)
          installed = action === 'installService'
          changes++
        }
        return route.fulfill({
          json: { supported: true, installed, running: installed, busy: false },
        })
      }
      if (action === 'usageReport')
        return route.fulfill({
          json: {budget:{day:15,limit:24576},days:Array.from({ length: 30 }, (_, i) => ({
            date: '2026-11-' + String(i + 1).padStart(2, '0'),
            up: [231, 152, 389, 554, 97, 326, 204][i % 7] * 1048576,
            down: [534, 920, 1420, 681, 464, 1110, 2190][i % 7] * 1048576,
          }))},
        })
      if (action === 'checkUpdate' || action === 'downloadUpdate')
        return route.fulfill({
          json: { version: '1.0.1', available: true, installer: true },
        })
      if (action === 'login') return route.fulfill({ json: { supported: true, enabled: false } })
      if (action === 'startupMode' || action === 'tunRecovery') {
        if (action === 'tunRecovery') recovery = enabled
        else startup = route.request().postDataJSON().value
        const response = await route.fetch({ postData: { action: 'state' } })
        return route.fulfill({
          json: {
            ...(await response.json()),
            desktop: true,
            platform: 'windows',
            startup,
            tunRecovery: recovery,
          },
        })
      }
      if (action === 'state') {
        const response = await route.fetch()
        const state = await response.json()
        return route.fulfill({
          json: { ...state, desktop: true, platform: 'windows', startup, tunRecovery: recovery },
        })
      }
      return route.continue()
    })
    await p.reload()
    await p.waitForFunction(() => document.querySelector('#platform').textContent === 'Windows')
    await nav('preferences')
    await p.click('#changeService')
    await p.click('#cancelService')
    assert.equal(changes, 0)
    await p.click('#changeService')
    await p.click('#confirmService')
    await p.waitForFunction(() =>
      document.querySelector('#serviceState').textContent.includes('待命'),
    )
    assert.equal(changes, 1)
    await p.click('#tunRecovery')
    await p.waitForSelector('#tunRecovery[aria-checked=true]')
    assert.equal(recovery, true)
    await p.selectOption('#autoMode', 'tun')
    await p.waitForFunction(() =>
      document.querySelector('#autoHint').textContent.includes('常驻服务'),
    )
    await p.waitForSelector('#toast', { state: 'hidden' })
    await p.screenshot({ path: 'build/Luma-service-preview.png', fullPage: true })
    await p.click('#tunRecovery')
    await p.waitForSelector('#tunRecovery[aria-checked=false]')
    await p.click('#changeService')
    await p.click('#confirmService')
    await p.waitForFunction(() => document.querySelector('#serviceState').textContent === '未安装')
    assert.equal(changes, 2)
    await p.waitForSelector('#toast', { state: 'hidden' })
    await p.click('#viewHistory')
    await p.click('#week')
    await p.waitForSelector('#historyPlot .dayBar')
    await p.locator('#historyPlot .dayBar').nth(4).click()
    assert((await p.textContent('#historyDetail')).includes('11-28'))
    await p.screenshot({ path: 'build/Luma-history.png' })
    await p.click('[data-range=cycle]')
    assert.equal(await p.locator('.dayBar').count(),16)
    await p.click('[data-range=week]')
    assert.equal(await p.locator('.dayBar').count(),1)
    await p.click('#historyDialog [data-dismiss]')
    await p.locator('#customChannel').evaluate(node => {node.open = true})
    await p.fill('#updateURL', 'https://example.org/latest.json')
    await p.click('#checkUpdate')
    await p.click('#downloadUpdate')
    await p.click('#installUpdate')
    await p.waitForSelector('#installDialog')
    await p.click('#installDialog [data-dismiss]')
    wakeStatus = 'network'
    await p.reload()
    await p.waitForSelector('#failure:not([hidden])')
    assert((await p.textContent('#failure')).includes('网络服务已切换'))
    assert(!(await p.textContent('#systemHint')).includes('已接管'))
    await p.click('#health')
    assert((await p.textContent('#diagnosticRows')).includes('网络服务已切换'))
    await p.waitForSelector('#refreshNetwork')
    assert.deepEqual((await p.locator('#sessionStats dd').allTextContents()).slice(-4), [
      '2',
      '1',
      '0',
      '0',
    ])
    await p.screenshot({ path: 'build/Luma-network.png' })
    await p.click('#refreshNetwork')
    await p.waitForFunction(() => document.querySelector('#refreshResult').textContent === '已刷新')
    assert.equal(refreshCalls, 1)
    assert((await p.textContent('#diagnosticRows')).includes('与设置一致'))
    assert(await p.isHidden('#failure'))
    await p.click('#copyReport')
    const snapshot = await p.inputValue('#safeReport')
    assert(snapshot.includes('proxyCheck=matched') && snapshot.includes('refreshes=3 wakes=1'))
    await p.click('#healthDialog [data-dismiss]')
    wakeStatus = 'private-address.invalid'
    await p.waitForFunction(() =>
      document.querySelector('#failure').textContent.includes('暂时无法核对'),
    )
    await p.setViewportSize({ width: 660, height: 520 })
    await p.click('#health')
    await p.click('#copyReport')
    assert(!(await p.inputValue('#safeReport')).includes('private-address'))
    assert(
      await p.evaluate(() => {
        const pane = document.querySelector('#healthScroll')
        return (
          pane.clientHeight < pane.scrollHeight &&
          pane.scrollWidth <= pane.clientWidth &&
          document.documentElement.scrollWidth <= innerWidth
        )
      }),
    )
    await p.click('#healthDialog [data-dismiss]')
    assert.deepStrictEqual(errors, [])
    console.log('UI checks passed')
  } finally {
    if (browser) await browser.close()
    child.kill('SIGINT')
  }
})().catch((e) => {
  console.error(e)
  process.exitCode = 1
})
