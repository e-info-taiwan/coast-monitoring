const assert=require('node:assert/strict');
const {form}=require('./navigation.test.cjs');

const boardSetup=`
  var board={format:ENTRY_FORMAT,version:'dec29',taxa:['fish','invert','rare'].flatMap(k=>previewBoard[k].map(([name_en,name_zh,size_class],i)=>({
    taxon_group:k,name_en,name_zh,size_class,entry_row_id:String(i),is_active:true
  }))).reverse(),impacts:previewBoard.impact.map(([name_en,name_zh,value_type,impact_group],i)=>({
    name_en,name_zh,value_type,impact_group,entry_row_id:String(i),is_active:true
  })).reverse()};
  applyEntryBoard(board);
  C.sites=[['北','甲站','A',23,{site_code:'AA',latitude:23,longitude:120,site_defaults:{
    orientation:'N-S',distance_shore_m:0.5,protected:true,prohibited_activities:['Commerial fishing','Other(Please specify)'],
    prohibited_other:'其他 Other',river_mouth_width:'3.4'
  }}]];
  var activity={activity_id:9,name:'測試',site_ids:[23],start_date:'2026-12-25',end_date:'2026-12-25'};
  var first={event_db_id:64,site_id:23,survey_date:'2026-12-25',event_time:'09:00',depth_m:5,submitted_methods:['line','belt_invert'],
    can_continue:true,remaining_methods:['belt_fish'],methods:{
      line:{team_leaders:['甲'],team_scientists:['乙'],recorders:['舊人']},
      belt_invert:{team_leaders:['甲'],team_scientists:['乙']},
      belt_fish:{recorders:[]}
    },water_temp_c:27,visibility_min_m:5,visibility_max_m:10,
    entry_metadata:{weather:'Cloudy',destructive_storm:false,end_time:'10:45',site_snapshot:{orientation:'E-W'}}};
  state.activityCode='local';step=0;state.methods=[];
`;
const f=form(false);
f.run(boardSetup);
for(const change of ["bad.format='reefcheck-web-v4'","bad.taxa.pop()","bad.impacts[0].entry_row_id='0'","bad.taxa.find(r=>r.name_en==='Echinothrix').entry_row_id='44'"]){
  assert.throws(()=>f.run(`{const bad=structuredClone(board);${change};applyEntryBoard(bad)}`));
  assert.match(f.run('entryBoardIssue()'),/重新載入/);
  f.run('applyEntryBoard(board)');
}
f.run("state.boardVersion='wrong';");
assert.match(f.run('entryBoardIssue()'),/版本/);
f.run("delete state.boardVersion;state.methods=['fish','invert'];state.fishLengthMode='split';initializeScientificObservations()");
assert.equal(f.run("fishRows().find(r=>r.name==='Parrotfish'&&r.size==='<20cm').id"),'14');
assert.match(f.run('beltBoard("invert")'),/刺棘海膽/);
assert.match(f.run('beltBoard("invert")'),/海參（梅花參、紅腹黑海參、方型參）/);
assert.equal(f.run("payload().belt_observations.find(r=>r.taxon_name_en__lookup==='Echinothrix').entry_row_id"),'14');
assert.equal(f.run("payload().impact_observations.find(r=>r.impact_name_en__lookup==='Coral damage: other').entry_row_id"),'2');
f.run("state.fishLengthMode='combined';state.fish['6:1']='7';state.fish['15:1']='2';");
assert.match(f.run('entrySettings()'),/魚類是否分體長紀錄/);
assert.equal(f.run("fishRows().every(r=>!r.size)"),true);
assert.equal(f.run("new Set(fishRows().map(r=>r.name)).size"),9);
assert.equal(f.run("fishRows().length"),9);
assert.equal(f.run("fishRows().some(r=>r.name==='Grouper'&&r.size)"),false);
f.run("state.fish['14:1']='3'");
assert.equal(f.run("submissionPayload().belt_observations.find(r=>r.taxon_group==='fish'&&r.taxon_local_row_id==='15').count"),2);
assert.equal(f.run("submissionPayload().belt_observations.some(r=>'entry_row_id' in r||r.taxon_group==='fish'&&r.taxon_size_class__lookup!=='' )"),false);
f.run("state.fishLengthMode='split'");
assert.equal(f.run("fishRows().length"),14);
assert.equal(f.run("fishRows().filter(r=>r.name==='Parrotfish'&&r.size).length"),2);
assert.equal(f.run("submissionPayload().belt_observations.find(r=>r.taxon_group==='fish'&&r.taxon_local_row_id==='6').count"),7);
assert.equal(f.run("submissionPayload().belt_observations.some(r=>r.taxon_group==='fish'&&r.taxon_local_row_id==='15')"),false);
f.run("state.fishLengthMode='combined'");
f.run("state.fish['0:1']='NA';$('#modal').close=()=>{};");
f.click('confirm-zero',{sheet:'fish'});
assert.equal(f.run("state.fish['0:1']"),'NA');
assert.equal(f.run("state.fish['0:2']"),'0');
assert.equal(f.run("state.fish['15:1']"),'2');
assert.equal(f.run("state.impact['5:1']"),'NA');

