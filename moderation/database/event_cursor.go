package database

import "time"

type EventCursor struct {
	OccurredAt time.Time
	EventID    string
}
