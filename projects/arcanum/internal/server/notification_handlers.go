package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"udit.ca/arcanum/internal/notification"
)

// notificationListResponse is the JSON envelope for GET /api/notifications.
type notificationListResponse struct {
	Notifications []notification.Notification `json:"notifications"`
	Total         int                         `json:"total"`
	UnreadCount   int                         `json:"unreadCount"`
}

// notificationIDsRequest is the request body for mark-read and delete.
type notificationIDsRequest struct {
	IDs []string `json:"ids"`
}

func (s *Server) handleListNotifications(w http.ResponseWriter, r *http.Request) {
	if s.notifStore == nil {
		writeJSON(w, http.StatusOK, notificationListResponse{Notifications: []notification.Notification{}})
		return
	}

	query := r.URL.Query()
	filter := notificationFilterFromQuery(query)
	limit, offset := notificationPageParams(query)

	// Fetch all matching from store (no pagination at store level).
	items, _, err := s.notifStore.List(filter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{jsonKeyError: err.Error()})
		return
	}

	// Apply user preference filters (category contract, muted types, master
	// toggle). Read under the config lock — handleUpdatePreferences writes the
	// same field.
	prefs := s.notificationPrefs()
	filtered := filterNotificationsByPrefs(items, prefs)
	total := len(filtered)
	page := paginateNotifications(filtered, limit, offset)

	writeJSON(w, http.StatusOK, notificationListResponse{
		Notifications: page,
		Total:         total,
		UnreadCount:   s.filteredUnreadCount(prefs),
	})
}

// notificationPrefs returns a normalised deep copy of the stored preferences.
//
// The copy is taken inside the lock because Normalize writes into the maps it
// is given, and a shallow struct copy would alias the live config's maps — the
// digester calls this on every published notification, so that aliasing is a
// concurrent map write, which aborts the process rather than panicking.
func (s *Server) notificationPrefs() notification.Preferences {
	var prefs notification.Preferences
	s.readConfig(func() { prefs = s.cfg.NotificationPrefs.Clone() })
	prefs.Normalize()
	return prefs
}

func notificationFilterFromQuery(query map[string][]string) notification.ListFilter {
	filter := notification.ListFilter{}
	if cat := firstQueryValue(query, "category"); cat != "" {
		filter.Category = notification.Category(cat)
	}
	if et := firstQueryValue(query, "type"); et != "" {
		filter.EventTypes = []notification.EventType{notification.EventType(et)}
	}
	if readStr := firstQueryValue(query, "read"); readStr != "" {
		read := readStr == "true"
		filter.ReadState = &read
	}
	return filter
}

func notificationPageParams(query map[string][]string) (int, int) {
	limit := 50
	if limitStr := firstQueryValue(query, "limit"); limitStr != "" {
		if v, err := strconv.Atoi(limitStr); err == nil && v > 0 {
			limit = v
		}
	}
	offset := 0
	if offsetStr := firstQueryValue(query, "offset"); offsetStr != "" {
		if v, err := strconv.Atoi(offsetStr); err == nil && v >= 0 {
			offset = v
		}
	}
	return limit, offset
}

func firstQueryValue(query map[string][]string, key string) string {
	values := query[key]
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func filterNotificationsByPrefs(items []notification.Notification, prefs notification.Preferences) []notification.Notification {
	filtered := make([]notification.Notification, 0, len(items))
	for _, n := range items {
		if prefs.ShouldDeliver(n) {
			filtered = append(filtered, n)
		}
	}
	return filtered
}

func paginateNotifications(items []notification.Notification, limit, offset int) []notification.Notification {
	total := len(items)
	start := offset
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}
	return items[start:end]
}

