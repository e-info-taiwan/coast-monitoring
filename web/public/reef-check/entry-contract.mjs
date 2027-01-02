// Volunteer wire contract. v4 indexes are not interchangeable with new rows.
export const ENTRY_FORMAT = 'reefcheck-web-v5';
export const METHODS = {line:'line', fish:'belt_fish', invert:'belt_invert'};
export const WEATHER = {Sunny:'晴朗', 'Partly Cloudy':'多雲', Cloudy:'陰', Raining:'雨'};
const yesNo = ['Yes','No'];
const pressure = ['None','Low','Med','High'];
export const SITE_GROUPS = [
  ['場址與穿越線', [
    ['country','國家'], ['state_province','縣市'], ['city_town','鄉鎮／區'],
    ['orientation','穿越線方向',['N-S','E-W','NE-SW','SE-NW']],
    ['dist_from_shore_m','起點離岸距離（m）','number'],
    ['dist_from_river_km','最近河流距離（km）','number'],
    ['river_mouth_width_m','河口寬度',['<10m','11-50m','51-100m','101-500m']],
    ['dist_to_pop_center_km','最近人口中心距離（km）','number'],
    ['population_size_k','人口數（千人）','number']
  ]],
  ['選點與庇護', [
    ['is_best_reef','區內最佳礁岩',yesNo],
    ['why_selected','選點原因',['MPA','Impacted','Dive Site','Research','Other'],'multi'],
    ['why_selected_other','其他選點原因'], ['sheltered','庇護狀態',['Always','Sometimes','Exposed']]
  ]],
  ['人為影響', [
    ['anthropogenic_impact','整體人為影響',pressure],
    ['siltation','泥沙沉積',['Never','Occasionally','Often','Always']],
    ['blast_fishing','炸魚',pressure], ['poison_fishing','毒魚',pressure],
    ['aquarium_fishing','水族捕撈',pressure], ['harvest_inverts_food','食用無脊椎採集',pressure],
    ['harvest_inverts_curio','紀念品無脊椎採集',pressure], ['tourist_diving','觀光潛水／浮潛',pressure],
    ['sewage_pollution','生活污水',pressure], ['industrial_pollution','工業污染',pressure],
    ['commercial_fishing','商業捕魚',pressure], ['live_food_fish_trade','活魚貿易',pressure],
    ['artisinal_recreational','傳統／休閒漁撈',pressure],
    ['yachts_present','1 km 內遊艇',['None','Few(1-2)','Med(3-5)','Many(>5)']],
    ['other_impacts','其他衝擊']
  ]],
  ['保護情形與合作單位', [
    ['any_protection','法律／地方保護',yesNo],
    ['protection_enforced','保護是否落實',yesNo],
    ['poaching_level','盜獵程度',['None','Low(<1/month)','Med(>1/month and <1/week)','High(1+/week)']],
    ['banned_activities','禁止活動',['Spearfishing','Anchoring','Commerial fishing','Diving','Recreational fishing','Invertebrate/shell collecting','Other(Please specify)'],'multi'],
    ['banned_activities_other','其他禁止活動說明（中英文）'],
    ['affiliations','合作／贊助單位']
  ]]
];
const protectedOnly = ['protection_enforced','poaching_level','banned_activities','banned_activities_other'];
// Keep the original backup keys on disk. Translate only at the API boundary.
// County and location come from the site itself and aren't SiteDefaults fields.
const snapshotKeys={
  country:'country',orientation:'orientation',dist_from_shore_m:'distance_shore_m',
  dist_from_river_km:'distance_river_km',river_mouth_width_m:'river_mouth_width',
  dist_to_pop_center_km:'population_distance_km',population_size_k:'population_thousands',
  is_best_reef:'best_reef',why_selected:'site_choice',why_selected_other:'site_choice_other',
  sheltered:'shelter',anthropogenic_impact:'human_impact',siltation:'silt',
  blast_fishing:'dynamite_fishing',poison_fishing:'poison_fishing',aquarium_fishing:'aquarium_fishing',
  harvest_inverts_food:'food_invertebrate_collection',harvest_inverts_curio:'souvenir_invertebrate_collection',
  tourist_diving:'tourism',sewage_pollution:'sewage',industrial_pollution:'industrial_pollution',
  commercial_fishing:'commercial_fishing',live_food_fish_trade:'live_fish_trade',
  artisinal_recreational:'recreational_fishing',yachts_present:'yachts',other_impacts:'other_impact',
  any_protection:'protected',protection_enforced:'protection_enforced',poaching_level:'poaching',
  banned_activities:'prohibited_activities',banned_activities_other:'prohibited_other',affiliations:'sponsors'
};
export function siteSnapshot(source={}, submission=false) {
  const result={};
  for(const [,fields] of SITE_GROUPS) for(const [key,,type,mode] of fields){
    const wire=snapshotKeys[key];
    if(!wire || submission && protectedOnly.includes(key) && source.any_protection!=='Yes')continue;
    const value=source?.[submission?key:wire];
    if(value==null || value==='')continue;
    const dest=submission?wire:key;
    if(mode==='multi')result[dest]=Array.isArray(value)?[...value]:[value];
    else if(type==='number')result[dest]=Number(value);
    else if(type===yesNo)result[dest]=submission?value==='Yes':(value?'Yes':'No');
    else result[dest]=String(value);
  }
  return result;
}

export function photoIdValid(id){
  return typeof id==='string' && /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i.test(id);
}

// Validate the complete board before replacing any local display list. In
// particular, neither array order nor a matching row count identifies a species.
export function boardRows(board, expected){
  if(board?.format!==ENTRY_FORMAT || !Array.isArray(board.taxa) || !Array.isArray(board.impacts)) throw Error('Unsupported board version');
  const lists={fish:[],invert:[],rare:[],impact:[]};
  for(const row of [...board.taxa,...board.impacts]){
    const group=row.taxon_group || 'impact', id=String(row.entry_row_id);
    if(!Object.hasOwn(lists,group)||!row.is_active||row.is_aggregate||!row.name_en||!/^\d+$/.test(id)) throw Error('Invalid entry row');
    lists[group].push(group==='impact'
      ? [row.name_en,row.name_zh||row.name_en,row.has_raw_count?'count':row.value_type,row.impact_group,id]
      : [row.name_en,row.name_en==='Sea cucumber'?'海參（梅花參、紅腹黑海參、方型參）':row.name_zh||row.name_en,row.size_class||'',id]);
  }
  const signatures=[];
  for(const [group,rows] of Object.entries(lists)){
    const ids=new Set(rows.map(r=>r.at(-1)));
    if(ids.size!==rows.length || rows.length!==expected[group].length) throw Error('Incomplete board');
    for(const [index,ref] of expected[group].entries()){
      const match=rows.find(r=>r[0]===ref[0] && r[2]===ref[2] && (group!=='impact'||r[3]===ref[3]));
      if(!match || match.at(-1)!==String(index)) throw Error('Incompatible entry row ID');
      signatures.push([group,index,match[0],match[2]]);
    }
  }
  return {lists,version:String(board.version??board.format),signature:JSON.stringify(signatures)};
}

export function isReceipt(result){
  return result?.status==='saved' && typeof result.receipt_id==='string' && !!result.receipt_id.trim() &&
    typeof result.saved_at==='string' && Number.isFinite(Date.parse(result.saved_at));
}
