// Offline exercise against a real core. Proxy addresses are loopback and never probed.
const { chromium } = require('playwright')
const { spawn } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const assert = require('node:assert/strict')

;(async () => {
  fs.mkdirSync('build', {recursive:true})
  const dir = fs.mkdtempSync(path.resolve('build/scale-'))
  const count = 2000
  const yaml = ['proxies:']
  for (let i = 0; i < count; i++) {
    yaml.push(' - {name: Tokyo ' + String(i).padStart(4,'0') + ', type: trojan, server: 127.0.0.1, port: 41990, password: fixture}')
  }
  yaml.push('proxy-groups:', ' - {name: Japan, type: select, include-all: true}', 'rules: ["MATCH,Japan"]')
  fs.writeFileSync(path.join(dir, 'profile.json'), JSON.stringify({
    name:'大订阅测试', port:31768, mode:'rule', yaml:yaml.join('\n'),
  }))
  const proc = spawn(process.env.LUMA_BIN || './build/luma',['-dir',dir,'-no-open'])
  let browser
  try {
    const url = await new Promise((resolve,reject) => {
      proc.once('exit',()=>reject(Error('No UI')))
      proc.stdout.on('data', b=>{
        const m = b.toString().match(/http:\/\/127[^\s]+/)
        if (m) resolve(m[0])
      })
    })
    browser = await chromium.launch({executablePath:process.env.CHROME,headless:true})
    const page = await browser.newPage({viewport:{width:1200,height:820}})
    page.setDefaultTimeout(45000)
    const errors = []
    page.on('pageerror', e=>errors.push(e.message))
    await page.goto(url)
    await page.click('#switch:enabled')
    await page.waitForFunction(()=>state?.running)
    const sizes = await page.evaluate(async () => {
      const full = await call('state')
      const compact = await call('state',{nodeVersion:full.nodeVersion})
      const fallback = await call('state',{nodeVersion:'old'})
      const size = o=>new TextEncoder().encode(JSON.stringify(o)).length
      return {fullBytes:size(full),steadyBytes:size(compact),omitted:compact.nodesUnchanged,
        recovered:fallback.groups.find(g=>g.name==='Japan').nodes.length}
    })
    assert(sizes.omitted && sizes.steadyBytes * 10 < sizes.fullBytes)
    assert.equal(sizes.recovered,count)
    await page.click('[data-page=nodes]')
    await page.waitForSelector('.moreNodes')
    const first = await page.locator('.node').count()
    assert(first < 300)
    await page.locator('.moreNodes').first().click()
    assert(await page.locator('.node').count() > first)
    await page.fill('#searchNodes','Tokyo 1999')
    await page.locator('.pick').filter({hasText:'Tokyo 1999'}).first().click()
    await page.waitForFunction(()=>state.groups.some(g=>g.current==='Tokyo 1999'))
    await page.fill('#searchNodes','')
    await page.waitForFunction(()=>state.nodesUnchanged && !reading)
    assert(await page.locator('.node.selected').filter({hasText:'Tokyo 1999'}).count() > 0)
    assert.equal(await page.evaluate(()=>state.groups.find(g=>g.name==='Japan').nodes.length),count)
    await page.screenshot({path:'build/Luma-scale16.png'})
    assert.deepEqual(errors,[])
    console.log(JSON.stringify({nodes:count,initialRows:first,...sizes}))
  } finally {
    if (browser) await browser.close()
    proc.kill('SIGTERM')
    if (proc.exitCode===null) await new Promise(resolve=>proc.once('exit',resolve))
    fs.rmSync(dir,{recursive:true,force:true})
  }
})().catch(e=>{console.error(e);process.exitCode=1})
