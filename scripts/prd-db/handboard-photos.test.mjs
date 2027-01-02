import test from 'node:test'
import assert from 'node:assert/strict'
import {JSDOM} from 'jsdom'
import {mountHandboardPhotos} from '../../web/admin/handboard-photos.js'

const fixture = () => {
  const dom = new JSDOM('<main><figure data-handboard-photo="photo-id"><a><img hidden></a><p data-photo-status></p></figure></main>')
  const root = dom.window.document.querySelector('main'), revoked = []
  dom.window.URL.createObjectURL = () => 'blob:authenticated-photo'
  dom.window.URL.revokeObjectURL = url => revoked.push(url)
  return {dom, root, revoked}
}
const flush = () => new Promise(resolve => setImmediate(resolve))

test('photos use authenticated blob reads, support opening originals, and release detached previews',async()=>{
  const f=fixture(), requests=[]
  try {
    mountHandboardPhotos(f.root,async(path,options)=>{requests.push({path,...options});return new Blob(['fixture'],{type:'image/png'})})
    await flush()
    assert.deepEqual(requests,[{path:'/admin/reef-check-data/handboard-photos/photo-id',responseType:'blob'}])
    assert.equal(f.root.querySelector('img').src,'blob:authenticated-photo')
    assert.equal(f.root.querySelector('img').hidden,false)
    assert.equal(f.root.querySelector('a').href,'blob:authenticated-photo')
    f.root.remove();await flush()
    assert.deepEqual(f.revoked,['blob:authenticated-photo'])
  }finally{f.dom.window.close()}
})

test('failed and stale photo reads never render an unauthorized or obsolete image',async()=>{
  const f=fixture()
  try{
    const cleanup=mountHandboardPhotos(f.root,async()=>{throw Error('unauthorized')})
    await flush();assert.match(f.root.textContent,/照片載入失敗/)
    assert.equal(f.root.querySelector('img').getAttribute('src'),null);cleanup()
    let resolve
    const cancel=mountHandboardPhotos(f.root,()=>new Promise(r=>{resolve=r}))
    cancel();resolve(new Blob(['fixture'],{type:'image/png'}));await flush()
    assert.equal(f.root.querySelector('img').getAttribute('src'),null)
  }finally{f.dom.window.close()}
})