func (s *Server) handleMarkRead(w http.ResponseWriter, r *http.Request) {
	if s.notifStore == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var req notificationIDsRequest
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{jsonKeyError: errInvalidReqBody})
		return
	}
	if len(req.IDs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{jsonKeyError: "ids required"})
		return
	}
	if err := s.notifStore.MarkRead(req.IDs); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{jsonKeyError: err.Error()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMarkAllRead(w http.ResponseWriter, _ *http.Request) {
	if s.notifStore == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := s.notifStore.MarkAllRead(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{jsonKeyError: err.Error()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDeleteNotifications(w http.ResponseWriter, r *http.Request) {
	if s.notifStore == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var req notificationIDsRequest
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{jsonKeyError: errInvalidReqBody})
		return
	}
	if len(req.IDs) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{jsonKeyError: "ids required"})
		return
	}
	if err := s.notifStore.Delete(req.IDs); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{jsonKeyError: err.Error()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleUnreadCount(w http.ResponseWriter, _ *http.Request) {
	count := 0
	if s.notifStore != nil {
		count = s.filteredUnreadCount(s.notificationPrefs())
	}
	writeJSON(w, http.StatusOK, map[string]int{"count": count})
}

// filteredUnreadCount returns the number of unread notifications that pass
// the user's preference filters (category contract, muted types, master toggle).
func (s *Server) filteredUnreadCount(prefs notification.Preferences) int {
	if s.notifStore == nil {
		return 0
	}
	unreadOnly := false
	items, _, err := s.notifStore.List(notification.ListFilter{ReadState: &unreadOnly})
	if err != nil {
		return 0
	}
	count := 0
	for _, n := range items {
		if prefs.ShouldDeliver(n) {
			count++
		}
	}
	return count
}

// notificationMetadataResponse tells the UI which categories and digest windows
// exist, so the settings surfaces are driven by the backend rather than by a
// hand-maintained copy of the same lists.
type notificationMetadataResponse struct {
	Categories    []notification.Category     `json:"categories"`
	DigestWindows []notification.DigestWindow `json:"digestWindows"`
	Severities    []notification.Severity     `json:"severities"`
}

// testNotificationResponse is what the current preferences would do with a
// notification in the tested category.
type testNotificationResponse struct {
	Delivered bool `json:"delivered"`
	Desktop   bool `json:"desktop"`
	Digested  bool `json:"digested"`
}

// handleTestNotification publishes a notification for one category so the user
// can confirm their settings actually do what they say.
//
// This exists because the failures this redesign fixed were all invisible: a
// muted category that never muted, and a desktop switch that never reached the
// desktop, both look exactly like "nothing happened to be emitted yet". Being
// able to provoke one on demand is the difference between a setting the user
// trusts and a setting they merely hope about.
func (s *Server) handleTestNotification(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Category notification.Category `json:"category"`
	}
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{jsonKeyError: errInvalidReqBody})
		return
	}

	eventType, ok := testEventForCategory(req.Category)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{jsonKeyError: "unknown category"})
		return
	}

	n := notification.New(
		eventType,
		notification.SeverityInfo,
		fmt.Sprintf("Test %s notification", notification.CategoryLabel(req.Category)),
		notification.WithDetail("If you can see this, this category is being delivered."),
		notification.WithMetadata("test", "true"),
	)

	prefs := s.notificationPrefs()
	notification.PublishIfBus(s.eventBus, n)

	// Reporting what the current settings would do with it turns a silent
	// non-delivery into an explanation.
	writeJSON(w, http.StatusOK, testNotificationResponse{
		Delivered: prefs.ShouldDeliver(n),
		Desktop:   prefs.ShouldDesktopNotify(n),
		Digested:  notification.ShouldDigest(prefs, n),
	})
}

// testEventForCategory picks a representative real event type per category, so
// the test notification travels exactly the same filter path as a genuine one
// rather than a synthetic type with different handling.
func testEventForCategory(c notification.Category) (notification.EventType, bool) {
	switch c {
	case notification.CategoryRefresh:
		return notification.EventRefreshComplete, true
	case notification.CategorySecurity:
		return notification.EventSecurityScanComplete, true
	case notification.CategoryCommand:
		return notification.EventCommandComplete, true
	case notification.CategorySystem:
		return notification.EventSystemUpdate, true
	default:
		return "", false
	}
}

func (s *Server) handleNotificationMetadata(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, notificationMetadataResponse{
		Categories:    notification.AllCategories(),
		DigestWindows: notification.AllDigestWindows(),
		Severities:    notification.AllSeverities(),
	})
}

func (s *Server) handleGetPreferences(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.notificationPrefs())
}

func (s *Server) handleUpdatePreferences(w http.ResponseWriter, r *http.Request) {
	var prefs notification.Preferences
	if json.NewDecoder(r.Body).Decode(&prefs) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{jsonKeyError: errInvalidReqBody})
		return
	}
	// Normalise before persisting so a partial PUT from the UI cannot leave the
	// stored model half-populated, and so an unknown digest window or severity
	// is corrected rather than saved.
	prefs.Normalize()
	if err := s.updateConfig(func() { s.cfg.NotificationPrefs = prefs }); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{jsonKeyError: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, prefs)
}
