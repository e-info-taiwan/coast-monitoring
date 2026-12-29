package main

import (
	"coast-monitoring/internal/repository"
	"coast-monitoring/internal/service"
	"context"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	var (
		csvDir          = flag.String("csv-dir", "", "Path to the csv directory containing the import files")
		replaceAll      = flag.Bool("replace-observations", false, "Atomically replace all reef surveys and observations; preserve master data, accounts and activities")
		backupFile      = flag.String("backup-file", "", "New full pg_dump archive required for a committed replacement")
		publishOnly     = flag.Bool("publish-existing-only", false, "Publish untouched historical drafts listed in event.csv without reimporting observations")
		dryRun          = flag.Bool("dry-run", false, "Validate all source rows in a transaction and roll back")
		substrateFormat = flag.String("substrate-format", "canonical", "canonical, entry0, or legacy10; numeric 0/10 require an explicit convention")
		dbURL           = flag.String("db-url", "", "PostgreSQL database URL or connection string")
	)
	flag.Parse()
	if *replaceAll && (*publishOnly || (!*dryRun && *backupFile == "")) {
		log.Fatal("replacement requires --backup-file unless --dry-run, and cannot publish-only")
	}

	if *csvDir == "" {
		log.Fatal("missing --csv-dir flag")
	}
	if *dbURL == "" {
		*dbURL = os.Getenv("DATABASE_URL")
	}
	if *dbURL == "" {
		log.Fatal("missing --db-url or DATABASE_URL; choose the target database explicitly")
	}

	ctx := context.Background()
	config, err := pgxpool.ParseConfig(*dbURL)
	if err != nil {
		log.Fatalf("parse db config: %v", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		log.Fatalf("connect to db: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("ping db: %v", err)
	}
	log.Printf("connected to database successfully")

	hash, snapshot, err := importSourceSnapshot(*csvDir)
	if err != nil {
		log.Fatalf("read source snapshot: %v", err)
	}
	var attemptID int
	if err = pool.QueryRow(ctx, `INSERT INTO reef_import_attempt(source_sha256,source_snapshot,source_format,status) VALUES($1,$2::jsonb,$3,'validating') RETURNING id`, hash, snapshot, *substrateFormat).Scan(&attemptID); err != nil {
		log.Fatalf("record import attempt (apply migrations first): %v", err)
	}
	start := time.Now()
	var importErr error
	if *publishOnly {
		importErr = publishExisting(ctx, pool, *csvDir, *dryRun)
	} else {
		importErr = prepareSiteMatches(ctx, pool, *csvDir, hash)
		if importErr == nil {
			importErr = runImportWithReplacement(ctx, pool, *csvDir, *dryRun, *substrateFormat, *replaceAll, *backupFile)
		}
	}
	status := "completed"
	if *dryRun {
		status = "validated"
	}
	message := ""
	if importErr != nil {
		status = "failed"
		message = importErr.Error()
	}
	report, _ := json.Marshal(map[string]any{"dry_run": *dryRun, "publish_existing_only": *publishOnly, "replace_observations": *replaceAll, "duration_ms": time.Since(start).Milliseconds(), "error": message})
	if _, err = pool.Exec(ctx, `UPDATE reef_import_attempt SET status=$2,report=$3::jsonb,updated_at=now() WHERE id=$1`, attemptID, status, report); err != nil {
		log.Fatalf("save import result: %v", err)
	}
	if importErr != nil {
		log.Fatalf("import failed: %v", importErr)
	}
	log.Printf("=== Import finished successfully in %v ===", time.Since(start))
}

func runImport(ctx context.Context, pool *pgxpool.Pool, csvDir string, dryRun bool, substrateFormat string) error {
	return runImportWithReplacement(ctx, pool, csvDir, dryRun, substrateFormat, false, "")
}

func runImportWithReplacement(ctx context.Context, pool *pgxpool.Pool, csvDir string, dryRun bool, substrateFormat string, replaceAll bool, backupFile string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if replaceAll {
		if err := prepareReplacement(ctx, tx, backupFile, dryRun); err != nil {
			return err
		}
	}

	// 1. site_official_lookup.csv (61 rows)
	log.Printf("--> 1/8: Importing site_official_lookup.csv ...")
	siteMap, err := importSites(ctx, tx, filepath.Join(csvDir, "site_official_lookup.csv"))
	if err != nil {
		return fmt.Errorf("import sites: %w", err)
	}
	log.Printf("    Sites loaded/cached: %d", len(siteMap))

	// 2. Masters validation & cache
	log.Printf("--> 2/8: Validating & caching masters (substrate_type, taxon, impact_type) ...")
	substrateCodes, err := loadSubstrateCodes(ctx, tx)
	if err != nil {
		return fmt.Errorf("load substrate codes: %w", err)
	}
	log.Printf("    Substrate codes: %d", len(substrateCodes))

	taxonMap, err := loadTaxonMap(ctx, tx)
	if err != nil {
		return fmt.Errorf("load taxon map: %w", err)
	}
	log.Printf("    Taxon map entries: %d", len(taxonMap))

	impactMap, err := loadImpactMap(ctx, tx)
	if err != nil {
		return fmt.Errorf("load impact map: %w", err)
	}
	log.Printf("    Impact map entries: %d", len(impactMap))

	// 3. diver.csv (65 rows)
	log.Printf("--> 3/8: Importing diver.csv ...")
	diverMap, err := importDivers(ctx, tx, filepath.Join(csvDir, "diver.csv"))
	if err != nil {
		return fmt.Errorf("import divers: %w", err)
	}
	log.Printf("    Divers loaded/cached: %d", len(diverMap))

	// 4. survey.csv (392 rows)
	log.Printf("--> 4/8: Importing survey.csv ...")
	surveyMap, err := importSurveys(ctx, tx, filepath.Join(csvDir, "survey.csv"), siteMap)
	if err != nil {
		return fmt.Errorf("import surveys: %w", err)
	}
	log.Printf("    Surveys loaded/cached: %d", len(surveyMap))

	// 5. event.csv (726 rows)
	log.Printf("--> 5/8: Importing event.csv ...")
	eventMap, err := importEvents(ctx, tx, filepath.Join(csvDir, "event.csv"), surveyMap)
	if err != nil {
		return fmt.Errorf("import events: %w", err)
	}
	log.Printf("    Events loaded/cached: %d", len(eventMap))

	// 6. transect.csv (1,985 rows)
	log.Printf("--> 6/8: Importing transect.csv ...")
	transectMap, err := importTransects(ctx, tx, filepath.Join(csvDir, "transect.csv"))
	if err != nil {
		return fmt.Errorf("import transects: %w", err)
	}
	log.Printf("    Transects loaded/cached: %d", len(transectMap))

	// 7. transect_participant.csv (279 rows)
	log.Printf("--> 7/8: Importing transect_participant.csv ...")
	participantCount, err := importParticipants(ctx, tx, filepath.Join(csvDir, "transect_participant.csv"), transectMap, diverMap)
	if err != nil {
		return fmt.Errorf("import participants: %w", err)
	}
	log.Printf("    Participants upserted: %d", participantCount)

	// 8. Observations
	log.Printf("--> 8/8: Importing observation tables ...")
	spCount, err := importSubstratePoints(ctx, tx, filepath.Join(csvDir, "substrate_point.csv"), transectMap, substrateCodes, substrateFormat)
	if err != nil {
		return fmt.Errorf("import substrate points: %w", err)
	}
	log.Printf("    Substrate points upserted: %d", spCount)

	sbCount, err := importSubstrateBleaching(ctx, tx, filepath.Join(csvDir, "substrate_bleaching.csv"), transectMap)
	if err != nil {
		return fmt.Errorf("import substrate bleaching: %w", err)
	}
	log.Printf("    Substrate bleaching upserted: %d", sbCount)

	boCount, err := importBeltObservations(ctx, tx, filepath.Join(csvDir, "belt_observation.csv"), transectMap, taxonMap)
	if err != nil {
		return fmt.Errorf("import belt observations: %w", err)
	}
	log.Printf("    Belt observations upserted: %d", boCount)

	ioCount, err := importImpactObservations(ctx, tx, filepath.Join(csvDir, "impact_observation.csv"), transectMap, impactMap)
	if err != nil {
		return fmt.Errorf("import impact observations: %w", err)
	}
	log.Printf("    Impact observations upserted: %d", ioCount)

	if _, err := importIncidentalSightings(ctx, tx, filepath.Join(csvDir, "incidental_sighting.csv"), transectMap, taxonMap); err != nil {
		return err
	}
	if replaceAll {
		if err := verifyReplacementCounts(ctx, tx, csvDir); err != nil {
			return err
		}
	}

	if dryRun {
		log.Print("validation successful; all changes rolled back")
		return nil
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	log.Printf("Transaction committed successfully.")
	return nil
}

func cleanKey(s string) string {
	s = strings.TrimPrefix(s, "\ufeff")
	return strings.TrimSpace(s)
}

func readCSV(path string) ([]map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	reader := csv.NewReader(f)
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	for i := range header {
		header[i] = cleanKey(header[i])
	}

	var rows []map[string]string
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read row: %w", err)
		}
		row := make(map[string]string, len(header))
		for i, val := range record {
			if i < len(header) {
				row[header[i]] = strings.TrimSpace(val)
				if header[i] == "raw_text" {
					row[header[i]] = val
				}
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func importSites(ctx context.Context, tx pgx.Tx, path string) (map[string]int, error) {
	rows, err := readCSV(path)
	if err != nil {
		return nil, err
	}
	hash, _, err := importSourceSnapshot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	sites, err := repository.NewReefDataRepository(tx).ListSites(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for index, row := range rows {
		var id *int
		err = tx.QueryRow(ctx, `SELECT target_site_id FROM reef_import_site_match WHERE source_sha256=$1 AND source_filename=$2 AND source_row=$3 AND status IN ('matched','confirmed')`, hash, filepath.Base(path), index+2).Scan(&id)
		if err != nil && err != pgx.ErrNoRows {
			return nil, err
		}
		if id == nil {
			code := row["site_code"]
			if code == "" {
				code = row["siteCode"]
			}
			result := service.MatchImportSite(service.SiteImportIdentity{SiteCode: code, NameZH: row["name_zh"], NameEN: row["dive_site__lookup"]}, sites)
			id = result.SiteID
		}
		if id == nil {
			return nil, fmt.Errorf("%s 第 %d 列樣點 %q 待人工對應；匯入不建立樣點", filepath.Base(path), index+2, row["dive_site__lookup"])
		}
		key := row["dive_site__lookup"]
		if prior, ok := out[key]; ok && prior != *id {
			return nil, fmt.Errorf("來源名稱 %q 對應多個樣點", key)
		}
		out[key] = *id
	}
	// Only unique canonical/alias values are eligible as additional survey lookups.
	for _, site := range sites {
		for _, name := range append([]string{site.NameEN}, site.HistoricalAliases...) {
			if name == "" {
				continue
			}
			result := service.MatchImportSite(service.SiteImportIdentity{NameEN: name}, sites)
			if result.SiteID != nil {
				if _, ok := out[name]; !ok {
					out[name] = *result.SiteID
				}
			}
		}
	}
	return out, nil
}

func loadSubstrateCodes(ctx context.Context, tx pgx.Tx) (map[string]bool, error) {
	rows, err := tx.Query(ctx, `SELECT code FROM substrate_type`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	codes := make(map[string]bool)
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		codes[code] = true
	}
	return codes, rows.Err()
}

func loadTaxonMap(ctx context.Context, tx pgx.Tx) (map[string]int, error) {
	rows, err := tx.Query(ctx, `SELECT id, taxon_group, name_en, COALESCE(size_class, '') FROM taxon`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := make(map[string]int)
	for rows.Next() {
		var id int
		var group, nameEn, sizeClass string
		if err := rows.Scan(&id, &group, &nameEn, &sizeClass); err != nil {
			return nil, err
		}
		key := fmt.Sprintf("%s|%s|%s", group, nameEn, sizeClass)
		m[key] = id
	}
	return m, rows.Err()
}

func loadImpactMap(ctx context.Context, tx pgx.Tx) (map[string]int, error) {
	rows, err := tx.Query(ctx, `SELECT id, impact_group, name_en FROM impact_type`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := make(map[string]int)
	for rows.Next() {
		var id int
		var group, nameEn string
		if err := rows.Scan(&id, &group, &nameEn); err != nil {
			return nil, err
		}
		key := fmt.Sprintf("%s|%s", group, nameEn)
		m[key] = id
	}
	return m, rows.Err()
}

func importDivers(ctx context.Context, tx pgx.Tx, path string) (map[string]int, error) {
	rows, err := readCSV(path)
	if err != nil {
		return nil, err
	}

	for _, r := range rows {
		diverKey := r["diver_key"]
		if diverKey == "" {
			continue
		}
		nameZh := r["name_zh"]
		nameEn := r["name_en"]
		code := r["reef_check_code"]
		isActive := r["is_active"] != "false"

		_, err := tx.Exec(ctx, `
			INSERT INTO diver (diver_key, name_zh, name_en, reef_check_code, is_active)
			VALUES ($1, NULLIF($2, ''), NULLIF($3, ''), NULLIF($4, ''), $5)
			ON CONFLICT (diver_key) DO NOTHING
		`, diverKey, nameZh, nameEn, code, isActive)
		if err != nil {
			return nil, fmt.Errorf("upsert diver %s: %w", diverKey, err)
		}
	}

	diverMap := make(map[string]int)
	dbRows, err := tx.Query(ctx, `SELECT id, diver_key FROM diver WHERE diver_key IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer dbRows.Close()
	for dbRows.Next() {
		var id int
		var k string
		if err := dbRows.Scan(&id, &k); err != nil {
			return nil, err
		}
		diverMap[k] = id
	}
	return diverMap, dbRows.Err()
}

func importSurveys(ctx context.Context, tx pgx.Tx, path string, siteMap map[string]int) (map[string]int, error) {
	rows, err := readCSV(path)
	if err != nil {
		return nil, err
	}

	surveyMap := make(map[string]int)
	for _, r := range rows {
		surveyKey := r["survey_key"]
		siteName := r["site_name_en__lookup"]
		siteID, ok := siteMap[siteName]
		if !ok {
			return nil, fmt.Errorf("site %q not found for survey %s", siteName, surveyKey)
		}
		startDate := r["start_date"]
		endDate := r["end_date"]
		label := r["label"]

		var surveyID int
		err := tx.QueryRow(ctx, `
            WITH inserted AS (
                INSERT INTO survey (site_id, start_date, end_date, label)
                VALUES ($1, $2, $3, NULLIF($4, ''))
                ON CONFLICT (site_id, start_date) DO NOTHING RETURNING id
            ) SELECT id FROM inserted UNION ALL
              SELECT id FROM survey WHERE site_id = $1 AND start_date = $2 LIMIT 1
		`, siteID, startDate, endDate, label).Scan(&surveyID)
		if err != nil {
			return nil, fmt.Errorf("upsert survey %s: %w", surveyKey, err)
		}
		surveyMap[surveyKey] = surveyID
	}
	return surveyMap, nil
}

func importEvents(ctx context.Context, tx pgx.Tx, path string, surveyMap map[string]int) (map[string]string, error) {
	rows, err := readCSV(path)
	if err != nil {
		return nil, err
	}

	eventMap := make(map[string]string)
	for _, r := range rows {
		eventKey := r["event_key"]
		eventID := r["event_id"]
		surveyKey := r["survey_key"]
		surveyID, ok := surveyMap[surveyKey]
		if !ok {
			return nil, fmt.Errorf("survey %q not found for event %s", surveyKey, eventID)
		}
		surveyDate := r["survey_date"]
		eventTime := r["event_time"]
		if eventTime == "" {
			eventTime = "na"
		}
		depthM, err := strconv.ParseFloat(r["depth_m"], 64)
		if err != nil {
			return nil, fmt.Errorf("parse depth %q for event %s: %w", r["depth_m"], eventID, err)
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO event (survey_id, event_id, survey_date, event_time, depth_m, publication_status)
			VALUES ($1, $2, $3, $4, $5, 'published')
			ON CONFLICT (event_id) DO NOTHING
		`, surveyID, eventID, surveyDate, eventTime, depthM)
		if err != nil {
			return nil, fmt.Errorf("upsert event %s: %w", eventID, err)
		}
		eventMap[eventKey] = eventID
	}
	return eventMap, nil
}

func importTransects(ctx context.Context, tx pgx.Tx, path string) (map[string]int, error) {
	rows, err := readCSV(path)
	if err != nil {
		return nil, err
	}

	transectMap := make(map[string]int)
	for _, r := range rows {
		transectKey := r["transect_key"]
		eventID := r["event_id"]
		method := r["method"]

		var startTime *string
		if r["start_time"] != "" {
			v := r["start_time"]
			startTime = &v
		}
		var waterTemp *float64
		if r["water_temp_c"] != "" {
			if v, err := strconv.ParseFloat(r["water_temp_c"], 64); err == nil {
				waterTemp = &v
			}
		}
		var visMin *float64
		if r["visibility_min_m"] != "" {
			if v, err := strconv.ParseFloat(r["visibility_min_m"], 64); err == nil {
				visMin = &v
			}
		}
		var visMax *float64
		if r["visibility_max_m"] != "" {
			if v, err := strconv.ParseFloat(r["visibility_max_m"], 64); err == nil {
				visMax = &v
			}
		}
		var comments *string
		if r["comments"] != "" {
			v := r["comments"]
			comments = &v
		}
		var rkcNote *string
		if r["rkc_bleaching_note"] != "" {
			v := r["rkc_bleaching_note"]
			rkcNote = &v
		}

		var transectID int
		err := tx.QueryRow(ctx, `
            WITH inserted AS (
                INSERT INTO transect (event_id, method, start_time, water_temp_c, visibility_min_m, visibility_max_m, comments, rkc_bleaching_note,fish_size_mode)
                VALUES ($1, $2, $3, $4, $5, $6, $7, $8,NULLIF($9,''))
                ON CONFLICT (event_id, method) DO NOTHING RETURNING id
            ) SELECT id FROM inserted UNION ALL
              SELECT id FROM transect WHERE event_id = $1 AND method = $2 LIMIT 1
		`, eventID, method, startTime, waterTemp, visMin, visMax, comments, rkcNote, r["fish_recording_mode"]).Scan(&transectID)
		if err != nil {
			return nil, fmt.Errorf("upsert transect %s: %w", transectKey, err)
		}
		transectMap[transectKey] = transectID
	}
	return transectMap, nil
}

func importParticipants(ctx context.Context, tx pgx.Tx, path string, transectMap map[string]int, diverMap map[string]int) (int, error) {
	rows, err := readCSV(path)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, r := range rows {
		transectKey := r["transect_key"]
		transectID, ok := transectMap[transectKey]
		if !ok {
			return 0, fmt.Errorf("transect %q not found for participant", transectKey)
		}
		diverKey := r["diver_key"]
		diverID, ok := diverMap[diverKey]
		if !ok {
			return 0, fmt.Errorf("diver %q not found for participant", diverKey)
		}
		role := r["role"]

		_, err := tx.Exec(ctx, `
			INSERT INTO transect_participant (transect_id, diver_id, role)
			VALUES ($1, $2, $3)
			ON CONFLICT (transect_id, diver_id, role) DO NOTHING
		`, transectID, diverID, role)
		if err != nil {
			return 0, fmt.Errorf("insert participant: %w", err)
		}
		count++
	}
	return count, nil
}

func importSubstratePoints(ctx context.Context, tx pgx.Tx, path string, transectMap map[string]int, substrateCodes map[string]bool, sourceFormat string) (int, error) {
	rows, err := readCSV(path)
	if err != nil {
		return 0, err
	}

	const batchSize = 2000
	total := len(rows)
	for i := 0; i < total; i += batchSize {
		end := i + batchSize
		if end > total {
			end = total
		}
		batch := &pgx.Batch{}
		for _, r := range rows[i:end] {
			transectKey := r["transect_key"]
			transectID, ok := transectMap[transectKey]
			if !ok {
				return 0, fmt.Errorf("transect %q not found in substrate_point", transectKey)
			}
			segment, err := strconv.Atoi(r["segment"])
			if err != nil || segment < 1 || segment > 4 {
				return 0, fmt.Errorf("invalid segment %q", r["segment"])
			}
			pos, err := strconv.ParseFloat(r["position_m"], 64)
			if err != nil || math.IsNaN(pos) || math.IsInf(pos, 0) || pos < float64((segment-1)*25) || pos > float64((segment-1)*25)+19.5 || pos*2 != math.Trunc(pos*2) {
				return 0, fmt.Errorf("invalid position %q", r["position_m"])
			}
			code, err := normalizeImportSubstrate(r["substrate_code"], sourceFormat)
			if err != nil {
				return 0, err
			}
			if !substrateCodes[code] {
				return 0, fmt.Errorf("invalid substrate_code %q", code)
			}
			layer := r["substrate_layer"]
			if layer == "" {
				layer = "surface"
			}

			health, bleached, disease, err := importPointHealth(r, code, layer)
			if err != nil {
				return 0, fmt.Errorf("%s segment %d position %g: %w", transectKey, segment, pos, err)
			}
			raw := r["raw_input_code"]
			if raw == "" {
				raw = r["substrate_code"]
			}
			version := r["source_template_or_version"]
			if version == "" {
				version = sourceFormat
			}

			batch.Queue(`
				INSERT INTO substrate_point (transect_id, segment, position_m, substrate_layer, substrate_code,raw_input_code,source_template_or_version,health_status,is_bleached,disease_status)
 VALUES ($1,$2,$3,$4,$5,NULLIF($6,''),NULLIF($7,''),$8,$9,$10)
				ON CONFLICT (transect_id, position_m, substrate_layer) DO NOTHING
			`, transectID, segment, pos, layer, code, raw, version, health, bleached, disease)
		}

		br := tx.SendBatch(ctx, batch)
		for j := i; j < end; j++ {
			if _, err := br.Exec(); err != nil {
				br.Close()
				return 0, fmt.Errorf("batch exec substrate point %d: %w", j, err)
			}
		}
		if err := br.Close(); err != nil {
			return 0, fmt.Errorf("batch close substrate point: %w", err)
		}
	}
	return total, nil
}

func importSubstrateBleaching(ctx context.Context, tx pgx.Tx, path string, transectMap map[string]int) (int, error) {
	rows, err := readCSV(path)
	if err != nil {
		return 0, err
	}

	batch := &pgx.Batch{}
	for _, r := range rows {
		transectKey := r["transect_key"]
		transectID, ok := transectMap[transectKey]
		if !ok {
			return 0, fmt.Errorf("transect %q not found in substrate_bleaching", transectKey)
		}
		segment, err := strconv.Atoi(r["segment"])
		if err != nil || segment < 1 || segment > 4 {
			return 0, fmt.Errorf("invalid segment %q", r["segment"])
		}
		hcBleached, hcStatus, err := parseNullableImportCount(r["hc_bleached_count"], r["hc_record_status"])
		if err != nil {
			return 0, err
		}
		scBleached, scStatus, err := parseNullableImportCount(r["sc_bleached_count"], r["sc_record_status"])
		if err != nil {
			return 0, err
		}

		batch.Queue(`
			INSERT INTO substrate_bleaching (transect_id, segment, hc_bleached_count, sc_bleached_count,hc_record_status,sc_record_status)
			VALUES ($1, $2, $3, $4,$5,$6)
			ON CONFLICT (transect_id, segment) DO NOTHING
		`, transectID, segment, hcBleached, scBleached, hcStatus, scStatus)
	}

	br := tx.SendBatch(ctx, batch)
	for i := range rows {
		if _, err := br.Exec(); err != nil {
			br.Close()
			return 0, fmt.Errorf("batch exec substrate bleaching %d: %w", i, err)
		}
	}
	if err := br.Close(); err != nil {
		return 0, fmt.Errorf("batch close substrate bleaching: %w", err)
	}
	return len(rows), nil
}

func importBeltObservations(ctx context.Context, tx pgx.Tx, path string, transectMap map[string]int, taxonMap map[string]int) (int, error) {
	rows, err := readCSV(path)
	if err != nil {
		return 0, err
	}

	const batchSize = 2000
	total := len(rows)
	for i := 0; i < total; i += batchSize {
		end := i + batchSize
		if end > total {
			end = total
		}
		batch := &pgx.Batch{}
		for _, r := range rows[i:end] {
			transectKey := r["transect_key"]
			transectID, ok := transectMap[transectKey]
			if !ok {
				return 0, fmt.Errorf("transect %q not found in belt_observation", transectKey)
			}
			group := r["taxon_group"]
			nameEn := r["taxon_name_en__lookup"]
			sizeClass := r["taxon_size_class__lookup"]
			key := fmt.Sprintf("%s|%s|%s", group, nameEn, sizeClass)
			taxonID, ok := taxonMap[key]
			if !ok {
				return 0, fmt.Errorf("taxon %q not found in belt_observation", key)
			}
			segment, err := strconv.Atoi(r["segment"])
			if err != nil || segment < 1 || segment > 4 {
				return 0, fmt.Errorf("invalid segment %q", r["segment"])
			}
			count, status, err := parseNullableImportCount(r["count"], r["record_status"])
			if err != nil {
				return 0, err
			}

			batch.Queue(`
				INSERT INTO belt_observation (transect_id, taxon_id, segment, count,record_status)
				VALUES ($1, $2, $3, $4,$5)
				ON CONFLICT (transect_id, taxon_id, segment) DO NOTHING
			`, transectID, taxonID, segment, count, status)
		}

		br := tx.SendBatch(ctx, batch)
		for j := i; j < end; j++ {
			if _, err := br.Exec(); err != nil {
				br.Close()
				return 0, fmt.Errorf("batch exec belt observation %d: %w", j, err)
			}
		}
		if err := br.Close(); err != nil {
			return 0, fmt.Errorf("batch close belt observation: %w", err)
		}
	}
	return total, nil
}

func importImpactObservations(ctx context.Context, tx pgx.Tx, path string, transectMap map[string]int, impactMap map[string]int) (int, error) {
	rows, err := readCSV(path)
	if err != nil {
		return 0, err
	}

	const batchSize = 2000
	total := len(rows)
	for i := 0; i < total; i += batchSize {
		end := i + batchSize
		if end > total {
			end = total
		}
		batch := &pgx.Batch{}
		for _, r := range rows[i:end] {
			transectKey := r["transect_key"]
			transectID, ok := transectMap[transectKey]
			if !ok {
				return 0, fmt.Errorf("transect %q not found in impact_observation", transectKey)
			}
			group := r["impact_group"]
			nameEn := r["impact_name_en__lookup"]
			key := fmt.Sprintf("%s|%s", group, nameEn)
			impactID, ok := impactMap[key]
			if !ok {
				return 0, fmt.Errorf("impact %q not found in impact_observation", key)
			}
			segment, err := strconv.Atoi(r["segment"])
			if err != nil || segment < 1 || segment > 4 {
				return 0, fmt.Errorf("invalid segment %q", r["segment"])
			}
			rawValue, status, unit, err := parseImportImpact(r["raw_value"], r["record_status"], r["source_unit"], group)
			if err != nil {
				return 0, err
			}

			batch.Queue(`
				INSERT INTO impact_observation (transect_id, impact_type_id, segment, raw_value,record_status,source_unit)
				VALUES ($1, $2, $3, $4,$5,$6)
				ON CONFLICT (transect_id, impact_type_id, segment) DO NOTHING
			`, transectID, impactID, segment, rawValue, status, unit)
		}

		br := tx.SendBatch(ctx, batch)
		for j := i; j < end; j++ {
			if _, err := br.Exec(); err != nil {
				br.Close()
				return 0, fmt.Errorf("batch exec impact observation %d: %w", j, err)
			}
		}
		if err := br.Close(); err != nil {
			return 0, fmt.Errorf("batch close impact observation: %w", err)
		}
	}
	return total, nil
}

func normalizeImportSubstrate(code, format string) (string, error) {
	code = strings.TrimSpace(code)
	switch format {
	case "entry0":
		return service.NormalizeEntrySubstrate(code), nil
	case "legacy10":
		if code == "0" {
			return "", fmt.Errorf("legacy 0 is ambiguous; use explicit canonical NA or OT")
		}
		if code == "10" {
			return "OT", nil
		}
		return service.NormalizeEntrySubstrate(code), nil
	case "canonical":
		if _, err := strconv.Atoi(code); err == nil {
			return "", fmt.Errorf("numeric substrate %q requires --substrate-format entry0 or legacy10", code)
		}
		return code, nil
	default:
		return "", fmt.Errorf("unknown substrate source convention %q", format)
	}
}
func parseImportCount(value, status string) (int, string, error) {
	if value == "NA" || value == "-" || status == "not_recorded" {
		return 0, "not_recorded", nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 || n > 2147483647 {
		return 0, "", fmt.Errorf("invalid count %q; missing data must be explicit NA", value)
	}
	return n, "recorded", nil
}

// Only IDs from the supplied historical manifest are eligible. Manual publication
// decisions and web submissions are preserved, including deliberate drafts.
func publishExisting(ctx context.Context, pool *pgxpool.Pool, dir string, dryRun bool) error {
	rows, err := readCSV(filepath.Join(dir, "event.csv"))
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if row["event_id"] == "" {
			return fmt.Errorf("event.csv contains an empty event_id")
		}
		ids = append(ids, row["event_id"])
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `WITH previous AS (
 SELECT e.id,e.publication_status FROM event e
 WHERE e.event_id=ANY($1::text[]) AND e.publication_status='draft'
 AND e.submission_snapshot IS NULL
 AND NOT EXISTS(SELECT 1 FROM reef_check_entry_metadata m WHERE m.event_id=e.id)
 AND NOT EXISTS(SELECT 1 FROM reef_publication_audit a WHERE a.event_id=e.id)
 FOR UPDATE), changed AS (
 UPDATE event e SET publication_status='published',updated_at=now()
 FROM previous p WHERE e.id=p.id RETURNING e.id)
 INSERT INTO reef_publication_audit(event_id,old_status,new_status)
 SELECT p.id,p.publication_status,'published' FROM previous p JOIN changed c ON c.id=p.id`, ids)
	if err != nil {
		return err
	}
	log.Printf("Historical drafts published: %d (dry-run: %t)", tag.RowsAffected(), dryRun)
	if dryRun {
		return nil
	}
	return tx.Commit(ctx)
}
