-- Source: 海洋網站樣點下拉選單與組合, gid=1800300389 (2026-12-15).
-- Separate Reef Check parent places from the general-observation locations table.
CREATE TABLE reef_location(id serial PRIMARY KEY,name text NOT NULL UNIQUE CHECK(btrim(name)<>''),updated_at timestamptz NOT NULL DEFAULT now());
ALTER TABLE site ADD COLUMN reef_location_id integer REFERENCES reef_location(id);
CREATE INDEX site_reef_location ON site(reef_location_id);
CREATE TEMP TABLE reef_location_seed(name_zh text,name_en text,location_name text) ON COMMIT DROP;
INSERT INTO reef_location_seed VALUES
 ('野柳','YeLiu','野柳'),
 ('潮境保育區','Chaojing protected area','潮境保育區'),
 ('番仔澳','FanCai''ao','番仔澳'),
 ('鼻頭','BiTou','鼻頭'),
 ('龍洞1.5號','LongDong1.5','龍洞1.5號'),
 ('龍洞4號-北','LongDong4North','龍洞4號'),
 ('龍洞4號-南','LongDong4South','龍洞4號'),
 ('和平島','HePingIsland','和平島'),
 ('合界','HeChei','合界'),
 ('後壁湖花園','HouBiGarden','後壁湖花園'),
 ('石梯坪','ShiTiPing','花東'),
 ('基翬','GiHaw','花東'),
 ('杉原','ShanYuan','花東'),
 ('加母子灣','KamodBay','花東'),
 ('東嶼坪西側','EasternIsletW','東西嶼坪'),
 ('東嶼坪東側','EasternIsletE','東西嶼坪'),
 ('東嶼坪南側','EasternIsletS','東西嶼坪'),
 ('西嶼坪東側','WesternIsletE','東西嶼坪'),
 ('西嶼坪南側','WesternIsletS','東西嶼坪'),
 ('東嶼坪北側','EasternIsletN','東西嶼坪'),
 ('西嶼坪北側','WesternIsletN','東西嶼坪'),
 ('杭灣','HungWan','澎湖本島'),
 ('山水港','ShanShuiHarbour','澎湖本島'),
 ('美人洞','BeautyCave','小琉球'),
 ('漁埕尾','YuChenWei','小琉球'),
 ('厚石','HouShi','小琉球'),
 ('杉福','ShanFu','小琉球'),
 ('柴口','ChaiKou','綠島'),
 ('公館鼻','GongGuan','綠島'),
 ('將軍岩','JiangJunYan','綠島'),
 ('石朗','ShiLang','綠島'),
 ('龜灣','TurtleBay','綠島'),
 ('大白沙','DaBaiSha','綠島'),
 ('玉女岩','BeautyRock','蘭嶼'),
 ('母雞岩','HenRock','蘭嶼'),
 ('南獅','LionSouth','蘭嶼'),
 ('東清小涼亭','Iranmeylek','蘭嶼'),
 ('曙光礁','DawnReef','蘭嶼');
INSERT INTO reef_location(name) SELECT DISTINCT location_name FROM reef_location_seed ORDER BY location_name;
WITH matches AS (SELECT s.id,m.location_name FROM site s JOIN reef_location_seed m ON btrim(s.name_zh)=m.name_zh OR lower(btrim(s.name_en))=lower(m.name_en)), unique_matches AS (SELECT id,min(location_name) name FROM matches GROUP BY id HAVING count(*)=1)
UPDATE site s SET reef_location_id=l.id FROM unique_matches m JOIN reef_location l ON l.name=m.name WHERE s.id=m.id;

