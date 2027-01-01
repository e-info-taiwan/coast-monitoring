package service

// ReefActivityEntry extends the existing verify response without changing its IDs.
type ReefActivityEntry struct {
	ReefCheckActivity
	Events []ReefActivityEntryEvent `json:"events"`
}

type ReefActivityMethodState struct {
	Status          string   `json:"status"`
	Submitted       bool     `json:"submitted"`
	SubmissionCount int      `json:"submission_count"`
	Recorders       []string `json:"recorders"`
	TeamLeaders     []string `json:"team_leaders"`
	TeamScientists  []string `json:"team_scientists"`
}

// Submission status is distinct from staff review/publication. No observation
// arrays, photo IDs, access codes, account IDs or contact details are returned.
type ReefActivityEntryEvent struct {
	WaterTempC       *float64                           `json:"water_temp_c"`
	VisibilityMinM   *float64                           `json:"visibility_min_m"`
	VisibilityMaxM   *float64                           `json:"visibility_max_m"`
	EventDBID        int                                `json:"event_db_id"`
	EventID          string                             `json:"event_id"`
	SiteID           int                                `json:"site_id"`
	SiteNameZH       string                             `json:"site_name_zh"`
	SiteNameEN       string                             `json:"site_name_en"`
	SurveyDate       string                             `json:"survey_date"`
	EventTime        string                             `json:"event_time"`
	DepthM           float64                            `json:"depth_m"`
	Publication      string                             `json:"publication_status"`
	ReviewStatus     string                             `json:"review_status"`
	IdentityPending  bool                               `json:"identity_review_pending"`
	HasConflicts     bool                               `json:"has_conflicts"`
	CanContinue      bool                               `json:"can_continue"`
	SubmittedMethods []string                           `json:"submitted_methods"`
	RemainingMethods []string                           `json:"remaining_methods"`
	Methods          map[string]ReefActivityMethodState `json:"methods"`
	EntryMetadata    *ReefCheckEntryMetadata            `json:"entry_metadata,omitempty"`
}
