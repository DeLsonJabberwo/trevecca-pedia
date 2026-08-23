package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/lib/pq"
)

type WikiEvent struct {
	EventID      string    `json:"event_id"`
	OccurredAt   time.Time `json:"occurred_at"`
	EventType    string    `json:"event_type"`
	ActorID      string    `json:"actor_id"`
	ActorEmail   string    `json:"actor_email"`
	RequestID    string    `json:"request_id"`
	ResourceType string    `json:"resource_type"`
	ResourceID   string    `json:"resource_id"`
	Summary      string    `json:"summary"`
}

func GetWikiEvents(ctx context.Context, db *sql.DB, eventTypes []string, since time.Time, cursor *EventCursor, eventID string, limit int) ([]WikiEvent, error) {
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
		SELECT event_id, occurred_at, event_type, actor_id, actor_email,
		       request_id, resource_type, resource_id, metadata
		FROM audit_events
		WHERE (COALESCE(cardinality($1::text[]), 0) = 0 OR event_type = ANY($1))
		  AND occurred_at >= $2
		  AND ($3::timestamptz IS NULL OR (occurred_at, event_id) < ($3::timestamptz, $4::uuid))
		  AND ($5::uuid IS NULL OR event_id = $5::uuid)
		ORDER BY occurred_at DESC, event_id DESC
		LIMIT $6
	`, pq.Array(eventTypes), since, beforeTime, beforeID, selectedEventID, limit)
	if err != nil {
		return nil, fmt.Errorf("query wiki audit events: %w", err)
	}
	defer rows.Close()

	events := make([]WikiEvent, 0, limit)
	for rows.Next() {
		var event WikiEvent
		var metadata []byte
		if err := rows.Scan(&event.EventID, &event.OccurredAt, &event.EventType, &event.ActorID,
			&event.ActorEmail, &event.RequestID, &event.ResourceType, &event.ResourceID, &metadata); err != nil {
			return nil, fmt.Errorf("scan wiki audit event: %w", err)
		}
		event.Summary = wikiEventSummary(event.EventType, metadata)
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate wiki audit events: %w", err)
	}
	return events, nil
}

func wikiEventSummary(eventType string, metadata []byte) string {
	var values struct {
		Slug  string `json:"slug"`
		Name  string `json:"name"`
		After struct {
			Slug string `json:"slug"`
			Name string `json:"name"`
		} `json:"after"`
	}
	if json.Unmarshal(metadata, &values) != nil {
		return "Wiki page activity"
	}
	if values.Name != "" {
		return values.Name
	}
	if values.After.Name != "" {
		return values.After.Name
	}
	if values.Slug != "" {
		return values.Slug
	}
	if values.After.Slug != "" {
		return values.After.Slug
	}
	if eventType == "wiki.page.categories_changed" {
		return "Page categories changed"
	}
	return "Wiki page activity"
}
