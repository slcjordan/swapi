package models

import "time"

type Film struct {
	ID           uint64
	Producer     string
	Title        string
	EpisodeID    uint64
	Director     string
	ReleaseDate  time.Time
	OpeningCrawl string
}
