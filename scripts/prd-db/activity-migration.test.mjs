import {test} from 'node:test'
import assert from 'node:assert/strict'
import fs from 'node:fs/promises'
import {PGlite} from '@electric-sql/pglite'

test('activity migration preserves legacy code hashes and only infers unambiguous parent places',async()=>{
 const db=new PGlite()
 try{
  await db.exec(`CREATE TABLE reef_check_activity(id int,code_hash text,is_active boolean);
   INSERT INTO reef_check_activity VALUES(1,'existing-hash',true);
   CREATE TABLE reef_location(id int,name text);INSERT INTO reef_location VALUES(7,'野柳'),(8,'合界');
   CREATE TABLE site(id int,reef_location_id int);INSERT INTO site VALUES(1,7),(2,7),(3,8),(4,null);
   CREATE TABLE public_content(id int,kind text,data jsonb);
   INSERT INTO public_content VALUES
   (1,'activity','{"recruitment_type":"public","site_ids":[1,2]}'),
   (2,'activity','{"recruitment_type":"internal","site_ids":[1,3]}'),
   (3,'activity','{"site_ids":null}'),(4,'activity','{"site_ids":["unknown"]}'),
   (5,'activity','{"site_ids":[1,4]}');`)
  await db.exec(await fs.readFile(new URL('../../migrations/000033_activity_editor.sql',import.meta.url),'utf8'))
  const rows=(await db.query('SELECT data FROM public_content ORDER BY id')).rows
  assert.equal(rows[0].data.reef_location_id,7);assert.equal(rows[0].data.location,'野柳')
  for(const row of rows.slice(1))assert.equal(row.data.reef_location_id,undefined)
  assert.ok(rows.every(row=>row.data.recruitment_type==='reef_check'))
  assert.deepEqual((await db.query('SELECT * FROM reef_check_activity')).rows,[{id:1,code_hash:'existing-hash',is_active:true,code_value:null}])
 }finally{await db.close()}
})