f.run("state.meta.site='A';state.siteDescription.orientation='NE-SW';applySiteDefaults()");
assert.equal(f.run('state.siteDescription.orientation'),'NE-SW');
assert.equal(f.run('state.meta.latitude'),'');
assert.equal(f.run('payload().entry_metadata.longitude'),null);
assert.equal(f.run('payload().entry_metadata.site_snapshot.river_mouth_width'),'3.4');
assert.ok(f.run("metaErrors().some(x=>x.includes('開始時間'))"));
assert.ok(f.run("metaErrors().some(x=>x.includes('結束時間'))"));
assert.ok(f.run("metaErrors().some(x=>x.includes('風暴'))"));
f.run("state.meta.majorStorms='Yes';state.meta.latitude='0';state.meta.depth='15.1';setTimePart('hour','7',true);setTimePart('minute','3',true);setTimePart('hour','18',true,'endTime');setTimePart('minute','5',true,'endTime');");
for(const part of ['經緯度','最近一次','深度'])assert.ok(f.run('metaErrors()').some(v=>v.includes(part)));
assert.equal(f.run('state.meta.time'),'07:03');
assert.equal(f.run('payload().entry_metadata.end_time'),'18:05');
f.run(`state.meta.lastStorm='八月 August';state.meta.visibility='0';for(const [,fields] of SITE_GROUPS)for(const [key,,type,kind] of fields){
 state.siteDescription[key]=kind==='multi'?type.slice():type==='number'?1.25:Array.isArray(type)?type[0]:'文字';
} var snapshot=payload(true).entry_metadata;`);
assert.equal(f.run("Object.keys(snapshot.site_snapshot).length"),f.run('SITE_GROUPS.flatMap(g=>g[1]).length-2'));
assert.equal(f.run("snapshot.last_storm"),'八月 August');
assert.equal(f.run('payload().transects[0].visibility_min_m'),0);
assert.equal(f.run("snapshot.site_snapshot.population_thousands"),1.25);
assert.ok(f.run("snapshot.site_snapshot.prohibited_activities.includes('Commerial fishing')"));
f.run("state=parseLocalBackup(JSON.stringify(payload(true)))[0];");
assert.equal(f.run('JSON.stringify(payload().entry_metadata)'),f.run('JSON.stringify(snapshot)'));
f.run("state.siteDescription.any_protection='No';state.meta.majorStorms='No';");
assert.equal(f.run("'poaching' in payload().entry_metadata.site_snapshot"),false);
assert.equal(f.run("payload().entry_metadata.last_storm"),'');
assert.equal(f.run("payload().entry_metadata.destructive_storm"),false);
assert.equal(f.run("snapshot.destructive_storm"),true);
assert.equal(f.run("siteSnapshot(snapshot.site_snapshot).any_protection"),'Yes');
assert.equal(f.run("siteSnapshot({protected:false}).any_protection"),'No');
const old=form(false);
old.run(`state.methods=['fish'];state.fish={'6:1':'4','1:1':0,'grouper-combined:1':'7'};state.line['0']=0;
 state=parseLocalBackup(JSON.stringify({format:'reefcheck-web-v4',draft_state:state}))[0];`);
assert.equal(old.run("canonical(points[0])"),'OT');
assert.equal(old.run("state.fish['13:1']"),'7');
assert.equal(old.run("state.fish['1:1']"),'0');
assert.match(old.run('legacyFishNotice()'),/≥20cm：4/);
old.click('confirm-zero',{sheet:'fish'});
assert.equal(old.run("state.fish['15:1']"),undefined);
assert.equal(old.run("state.fish['6:1']"),'4');
const legacy=form(false);
legacy.run(boardSetup);
legacy.run(`var previous=structuredClone(board);previous.taxa=previous.taxa.filter(r=>r.taxon_group!=='fish'||r.entry_row_id!=='15');
  applyEntryBoard(previous);state.methods=['fish'];state.fish={'15:1':'7','13:1':'3'};state.boardVersion=boardVersion;state.boardSignature=boardSignature;`);
