// Admin reads require the same authenticated headers as other API requests.
// Never put a session or CSRF token into an image URL.
export function mountHandboardPhotos(root, apiFetch) {
  const win = root.ownerDocument.defaultView
  const urls = []
  let active = true
  const dispose = () => {
    active = false
    observer.disconnect()
    urls.splice(0).forEach(url => win.URL.revokeObjectURL(url))
  }
  const observer = new win.MutationObserver(() => {
    if (!root.isConnected) dispose()
  })
  observer.observe(root.ownerDocument.body, { childList: true, subtree: true })
  root.querySelectorAll('[data-handboard-photo]').forEach(async figure => {
    const status = figure.querySelector('[data-photo-status]')
    try {
      const blob = await apiFetch(`/admin/reef-check-data/handboard-photos/${encodeURIComponent(figure.dataset.handboardPhoto)}`, { responseType: 'blob' })
      if (!active || !root.isConnected || !root.contains(figure)) return
      if (!['image/jpeg', 'image/png'].includes(blob.type)) throw Error('Invalid photo response')
      const url = win.URL.createObjectURL(blob)
      urls.push(url)
      figure.querySelector('a').href = url
      const img = figure.querySelector('img')
      img.src = url
      img.hidden = false
      status.textContent = ''
    } catch {
      if (active && root.contains(figure)) status.textContent = '照片載入失敗，請重新整理重試。'
    }
  })
  return dispose
}
