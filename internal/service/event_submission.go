package service

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

type EventSubmission struct {
	Generation    int             `json:"generation"`
	SourceKind    string          `json:"source_kind"`
	UpdatedAt     string          `json:"updated_at"`
	ID            int64           `json:"id"`
	EventID       int             `json:"event_id"`
	SubmittedBy   *string         `json:"submitted_by"`
	RecorderNames []string        `json:"recorder_names"`
	CreatedAt     string          `json:"created_at"`
	Payload       json.RawMessage `json:"payload"`
}
type MergeChoice struct {
	SubmissionID int64 `json:"submission_id"`
	Value        any   `json:"value"`
}
type MergeField struct {
	Path     string        `json:"path"`
	Choices  []MergeChoice `json:"choices"`
	Conflict bool          `json:"conflict"`
}
type EventIdentityCandidate struct {
	ID      int    `json:"id"`
	EventID string `json:"event_id"`
	Time    string `json:"event_time"`
	Status  string `json:"publication_status"`
}
type EventMergeReview struct {
	IdentityCandidates []EventIdentityCandidate `json:"identity_candidates"`

	Candidate       json.RawMessage   `json:"candidate,omitempty"`
	CandidateFields []MergeField      `json:"candidate_fields"`
	History         []json.RawMessage `json:"history"`
	CanConfirm      bool              `json:"can_confirm"`
	MergerName      string            `json:"merger_name"`
	ConfirmerName   string            `json:"confirmer_name"`
	Event           ReefDataEvent     `json:"event"`
	Submissions     []EventSubmission `json:"submissions"`
	Fields          []MergeField      `json:"fields"`
	Version         string            `json:"version"`
}
type EventMergeInput struct {
	Version     string                     `json:"version"`
	Resolutions map[string]json.RawMessage `json:"resolutions"`
}

// Arrays are matched by observation identity, never by their input ordering.
var mergeCollections = map[string][]string{
	"transects": {"method"}, "substrate_points": {"segment", "position_m", "substrate_layer"},
	"substrate_bleaching": {"segment", "substrate_code"},
	"belt_observations":   {"taxon_group", "taxon_name_en__lookup", "taxon_size_class__lookup", "segment"},
	"impact_observations": {"impact_group", "impact_name_en__lookup", "impact_value_type", "segment"},
	"mud_audit":           {"segment", "position_m"},
	"handboard_photos":    {"id"},
}

