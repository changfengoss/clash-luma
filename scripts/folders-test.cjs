// Offline library integration. Native UI variants forward JSON to the same
// disposable engine. Network fetches and OS-only actions use local fixtures.
const {chromium, webkit} = require('playwright')
const {spawn} = require('node:child_process')
const fs = require('node:fs')
const assert = require('node:assert/strict')
const yaml = port => 'proxies: [{name: Tokyo, type: trojan, server: 127.0.0.1, port: ' + port + ', password: fixture-only}]'
async function check(browser, platform) {
  const mobile = ['android','ios'].includes(platform)
  const tmp = fs.mkdtempSync('build/folders-')
  fs.writeFileSync(tmp + '/profile.json',JSON.stringify({name:'个人订阅',url:'https://example.invalid/a',port:7890,yaml:yaml(4443)}))
  const child = spawn(process.env.LUMA_BIN || './build/luma',['-no-open','-dir',tmp])
  const catalog = () => JSON.parse(fs.readFileSync(tmp + '/profiles.json','utf8'))
  child.on('exit', () => fs.rmSync(tmp,{recursive:true,force:true}))
  child.stderr.pipe(process.stderr)
  const viewport = mobile ? {width:393,height:852} : {width:1140,height:865}
  const page = await browser.newPage({viewport, isMobile:mobile, hasTouch:mobile})
  page.setDefaultTimeout(7500)
  const errors = [], refresh = []
  let batch=null, draft=null
  page.on('pageerror', e => {errors.push(e.message);console.error(e.message)})
  page.on('request',r=>{if (!r.url().startsWith('http://127.0.0.1:')) errors.push('unexpected external request')})
  try {
    const url = await new Promise((resolve,reject) => {
      child.once('error', reject)
      child.stdout.on('data', b => { const m=b.toString().match(/http:\/\/127[^\s]+/); if(m) resolve(m[0]) })
      child.on('exit', () => reject(Error('No launcher')))
    })
    if (mobile) await page.addInitScript(platform=>{
      const secret = location.hash.slice(1)
      async function request(id,data) {
        const action = JSON.parse(data).action
        let result
        if (action==='privacyStatus') result={accepted:true,revision:3,language:'zh'}
        else if (action==='scanQR') result={codes:[
          {code:'trojan://test@127.0.0.1:6443#NotChosen',x:.23,y:.5},
          {code:'trojan://test@127.0.0.1:8443#Osaka',x:.75,y:.5},
        ]}
        else if (action==='openConfigFile') result={yaml:'trojan://test@127.0.0.1:9443#Kyoto'}
        else if (action==='refreshPolicy') result={policy:'auto'}
        else {
          const r=await fetch('/api',{method:'POST',headers:{Authorization:'Bearer '+secret,'Content-Type':'application/json'},body:data})
          result=await r.json()
          if(result.profiles) Object.assign(result,{vpn:true,vpnPhase:'idle',desktop:false,platform,protected:true,theme:platform==='android'?'dark':'light'})
        }
        window.lumaReply(id,JSON.stringify(result))
      }
      if(platform==='android') window.LumaNative={request}
      else window.webkit={messageHandlers:{luma:{postMessage:({id,data})=>request(id,data)}}}
    },platform)
    await page.route('**/api',async route=>{
      const req = route.request().postDataJSON()
      if (draft && req.action === 'draftRead') return route.fulfill({json:draft})
      if (draft && req.action === 'draftDrop') {
        draft=null
        return route.fulfill({json:{mode:'off'}})
      }
      if (draft && req.action === 'state') {
        const response=await route.fetch()
        return route.fulfill({json:{...await response.json(),platform,drafts:{mode:'off',pending:true}}})
      }
      if (req.action === 'batch' || (batch && req.action === 'state')) {
        if (req.action === 'batch') {
          if (req.target!=='folder' || !req.folder) return route.fulfill({json:{error:'Expected folder'}})
          batch={all:true,folder:req.folder,total:2,times:{'1 · 个人订阅 / Tokyo':31,'3 · 工作专线 / Tokyo':44}}
        }
        const response=await route.fetch({postData:{action:'state'}})
        return route.fulfill({json:{...await response.json(),platform,batch}})
      }
      if (req.action === 'refresh') {
        refresh.push(req.id)
        if(refresh.length===1) return route.fulfill({json:{error:'下载超时'}})
        const response=await route.fetch({postData:{action:'state'}})
        return route.fulfill({json:{...await response.json(),refreshChanged:true}})
      }
      if (req.action === 'download') return route.fulfill({json:{yaml:yaml(7443)}})
      if (!mobile && ['state','folder','add','applyMix','appendNodes','createInbox'].includes(req.action)) {
        const response = await route.fetch()
        return route.fulfill({response,json:{...await response.json(),platform}})
      }
      return route.continue()
    })
    await page.goto(url)
    await page.waitForSelector('#switch:enabled')
    await page.click('[data-page=config]')
    await page.waitForSelector('.currentProfile')
    const original=catalog().current
    assert.equal(await page.locator('.libraryFolder').count(),0)
    const row = name => page.locator('.libraryFolder').filter({has:page.getByText(name,{exact:true}).and(page.locator('.folderToggle strong'))})
    const action = key => page.locator('#profileMenu [data-action='+key+']').click()
    const click = (name,selector) => row(name).locator(selector).first().click()
    const submit = async () => {
      await page.click('#folderSubmit')
      await page.waitForSelector('#folderDialog',{state:'hidden'})
    }
    const create = async name => {
      await page.click('#newFolder')
      await page.fill('#folderName',name)
      await submit()
      await row(name).waitFor()
    }
    const manage = async (name,key) => {
      await click(name,'.folderMore')
      await action(key)
    }
    const plus = async (name,key) => {
      await click(name,'.folderAdd')
      await action(key)
    }
    const paste = async link => {
      await plus('自建服务器','paste')
      await page.fill('#manualLink',link)
      await page.waitForSelector('#confirmLink:enabled')
    }
    const finish = async () => {
      await page.click('#confirmLink')
      await page.waitForSelector('#incomingDialog',{state:'hidden'})
    }
    const shot = async name => {
      await page.waitForTimeout(220)
      await page.screenshot({path:'build/Luma-folders-'+platform+'-'+name+'.png',animations:'disabled'})
    }
    await create('常用订阅')
    await page.click('.profileMore')
    await action('move')
    await submit()
    await row('常用订阅').locator('.currentProfile').waitFor()
    await create('自建服务器')
    await create('其他')
    await manage('其他','rename')
    await page.fill('#folderName','常用订阅')
    await page.click('#folderSubmit')
    await page.waitForSelector('#folderError:not([hidden])')
    await page.fill('#folderName','旅行备用')
    await submit()
    await manage('旅行备用','up')
    await page.waitForFunction(() => document.querySelectorAll('.folderToggle strong')[1]?.textContent==='旅行备用')
    await manage('常用订阅','pin')
    await page.waitForSelector('.folderPin')
    await paste('trojan://test@127.0.0.1:443#Tokyo')
    assert.equal(await page.inputValue('#importTarget'),'inbox')
    await finish()
    await row('自建服务器').locator('.profileCard').waitFor()
    const inbox=catalog().entries.find(p=>p.inbox)
    assert(inbox && inbox.folder===catalog().folders.find(f=>f.name==='自建服务器').id)
    await paste('trojan://test@127.0.0.1:443#Alias')
    assert.equal(await page.inputValue('#importTarget'),inbox.id)
    assert.equal(await page.textContent('#confirmLink'),'完成')
    await finish()
    await paste('trojan://test@127.0.0.1:1443#Seoul')
    await finish()
    assert.equal(catalog().entries.length,2)
    assert.match(catalog().entries[1].yaml,/Seoul/)
    if (mobile) {
      for (const key of ['scan','file']) {
        await plus('自建服务器',key)
        if (key==='scan') await page.locator('.qrOption').nth(1).click()
        await page.waitForSelector('#confirmLink:enabled')
        assert.equal(await page.inputValue('#importTarget'),inbox.id)
        await finish()
      }
      assert.match(catalog().entries[1].yaml,/Osaka/)
      assert.doesNotMatch(catalog().entries[1].yaml,/NotChosen/)
      assert.match(catalog().entries[1].yaml,/Kyoto/)
    }
    await plus('常用订阅','paste')
    await page.fill('#manualLink','https://example.invalid/b')
    await finish()
    await page.waitForFunction(()=>document.querySelector('#yaml').value.includes('7443'))
    if (mobile) {
      await page.waitForSelector('#profilePreview[data-phase=ready]')
      assert.match(await page.textContent('#reviewLocation'),/常用订阅/)
      await page.click('#cancelEdit')
      await action('paste')
      assert.match(await page.textContent('#importFolder'),/常用订阅/)
      await page.fill('#manualLink','https://example.invalid/b')
      await finish()
      await page.waitForSelector('#profilePreview[data-phase=ready]')
      await page.click('#editRaw')
    }
    await page.fill('#name','工作专线')
    await page.click('#save')
    await page.waitForSelector('#editor',{state:'hidden'})
    assert.equal(catalog().entries[2].folder,catalog().entries[0].folder)
    await page.evaluate(async yaml=>{
      const folder=state.folders.find(f=>f.name==='旅行备用').id
      show(await call('add',{folder,profile:{name:'亚洲优选',port:7890,yaml,url:'https://example.invalid/c'}}))
    },yaml(2443))
    await manage('常用订阅','refresh')
    await page.waitForFunction(()=>document.querySelector('#toast').textContent.includes('已检查 2/2'))
    assert.deepEqual(refresh,[original,catalog().entries[2].id])
    assert.equal(catalog().current,original)
    await click('自建服务器','.folderToggle')
    await row('自建服务器').locator('.folderToggle[aria-expanded=false]').waitFor()
    await page.fill('#profileSearch','Seoul')
    await row('自建服务器').locator('.profileCard').waitFor()
    assert.equal(await page.locator('.profileCard').count(),1)
    await click('自建服务器','.folderToggle')
    await row('自建服务器').locator('.folderToggle[aria-expanded=false]').waitFor()
    assert.equal(await page.inputValue('#profileSearch'),'Seoul')
    await click('自建服务器','.folderToggle')
    await row('自建服务器').locator('.profileCard').waitFor()
    await page.fill('#profileSearch','')
    await row('自建服务器').locator('.folderToggle[aria-expanded=false]').waitFor()
    await page.reload()
    await page.waitForSelector('#switch:enabled')
    await page.click('[data-page=config]')
    await row('自建服务器').locator('.folderToggle[aria-expanded=false]').waitFor()
    await click('自建服务器','.folderToggle')
    await click('旅行备用','.folderToggle')
    await row('旅行备用').locator('.folderToggle[aria-expanded=false]').waitFor()
    assert.deepEqual(await page.locator('.folderToggle strong').allTextContents(),['常用订阅','旅行备用','自建服务器'])
    await shot('list')
    await click('自建服务器','.folderAdd')
    await page.waitForSelector('#profileMenu [data-action=paste]')
    await shot('add')
    await page.click('#profileMenu [data-dismiss]')
    if (mobile) await click('常用订阅','.folderMore')
    else await row('常用订阅').locator('.folderToggle').click({button:'right',position:{x:290,y:22}})
    await page.waitForSelector('#profileMenu [data-action=test]')
    await shot('menu')
    await action('test')
    await page.waitForSelector('#latencyResults .latencyRow')
    assert.match(await page.textContent('#latencyStatus'),/常用订阅/)
    assert.equal(await page.locator('.latencyRow').count(),2)
    assert.equal(catalog().current,original)
    batch=null
    await page.click('[data-page=config]')
    await plus('常用订阅','mix')
    await page.waitForSelector('#mixForm:not([hidden])')
    assert.equal(await page.textContent('#mixCount'),'2 / 8')
    await page.click('#reviewMix')
    await page.waitForSelector('#applyMix:enabled')
    await page.click('#applyMix')
    await page.waitForSelector('#mixDialog',{state:'hidden'})
    assert.equal(catalog().entries[4].folder,catalog().entries[0].folder)
    await plus('旅行备用','move')
    await page.locator('#folderChoices input').nth(1).check()
    await page.locator('#folderChoices input').nth(2).check()
    await submit()
    assert.equal(await row('旅行备用').locator('.profileCard').count(),3)
    if (!mobile && browser.browserType().name()==='chromium') {
      await row('旅行备用').locator('.profileToggle').first().dragTo(row('自建服务器').locator('.folderToggle'))
      await row('自建服务器').locator('.profileCard').waitFor()
    }
    await manage('常用订阅','remove')
    await submit()
    await row('未分组').locator('.currentProfile').waitFor()
    assert.equal(catalog().current,original)
    assert.equal(catalog().entries.length,5)
    const destination=catalog().folders.find(f=>f.name==='自建服务器').id
    draft={token:'preview',profile:{folder:destination,name:'恢复的配置',port:7890,yaml:yaml(7444)}}
    await page.evaluate(async()=>show(await call('state')))
    await page.click('#recoverDraft')
    await page.waitForSelector('#editor:not([hidden])')
    assert.match(await page.textContent('#editorTitle'),/自建服务器/)
    await page.click('#save')
    await page.waitForSelector('#editor',{state:'hidden'})
    assert.equal(catalog().entries.at(-1).folder,destination)
    assert.deepEqual(errors,[])
    console.log(platform,'folder migration, scoped imports, refresh, search, order, composition and deletion OK')
  } catch(e) {
    console.error(platform, await page.evaluate(()=>[document.querySelector('dialog[open]')?.id,document.querySelector('#toast')?.textContent]))
    await page.screenshot({path:'build/folder-debug-'+platform+'.png'})
    throw e
  } finally {await page.close();child.kill()}
}
;(async()=>{
  const wk = process.env.LUMA_WEBKIT_PATH
  fs.mkdirSync('build',{recursive:true})
  const browser = await (wk?webkit:chromium).launch({executablePath:wk||process.env.CHROME,headless:true})
  try {
    for (const os of wk?['darwin','ios']:['windows','android','linux']) {
      if (!process.env.LUMA_TEST_OS || process.env.LUMA_TEST_OS===os) await check(browser,os)
    }
  } finally {await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1})
