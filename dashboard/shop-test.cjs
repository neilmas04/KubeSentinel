// Run from the repository root against the read-only Phase 6B observer.
const { chromium } = require('playwright')
const fs = require('node:fs')
const assert = require('node:assert/strict')
const base = 'http://127.0.0.1:8766'
const out = 'experiments/results/phase6b/'
async function run() {
  const browser = await chromium.launch({channel:'chrome'})
  try {
    const page = await browser.newPage({viewport:{width:1440,height:1000}})
    page.setDefaultTimeout(10000)
    const errors = []
    page.on('pageerror', e => errors.push(e.message))
    const data = await (await page.request.get(base+'/api/v1/overview')).json()
    assert.equal(data.namespace,'kubesentinel-demo')
    assert.equal(data.lab.ready,2)
    assert.equal(data.lab.order.ready,true)
    assert.equal(data.recovery_enabled,false)
    assert.equal(data.fresh,true)
    assert.equal(data.workloads.length,2)
    assert.equal(new Set(data.workloads.map(p=>p.pod_uid)).size,2)
    assert.equal((await page.request.post(base+'/api/v1/overview')).status(),405)
    fs.writeFileSync(out+'overview.json',JSON.stringify(data,null,2))
    for (const route of ['overview','monitoring','predictions','recovery','history','research']) {
      await page.goto(base+'/#'+route)
      await page.locator('nav a.active[href="#'+route+'"]').waitFor()
      await page.getByText('API Connected',{exact:true}).waitFor()
      if (route==='monitoring') {
        await page.getByText(data.lab.order.pod_uid,{exact:false}).waitFor()
        for (const pod of data.workloads) {
          await page.getByRole('button',{name:pod.pod}).click()
          await page.getByText(pod.pod_uid,{exact:true}).waitFor()
        }
      }
      if (route==='overview') {
        const m=data.lab.order.metrics
        await page.locator('.shop').getByText(m.success+' / '+m.failed,{exact:true}).waitFor()
      }
      if (route==='research') {
        await page.locator('img').first().waitFor({state:'attached'})
        assert.equal(await page.locator('.shop').count(),0)
      }
      if (['overview','monitoring','predictions','recovery'].includes(route))
        await page.screenshot({path:out+route+'.png',fullPage:true})
      console.log(route,'passed')
    }
    await page.setViewportSize({width:390,height:844})
    await page.goto(base+'/#overview')
    await page.locator('.shop').waitFor()
    assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true)
    assert.deepEqual(errors,[])
    console.log('mobile width, API method and browser errors passed')
  } finally { await browser.close() }
}
run().catch(e=>{console.error(e);process.exitCode=1})
