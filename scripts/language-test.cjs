// Launch a new process and an empty browser context on every iteration.
// No profile imports, VPN connections or OS preference changes are needed.
const assert = require('node:assert/strict')
const { spawn } = require('node:child_process')
const { once } = require('node:events')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { chromium, webkit } = require('playwright')

// Check the actual error catalogue for every OS, even on hosts where that
// OS's native APIs cannot run. Use neutral parameters for formatted errors.
function coreErrors() {
  const messages = new Set()
  for (const folder of ['internal/engine', 'internal/sysproxy', 'internal/desktop', 'internal/device', 'mobile']) {
    const dir = path.join(__dirname, '..', folder)
    for (const file of fs.readdirSync(dir)) {
      if (!file.endsWith('.go') || file.endsWith('_test.go')) continue
      const source = fs.readFileSync(path.join(dir, file), 'utf8')
      for (const [, text] of source.matchAll(/(?:errors\.New|fmt\.Errorf)\("([^"]*[一-鿿][^"]*)"/g)) {
        messages.add(text.replaceAll('%s','Example').replaceAll('%d','7'))
      }
    }
  }
  return [...messages]
}

async function launch(browser, dir, lang, next) {
  const child = spawn(process.env.LUMA_BIN || './build/luma', ['-no-open', '-dir', dir])
  const exited = once(child, 'exit')
  let page
  try {
    const url = await new Promise((resolve, reject) => {
      const timer = setTimeout(() => reject(Error('Launcher timed out')), 15000)
      let output = ''
      child.stdout.on('data', chunk => {
        output += chunk
        const found = output.match(/http:\/\/127\S+/)
        if (found) {
          clearTimeout(timer)
          resolve(found[0])
        }
      })
      exited.then(() => reject(Error('Launcher stopped')), reject).finally(() => clearTimeout(timer))
    })
    page = await browser.newPage({ viewport: {width: 1240, height: 885} })
    const errors = []
    page.on('pageerror', e => errors.push(e.message))
    page.setDefaultTimeout(10000)
    const platform = process.env.LUMA_TEST_OS
    if (platform) {
      // Exercise platform-specific settings without changing OS network settings.
      await page.route('**/api', async route => {
        if (route.request().postDataJSON().action !== 'state') return route.continue()
        const response = await route.fetch()
        await route.fulfill({response, json: {...await response.json(), platform, desktop: true}})
      })
    }
    await page.goto(url)
    await page.waitForSelector('nav [data-page=preferences]')
    if (platform) assert.equal(await page.innerText('#platform'), {linux:'Linux', windows:'Windows', darwin:'macOS'}[platform])
    assert.equal(await page.getAttribute('html','lang'), lang === 'zh' ? 'zh-CN' : lang)
    const invalid = await page.evaluate(() =>
      call('language', {value:'invalid'}).catch(e => [e.message, e.original]))
    assert.deepEqual(invalid, [lang === 'zh' ? '不支持的界面语言' : 'Unsupported language.', '不支持的界面语言'])
    if (lang === 'en') {
      const remaining = await page.evaluate(messages => messages.filter(s => /[一-鿿]/.test(t(s))), coreErrors())
      assert.deepEqual(remaining, [], 'Untranslated core or system error')
      assert.deepEqual(await page.evaluate(() => [
        t('TCP · 连接被拒绝 · 目标端口 443'),
        t('规则集「工作入口」第 7 行格式有误'),
        t('更新服务返回 HTTP 503'),
        t('定时更新 · 配置 2失败，已保留原配置'),
        t('无法创建 VPN 接口'),
        t('自定义名称'),
      ]), [
        'TCP · Connection refused · Destination port 443',
        'Rule set “工作入口” has invalid syntax on line 7.',
        'The update service returned HTTP 503.',
        'Scheduled update · Profile 2 · Failed. Previous profile kept.',
        'Could not create a VPN interface.',
        '自定义名称',
      ])
      const untranslated = []
      for (const name of ['home','nodes','config','policy','streams','journal','preferences']) {
        await page.click('[data-page=' + name + ']')
        await page.waitForSelector('#' + name + ':not(.loading)')
        const labels = await page.evaluate(() => Array.from(document.querySelectorAll('body *'))
          .filter(el => el.getClientRects().length)
          .flatMap(el => [...el.childNodes].filter(n => n.nodeType === Node.TEXT_NODE).map(n => n.textContent.trim()))
          .filter(s => /[一-鿿]/.test(s) && !['简体中文', '直连示例'].includes(s)))
        untranslated.push(...labels.map(s => name + ' / ' + s))
      }
      assert.deepEqual([...new Set(untranslated)], [])
    }
    await page.click('nav [data-page=preferences]')
    await page.waitForSelector('[data-language=' + lang + '][aria-pressed=true]')
    if (next) {
      await page.click('[data-language=' + next + ']')
      await page.waitForSelector('[data-language=' + next + '][aria-pressed=true]')
    }
    assert.equal(fs.readFileSync(path.join(dir,'ui-language'),'utf8'), next || lang)
    assert.deepEqual(errors, [])
  } finally {
    child.kill('SIGTERM')
    await Promise.all([exited, page?.close()])
  }
}

;(async () => {
  const wk = process.env.LUMA_WEBKIT_PATH
  const browser = await (wk ? webkit : chromium).launch({executablePath: wk || process.env.CHROME})
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'luma-language-'))
  try {
    await launch(browser, dir, 'zh', 'en')
    await launch(browser, dir, 'en', 'zh')
    await launch(browser, dir, 'zh')
    console.log((wk ? 'WebKit' : 'Chromium') + ' · desktop restart, localized errors and settings OK')
  } finally {
    await browser.close()
    fs.rmSync(dir, {recursive:true, force:true})
  }
})().catch(error => {
  console.error(error)
  process.exitCode = 1
})
