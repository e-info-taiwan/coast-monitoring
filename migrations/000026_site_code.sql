-- Formal site codes are assigned by the data owner, never inferred from names.
-- Existing event IDs and their observation/receipt references remain unchanged.
ALTER TABLE site ADD COLUMN site_code text;
ALTER TABLE site ADD CONSTRAINT site_code_format CHECK (
  site_code IS NULL OR site_code ~ '^[A-Za-z0-9]+(-[A-Za-z0-9]+)*$'
);
CREATE UNIQUE INDEX site_code_unique ON site (lower(site_code)) WHERE site_code IS NOT NULL;

-- Source: 台灣珊瑚礁體檢siteCode_氣溫測站對照表.csv, supplied 2026-12-15.
-- Only site codes are applied; coordinates and air/marine stations are untouched.
CREATE TEMP TABLE reef_site_code_seed(name_zh text, name_en text, code text UNIQUE) ON COMMIT DROP;
INSERT INTO reef_site_code_seed VALUES
 ('野柳','YeLiu','YL'),
 ('潮境保育區','Chaojing protected area','CJ'),
 ('番仔澳','FanCai''ao','FCA'),
 ('鼻頭','BiTou','BT'),
 ('龍洞1.5號','LongDong1.5','LD15'),
 ('龍洞4號-北','LongDong4North','LD4N'),
 ('龍洞4號-南','LongDong4South','LD4S'),
 ('和平島','HePingIsland','HPI'),
 ('合界','HeChei','HC'),
 ('後壁湖花園','HouBiGarden','HBG'),
 ('石梯坪','ShiTiPing','STP'),
 ('基翬','GiHaw','GH'),
 ('杉原','ShanYuan','SY'),
 ('加母子灣','KamodBay','KMB'),
 ('東嶼坪西側','EasternIsletW','EIW'),
 ('東嶼坪東側','EasternIsletE','EIE'),
 ('東嶼坪南側','EasternIsletS','EIS'),
 ('西嶼坪東側','WesternIsletE','WIE'),
 ('西嶼坪南側','WesternIsletS','WIS'),
 ('東嶼坪北側','EasternIsletN','EIN'),
 ('西嶼坪北側','WesternIsletN','WIN'),
 ('杭灣','HungWan','HW'),
 ('山水港','ShanShuiHarbour','SSH'),
 ('美人洞','BeautyCave','BC'),
 ('漁埕尾','YuChenWei','YCW'),
 ('厚石','HouShi','HS'),
 ('杉福','ShanFu','SF'),
 ('柴口','ChaiKou','CK'),
 ('公館鼻','GongGuan','GG'),
 ('將軍岩','JiangJunYan','JJY'),
 ('石朗','ShiLang','SL'),
 ('龜灣','TurtleBay','TB'),
 ('大白沙','DaBaiSha','DBS'),
 ('沈箱','ChenShiang','CS'),
 ('玉女岩','BeautyRock','BR'),
 ('母雞岩','HenRock','HR'),
 ('南獅','LionSouth','LS'),
 ('東清小涼亭','Iranmeylek','IML'),
 ('曙光礁','DawnReef','DR'),
 ('龍洞1號','LongDong1','LD1'),
 ('深澳','ShenAo','SA'),
 ('基隆嶼','KeeLungIslet','KLI'),
 ('蛤板灣','GeBanBay','GBB'),
 ('肚仔坪','DuoZaiPing','DZP'),
 ('南鐵砧東側','NanTieZhenE','NTZE'),
 ('東吉港','DongJiHarbour','DJH'),
 ('新社','pateRungan','PRG'),
 ('土地公廟','LandTemple','LT'),
 ('椰油灣','Yeyou','YY'),
 ('雙獅岩','TwinLionsRock','TLR'),
 ('野銀','Ivalino','IVL'),
 ('自來水廠','WaterStation','WS'),
 ('軍艦岩','WarshipRock','WR'),
 ('虎頭坡','HuTouPo','HTP'),
 ('朗島港','Iraraley','IRL'),
 ('坦克岩','TankRock','TR'),
 ('乳頭山','NippleMount','NM');

-- Accept only unambiguous exact names. Conflicting Chinese/English matches and
-- duplicate site names remain unset for manual review instead of guessing.
WITH candidates AS (
 SELECT s.id, m.code FROM site s JOIN reef_site_code_seed m
 ON lower(btrim(s.name_en))=lower(m.name_en) OR btrim(s.name_zh)=m.name_zh
), unambiguous AS (
 SELECT id,min(code) AS code FROM candidates GROUP BY id HAVING count(*)=1
), unique_codes AS (
 SELECT code FROM candidates GROUP BY code HAVING count(*)=1
)
UPDATE site s SET site_code=m.code FROM unambiguous m JOIN unique_codes u USING(code)
WHERE s.id=m.id;
