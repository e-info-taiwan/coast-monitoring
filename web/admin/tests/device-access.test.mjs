import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import vm from 'node:vm'

const source = await readFile(new URL('../device-access.js', import.meta.url), 'utf8')
const volunteerHTML = await readFile(new URL('../../public/reef-check/index.html', import.meta.url), 'utf8')
const volunteerStartup = volunteerHTML.match(/<script type="module">([\s\S]*?)<\/script>/)?.[1]
async function startVolunteer(window) {
  const loaded = []
  // Execute the real page's startup branch, recording module loads in place of
  // network imports. A blocked device must never load the draft/API handlers.
  assert.ok(volunteerStartup)
  await vm.runInNewContext(`(async () => {${volunteerStartup.replaceAll('import(', 'load(')}})()`, {
    window, load: async path => { loaded.push(path) },
  })
  return loaded
}
function run(userAgent, width, height, maxTouchPoints = 0, mobile) {
  const listeners = {}
  const element = () => ({children: [], appendChild(child) { this.children.push(child) }, setAttribute() {}, replaceChildren(...children) { this.children = children }})
  const document = {
    documentElement: {classList: {add() {}}}, head: element(), body: element(),
    createElement: element, addEventListener(name, fn) { listeners[name] = fn },
  }
  document.body.children = [{id: 'login'}, {id: 'editor'}, {id: 'drawer'}]
  const window = {}
  vm.runInNewContext(source, {window, document, navigator: {userAgent, maxTouchPoints, userAgentData: {mobile}}, screen: {width, height}})
  listeners.DOMContentLoaded?.()
  return {window, document}
}

for (const [name, ua, w, h, touch, mobile] of [
  ['iPhone portrait', 'iPhone Mobile Safari', 390, 844, 5],
  ['iPhone landscape', 'iPhone Mobile Safari', 844, 390, 5],
  ['Android phone', 'Linux; Android 15; Pixel Mobile', 412, 915, 5],
  ['Android landscape', 'Linux; Android 15; Pixel Mobile', 915, 412, 5],
  ['phone desktop mode', 'X11; Linux x86_64 Chrome', 412, 915, 5],
  ['mobile client hint', 'Unknown', 800, 900, 0, true],
]) test(`${name}: removes controls and prevents volunteer startup`, async () => {
  const {window, document} = run(ua, w, h, touch, mobile)
  assert.equal(window.adminDeviceBlocked, true)
  assert.equal(document.body.children.length, 1)
  assert.equal(document.body.children[0].id, 'admin-device-notice')
  assert.equal(document.body.children[0].children[0].textContent, '請使用電腦、平板開啟')
  assert.deepEqual(await startVolunteer(window), [])
})

for (const [name, ua, w, h, touch] of [
  ['desktop', 'Macintosh; Intel Mac OS X', 1440, 900, 0],
  ['small desktop screen', 'Windows NT 10.0', 500, 800, 0],
  ['touch laptop', 'Windows NT 10.0', 1920, 1080, 10],
  ['iPad', 'iPad Mobile Safari', 768, 1024, 5],
  ['iPad desktop user agent', 'Macintosh; Intel Mac OS X', 820, 1180, 5],
  ['Android tablet', 'Linux; Android 15; SM-X210', 800, 1280, 5],
  ['small Android tablet', 'Linux; Android 14; Tablet', 600, 960, 5],
]) test(`${name}: preserves admin and starts the volunteer form`, async () => {
  const {window, document} = run(ua, w, h, touch)
  assert.equal(window.adminDeviceBlocked, false)
  assert.equal(document.body.children.length, 3)
  assert.equal(document.head.children.length, 0)
  assert.deepEqual(await startVolunteer(window), ['/public/reef-check/catalog.js', '/public/reef-check/app.js'])
})

test('volunteer entry blocks before styles and only loads the app through guarded startup', () => {
  const guard = volunteerHTML.indexOf('src="/admin/device-access.js"')
  assert.ok(guard > 0 && guard < volunteerHTML.indexOf('<link'))
  assert.ok(guard < volunteerHTML.indexOf('<script type="module">'))
  assert.doesNotMatch(volunteerHTML, /<script[^>]+src="\/public\/reef-check\/(?:app|catalog)\.js"/)
})

test('all admin entry pages install the guard before startup or redirects', async () => {
  for (const name of ['index.html', 'public-content.html', 'reef-activities.html', 'oauth-callback.html']) {
    const html = await readFile(new URL(`../${name}`, import.meta.url), 'utf8')
    const guard = html.indexOf('src="/admin/device-access.js"')
    assert.ok(guard > 0, name)
    assert.ok(html.indexOf('if (!window.adminDeviceBlocked)') > guard || html.indexOf('if (window.adminDeviceBlocked) return') > guard, name)
    assert.doesNotMatch(html, /http-equiv="refresh"/)
    assert.doesNotMatch(html, /<script[^>]+src="\/app.js"/)
  }
})
