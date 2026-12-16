// Shared by admin and volunteer entry pages; run before startup or redirects.
// This is a UI device policy;
// API authentication and staff permissions remain enforced by the backend.
(() => {
  const ua = navigator.userAgent || ""
  const touch = navigator.maxTouchPoints > 0
  const ipad = /iPad/i.test(ua) || (/Macintosh/i.test(ua) && touch)
  const tablet = ipad || /Tablet|PlayBook|Silk/i.test(ua) || (/Android/i.test(ua) && !/Mobile/i.test(ua))
  const phone = /iPhone|iPod|Windows Phone|Android.*Mobile|Mobile.*Android/i.test(ua)
  // Screen dimensions, rather than viewport width, keep desktop windows and
  // tablet split views usable. The short edge also handles phone landscape.
  const shortEdge = Math.min(screen.width || Infinity, screen.height || Infinity)
  window.adminDeviceBlocked = !tablet && (phone || navigator.userAgentData?.mobile === true || (touch && shortEdge < 600))
  if (!window.adminDeviceBlocked) return

  document.documentElement.classList.add("admin-phone-blocked")
  const style = document.createElement("style")
  style.textContent = `
    html.admin-phone-blocked body { margin: 0; padding: 0; display: block; background: #f3f7f6; }
    html.admin-phone-blocked body > :not(#admin-device-notice) { display: none !important; }
    #admin-device-notice { box-sizing: border-box; min-height: 100vh; min-height: 100dvh;
      display: grid; place-content: center; padding: 32px 24px; text-align: center;
      color: #215e5a; font-family: system-ui, sans-serif; }
    #admin-device-notice h1 { font-size: 22px; line-height: 1.6; margin: 0; }
  `
  document.head.appendChild(style)
  document.addEventListener("DOMContentLoaded", () => {
    const notice = document.createElement("main")
    notice.id = "admin-device-notice"
    notice.setAttribute("role", "alert")
    const heading = document.createElement("h1")
    heading.textContent = "請使用電腦、平板開啟"
    notice.appendChild(heading)
    // Remove controls altogether, including dialogs and keyboard focus targets.
    document.body.replaceChildren(notice)
    document.title = "請使用電腦、平板開啟"
  }, { once: true })
})()