func pointer(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1") }
func flattenMerge(v any, path string, out map[string]any) error {
	switch x := v.(type) {
	case map[string]any:
		for k, w := range x {
			// A source snapshot is atomic; never merge a station from one source
			// with the timestamp or temperature of another.
			if path == "/entry_metadata" && k == "air_temperature_reference" {
				out[path+"/"+k] = w
				continue
			}
			// Source-local identifiers are not observations. Activity codes are secrets.
			if k == "event_db_id" || k == "activity_code" || k == "transect_key" || k == "event_key" || k == "event_id" || k == "taxon_local_row_id" || k == "status" || k == "validation_issues" {
				continue
			}
			if keys, ok := mergeCollections[k]; ok {
				a, _ := w.([]any)
				seen := map[string]bool{}
				for _, row := range a {
					m, ok := row.(map[string]any)
					if !ok {
						return fmt.Errorf("%w: 觀測格式錯誤", ErrValidation)
					}
					id := []any{}
					for _, key := range keys {
						id = append(id, m[key])
					}
					b, _ := json.Marshal(id)
					name := string(b)
					if seen[name] {
						return fmt.Errorf("%w: 觀測項目重複", ErrValidation)
					}
					seen[name] = true
					if err := flattenMerge(m, path+"/"+k+"/"+pointer(name), out); err != nil {
						return err
					}
				}
			} else if err := flattenMerge(w, path+"/"+pointer(k), out); err != nil {
				return err
			}
		}
	default:
		out[path] = v
	}
	return nil
}
func MergeFields(subs []EventSubmission) ([]MergeField, error) {
	fields := map[string]*MergeField{}
	for _, s := range subs {
		var obj any
		if err := json.Unmarshal(s.Payload, &obj); err != nil {
			return nil, err
		}
		// Method-specific empty metadata in another handboard is not a competing observation.
		if object, ok := obj.(map[string]any); ok {
			metadata, _ := object["entry_metadata"].(map[string]any)
			if metadata == nil {
				metadata = map[string]any{}
				object["entry_metadata"] = metadata
			}
			for _, k := range []string{"end_time", "destructive_storm", "last_storm"} {
				if _, ok := metadata[k]; !ok {
					metadata[k] = nil
				}
			}
			snapshot, _ := metadata["site_snapshot"].(map[string]any)
			if snapshot == nil {
				snapshot = map[string]any{}
			}
			typ := reflect.TypeOf(SiteDefaults{})
			for i := 0; i < typ.NumField(); i++ {
				k := strings.Split(typ.Field(i).Tag.Get("json"), ",")[0]
				if _, ok := snapshot[k]; !ok {
					snapshot[k] = nil
				}
			}
			metadata["site_snapshot"] = snapshot
			if points, ok := object["substrate_points"].([]any); ok {
				for _, value := range points {
					if point, ok := value.(map[string]any); ok {
						if _, present := point["health_reviewed"]; !present {
							point["health_reviewed"] = point["health_status"] != nil || point["is_bleached"] != nil
						}
						if _, present := point["disease_status"]; !present {
							point["disease_status"] = nil
						}
						if _, present := point["raw_input_code"]; !present {
							point["raw_input_code"] = nil
						}
					}
				}
			}
			methods := map[string]bool{}
			rows, _ := object["transects"].([]any)
			for _, row := range rows {
				if m, ok := row.(map[string]any); ok {
					if format, _ := object["format"].(string); IsReefCheckWebFormat(format) {
						m["entry_format"] = format
					}
					key, _ := m["method"].(string)
					methods[key] = true
				}
			}
			if !methods["line"] {
				delete(object, "bleaching_mode")
				delete(object, "rkc_bleaching_note")
			}
			if !methods["belt_invert"] {
				delete(object, "other_damage_note")
			}
		}
		flat := map[string]any{}
		if err := flattenMerge(obj, "", flat); err != nil {
			return nil, err
		}
		for p, v := range flat {
			f := fields[p]
			if f == nil {
				f = &MergeField{Path: p}
				fields[p] = f
			}
			f.Choices = append(f.Choices, MergeChoice{s.ID, v})
		}
	}
	out := []MergeField{}
	for _, f := range fields {
		if f.Path == "/format" {
			format, _ := f.Choices[0].Value.(string)
			for _, c := range f.Choices {
				if c.Value != format {
					format = "reefcheck-review-v1"
				}
			}
			for i := range f.Choices {
				f.Choices[i].Value = format
			}
		}
		base, _ := json.Marshal(f.Choices[0].Value)
		for _, c := range f.Choices[1:] {
			b, _ := json.Marshal(c.Value)
			if string(base) != string(b) {
				f.Conflict = true
			}
		}
		out = append(out, *f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}
func ResolveMerge(fields []MergeField, res map[string]json.RawMessage) (ReefCheckSurveySubmission, error) {
	root := map[string]any{}
	known := map[string]bool{}
	for _, f := range fields {
		known[f.Path] = true
		v := f.Choices[0].Value
		if raw, ok := res[f.Path]; ok {
			if err := json.Unmarshal(raw, &v); err != nil {
				return ReefCheckSurveySubmission{}, ErrValidation
			}
		} else if f.Conflict {
			// Recorder lists are contributors, so retain all names without treating them as conflicting measurements.
			if strings.HasSuffix(f.Path, "/recorders") {
				names := []any{}
				seen := map[string]bool{}
				for _, c := range f.Choices {
					a, _ := c.Value.([]any)
					for _, n := range a {
						b, _ := json.Marshal(n)
						if !seen[string(b)] {
							seen[string(b)] = true
							names = append(names, n)
						}
					}
				}
				v = names
			} else {
				return ReefCheckSurveySubmission{}, fmt.Errorf("%w: 尚未解決衝突 %s", ErrValidation, f.Path)
			}
		}
		parts := strings.Split(strings.TrimPrefix(f.Path, "/"), "/")
		m := root
		for i, part := range parts {
			part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
			if i == len(parts)-1 {
				m[part] = v
			} else {
				next, ok := m[part].(map[string]any)
				if !ok {
					next = map[string]any{}
					m[part] = next
				}
				m = next
			}
		}
	}
	for p := range res {
		if !known[p] {
			return ReefCheckSurveySubmission{}, fmt.Errorf("%w: 未知合併欄位", ErrValidation)
		}
	}
	for name := range mergeCollections {
		m, _ := root[name].(map[string]any)
		a := []any{}
		keys := []string{}
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			a = append(a, m[k])
		}
		root[name] = a
	}
	// Rebuild source-local transect references using stable method names.
	if a, ok := root["transects"].([]any); ok {
		for _, row := range a {
			m := row.(map[string]any)
			m["transect_key"] = m["method"]
		}
	}
	for _, name := range []string{"substrate_points", "substrate_bleaching", "belt_observations", "impact_observations"} {
		for _, row := range root[name].([]any) {
			m := row.(map[string]any)
			method := "line"
			if name == "belt_observations" {
				method = "belt_invert"
				if m["taxon_group"] == "fish" {
					method = "belt_fish"
				}
			}

			if name == "impact_observations" {
				method = "belt_invert"
			}
			m["transect_key"] = method
		}
	}
	for _, row := range root["belt_observations"].([]any) {
		m := row.(map[string]any)
		if name, ok := m["taxon_name_en__lookup"].(string); ok && strings.HasPrefix(name, "Other: ") {
			m["taxon_local_row_id"] = "merged-other"
		}
	}
	root["activity_code"] = "reviewed"
	raw, err := json.Marshal(root)
	if err != nil {
		return ReefCheckSurveySubmission{}, err
	}
	var sub ReefCheckSurveySubmission
	err = json.Unmarshal(raw, &sub)
	return sub, err
}

type EventSubmissionEdit struct {
	Version     string                     `json:"version"`
	Resolutions map[string]json.RawMessage `json:"resolutions"`
}
