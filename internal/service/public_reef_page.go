package service

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

type ReefSeriesPage struct {
	Depth       *float64  `json:"depth_m"`
	Depths      []float64 `json:"available_depths"`
	Dates       []string  `json:"available_dates"`
	Years       []int     `json:"available_years"`
	EventIDs    []string  `json:"event_ids"`
	Page        int       `json:"page"`
	PageSize    int       `json:"page_size"`
	Total       int       `json:"total_events"`
	HasPrevious bool      `json:"has_previous"`
	HasNext     bool      `json:"has_next"`
}
type ReefComparisonSelection struct {
	SiteID int      `json:"site_id"`
	Depth  *float64 `json:"depth_m"`
}

// selections=102:5,151:10,102:10 is independent of the legacy global depth.
func ParseReefComparison(q url.Values) ([]ReefComparisonSelection, error) {
	raw := q.Get("selections")
	modern := raw != ""
	if !modern {
		raw = q.Get("site_ids")
	}
	parts := strings.Split(raw, ",")
	bad := func() ([]ReefComparisonSelection, error) {
		return nil, fmt.Errorf("%w: 比較需 2–20 組不重複的樣點及深度，例如 selections=102:5,151:10", ErrValidation)
	}
	if len(parts) < 2 || len(parts) > 20 {
		return bad()
	}
	out := []ReefComparisonSelection{}
	seen := map[string]bool{}
	for _, p := range parts {
		idText, depthText, hasDepth := strings.Cut(p, ":")
		id, e := strconv.Atoi(idText)
		if e != nil || id <= 0 || modern != hasDepth {
			return bad()
		}
		var depth *float64
		if hasDepth {
			v, e := strconv.ParseFloat(depthText, 64)
			if e != nil || !finite(v) || v <= 0 || v > 100 {
				return bad()
			}
			depth = &v
		}
		key := strconv.Itoa(id)
		if depth != nil {
			key += ":" + strconv.FormatFloat(*depth, 'f', -1, 64)
		}
		if seen[key] {
			return bad()
		}
		seen[key] = true
		out = append(out, ReefComparisonSelection{id, depth})
	}
	return out, nil
}
