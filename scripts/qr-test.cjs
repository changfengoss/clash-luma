// Exercises the actual desktop API and bundled decoder using only offline fixtures.
const { chromium } = require('playwright')
const { spawn } = require('node:child_process')
const fs = require('node:fs')
const assert = require('node:assert/strict')
const { image, link } = require('./qr-subscription.cjs')

async function test() {
  const dir = fs.mkdtempSync('build/qr-test-')
  const child = spawn(process.env.LUMA_BIN || './build/luma', ['-no-open', '-dir', dir])
  let browser
  try {
    const url = await new Promise((resolve, reject) => {
      child.stdout.on('data', (data) => {
        const match = data.toString().match(/http:\/\/127\S+/)
        if (match) resolve(match[0])
      })
      child.once('error', reject)
      child.once('exit', () => reject(Error('Test server stopped')))
    })
    browser = await chromium.launch({ executablePath: process.env.CHROME, headless: true })
    const page = await browser.newPage({ viewport: { width: 1152, height: 800 } })
    const calls = [],
      errors = []
    let testSave = false
    const plans = []
    page.on('pageerror', (e) => errors.push(e.message))
    await page.route('**/*', (route) => {
      const r = route.request()
      if (new URL(r.url()).origin !== new URL(url).origin) {
        errors.push('unexpected external request')
        return route.abort()
      }
      if (r.method() === 'POST') {
        const action = r.postDataJSON().action
        calls.push(action)
        if (action === 'geoPlan') plans.push(r.postDataJSON())
        if (action === 'add' && testSave) return route.continue()
        if (['download', 'add', 'save', 'start', 'refresh', 'geoBegin', 'system', 'tun'].includes(action)) return route.abort()
      }
      return route.continue()
    })
    await page.goto(url)
    await page.waitForFunction(() => !!state)
    await page.click('[data-page=config]')
    await page.waitForSelector('#library')
    assert(await page.isHidden('#quickScan'))
    const deliver = async (event, copies = 1, mime = 'image/gif', picture = image) =>
      page.evaluate(
        ({ image, event, copies, mime }) => {
          const dt = new DataTransfer()
          const bytes = Uint8Array.from(atob(image.split(',')[1]), (ch) => ch.charCodeAt(0))
          for (let n = 0; n < copies; n++)
            dt.items.add(new File([bytes], n + '.gif', { type: mime }))
          const e =
            event === 'paste'
              ? new ClipboardEvent(event, { clipboardData: dt, bubbles: true, cancelable: true })
              : new DragEvent(event, { dataTransfer: dt, bubbles: true, cancelable: true })
          return !document.querySelector('#config').dispatchEvent(e)
        },
        { image: picture, event, copies, mime },
      )
    assert(await deliver('dragover'))
    assert(await page.isVisible('#qrDrop'))
    assert(await deliver('drop'))
    await page.waitForSelector('#qrDialog')
    assert(await page.isHidden('#qrDrop'))
    assert.equal(await page.textContent('#qrSummary'), 'HTTPS 订阅 · sub.example.org')
    assert(!(await page.textContent('#qrDialog')).includes('demo-'))
    assert.equal(await page.inputValue('#url'), '')
    await page.screenshot({ path: 'build/QR-desktop-review.png' })
    await page.keyboard.press('Escape')
    await page.waitForFunction(() => !qrPending)
    assert(await page.isVisible('#library'))
    // Plain text paste in existing fields must be left to the platform.
    assert(
      await page.evaluate(() => {
        const dt = new DataTransfer()
        dt.setData('text/plain', 'ordinary text')
        return document
          .querySelector('#profileSearch')
          .dispatchEvent(
            new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }),
          )
      }),
    )
    assert(await deliver('paste', 2))
    assert((await page.textContent('#toast')).includes('一张'))
    assert(await deliver('paste', 1, 'image/svg+xml'))
    assert((await page.textContent('#toast')).includes('PNG'))
    const grid = await require('./qr-grid.cjs')(page)
    // A regular grid generates many false finder triples. Detect the physical
    // symbols first and deduplicate only when asking which payload to import.
    const repeated = await page.evaluate(async src => {
      const img = new Image()
      img.src = src
      await img.decode()
      const canvas = document.createElement('canvas')
      const ctx = canvas.getContext('2d')
      const w = canvas.width = 1280, h = canvas.height = 960
      ctx.imageSmoothingEnabled = false
      ctx.fillStyle = 'white'
      ctx.fillRect(0, 0, w, h)
      for (let i = 0; i < 12; i++) ctx.drawImage(img, i % 4 * 320 + 35, Math.floor(i / 4) * 320 + 35, 250, 250)
      const codes = readQRs(ctx.getImageData(0, 0, w, h).data, w, h)
      return [codes.length, qrSource(await chooseQRResult(codes))]
    }, image)
    assert.deepEqual(repeated, [12, link])
    const before = calls.length
    assert(await deliver('drop', 1, 'image/png', grid))
    await page.waitForSelector('#qrChoices[open]')
    assert.equal(await page.locator('.qrOption').count(), 2)
    assert.doesNotMatch(await page.locator('#qrChoices').evaluate(el=>el.outerHTML), /demo-|550e8400|subscription\?t=/)
    await page.screenshot({path:'build/QR-desktop-choices.png'})
    await page.keyboard.press('Escape')
    await page.waitForFunction(()=>!qrPending)
    assert(await page.isVisible('#library'))
    assert(!calls.slice(before).some(a=>['parseImport','download','previewImport','add','save'].includes(a)))
    assert(await deliver('paste', 1, 'image/png', grid))
    await page.waitForSelector('#qrChoices[open]')
    await page.locator('.qrOption').filter({hasText:'sub.example.org'}).click()
    await page.waitForSelector('#qrDialog[open]')
    assert.equal(await page.textContent('#qrSummary'), 'HTTPS 订阅 · sub.example.org')
    await page.click('#useQR')
    await page.waitForFunction((link) => document.querySelector('#url').value === link, link)
    assert.equal(await page.inputValue('#yaml'), '')
    assert.equal(await page.getAttribute('#url', 'type'), 'text')
    assert.equal(await page.getAttribute('#url', 'autocomplete'), 'off')
    await page.fill('#yaml', 'keep this draft')
    await page.evaluate(() => {
      receiveQR(async () => Array.from({length: 14}, (_,i) => ({
        code:'https://example.org/fixture?token='+i, x:0.1+(i%4)*0.07, y:0.1+Math.floor(i/4)*0.2,
      })))
    })
    await page.waitForSelector('#qrChoices[open]')
    assert.equal(await page.locator('.qrOption').count(),12)
    assert(await page.isHidden('#qrMap'))
    assert.match(await page.locator('.qrOption').nth(1).textContent(), /第 1 行 · 从左数第 2 个/)
    await page.locator('.qrOption').last().scrollIntoViewIfNeeded()
    assert(await page.locator('#qrOptions').evaluate(el=>el.scrollTop>0))
    await page.evaluate(()=>window.lumaVisibility(false))
    await page.waitForFunction(()=>!qrPending)
    await page.evaluate(()=>window.lumaVisibility(true))
    assert.equal(await page.inputValue('#yaml'),'keep this draft')
    assert.equal(await page.locator('#qrChoices button.qrOption').count(),0)
    const chooser = page.waitForEvent('filechooser')
    await page.click('#chooseQR')
    await (
      await chooser
    ).setFiles({
      name: 'qr.gif',
      mimeType: 'image/gif',
      buffer: Buffer.from(image.split(',')[1], 'base64'),
    })
    await page.click('#qrDialog [data-dismiss]')
    assert.equal(await page.inputValue('#yaml'), 'keep this draft')
    await page.waitForFunction(() => !qrPending)
    assert.deepEqual(
      await page.evaluate(() =>
        [
          'clash://install-config?url=http://sub.example.org/',
          'clash://install-config?url=https://first.test&url=https://second.test',
          'clash://install-config?url=javascript:demo',
          'clash://install-config?url=clash://install-config',
        ].map((text) => {
          try {
            qrSource(text)
            return false
          } catch {
            return true
          }
        }),
      ),
      [true, true, true, true],
    )
    await page.evaluate(() => receiveQR(async () => 'http://sub.example.org/'))
    assert(await page.isHidden('#qrDialog'))
    assert.equal(await page.inputValue('#yaml'), 'keep this draft')
    await page.click('#cancelEdit')
    await page.click('#dropDraft')
    await page.waitForSelector('#library')
    // Decode a real single-node QR, then exercise the same native scanner callback
    // for a Base64 list. Neither case should turn into a subscription download.
    await page.setInputFiles('#qrFile',{name:'vless.png',mimeType:'image/png',
      buffer:Buffer.from(require('./vless-qr.cjs').split(',')[1],'base64')})
    await page.waitForSelector('#qrDialog[open]')
    assert.match(await page.textContent('#qrSummary'),/1 个节点/)
    assert.doesNotMatch(await page.innerText('#qrDialog'),/550e8400|example.org|127.0.0.1/)
    await page.click('#useQR')
    await page.waitForFunction(()=>!qrPending && document.querySelector('#yaml').value.includes('vless'))
    assert.equal(await page.inputValue('#name'),'Tokyo')
    assert.equal(await page.inputValue('#url'),'')
    await page.click('#cancelEdit')
    await page.click('#dropDraft')
    await page.waitForSelector('#library')
    await page.evaluate(() => { receiveQR(async()=>btoa('trojan://test-only@127.0.0.1:443#One\ntrojan://test-only@127.0.0.1:8443#Two')) })
    await page.waitForSelector('#qrDialog[open]')
    assert.match(await page.textContent('#qrSummary'),/2 个节点/)
    await page.click('#qrDialog [data-dismiss]')
    await page.waitForFunction(()=>!qrPending)
    // The decoder can complete after the user navigates away.
    await page.evaluate(() => {
      receiveQR(
        () =>
          new Promise((resolve) => {
            window.lateQR = resolve
          }),
      )
    })
    await page.click('[data-page=home]')
    await page.evaluate((link) => window.lateQR(link), link)
    await page.waitForFunction(() => !qrPending)
    assert(await page.isHidden('#qrDialog'))
    assert(!(await deliver('paste')))
    assert.equal(await page.inputValue('#url'), '')
    assert.equal(calls.filter((a) => a === 'parseImport').length, 6)
    assert(!calls.some((a) => ['download', 'save', 'add', 'start', 'refresh'].includes(a)))
    assert.deepEqual(errors, [])
    console.log(
      'QR desktop: file, paste, drop, cancellation, malformed URLs, stale responses, privacy OK',
    )
    testSave = true
    await page.click('[data-page=config]')
    await page.click('#newProfile')
    await page.click('#setupManual')
    assert.equal(await page.textContent('#saveStart'), '保存并启动本地代理')
    await page.fill('#name', '地区规则测试')
    await page.fill('#yaml', 'proxies: [{name: Tokyo, type: trojan, server: 127.0.0.1, port: 1234, password: fixture}]\nrules: ["GEOSITE,cn,Tokyo","GEOIP,CN,DIRECT","IP-ASN,123,DIRECT"]')
    await page.click('#saveStart')
    await page.waitForSelector('#geoDialog')
    assert.deepEqual(await page.locator('#geoFiles span').allTextContents(), ['GeoIP', 'GeoSite', 'ASN'])
    assert.equal(await page.inputValue('#geoNode'), 'Tokyo')
    assert.equal(await page.textContent('#profileName'), '地区规则测试')
    await page.screenshot({ path: 'build/desktop-geo-preview.png' })
    await page.click('#geoCancel')
    await page.waitForSelector('#switch:enabled')
    // Exercise all desktop launch paths against the real engine, without
    // changing the host network or initiating a download.
    for (const action of ['start', 'system', 'tun']) {
      await page.evaluate((name) => { void perform(name, { enabled: true }) }, action)
      await page.waitForSelector('#geoDialog')
      assert.equal(plans.at(-1).forTun, action === 'tun')
      await page.keyboard.press('Escape')
      await page.waitForSelector('#switch:enabled')
    }
    assert.equal(plans.length, 4)
    assert(!calls.some((a) => ['geoBegin', 'start', 'system', 'tun'].includes(a)))
    assert.equal(await page.textContent('#status'), '代理未启动')
    await page.click('#health')
    await page.click('#runDiagnosis')
    await page.waitForSelector('#diagnosisAction')
    assert.equal(await page.locator('#diagnosisResult .warn').count(), 3)
    assert((await page.textContent('#diagnosisResult')).includes('GeoSite'))
    assert(!(await page.textContent('#diagnosisResult')).includes('Tokyo'))
    await page.screenshot({ path: 'build/desktop-diagnose.png' })
    await page.click('#diagnosisAction')
    assert(!calls.includes('geoBegin'))
    assert.deepEqual(errors, [])
    console.log('Desktop offline save, selected profile, region preflight and cancel OK')
  } finally {
    if (browser) await browser.close()
    child.kill()
    fs.rmSync(dir, { recursive: true, force: true })
  }
}
test().catch((error) => {
  console.error(error)
  process.exitCode = 1
})