assert.match(legacy.run('entrySettings()'),/尚未開放不分體長/);
assert.ok(legacy.run("issues().some(i=>i.text.includes('尚未開放不分體長'))"));
legacy.run("state.fishLengthMode='split'");
assert.equal(legacy.run('fishModeIssue()'),'');
assert.match(legacy.run("legacyFishNotice()"),/總數：7/);
legacy.click('confirm-zero',{sheet:'fish'});
assert.equal(legacy.run("state.fish['14:1']"),undefined);
assert.equal(legacy.run("state.fish['8:1']"),undefined);
legacy.run("state.fishLengthMode='combined';applyEntryBoard(board)");
assert.equal(legacy.run('entryBoardIssue()'),'');
assert.equal(legacy.run('fishModeIssue()'),'');
assert.equal(legacy.run("submissionPayload().belt_observations.find(r=>r.taxon_local_row_id==='15').count"),7);
console.log('PASS: versioned rows, separate lengths, defaults/snapshots, all Appendix D fields, conditional data and NA.');

for(const [mode,valid,invalid] of [
 ['general',['91','92','1','2','0'],['a','b','c','9a','9b','9c','10','OT','NA']],
 ['classified',['9a','9b','9c','92','a','b','c','2','0'],['1','91','10','OT','NA']]
]){
 const g=form(false);
 g.run(`state.coralMorphology='${mode}';points.forEach(p=>state.line[p.key]='6');state.linePhase='bleaching';`);
 for(const value of invalid)assert.equal(g.run(`validCode('${value}')`),false,value);
 for(const value of valid){
   assert.equal(g.run(`validCode('${value}')`),true,value);
   if(value==='0')continue;
   g.run(`state.line['0']='${value}';clearHealth('0');state.linePhase='bleaching';step=2;`);
   const summary=g.run('bleachingSummary()');
   g.click('toggle-unknown',{key:'0'});
   assert.equal(g.run('submissionPayload().substrate_points[0].health_reviewed'),false);
   g.click('confirm-line-bleaching');
   assert.equal(g.run('payload().substrate_points[0].is_bleached'),null);
   assert.equal(g.run('submissionPayload().substrate_points[0].health_reviewed'),true);
   assert.equal(g.run('submissionPayload().substrate_points[0].health_status'),null);
   g.click('line-return-phase',{phase:'bleaching'});
   g.click('toggle-bleach-point',{key:'0'});
   g.click('toggle-disease',{key:'0'});
   g.click('confirm-line-bleaching');
   g.run('state=parseLocalBackup(JSON.stringify(localBackup([state])))[0];');
   const point=g.run('payload().substrate_points[0]');
   assert.equal(point.raw_input_code,value);
   assert.equal(point.is_bleached,true);
   assert.equal(point.disease_status,true);
   assert.equal(point.health_status,'bleached');
   assert.equal(point.segment,1);assert.equal(point.position_m,0);
   assert.doesNotMatch(g.run('reviewLinePanel()'),/data-action="toggle-/);
   if(value.startsWith('9')){
     assert.equal(point.substrate,'SI');
     assert.equal(point.silt_underlying,value==='92'?'SC':'HC');
     assert.equal(point.coral_morphology,/9[abc]/.test(value)?value[1]:null);
     assert.equal(g.run('bleachingSummary()'),summary);
     assert.match(g.run('reviewLinePanel()'),/泥下/);
   }
   g.run("step=3;state.linePhase='bleaching'");
   g.click('toggle-disease',{key:'0'});
   assert.equal(g.run("state.disease['0']"),true);
 }
 g.run("state.line['0']='94';state.line['0.5']='9'");
 for(const p of g.run('payload().substrate_points.slice(0,2)')){
   assert.equal(p.health_reviewed,false);assert.equal(p.disease_status,null);assert.equal(p.health_status,null);assert.equal(p.is_bleached,null);
 }
 assert.equal(g.run("bleachingGroupIndexes().length"),0);
 g.run("state.line['0']='92';clearHealth('0');step=2;state.linePhase='bleaching'");
 g.click('toggle-disease',{key:'0'});
 assert.equal(g.run('submissionPayload().substrate_points[0].health_reviewed'),false);
 assert.equal(g.run("state.healthStatus['0']"),undefined);
 g.click('toggle-unknown',{key:'0'});g.click('confirm-line-bleaching');
 assert.equal(g.run('payload().substrate_points[0].is_bleached'),null);
 assert.equal(g.run('payload().substrate_points[0].disease_status'),true);
}
console.log('PASS: surface and mud modes, raw/canonical, explicit unknown, disease, surface-only counts, 94 clearing and read-only review.');

const v=form(false);
v.run(boardSetup);
assert.throws(()=>v.run("verifiedEvents({...activity,events:[first,first]})"));
assert.throws(()=>v.run("verifiedEvents({...activity,events:[{...first,site_id:55}]})"));
v.run("state.activity=activity;verifiedDraft=state.id;activityEvents=verifiedEvents(activity)");
assert.match(v.run("eventPicker()"),/未提供既有氣瓶清單/);
assert.doesNotMatch(v.run("eventPicker()"),/目前沒有/);
v.run("activityEvents=verifiedEvents({...activity,events:[]})");
assert.match(v.run("eventPicker()"),/目前沒有/);
v.run("activityEvents=verifiedEvents({...activity,events:[first]});chooseCylinder(64)");
assert.equal(v.run("submissionPayload().event_db_id"),64);
assert.equal(v.run('state.meta.leader'),'甲');
assert.equal(v.run('state.meta.scientist'),'乙');
assert.equal(v.run('state.recorders.fish'),'');
assert.equal(v.run("state.methods.join()"),'fish');
v.run("first.methods.belt_invert.team_leaders=['丙'];first.identity_review_pending=true;first.has_conflicts=true;first.can_continue=false");
assert.equal(v.run("sharedPerson(first,'team_leaders')"),'');
assert.match(v.run('eventPicker()'),/歸屬待管理員確認/);
assert.match(v.run('eventPicker()'),/投稿內容有差異/);
assert.match(v.run('eventPicker()'),/暫不可續填/);
assert.ok(v.run('eventErrors().length'));
v.run("first.can_continue=true");
assert.equal(v.run("state.siteDescription.orientation"),'E-W');
assert.equal(v.run("state.meta.majorStorms"),'No');
assert.equal(v.run("submissionPayload().entry_metadata.site_snapshot"),undefined);
assert.equal(v.run("metaErrors().some(e=>e.includes('單一數值'))"),true);
v.run("state.meta.time='09:30';state.meta.visibility='5'");
assert.equal(v.run("submissionPayload().event_db_id"),undefined);
assert.match(v.run("eventNotice()"),/潛在衝突/);
v.run("state.meta.time='09:00';state.fish['6:1']='7';activityEvents=verifiedEvents(activity)");
assert.equal(v.run("submissionPayload().event_db_id"),undefined);
assert.ok(v.run("eventErrors().length"));
v.click('detach-cylinder');
assert.equal(v.run("eventErrors().length"),0);
assert.equal(v.run("state.fish['6:1']"),'7');
v.run("state.handboardPhotos=[{id:'bad',method:'belt_fish',date:state.meta.date,site_id:23}]");
assert.ok(v.run("metaErrors().some(e=>e.includes('照片'))"));
v.run("state.handboardPhotos[0].id='00000000-0000-4000-8000-000000000001'");
assert.equal(v.run("metaErrors().some(e=>e.includes('照片'))"),false);
v.run("state.handboardPhotos.push(state.handboardPhotos[0])");
assert.ok(v.run("metaErrors().some(e=>e.includes('照片'))"));
v.run("state.methods=['line'];state.mud=true;state.line['0']='9';state.down['0']='2';state.healthStatus['0']='bleached'");
assert.equal(v.run("submissionPayload().substrate_points[0].raw_input_code"),'92');
assert.equal(v.run("submissionPayload().substrate_points[0].substrate_code"),'SI(SC)');
assert.equal(v.run("submissionPayload().mud_audit[0].down"),'SC');
assert.equal(v.run("state.line['0']"),'9');
assert.equal(v.run("validCode('HC')"),false);
assert.equal(v.run("validCode('SI(SC)')"),false);
console.log('PASS: v5 wire format, absent vs empty list, exact cylinder identity, original snapshot, photos and legacy mud pair.');
