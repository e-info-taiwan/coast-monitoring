export function activityTypeLabel(type) {
 return {reef_check:'珊瑚礁體檢',ocean_lecture:'海洋講座',ecodiver:'EcoDriver 增能',public:'珊瑚礁體檢',internal:'珊瑚礁體檢'}[type]||'活動'
}
export function activityRegistration(data,now=Date.now()) {
 const end=Date.parse(data.end_at),deadline=data.registration_deadline?Date.parse(data.registration_deadline):end
 const closed=['closed','cancelled','completed'].includes(data.status)||!Number.isFinite(end)||!Number.isFinite(deadline)||now>=Math.min(end,deadline)
 return {open:!closed&&Boolean(data.registration_url),label:closed?'報名已截止':data.registration_url?'開放報名':'報名資訊未提供'}
}
