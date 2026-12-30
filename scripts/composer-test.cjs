const { expandProfile } = require('./profile-test-helpers.cjs')
// Offline smoke test against the real desktop engine. No subscription or probe service required.
const { chromium } = require('playwright')
const { spawn } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const assert = require('node:assert/strict')
;(async () => {
  fs.mkdirSync('build', { recursive: true })
  const dir = fs.mkdtempSync(path.resolve('build/composer-'))
  const profile = {
    name: '个人订阅',
    mode: 'rule',
    port: 7890,
    yaml: `proxies:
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
    await p.click('[data-page=config]')
    await p.click('#newProfile')
    await p.click('#setupManual')
    await p.fill('#name', '办公订阅')
    await p.fill('#yaml', profile.yaml.replaceAll('demo-credential', 'second-credential'))
    await p.click('#save')
    await p.waitForFunction(() => document.querySelectorAll('.profileCard').length === 2)
    const before = catalog()
    await p.click('#newMix')
    await p.fill('#mixName', '个人与办公')
    await p.fill('#mixGroupName', '常用线路')
    await p.check('#mixSources input')
    await p.waitForFunction(() => document.querySelectorAll('#mixAll input:checked').length === 2)
    await p.click('#addMixGroup')
    await p.fill('#mixGroupName', '办公')
    await p.locator('#mixNodes input').first().check()
    await p.locator('#mixNodes input').last().check()
    await p.locator('#mixDialog').evaluate((el) => (el.scrollTop = 0))
    await p.screenshot({ path: 'build/Luma-compose13.png' })
    await p.click('#reviewMix')
    await p.waitForSelector('#mixReview:not([hidden])')
    assert((await p.textContent('#mixDelta')).includes('S2 · Tokyo 01'))
    assert(!(await p.textContent('#mixDialog')).includes('credential'))
    await p.screenshot({ path: 'build/Luma-diff13.png' })
    assert.deepEqual(before, catalog())
    await p.click('#applyMix')
    await expandProfile(p, '.profileCard:has(.editMix)')
    await p.waitForSelector('.editMix')
    let saved = catalog()
    assert.deepEqual(saved.entries.slice(0, 2), before.entries)
    assert.equal(saved.current, before.current)
    const mix = saved.entries[2]
    assert.equal(mix.name, '个人与办公')
    assert(mix.yaml.includes('MATCH,常用线路'))
    await p.click('.profileCard:has(.editMix) .profileMore')
    assert.equal(await p.textContent('#profileMenu [data-action=edit]'), '编辑组合')
    assert.equal(await p.textContent('#profileMenu [data-action=versions]'), '组合历史')
    assert.equal(await p.locator('#profileMenu :is([data-action=nodes],[data-action=refresh])').count(), 0)
    await p.click('#profileMenu [data-action=compare]')
    assert.equal(await p.inputValue('#compareB'), mix.id)
    await p.click('#compareDialog [data-dismiss]')
    await p.click('#compareProfiles')
    await p.selectOption('#compareB', mix.id)
    await p.waitForFunction(() =>
      document.querySelector('#compareDelta').textContent.includes('办公'),
    )
    await p.click('#compareDialog [data-dismiss]')
    await p.click('.editMix')
    await p.waitForSelector('#mixForm:not([hidden])')
    await p.click('#mixTabs button:last-child')
    assert.equal(await p.inputValue('#mixGroupName'), '办公')
    await p.click('#removeMixGroup')
    await p.click('#reviewMix')
    await p.waitForSelector('#applyMix:enabled')
    assert((await p.textContent('#mixDelta')).includes('移除策略组'))
    await p.click('#applyMix')
    await p.waitForSelector('#mixDialog', { state: 'hidden' })
    await p.click('.versionBtn')
    await p.waitForSelector('.rollbackBtn')
    assert(await p.isHidden('#fetchPreview'))
    await p.click('.rollbackBtn')
    await p.waitForSelector('#applyVersion:enabled')
    await p.click('#applyVersion')
    await p.waitForSelector('#versionsDialog', { state: 'hidden' })
    assert.equal(catalog().entries[2].yaml, mix.yaml)
    assert.deepEqual(errors, [])
    console.log('Compose, compare, rebuild, history, rollback and original profile isolation OK')
  } finally {
    if (browser) await browser.close()
    proc.kill()
    fs.rmSync(dir, { recursive: true, force: true })
  }
})()
