// Validation matches the API; never substitute a default geometry.
export function parseGeometry(raw) {
 const g=JSON.parse(raw),point=p=>Array.isArray(p)&&p.length===2&&p.every(Number.isFinite)&&Math.abs(p[0])<=180&&Math.abs(p[1])<=90
 const polygon=p=>Array.isArray(p)&&p.length>0&&p.every(r=>Array.isArray(r)&&r.length>=4&&r.every(point)&&r[0][0]===r.at(-1)[0]&&r[0][1]===r.at(-1)[1])
 const valid=g&&((g.type==='Point'&&point(g.coordinates))||(g.type==='Polygon'&&polygon(g.coordinates))||(g.type==='MultiPolygon'&&Array.isArray(g.coordinates)&&g.coordinates.length>0&&g.coordinates.every(polygon)))
 if(!valid)throw new Error('GeoJSON 僅接受有效 Point、Polygon、MultiPolygon；面範圍需閉合，座標順序為經度、緯度。')
 return g
}
let leaflet
function loadLeaflet(){
 if(globalThis.L)return Promise.resolve(globalThis.L)
 if(!leaflet)leaflet=new Promise((resolve,reject)=>{
  const css=document.createElement('link');css.rel='stylesheet';css.href='https://unpkg.com/leaflet@1.9.4/dist/leaflet.css';document.head.append(css)
  const script=document.createElement('script');script.src='https://unpkg.com/leaflet@1.9.4/dist/leaflet.js';script.onload=()=>resolve(globalThis.L);script.onerror=()=>{leaflet=null;reject(new Error('地圖元件載入失敗，請重試。'))};document.head.append(script)
 });return leaflet
}
export function bindGeometryPreview(form){
 const input=form.elements.geometry,area=form.querySelector('[data-geometry-preview]'),status=form.querySelector('[data-geometry-status]')
 let map,layer,revision=0
 const update=async()=>{const version=++revision;layer?.remove();layer=null
  try{const geometry=parseGeometry(input.value);status.textContent='載入預覽中…';const L=await loadLeaflet();if(version!==revision||!area.isConnected)return
   if(!map){map=L.map(area);L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png',{attribution:'© OpenStreetMap contributors',maxZoom:19}).addTo(map)}
   layer=L.geoJSON(geometry).addTo(map);map.invalidateSize();map.fitBounds(layer.getBounds().pad(.15),{maxZoom:16});status.textContent='範圍預覽；尚未儲存或發布。'
  }catch(e){if(version===revision)status.textContent=e.message}
 }
 input.addEventListener('input',update);void update()
}
