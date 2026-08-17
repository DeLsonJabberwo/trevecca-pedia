package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/lib/pq"
)

type AuthEvent struct {
	EventID         string    `json:"event_id"`
	OccurredAt      time.Time `json:"occurred_at"`
	EventType       string    `json:"event_type"`
	SubjectUserID   *string   `json:"subject_user_id,omitempty"`
	RequestID       string    `json:"request_id"`
	Reason          *string   `json:"reason,omitempty"`
	OccurrenceCount int64     `json:"occurrence_count"`
}

func GetAuthEvents(ctx context.Context, db *sql.DB, eventTypes []string, since time.Time, cursor *EventCursor, eventID string, limit int) ([]AuthEvent, error) {
	var beforeTime any
	var beforeID any
	if cursor != nil {
		beforeTime = cursor.OccurredAt
		beforeID = cursor.EventID
	}
	var selectedEventID any
	if eventID != "" {
		selectedEventID = eventID
	}
	rows, err := db.QueryContext(ctx, `
		SELECT events.event_id,
		       COALESCE(occurrences.last_occurred_at, events.occurred_at) AS activity_at,
		       events.event_type, events.subject_user_id, events.request_id, events.reason,
		       COALESCE(occurrences.occurrence_count, 1)
		FROM audit_events events
		LEFT JOIN audit_event_occurrences occurrences ON occurrences.audit_event_id = events.event_id
		WHERE (COALESCE(cardinality($1::text[]), 0) = 0 OR events.event_type = ANY($1))
		  AND COALESCE(occurrences.last_occurred_at, events.occurred_at) >= $2
		  AND ($3::timestamptz IS NULL OR (COALESCE(occurrences.last_occurred_at, events.occurred_at), events.event_id) < ($3::timestamptz, $4::uuid))
		  AND ($5::uuid IS NULL OR events.event_id = $5::uuid)
		ORDER BY activity_at DESC, events.event_id DESC
		LIMIT $6
	`, pq.Array(eventTypes), since, beforeTime, beforeID, selectedEventID, limit)
	if err != nil {
		return nil, fmt.Errorf("query auth audit events: %w", err)
	}
	defer rows.Close()

	events := make([]AuthEvent, 0, limit)
	for rows.Next() {
		var event AuthEvent
		var subjectUserID sql.NullString
		var reason sql.NullString
		if err := rows.Scan(&event.EventID, &event.OccurredAt, &event.EventType, &subjectUserID,
			&event.RequestID, &reason, &event.OccurrenceCount); err != nil {
			return nil, fmt.Errorf("scan auth audit event: %w", err)
		}
		if subjectUserID.Valid {
			event.SubjectUserID = &subjectUserID.String
		}
		if reason.Valid {
			event.Reason = &reason.String
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate auth audit events: %w", err)
	}
	return events, nil
}
