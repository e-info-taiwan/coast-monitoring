import {test} from 'node:test'
import assert from 'node:assert/strict'
import {JSDOM} from 'jsdom'
import {createPublicContent} from '../../web/admin/public-content.js'

const tick = () => new Promise(resolve => setTimeout(resolve, 0))
async function setup(items) {
  const dom = new JSDOM('<main></main>')
  const panel = dom.window.document.querySelector('main')
  const scrolls = []
  dom.window.HTMLElement.prototype.scrollIntoView = function(options) { scrolls.push({element: this, options}) }
  const app = createPublicContent({apiFetch: async path => path === '/admin/sites' ? [] : items, drawer: {}, notify() {}})
  app.render(panel, 'activity')
  await tick()
  const select = (name, value) => {
    const node = panel.querySelector(`[data-pc="${name}"]`)
    node.value = value
    node.dispatchEvent(new dom.window.Event('change'))
  }
  const titles = () => [...panel.querySelectorAll('tbody strong')].map(node => node.textContent)
  return {dom, panel, app, select, titles, scrolls, close() { app.reset(); dom.window.close() }}
}
const item = (id, start_at, recruitment_type = 'reef_check', publication_status = 'draft') => ({id, publication_status, data: {title: `活動 ${id}`, start_at, recruitment_type}})

test('activity year/type intersect with publication and search; Taipei year and clearing are correct', async () => {
  const ctx = await setup([
    item(1, '2026-12-31T16:30:00Z', 'ocean_lecture', 'published'), // Taiwan 2027
    item(2, '2026-12-31T15:30:00Z', 'ocean_lecture'),
    item(3, '2026-01-01T09:00:00+08:00'),
    item(4, '2025-01-01T09:00:00+08:00', 'ocean_lecture'),
  ])
  try {
    const {panel, select, titles, dom} = ctx
    assert.deepEqual([...panel.querySelector('[data-pc="activity-year"]').options].map(o => o.value), ['', '2027', '2026', '2025'])
    select('activity-year', '2026')
    assert.deepEqual(titles(), ['活動 2', '活動 3'])
    select('activity-type', 'ocean_lecture')
    assert.deepEqual(titles(), ['活動 2'])
    assert.equal(panel.querySelector('[data-pc="activity-year"]').value, '2026')
    panel.querySelector('[data-status="published"]').click()
    assert.match(panel.textContent, /沒有符合篩選條件/)
    panel.querySelector('[data-pc="clear"]').click()
    assert.equal(titles().length, 4)
    assert.equal(panel.querySelector('[data-pc="activity-year"]').value, '')
    assert.equal(panel.querySelector('[data-pc="activity-type"]').value, '')
    select('activity-year', '2027')
    select('activity-type', 'ocean_lecture')
    panel.querySelector('[data-status="published"]').click()
    assert.deepEqual(titles(), ['活動 1'])
    const search = panel.querySelector('[data-pc="search"]')
    search.value = '不存在'
    search.dispatchEvent(new dom.window.Event('input'))
    assert.match(panel.textContent, /沒有符合篩選條件/)
  } finally { ctx.close() }
})

test('pagination retains filters, focuses and scrolls to list top; filter change resets page', async () => {
  const rows = Array.from({length: 65}, (_, i) => item(i + 1, '2026-10-28T09:00:00+08:00', 'ocean_lecture'))
  rows.push(item(100, '2025-10-28T09:00:00+08:00'))
  const ctx = await setup(rows)
  try {
    const {panel, select, titles, scrolls, dom} = ctx
    select('activity-year', '2026'); select('activity-type', 'ocean_lecture')
    assert.equal(titles().length, 30)
    panel.querySelector('[data-pc="next"]').click()
    assert.equal(titles()[0], '活動 31')
    assert.match(panel.querySelector('.pc-pagination').textContent, /第 2 \/ 3 頁/)
    assert.equal(panel.querySelector('[data-pc="activity-year"]').value, '2026')
    assert.equal(panel.querySelector('[data-pc="activity-type"]').value, 'ocean_lecture')
    assert.equal(scrolls.length, 1)
    assert.equal(scrolls[0].element, panel.querySelector('.panel-header'))
    assert.equal(dom.window.document.activeElement, scrolls[0].element)
    assert.equal(scrolls[0].options.block, 'start')
    panel.querySelector('[data-pc="prev"]').click()
    assert.equal(titles()[0], '活動 1')
    assert.equal(scrolls.length, 2)
    panel.querySelector('[data-pc="next"]').click()
    select('activity-year', '2025')
    select('activity-type', '')
    assert.deepEqual(titles(), ['活動 100'])
    assert.equal(panel.querySelector('.pc-pagination'), null)
    select('activity-year', '2026')
    assert.equal(titles()[0], '活動 1')
  } finally { ctx.close() }
})
