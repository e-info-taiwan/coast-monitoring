package service

import "strings"

type SiteImportIdentity struct {
	SiteCode string `json:"site_code"`
	NameZH   string `json:"name_zh"`
	NameEN   string `json:"name_en"`
}
type SiteMatchResult struct {
	Status     string `json:"status"`
	SiteID     *int   `json:"site_id"`
	Candidates []int  `json:"candidates"`
	Reason     string `json:"reason"`
}

// Every supplied identifier must independently and uniquely resolve to the same
// existing master. An unknown name cannot be hidden by a matching siteCode.
func MatchImportSite(source SiteImportIdentity, sites []ReefDataSite) SiteMatchResult {
	out := SiteMatchResult{Status: "pending", Candidates: []int{}}
	normalize := func(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
	seen := map[int]bool{}
	target := 0
	valid := true
	supplied := 0
	for index, raw := range []string{source.SiteCode, source.NameZH, source.NameEN} {
		value := normalize(raw)
		if value == "" {
			continue
		}
		supplied++
		matches := []int{}
		for _, s := range sites {
			found := false
			switch index {
			case 0:
				found = normalize(s.SiteCode) == value
			case 1:
				found = normalize(s.NameZH) == value
			case 2:
				found = normalize(s.NameEN) == value
				for _, alias := range s.HistoricalAliases {
					found = found || normalize(alias) == value
				}
			}
			if found {
				matches = append(matches, s.ID)
				if !seen[s.ID] {
					seen[s.ID] = true
					out.Candidates = append(out.Candidates, s.ID)
				}
			}
		}
		if len(matches) != 1 {
			valid = false
			continue
		}
		if target != 0 && target != matches[0] {
			valid = false
		}
		target = matches[0]
	}
	if valid && supplied > 0 && target > 0 {
		out.Status = "matched"
		out.SiteID = &target
	} else {
		out.Reason = "名稱／siteCode 未唯一對應或彼此不一致，請管理者確認既有樣點"
	}
	return out
}
