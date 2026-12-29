package main

import (
 "context"
 "net/http"
 "os"
 "path/filepath"
 "testing"
 "coast-monitoring/internal/auth"
 "coast-monitoring/internal/config"
 "coast-monitoring/internal/repository"
 "coast-monitoring/internal/service"
)

// Opt-in, loopback-only preview backed by a disposable in-memory PostgreSQL.
// It never reads DATABASE_URL or contacts the deployed database.
func TestCustomerBrowserPreview(t *testing.T){
 if os.Getenv("REEF_BROWSER_PREVIEW")!="1"{t.Skip("manual browser preview")}
 runner,err:=filepath.Abs("../../scripts/prd-db/server.mjs");if err!=nil{t.Fatal(err)}
 t.Setenv("REEF_PGLITE_RUNNER",runner)
 ctx:=context.Background();pool,err:=browserPreviewPool(ctx,"postgres://test@127.0.0.1/test?sslmode=disable");if err!=nil{t.Fatal(err)};defer pool.Close()
 hash,err:=auth.HashPassword("local-preview-only");if err!=nil{t.Fatal(err)}
 if _,err=pool.Exec(ctx,`INSERT INTO users(email,name,role,password_hash) VALUES('preview@example.invalid','本機驗收管理者','admin',$1)`,hash);err!=nil{t.Fatal(err)}
 _,err=pool.Exec(ctx,`INSERT INTO reef_location(name) VALUES('本機地點 A'),('本機地點 B');
 INSERT INTO site(name_zh,name_en,site_code,is_approved,site_defaults) VALUES('本機驗收樣點','Local preview','TEST-PREVIEW',true,'{"country":"Taiwan","orientation":"N-S"}');
 INSERT INTO reef_location_site SELECT l.id,s.id FROM reef_location l CROSS JOIN site s WHERE l.name IN('本機地點 A','本機地點 B') AND s.site_code='TEST-PREVIEW';
 INSERT INTO survey(site_id,start_date,end_date) SELECT id,'2026-12-29','2026-12-29' FROM site WHERE site_code='TEST-PREVIEW';
 INSERT INTO event(survey_id,event_id,survey_date,event_time,depth_m,publication_status,end_time,destructive_storm,site_snapshot) SELECT id,'preview-event','2026-12-29','09:30',5,'published','10:30',false,'{"country":"Taiwan","orientation":"N-S"}' FROM survey WHERE site_id=(SELECT id FROM site WHERE site_code='TEST-PREVIEW');
 INSERT INTO transect(event_id,method,water_temp_c,visibility_min_m,visibility_max_m) VALUES('preview-event','line',25,10,10);
 INSERT INTO substrate_point(transect_id,segment,position_m,substrate_code,raw_input_code) SELECT t.id,seg,(seg-1)*25+n*0.5,CASE WHEN n<10 THEN 'HC-a' ELSE 'RC' END,CASE WHEN n<10 THEN 'a' ELSE '6' END FROM transect t CROSS JOIN generate_series(1,4) seg CROSS JOIN generate_series(0,39) n WHERE t.event_id='preview-event';
 UPDATE event SET publication_status='published' WHERE event_id='preview-event';`);if err!=nil{t.Fatal(err)}
 cfg:=config.Config{SecureCookies:false,SessionCookieName:"coast_preview_session",CSRFHeaderName:"X-CSRF-Token",AdminAllowedOrigins:[]string{"http://127.0.0.1:8099"},AppAllowedOrigins:[]string{"http://127.0.0.1:8099"}}
 marine:=service.NewCWAMarineService(repository.NewCWAMarineRepository(pool),nil)
 handler:=newServerHandler(cfg,pool,nil,marine)
 server:=&http.Server{Addr:"127.0.0.1:8099",Handler:handler}
 t.Log("Disposable preview: http://127.0.0.1:8099/admin/ ; preview@example.invalid / local-preview-only")
 if err=server.ListenAndServe();err!=nil&&err!=http.ErrServerClosed{t.Fatal(err)}
}
