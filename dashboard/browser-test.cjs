// Optional end-to-end verification against a running, healthy observe session.
const { chromium } = require('playwright')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const base = 'http://127.0.0.1:8765'
const out = 'experiments/results/phase6/screenshots'
async function run() {
  const browser = await chromium.launch({ channel: 'chrome', headless: true })
  try {
    const page = await browser.newPage({ viewport: { width: 1440, height: 960 } })
    const errors = []
    page.on('pageerror', (e) => {
      errors.push(e.message)
      console.error(e.message)
    })
    page.setDefaultTimeout(10000)
    let offline = false
    let release
    const gate = new Promise((resolve) => (release = resolve))
    await page.route('**/api/v1/overview', async (route) => {
      await gate
      return offline ? route.abort() : route.continue()
    })
    await page.goto(base, { waitUntil: 'domcontentloaded' })
    await page.getByText(/Connecting to the local runtime/).waitFor()
    release()
    await page.getByText('API Connected').waitFor()
    await page.locator('.plot polyline').first().waitFor()
    const live = await (await page.request.get(base + '/api/v1/overview')).json()
    assert.ok(live.fresh && live.lab.ready === 2 && !live.recovery_enabled)
    for (const p of live.workloads) assert.ok((await page.locator('body').innerText()).includes(p.pod))
    fs.mkdirSync(out, { recursive: true })
    const links = page.locator('nav a')
    assert.equal(await links.count(), 6)
    for (let i = 0; i < 6; i++) {
      const link = links.nth(i)
      await link.click()
      await page.getByRole('heading',{level:1,name:await link.innerText(),exact:true}).waitFor()
      if (i === 1) {
        await page.locator('tbody button').last().click()
        assert.ok(
          (await page.locator('.identity').allInnerTexts())
            .join('')
            .includes(live.lab.inventory.at(-1).uid || live.lab.inventory.at(-1).pod_uid),
        )
      }
      if (i === 3) await page.getByText('No recovery decisions in this session.').waitFor()
      if (i === 4) {
        await page.getByText(/f8bd0668bd4c92a6/).waitFor()
        await page.getByText('Replacement detected').waitFor()
      }
      if (i === 5) {
        await page.getByText('938/939', { exact: true }).first().waitFor()
        await page.waitForFunction(
          () =>
            document.images.length === 7 && Array.from(document.images).every((i) => i.naturalWidth > 0),
        )
        await page.locator('summary').click()
        assert.equal(await page.locator('details tbody tr').count(), 12)
        await page.locator('summary').click()
      }
      const name = (await link.getAttribute('href')).slice(1)
      await page.screenshot({ path: out + '/' + name + '.png', fullPage: true })
      console.log('PASS', name)
    }
    await page.setViewportSize({ width: 390, height: 844 })
    for (let i = 0; i < 6; i++) {
      await page.getByLabel('Open navigation').click()
      await links.nth(i).click()
      await page.getByRole('heading',{level:1,name:await links.nth(i).textContent(),exact:true}).waitFor()
      assert.ok(
        await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
        'Mobile overflow ' + i,
      )
      if (i === 0) await page.screenshot({ path: out + '/mobile.png', fullPage: true })
    }
    await page.getByLabel('Open navigation').click()
    await links.first().click()
    offline = true
    await page.getByText('API Disconnected', { exact: true }).waitFor()
    assert.equal(await page.locator('.plot polyline').count(), 0)
    offline = false
    await page.getByText('API Connected').waitFor()
    await page.locator('.plot polyline').first().waitFor()
    assert.deepEqual(errors, [])
    console.log('PASS responsive pages, API outage and automatic reconnection')
  } finally {
    await browser.close()
  }
}
run().catch((e) => {
  console.error(e)
  process.exitCode = 1
})
