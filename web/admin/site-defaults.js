// Shared typed fields for site defaults and an observation's saved snapshot.
const esc=v=>String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))
const impact=['None','Low','Med','High']
export const siteDefaultFields=[
 ['country','國家'],['orientation','穿越線方向',['N-S','E-W','NE-SW','SE-NW']],
 ['distance_shore_m','起點離岸距離（m）','number'],['distance_river_km','最近河流距離（km）','number'],['river_mouth_width','河口寬度（級距或歷史數值）'],
 ['population_distance_km','最近人口中心距離（km）','number'],['population_thousands','人口（千人）','number'],
 ['best_reef','區內最佳礁岩','boolean'],['site_choice','選點原因',['MPA','Impacted','Dive Site','Research','Other'],'multiple'],['site_choice_other','其他選點原因'],
 ['shelter','庇護狀態',['Always','Sometimes','Exposed']],['human_impact','整體人為影響',impact],['silt','泥沙沉積',['Never','Occasionally','Often','Always']],
 ...[['dynamite_fishing','炸魚'],['poison_fishing','毒魚'],['aquarium_fishing','水族捕撈'],['food_invertebrate_collection','食用無脊椎採集'],['souvenir_invertebrate_collection','紀念品無脊椎採集'],['tourism','觀光潛水／浮潛'],['sewage','生活污水'],['industrial_pollution','工業污染'],['commercial_fishing','商業捕魚'],['live_fish_trade','活魚貿易'],['recreational_fishing','傳統／休閒漁撈']].map(([key,label])=>[key,label,impact]),
 ['yachts','一公里內遊艇',['None','Few(1-2)','Med(3-5)','Many(>5)']],['other_impact','其他衝擊'],['protected','法律／地方保護','boolean'],['protection_enforced','保護是否落實','boolean'],['poaching','盜捕程度',['None','Low(<1/month)','Med(>1/month and <1/week)','High(1+/week)']],
 ['prohibited_activities','禁止活動',['Spearfishing','Anchoring','Commerial fishing','Diving','Recreational fishing','Invertebrate/shell collecting','Other(Please specify)'],'multiple'],['prohibited_other','其他禁止活動說明'],['sponsors','合作／贊助單位']
]
export function siteDefaultsForm(value={},prefix='defaults.'){
 return siteDefaultFields.map(([key,label,type,multiple])=>{
 const name=prefix+key,v=value?.[key]
 if(multiple)return `<fieldset class="form-field"><legend>${esc(label)}</legend>${type.map(o=>`<label><input type="checkbox" name="${name}" value="${esc(o)}" ${(v||[]).includes(o)?'checked':''}>${esc(o)}</label>`).join('')}</fieldset>`
 let input
 if(type==='boolean'||Array.isArray(type)){
 const opts=type==='boolean'?['true','false']:type
 const values=v!=null&&v!==''&&!opts.includes(String(v))?[String(v),...opts]:opts
 input=`<select name="${name}"><option value="">未記錄</option>${values.map(o=>`<option value="${esc(o)}" ${String(v)===o?'selected':''}>${type==='boolean'?(o==='true'?'是':'否'):esc(o)}</option>`).join('')}</select>`
 }else input=`<input name="${name}" type="${type==='number'?'number':'text'}" ${type==='number'?'step="any" min="0"':''} value="${esc(v)}">`
 return `<label class="form-field"><span>${esc(label)}</span>${input}</label>`
 }).join('')
}
export function readSiteDefaults(form,prefix='defaults.'){
 const out={}
 for(const [key,,type,multiple] of siteDefaultFields){
 const v=form.get(prefix+key)
 if(multiple)out[key]=form.getAll(prefix+key)
 else if(type==='number')out[key]=v==null||v===''?null:Number(v)
 else if(type==='boolean')out[key]=v==null||v===''?null:v==='true'
 else out[key]=v??''
 }
 return out
}
