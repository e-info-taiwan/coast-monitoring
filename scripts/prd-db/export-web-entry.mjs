// Test-only: run the actual browser payload builder against an isolated config.
// Read a fixture over stdin; never contact a server or persist browser records.
import fs from 'node:fs'
import {JSDOM} from 'jsdom'
let input=''
for await(const chunk of process.stdin)input+=chunk
const fixture=JSON.parse(input),base=new URL('../../web/public/reef-check/',import.meta.url)
const dom=new JSDOM(fs.readFileSync(new URL('index.html',base),'utf8'),{url:'https://example.invalid/public/reef-check/',runScripts:'outside-only'})
const w=dom.window
w.structuredClone=structuredClone;w.scrollTo=()=>{}
w.fetch=()=>{throw Error('Web entry fixture must not access the network')}
try{
 w.eval(fs.readFileSync(new URL('catalog.js',base),'utf8'))
 w.eval(fs.readFileSync(new URL('air-temperature.mjs',base),'utf8').replace(/^export /gm,''))
 w.eval(fs.readFileSync(new URL('entry-contract.mjs',base),'utf8').replace(/^export /gm,'')+'\n'+fs.readFileSync(new URL('app.js',base),'utf8').replace(/^import .*$/gm,'').replace(/\nrender\(\);\ninitApp\(\);/,'\n')+'\nwindow.fixtureRun=source=>eval(source);')
 w.fixture=fixture
 const result=w.fixtureRun(`
  applyEntryBoard(fixture.config.entry_boards[ENTRY_FORMAT]);
  C.sites=[['Fixture',fixture.site.name_zh,fixture.site.name_en,fixture.site.id,{site_code:fixture.site.site_code}]];
  state=migrateRecord({...fresh(),...fixture.draft_state});
  state.activityCode=fixture.code;
  state.activity=fixture.activity;
  verifiedDraft=state.id;activityEvents=verifiedEvents(fixture.activity);
  state.meta={...fresh().meta,site:fixture.site.name_en,date:fixture.survey_date||'2026-11-02',time:fixture.event_time||'09:30',depth:String(fixture.depth_m??5),endTime:'14:30',majorStorms:'No',weather:'Sunny',leader:'Fixture leader',scientist:'Fixture scientist',temperature:'26',visibility:'10'};
  if(fixture.resume){
    const board=state;
    state=fresh();
    state.activityCode=fixture.code;
    state.activity=fixture.activity;
    verifiedDraft=state.id;
    chooseCylinder(fixture.resume);
    if(!state.meta.eventDBID||Object.values(state.recorders).some(Boolean))throw Error('Missing event or inherited recorder');
    for(const key of ['fish','invert','rare','impact','fishLengthMode','missingReason'])state[key]=board[key];
  }
  if(fixture.only){
    const method=Object.keys(METHODS).find(k=>METHODS[k]===fixture.only);
    if(!state.methods.includes(method))throw Error('Method unavailable');
    state.methods=[method];
  }
  state.recorders={line:'Line recorder',fish:'Fish recorder',invert:'Invert recorder'};
  state.handboardPhotos=fixture.photos.map(p=>({...p,site_id:fixture.site.id,date:state.meta.date,activity_id:state.activity.activity_id}));
  if(fixture.default_board){
    // Explicit synthetic v5 observations for this test only. Never upgrade a supplied legacy draft.
    state.coralMorphology='classified';
    for(const [key,value] of Object.entries(state.line))if(value==='1')state.line[key]='a';
    Object.assign(state.line,{'61':'0','0':'9a','0.5':'9b','1':'9c'});
    Object.assign(state.healthStatus,{'0':'unknown','0.5':'bleached','1':'not_bleached'});
    state.disease={'0':false,'0.5':true};
    Object.assign(state.fish,{'14:1':'2','14:2':'1','14:3':'3','14:4':'4'});
    Object.assign(state.invert,{'14:1':'1','14:2':'2','14:3':'4','14:4':'3'});
  }
  step=3;
  JSON.stringify({issues:issues().map(x=>x.text),payload:submissionPayload()});
 `)
 process.stdout.write(result)
}finally{w.close()}
