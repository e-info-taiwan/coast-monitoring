package service

import "encoding/json"

type BackupFile struct {
	Key         string          `json:"key"`
	Name        string          `json:"original_filename"`
	ContentType string          `json:"content_type"`
	Bytes       int64           `json:"bytes"`
	Events      json.RawMessage `json:"events"`
}
type AnnualBackupManifest struct {
	Year             int               `json:"year"`
	Version          string            `json:"version"`
	EventCount       int               `json:"event_count"`
	TotalBytes       int64             `json:"total_bytes"`
	Files            []BackupFile      `json:"files"`
	MissingOriginals []json.RawMessage `json:"missing_originals"`
}
