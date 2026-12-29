// Private operator backup. Schedule externally with the configured frequency;
// no public URL or application-user session is involved.
package main

import (
	"coast-monitoring/internal/repository"
	"context"
	"flag"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func main() {
	year := flag.Int("year", time.Now().Year(), "Full survey year")
	dir := flag.String("directory", os.Getenv("REEF_BACKUP_DIRECTORY"), "Private backup destination")
	retention := flag.Int("retention-days", 0, "Delete only reef-originals files older than this duration; 0 retains all")
	original := flag.String("original-file", "", "Register an original Excel before backup")
	eventIDs := flag.String("event-ids", "", "Comma-separated internal event IDs associated with the original file")
	flag.Parse()
	if *dir == "" {
		log.Fatal("--directory or REEF_BACKUP_DIRECTORY is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	repo := repository.NewReefDataRepository(pool)
	if *original != "" {
		data, err := os.ReadFile(*original)
		if err != nil {
			log.Fatal(err)
		}
		ids := []int{}
		for _, raw := range strings.Split(*eventIDs, ",") {
			id, e := strconv.Atoi(raw)
			if e != nil || id <= 0 {
				log.Fatal("invalid --event-ids")
			}
			ids = append(ids, id)
		}
		if _, err = repo.SaveOriginalExcel(ctx, filepath.Base(*original), data, ids, ""); err != nil {
			log.Fatal(err)
		}
	}
	manifest, err := repo.AnnualBackupManifest(ctx, *year)
	if err != nil {
		log.Fatal(err)
	}
	if err = os.MkdirAll(*dir, 0700); err != nil {
		log.Fatal(err)
	}
	for offset := 0; offset < len(manifest.Files) || offset == 0; offset += 25 {
		name := filepath.Join(*dir, fmt.Sprintf("reef-originals-%d-%s-part-%d.zip", *year, time.Now().UTC().Format("20060102T150405Z"), offset/25+1))
		file, err := os.OpenFile(name+".partial", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			log.Fatal(err)
		}
		err = repo.WriteAnnualBackup(ctx, file, *year, offset, 25, manifest.Version)
		closeErr := file.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(name + ".partial")
			log.Fatal(err)
		}
		if err = os.Rename(name+".partial", name); err != nil {
			log.Fatal(err)
		}
		log.Printf("saved batch %d: %s", offset/25+1, name)
	}
	log.Printf("complete: events=%d files=%d bytes=%d missing_originals=%d", manifest.EventCount, len(manifest.Files), manifest.TotalBytes, len(manifest.MissingOriginals))
	if *retention > 0 {
		files, _ := filepath.Glob(filepath.Join(*dir, "reef-originals-*.zip"))
		cutoff := time.Now().Add(-time.Duration(*retention) * 24 * time.Hour)
		for _, name := range files {
			info, err := os.Lstat(name)
			if err == nil && info.Mode().IsRegular() && info.ModTime().Before(cutoff) {
				if err = os.Remove(name); err != nil {
					log.Fatal(err)
				}
			}
		}
	}
}
