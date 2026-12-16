import {test} from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs/promises'
import {PGlite} from '@electric-sql/pglite'

test('site code migration applies only unambiguous official mappings and preserves historical records',async()=>{
 const db=new PGlite()
 try{
  await db.exec(`CREATE TABLE site(id serial PRIMARY KEY,name_zh text,name_en text,latitude numeric,cwa_station_id text);
   CREATE TABLE event(event_id text);
   INSERT INTO event VALUES('BeautyCave_2019_10_30_na_5m');
   INSERT INTO site(name_zh,name_en,latitude,cwa_station_id) VALUES
   ('後壁湖花園','HouBiGarden',21.9,'MARINE-KEEP'),
   ('美人洞','BeautyCave',22.3,'MARINE-KEEP'),
   ('合界','HeChei',NULL,NULL),
   ('不存在的樣點','UnknownSite',NULL,NULL),
   ('野柳','Ambiguous1',NULL,NULL),('野柳','Ambiguous2',NULL,NULL),
   ('石朗','ChaiKou',NULL,NULL);`)
  await db.exec('BEGIN;'+await fs.readFile(new URL('../../migrations/000026_site_code.sql',import.meta.url),'utf8')+'COMMIT;')
  const rows=(await db.query('SELECT site_code FROM site ORDER BY id')).rows
  assert.deepEqual(rows.map(r=>r.site_code),['HBG','BC','HC',null,null,null,null])
  assert.equal((await db.query('SELECT event_id FROM event')).rows[0].event_id,'BeautyCave_2019_10_30_na_5m')
  assert.deepEqual((await db.query('SELECT latitude,cwa_station_id FROM site WHERE id=1')).rows[0],{latitude:'21.9',cwa_station_id:'MARINE-KEEP'})
  await assert.rejects(db.exec("UPDATE site SET site_code='hbg' WHERE id=4"),/unique/)
  await assert.rejects(db.exec("UPDATE site SET site_code='bad_code' WHERE id=4"),/check constraint/)
 }finally{await db.close()}
})

test('location migration follows the supplied parent mapping without guessing missing places',async()=>{
 const db=new PGlite()
 try{
  await db.exec(`CREATE TABLE site(id serial PRIMARY KEY,name_zh text,name_en text,location text);
   INSERT INTO site(name_zh,name_en,location) VALUES
   ('後壁湖花園','HouBiGarden','恆春鎮'),('東嶼坪東側','EasternIsletE','望安鄉'),
   ('東嶼坪西側','EasternIsletW','望安鄉'),('東嶼坪南側','EasternIsletS','望安鄉'),
   ('沈箱','ChenShiang','綠島鄉'),('石朗','ChaiKou','綠島鄉');`)
  await db.exec('BEGIN;'+await fs.readFile(new URL('../../migrations/000030_reef_locations.sql',import.meta.url),'utf8')+'COMMIT;')
  const rows=(await db.query('SELECT l.name,s.location FROM site s LEFT JOIN reef_location l ON l.id=s.reef_location_id ORDER BY s.id')).rows
  assert.deepEqual(rows.map(r=>r.name),['後壁湖花園','東西嶼坪','東西嶼坪','東西嶼坪',null,null])
  assert.equal(rows[1].location,'望安鄉')
 }finally{await db.close()}
})
