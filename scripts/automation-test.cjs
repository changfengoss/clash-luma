// Offline smoke test against the real desktop engine. No subscription or probe service required.
const { chromium } = require('playwright')
const { spawn } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const assert = require('node:assert/strict')
;(async () => {
  fs.mkdirSync('build', { recursive: true })
  const dir = fs.mkdtempSync(path.resolve('build/automation-'))
  const profile = {
    name: '个人订阅',
    mode: 'rule',
    port: 30784,
    yaml: `dns:
  enable: true
  nameserver: [127.0.0.1:5358]
  use-hosts: true
hosts:
  example.org: 192.0.2.33
proxies:
  - {name: Tokyo 01, type: trojan, server: 127.0.0.1, port: 41301, password: demo-credential}
  - {name: Hong Kong 02, type: trojan, server: 127.0.0.1, port: 41302, password: demo-credential}
proxy-groups:
  - {name: 日常线路, type: select, include-all: true}
rules:
  - DOMAIN-SUFFIX,example.org,日常线路
  - MATCH,日常线路`,
  }
  fs.writeFileSync(path.join(dir, 'profile.json'), JSON.stringify(profile))
  const proc = spawn(process.env.LUMA_BIN || './build/luma', ['-dir', dir, '-no-open'])
  const catalog = () => JSON.parse(fs.readFileSync(path.join(dir, 'profiles.json'), 'utf8'))
  let browser
  try {
    const url = await new Promise((resolve, reject) => {
      proc.once('exit', () => reject(new Error('Luma unavailable')))
      proc.stdout.on('data', (data) => {
        const m = data.toString().match(/http:\/\/127[^\s]+/)
        if (m) resolve(m[0])
      })
    })
    browser = await chromium.launch({ executablePath: process.env.CHROME, headless: true })
    const p = await browser.newPage({ viewport: { width: 1220, height: 890 } })
    p.setDefaultTimeout(18000)
    const errors = []
    p.on('pageerror', (err) => errors.push(err.message))
    await p.goto(url)
    await p.waitForSelector('#switch:enabled')
    await p.click('#netActions')
    await p.waitForSelector('#actionPanel')
    await p.click('#actToggle')
    await p.waitForFunction(() => state.running && state.hasDNS)
    await p.waitForSelector('#networkDialog', {state:'hidden'})
    assert.match(await p.innerText('#routeQuality'), /Shift \+ K/)
    await p.keyboard.press('Control+Shift+k')
    await p.waitForSelector('#routePicker[open]')
    assert.equal(await p.locator('#pickerList button').count(),2)
    await p.screenshot({path:'build/Luma-tray-picker.png'})
    await p.click('#routePicker [data-dismiss]')
    // Only simulate the OS tray's one-shot envelope. Selections still
    // execute against the actual Go engine and catalog on disk.
    let panel = 'health'
    async function menu(r) {
      const req=r.request().postDataJSON()
      if (req.action==='takePanel') {
        const target=panel
        panel=''
        return r.fulfill({json:{panel:target}})
      }
      if(req.action!=='state' || !panel)return r.continue()
      const response=await r.fetch()
      await r.fulfill({response,json:{...await response.json(),panelReady:true}})
    }
    await p.route('**/api',menu)
    await p.waitForSelector('#healthDialog[open]')
    await p.click('#healthDialog [data-dismiss]')
    panel='route'
    await p.waitForSelector('#routePicker[open]')
    await p.unroute('**/api',menu)
    const initial = (await p.locator('#pickerList .picked').innerText()).includes('Tokyo 01') ? 'Tokyo 01' : 'Hong Kong 02'
    const alternate = initial === 'Tokyo 01' ? 'Hong Kong 02' : 'Tokyo 01'
    await p.locator('#pickerList button:enabled').filter({hasText: alternate}).click()
    await p.waitForSelector('#routePicker',{state:'hidden'})
    assert.equal(catalog().entries[0].selected['日常线路'],alternate)
    await p.click('#dashRoute')
    await p.locator('#pickerList button:enabled').filter({hasText: initial}).click()
    await p.waitForSelector('#routePicker',{state:'hidden'})
    assert.equal(catalog().entries[0].selected['日常线路'],initial)
    console.log('Tray routing, diagnostics, keyboard and desktop picker OK')
    await p.click('#netScenes')
    await p.click('#newScene')
    await p.fill('#sceneName', '日常上网')
    await p.selectOption('#sceneWhen', 'wifi')
    await p.selectOption('#sceneGroup', '日常线路')
    await p.selectOption('#sceneNode', 'Hong Kong 02')
    await p.click('#sceneSave')
    await p.waitForSelector('#netError:not([hidden])')
    assert.equal(catalog().scenes, undefined)
    await p.check('#sceneApprove')
    await p.click('#sceneSave')
    await p.waitForSelector('#sceneList .netCard')
    await p.click('#newScene')
    await p.fill('#sceneName', '视频模式')
    await p.selectOption('#sceneMode', 'global')
    await p.click('#sceneSave')
    await p.waitForFunction(() => document.querySelectorAll('#sceneList .netCard').length === 2)
    await p.click('#sceneList .secondary')
    await p.waitForFunction(() => state.automation?.last)
    assert.equal(catalog().entries[0].selected['日常线路'], 'Hong Kong 02')
    await p.screenshot({ path: 'build/Luma-scenes14.png' })
    await p.click('#pauseScene')
    await p.waitForFunction(() => state.automation.paused)
    await p.click('#netTabs [data-net=dns]')
    await p.fill('#dnsDomain', 'example.org')
    await p.click('#dnsGo')
    await p.waitForSelector('#dnsResult code')
    assert.equal(await p.textContent('#dnsResult code'), '192.0.2.33')
    await p.click('#dnsCapture')
    await p.waitForSelector('#dnsLive:not([hidden])')
    await p.screenshot({ path: 'build/Luma-dns14.png' })
    await p.click('#dnsCapture')
    await p.waitForSelector('#dnsLive', { state: 'hidden' })
    await p.click('#networkDialog [data-dismiss]')
    await p.keyboard.press('Control+k')
    await p.waitForSelector('#pinList .pinScene')
    await p.screenshot({ path: 'build/Luma-actions14.png' })
    await p.locator('#pinList .secondary').last().click()
    await p.waitForFunction(() => state.mode === 'global')
    await p.click('#netTabs [data-net=scenes]')
    await p.locator('#sceneList .netBtns .link').first().click()
    await p.locator('#sceneList .netBtns .link').nth(1).click()
    await p.waitForFunction(() => state.scenes.length === 1)
    await p.click('#networkDialog [data-dismiss]')
    await p.click('#switch')
    await p.waitForFunction(() => !state.running)
    assert.deepEqual(errors, [])
    console.log(
      'Desktop quick actions, DNS via local hosts, scene opt-in, apply, pause, delete and shortcut OK',
    )
  } finally {
    if (browser) await browser.close()
    proc.kill()
    fs.rmSync(dir, { recursive: true, force: true })
  }
})()
