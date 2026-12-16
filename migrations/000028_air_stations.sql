-- Air temperature mapping supplied in the project Drive folder (57 siteCodes).
-- Marine station assignments and historical water temperatures are unchanged.
CREATE TABLE cwa_air_station(id text PRIMARY KEY,name_zh text NOT NULL,station_type text NOT NULL CHECK(station_type IN ('auto_C0','cwb')));
ALTER TABLE site ADD COLUMN cwa_air_station_id text REFERENCES cwa_air_station(id);
CREATE TABLE cwa_air_daily_cache(station_id text REFERENCES cwa_air_station(id),observed_date date NOT NULL,observations jsonb NOT NULL,fetched_at timestamptz NOT NULL DEFAULT clock_timestamp(),PRIMARY KEY(station_id,observed_date));
INSERT INTO cwa_air_station(id,name_zh,station_type) VALUES
('C0AJ20','野柳','auto_C0'),
('C0B050','八斗子','auto_C0'),
('C0A950','鼻頭角','auto_C0'),
('C0R890','山海','auto_C0'),
('C0R880','後壁湖','auto_C0'),
('C0T9I0','豐濱','auto_C0'),
('C0SB60','白守蓮','auto_C0'),
('C0SD20','富山','auto_C0'),
('C0SB30','新蘭','auto_C0'),
('C0W190','望安','auto_C0'),
('467350','澎湖','cwb'),
('C0R270','琉球嶼','auto_C0'),
('C0S730','綠島','auto_C0'),
('C0S910','蘭嶼燈塔','auto_C0'),
('C0SD30','東清國小','auto_C0'),
('C0B020','基隆嶼','auto_C0'),
('467300','東吉島','cwb'),
('C0T9H0','加路蘭山','auto_C0'),
('C0S900','蘭嶼高中','auto_C0'),
('467620','蘭嶼','cwb');
UPDATE site SET cwa_air_station_id='C0AJ20' WHERE upper(site_code) IN ('YL');
UPDATE site SET cwa_air_station_id='C0B050' WHERE upper(site_code) IN ('CJ','FCA','HPI','SA');
UPDATE site SET cwa_air_station_id='C0A950' WHERE upper(site_code) IN ('BT','LD15','LD4N','LD4S','LD1');
UPDATE site SET cwa_air_station_id='C0R890' WHERE upper(site_code) IN ('HC');
UPDATE site SET cwa_air_station_id='C0R880' WHERE upper(site_code) IN ('HBG');
UPDATE site SET cwa_air_station_id='C0T9I0' WHERE upper(site_code) IN ('STP');
UPDATE site SET cwa_air_station_id='C0SB60' WHERE upper(site_code) IN ('GH');
UPDATE site SET cwa_air_station_id='C0SD20' WHERE upper(site_code) IN ('SY');
UPDATE site SET cwa_air_station_id='C0SB30' WHERE upper(site_code) IN ('KMB');
UPDATE site SET cwa_air_station_id='C0W190' WHERE upper(site_code) IN ('EIW','EIE','EIS','WIE','WIS','EIN','WIN','NTZE');
UPDATE site SET cwa_air_station_id='467350' WHERE upper(site_code) IN ('HW','SSH');
UPDATE site SET cwa_air_station_id='C0R270' WHERE upper(site_code) IN ('BC','YCW','HS','SF','GBB','DZP');
UPDATE site SET cwa_air_station_id='C0S730' WHERE upper(site_code) IN ('CK','GG','JJY','SL','TB','DBS','CS');
UPDATE site SET cwa_air_station_id='C0S910' WHERE upper(site_code) IN ('BR','WS','IRL','TR');
UPDATE site SET cwa_air_station_id='C0SD30' WHERE upper(site_code) IN ('HR','LS','IML','DR','TLR','WR','NM');
UPDATE site SET cwa_air_station_id='C0B020' WHERE upper(site_code) IN ('KLI');
UPDATE site SET cwa_air_station_id='467300' WHERE upper(site_code) IN ('DJH');
UPDATE site SET cwa_air_station_id='C0T9H0' WHERE upper(site_code) IN ('PRG');
UPDATE site SET cwa_air_station_id='C0S900' WHERE upper(site_code) IN ('LT','YY','HTP');
UPDATE site SET cwa_air_station_id='467620' WHERE upper(site_code) IN ('IVL');

-- Environmental metadata also applies to administrator-created events without an entry code.
ALTER TABLE reef_check_entry_metadata ALTER COLUMN entry_config_id DROP NOT NULL;
