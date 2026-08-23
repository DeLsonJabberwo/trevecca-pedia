package dashboard

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
	"web/auth"
	"web/config"
	"web/templates/components"
	dashboardtemplates "web/templates/dashboard"
	"web/utils"

	"github.com/gin-gonic/gin"
)

var eventsClient = &http.Client{Timeout: 10 * time.Second}

func GetDashboard(c *gin.Context) {
	user, _ := c.Get("user")
	authenticatedUser, _ := user.(*auth.User)
	showAuthEvents := auth.HasRole(authenticatedUser, "admin")
	content := dashboardtemplates.Dashboard(showAuthEvents)
	page := components.Page("Dashboard", content)
	if err := page.Render(c.Request.Context(), c.Writer); err != nil {
		utils.Logger(c).Error("dashboard rendering failed", "operation", "render_dashboard")
	}
}

func GetWikiEvents(c *gin.Context) {
	var response struct {
		Events  []dashboardtemplates.WikiEvent `json:"events"`
		HasMore bool                           `json:"has_more"`
	}
	if err := fetchEvents(c, "wiki", &response); err != nil {
		utils.Logger(c).Error("wiki dashboard events failed", "operation", "fetch_wiki_dashboard_events", "error", err)
		dashboardtemplates.EventsError().Render(c.Request.Context(), c.Writer)
		return
	}
	nextURL := ""
	if len(response.Events) > 0 {
		nextURL = nextEventsURL(c, "wiki", response.Events[len(response.Events)-1].OccurredAt, response.Events[len(response.Events)-1].EventID, response.HasMore)
	}
	if c.Query("event_id") != "" {
		dashboardtemplates.WikiEventRows(response.Events).Render(c.Request.Context(), c.Writer)
		return
	}
	if c.Query("before_id") != "" {
		dashboardtemplates.EventPage("wiki", dashboardtemplates.WikiEventRows(response.Events), nextURL).Render(c.Request.Context(), c.Writer)
		return
	}
	dashboardtemplates.WikiEvents(response.Events, nextURL).Render(c.Request.Context(), c.Writer)
}

func GetAuthEvents(c *gin.Context) {
	var response struct {
		Events  []dashboardtemplates.AuthEvent `json:"events"`
		HasMore bool                           `json:"has_more"`
	}
	if err := fetchEvents(c, "auth", &response); err != nil {
		utils.Logger(c).Error("auth dashboard events failed", "operation", "fetch_auth_dashboard_events", "error", err)
		dashboardtemplates.EventsError().Render(c.Request.Context(), c.Writer)
		return
	}
	nextURL := ""
	if len(response.Events) > 0 {
		nextURL = nextEventsURL(c, "auth", response.Events[len(response.Events)-1].OccurredAt, response.Events[len(response.Events)-1].EventID, response.HasMore)
	}
	if c.Query("event_id") != "" {
		dashboardtemplates.AuthEventRows(response.Events).Render(c.Request.Context(), c.Writer)
		return
	}
	if c.Query("before_id") != "" {
		dashboardtemplates.EventPage("auth", dashboardtemplates.AuthEventRows(response.Events), nextURL).Render(c.Request.Context(), c.Writer)
		return
	}
	dashboardtemplates.AuthEvents(response.Events, nextURL).Render(c.Request.Context(), c.Writer)
}

func StreamWikiEvents(c *gin.Context) {
	streamEvents(c, "wiki")
}

func StreamAuthEvents(c *gin.Context) {
	streamEvents(c, "auth")
}

func nextEventsURL(c *gin.Context, source string, occurredAt time.Time, eventID string, hasMore bool) string {
	if !hasMore {
		return ""
	}
	query := c.Request.URL.Query()
	query.Del("event_id")
	query.Set("before_time", occurredAt.Format(time.RFC3339Nano))
	query.Set("before_id", eventID)
	return "/dashboard/events/" + source + "?" + query.Encode()
}

func fetchEvents(c *gin.Context, source string, destination any) error {
	upstreamURL := fmt.Sprintf("%s/events/%s", config.ModerationURL, source)
	if c.Request.URL.RawQuery != "" {
		upstreamURL += "?" + c.Request.URL.RawQuery
	}
	req, err := utils.NewRequest(c.Request.Context(), http.MethodGet, upstreamURL, nil)
	if err != nil {
		return err
	}
	token, err := c.Cookie("auth_token")
	if err != nil || token == "" {
		return fmt.Errorf("auth token unavailable")
	}
	req.Header.Set("Authorization", "Bearer "+token)

	res, err := eventsClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("moderation API returned status %d", res.StatusCode)
	}
	return json.NewDecoder(res.Body).Decode(destination)
}

func streamEvents(c *gin.Context, source string) {
	req, err := utils.NewRequest(c.Request.Context(), http.MethodGet, fmt.Sprintf("%s/events/%s/stream", config.ModerationURL, source), nil)
	if err != nil {
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	token, err := c.Cookie("auth_token")
	if err != nil || token == "" {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	req.Header.Set("Accept", "text/event-stream")
	if lastEventID := c.GetHeader("Last-Event-ID"); lastEventID != "" {
		req.Header.Set("Last-Event-ID", lastEventID)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.AbortWithStatus(http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(res.Body)
		c.Data(res.StatusCode, res.Header.Get("Content-Type"), body)
		return
	}
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	for _, header := range []string{"Content-Type", "Cache-Control", "Connection", "X-Accel-Buffering"} {
		if value := res.Header.Get(header); value != "" {
			c.Header(header, value)
		}
	}
	c.Status(http.StatusOK)
	buffer := make([]byte, 4096)
	for {
		count, readErr := res.Body.Read(buffer)
		if count > 0 {
			if _, err := c.Writer.Write(buffer[:count]); err != nil {
				return
			}
			flusher.Flush()
		}
		if readErr != nil {
			return
		}
	}
}
