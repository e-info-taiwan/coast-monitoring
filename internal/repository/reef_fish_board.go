package repository

import (
	"context"
	"fmt"
	"strings"

	"coast-monitoring/internal/service"
)

// Validate the catalog before issuing a receipt. The same SQL predicate is used
// by materialization, staff-created boards and publication completeness checks.
func validateSubmissionFishBoard(ctx context.Context, db DBTX, sub service.ReefCheckSurveySubmission) error {
	for _, t := range sub.Transects {
		format := t.EntryFormat
		if format == "" {
			format = sub.Format
		}
		if t.Method != "belt_fish" || format != "reefcheck-web-v5" {
			continue
		}
		rows, err := db.Query(ctx, `SELECT x.name_en,COALESCE(x.size_class,''),x.name_zh,
 reef_fish_taxon_matches_mode(x.id,$1,$2),EXISTS(SELECT 1 FROM reef_entry_required_taxon r WHERE r.taxon_id=x.id AND r.template_format=$2)
 FROM taxon x WHERE x.taxon_group='fish' AND x.is_active AND NOT x.is_aggregate`, t.FishSizeMode, format)
		if err != nil {
			return err
		}
		type item struct {
			name              string
			matches, required bool
		}
		catalog := map[string]item{}
		key := func(name, size string) string {
			return strings.ToLower(strings.TrimSpace(name)) + ":" + strings.ToLower(strings.ReplaceAll(strings.TrimSpace(size), " ", ""))
		}
		for rows.Next() {
			var name, size string
			var x item
			if err = rows.Scan(&name, &size, &x.name, &x.matches, &x.required); err != nil {
				rows.Close()
				return err
			}
			catalog[key(name, size)] = x
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		seen := map[string]map[int]bool{}
		for _, b := range sub.BeltObservations {
			if b.TaxonGroup != "fish" || (b.TransectKey != "" && b.TransectKey != t.TransectKey) {
				continue
			}
			k := key(b.TaxonNameENLookup, b.TaxonSizeClassLookup)
			x, ok := catalog[k]
			// Named additional species remain independent, unclassified observations.
			custom := b.TaxonLocalRowID != "" && strings.HasPrefix(b.TaxonNameENLookup, "Other: ") && strings.TrimSpace(strings.TrimPrefix(b.TaxonNameENLookup, "Other: ")) != "" && b.TaxonSizeClassLookup == ""
			if !ok && !custom {
				return fmt.Errorf("%w: 未知物種或體長級距 %s (%s)", service.ErrValidation, b.TaxonNameENLookup, b.TaxonSizeClassLookup)
			}
			if ok && !x.matches {
				return fmt.Errorf("%w: 魚類體長模式與觀測列不符：%s (%s)", service.ErrValidation, b.TaxonNameENLookup, b.TaxonSizeClassLookup)
			}
			if seen[k] == nil {
				seen[k] = map[int]bool{}
			}
			if seen[k][b.Segment] {
				return fmt.Errorf("%w: 魚類觀測列重複：%s 第 %d 段", service.ErrValidation, b.TaxonNameENLookup, b.Segment)
			}
			seen[k][b.Segment] = true
		}
		for k, x := range catalog {
			if !x.matches || !x.required {
				continue
			}
			for seg := 1; seg <= 4; seg++ {
				if !seen[k][seg] {
					return fmt.Errorf("%w: 魚類手板缺少「%s」：第 %d 段", service.ErrValidation, x.name, seg)
				}
			}
		}
	}
	return nil
}
