package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/notification"
)

func newNotifTestServer(t *testing.T) (*config.Config, *Server) {
	t.Helper()
	cfg := &config.Config{
		NotificationPrefs: notification.DefaultPreferences(),
	}
	g := &mockGit{}
	sc := &mockScanner{}
	saver := func(c *config.Config) error { return nil }
	srv := NewWithDeps(cfg, g, sc, saver, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	return cfg, srv
}

func TestHandleListNotifications_Empty(t *testing.T) {
	_, srv := newNotifTestServer(t)
	ts := newHTTPTestServer(t, srv)

	resp, err := http.Get(ts.URL + "/api/notifications")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	var result notificationListResponse
	decodeJSON(t, resp, &result)
	if len(result.Notifications) != 0 {
		t.Errorf("notifications = %d, want 0", len(result.Notifications))
	}
	if result.Total != 0 {
		t.Errorf("total = %d, want 0", result.Total)
	}
	if result.UnreadCount != 0 {
		t.Errorf("unreadCount = %d, want 0", result.UnreadCount)
	}
}

func TestHandleListNotifications_WithItems(t *testing.T) {
	_, srv := newNotifTestServer(t)
	ts := newHTTPTestServer(t, srv)

	n1 := notification.New(notification.EventRefreshComplete, notification.SeverityInfo, "Refresh done")
	n2 := notification.New(notification.EventSecurityScanComplete, notification.SeverityWarning, "Scan done")
	_ = srv.notifStore.Add(n1)
	_ = srv.notifStore.Add(n2)

	resp, err := http.Get(ts.URL + "/api/notifications")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var result notificationListResponse
	decodeJSON(t, resp, &result)
	if len(result.Notifications) != 2 {
		t.Errorf("notifications = %d, want 2", len(result.Notifications))
	}
	if result.Total != 2 {
		t.Errorf("total = %d, want 2", result.Total)
	}
	if result.UnreadCount != 2 {
		t.Errorf("unreadCount = %d, want 2", result.UnreadCount)
	}
}

func TestHandleListNotifications_FilterCategory(t *testing.T) {
	_, srv := newNotifTestServer(t)
	ts := newHTTPTestServer(t, srv)

	_ = srv.notifStore.Add(notification.New(notification.EventRefreshComplete, notification.SeverityInfo, "Refresh"))
	_ = srv.notifStore.Add(notification.New(notification.EventSecurityScanComplete, notification.SeverityWarning, "Scan"))

	resp, err := http.Get(ts.URL + "/api/notifications?category=security")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var result notificationListResponse
	decodeJSON(t, resp, &result)
	if result.Total != 1 {
		t.Errorf("total = %d, want 1", result.Total)
	}
	if len(result.Notifications) != 1 {
		t.Fatalf("notifications = %d, want 1", len(result.Notifications))
	}
	if result.Notifications[0].Type != notification.EventSecurityScanComplete {
		t.Errorf("type = %q, want %q", result.Notifications[0].Type, notification.EventSecurityScanComplete)
	}
}

func TestHandleListNotifications_FilterReadState(t *testing.T) {
	_, srv := newNotifTestServer(t)
	ts := newHTTPTestServer(t, srv)

	n1 := notification.New(notification.EventRefreshComplete, notification.SeverityInfo, "Refresh")
	_ = srv.notifStore.Add(n1)
	_ = srv.notifStore.Add(notification.New(notification.EventSecurityScanComplete, notification.SeverityWarning, "Scan"))
	_ = srv.notifStore.MarkRead([]string{n1.ID})

	resp, err := http.Get(ts.URL + "/api/notifications?read=false")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var result notificationListResponse
	decodeJSON(t, resp, &result)
	if result.Total != 1 {
		t.Errorf("total = %d, want 1", result.Total)
	}
}

func TestHandleListNotifications_Pagination(t *testing.T) {
	_, srv := newNotifTestServer(t)
	ts := newHTTPTestServer(t, srv)

	for i := 0; i < 5; i++ {
		_ = srv.notifStore.Add(notification.New(notification.EventRefreshComplete, notification.SeverityInfo, "Refresh"))
	}

	resp, err := http.Get(ts.URL + "/api/notifications?limit=2&offset=0")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var result notificationListResponse
	decodeJSON(t, resp, &result)
	if len(result.Notifications) != 2 {
		t.Errorf("notifications = %d, want 2", len(result.Notifications))
	}
	if result.Total != 5 {
		t.Errorf("total = %d, want 5", result.Total)
	}
}

func TestNotificationPageParams(t *testing.T) {
	tests := []struct {
		name       string
		query      map[string][]string
		wantLimit  int
		wantOffset int
	}{
		{name: "defaults", query: map[string][]string{}, wantLimit: 50, wantOffset: 0},
		{name: "valid", query: map[string][]string{"limit": {"10"}, "offset": {"3"}}, wantLimit: 10, wantOffset: 3},
		{name: "invalid limit", query: map[string][]string{"limit": {"0"}, "offset": {"2"}}, wantLimit: 50, wantOffset: 2},
		{name: "invalid offset", query: map[string][]string{"limit": {"5"}, "offset": {"-1"}}, wantLimit: 5, wantOffset: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotLimit, gotOffset := notificationPageParams(tt.query)
			if gotLimit != tt.wantLimit {
				t.Errorf("limit = %d, want %d", gotLimit, tt.wantLimit)
			}
			if gotOffset != tt.wantOffset {
				t.Errorf("offset = %d, want %d", gotOffset, tt.wantOffset)
			}
		})
	}
}

func TestPaginateNotifications(t *testing.T) {
	items := []notification.Notification{
		{ID: "a"},
		{ID: "b"},
		{ID: "c"},
	}
	tests := []struct {
		name   string
		limit  int
		offset int
		want   []string
	}{
		{name: "middle page", limit: 2, offset: 1, want: []string{"b", "c"}},
		{name: "offset beyond end", limit: 2, offset: 10, want: []string{}},
		{name: "limit past end", limit: 10, offset: 1, want: []string{"b", "c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := paginateNotifications(items, tt.limit, tt.offset)
			if len(got) != len(tt.want) {
				t.Fatalf("len = %d, want %d", len(got), len(tt.want))
			}
			for i, wantID := range tt.want {
				if got[i].ID != wantID {
					t.Errorf("item[%d] = %q, want %q", i, got[i].ID, wantID)
				}
			}
		})
	}
}

func TestHandleMarkRead(t *testing.T) {
	_, srv := newNotifTestServer(t)
	ts := newHTTPTestServer(t, srv)

	n := notification.New(notification.EventRefreshComplete, notification.SeverityInfo, "Refresh")
	_ = srv.notifStore.Add(n)

	body := `{"ids":["` + n.ID + `"]}`
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/notifications/read", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNoContent)
	}

	if srv.notifStore.UnreadCount() != 0 {
		t.Errorf("unread = %d, want 0", srv.notifStore.UnreadCount())
	}
}

func TestHandleMarkRead_InvalidBody(t *testing.T) {
	_, srv := newNotifTestServer(t)
	ts := newHTTPTestServer(t, srv)

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/notifications/read", strings.NewReader("not json"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestHandleMarkRead_EmptyIDs(t *testing.T) {
	_, srv := newNotifTestServer(t)
	ts := newHTTPTestServer(t, srv)

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/notifications/read", strings.NewReader(`{"ids":[]}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestHandleMarkAllRead(t *testing.T) {
	_, srv := newNotifTestServer(t)
	ts := newHTTPTestServer(t, srv)

	_ = srv.notifStore.Add(notification.New(notification.EventRefreshComplete, notification.SeverityInfo, "1"))
	_ = srv.notifStore.Add(notification.New(notification.EventRefreshComplete, notification.SeverityInfo, "2"))

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/notifications/read-all", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNoContent)
	}

	if srv.notifStore.UnreadCount() != 0 {
		t.Errorf("unread = %d, want 0", srv.notifStore.UnreadCount())
	}
}

func TestHandleDeleteNotifications(t *testing.T) {
	_, srv := newNotifTestServer(t)
	ts := newHTTPTestServer(t, srv)

	n := notification.New(notification.EventRefreshComplete, notification.SeverityInfo, "Refresh")
	_ = srv.notifStore.Add(n)

	body := `{"ids":["` + n.ID + `"]}`
	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/notifications", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNoContent)
	}

	items, total, _ := srv.notifStore.List(notification.ListFilter{})
	if total != 0 {
		t.Errorf("total = %d, want 0", total)
	}
	if len(items) != 0 {
		t.Errorf("items = %d, want 0", len(items))
	}
}

func TestHandleUnreadCount(t *testing.T) {
	_, srv := newNotifTestServer(t)
	ts := newHTTPTestServer(t, srv)

	_ = srv.notifStore.Add(notification.New(notification.EventRefreshComplete, notification.SeverityInfo, "1"))
	_ = srv.notifStore.Add(notification.New(notification.EventRefreshComplete, notification.SeverityInfo, "2"))

	resp, err := http.Get(ts.URL + "/api/notifications/unread-count")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var result map[string]int
	decodeJSON(t, resp, &result)
	if result["count"] != 2 {
		t.Errorf("count = %d, want 2", result["count"])
	}
}

func TestHandleListNotifications_RespectsCategoryFloor(t *testing.T) {
	cfg, srv := newNotifTestServer(t)
	ts := newHTTPTestServer(t, srv)

	_ = srv.notifStore.Add(notification.New(notification.EventRefreshComplete, notification.SeverityInfo, "Refresh done"))
	_ = srv.notifStore.Add(notification.New(notification.EventSecurityScanComplete, notification.SeverityWarning, "Scan done"))
	_ = srv.notifStore.Add(notification.New(notification.EventSecurityScanFailed, notification.SeverityError, "Scan failed"))

	// Raise the refresh floor only. The security notifications must be
	// untouched — independent floors are the point of the per-category model.
	cfg.NotificationPrefs.Categories[notification.CategoryRefresh] = notification.CategoryPreference{
		Enabled: true, MinSeverity: notification.SeverityWarning,
	}

	resp, err := http.Get(ts.URL + "/api/notifications")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var result notificationListResponse
	decodeJSON(t, resp, &result)
	if result.Total != 2 {
		t.Errorf("total = %d, want 2 (the info refresh should be filtered out)", result.Total)
	}
	for _, n := range result.Notifications {
		if n.Type == notification.EventRefreshComplete {
			t.Errorf("notification %q should have been filtered by the refresh floor", n.Title)
		}
	}
}

// TestHandleListNotifications_DisabledCategoryIsSuppressed is the regression
// guard for the bug this redesign exists to fix: the old UI wrote a bare
// category name into MutedTypes, which every filter compared against a
// fully-qualified event type, so muting a category suppressed nothing at all.
func TestHandleListNotifications_DisabledCategoryIsSuppressed(t *testing.T) {
	cfg, srv := newNotifTestServer(t)
	ts := newHTTPTestServer(t, srv)

	_ = srv.notifStore.Add(notification.New(notification.EventSecurityScanFailed, notification.SeverityError, "Scan failed"))
	_ = srv.notifStore.Add(notification.New(notification.EventRefreshComplete, notification.SeverityInfo, "Refresh done"))

	cfg.NotificationPrefs.Categories[notification.CategorySecurity] = notification.CategoryPreference{
		Enabled: false, MinSeverity: notification.SeverityInfo,
	}

	resp, err := http.Get(ts.URL + "/api/notifications")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var result notificationListResponse
	decodeJSON(t, resp, &result)
	if result.Total != 1 {
		t.Fatalf("total = %d, want 1 (security is disabled)", result.Total)
	}
	if result.Notifications[0].Category() == notification.CategorySecurity {
		t.Error("a disabled category must not be delivered")
	}
}

func TestHandleUnreadCount_RespectsCategoryFloor(t *testing.T) {
	cfg, srv := newNotifTestServer(t)
	ts := newHTTPTestServer(t, srv)

	_ = srv.notifStore.Add(notification.New(notification.EventRefreshComplete, notification.SeverityInfo, "Refresh"))
	_ = srv.notifStore.Add(notification.New(notification.EventSecurityScanComplete, notification.SeverityWarning, "Scan"))

	cfg.NotificationPrefs.Categories[notification.CategoryRefresh] = notification.CategoryPreference{
		Enabled: true, MinSeverity: notification.SeverityWarning,
	}

	resp, err := http.Get(ts.URL + "/api/notifications/unread-count")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var result map[string]int
	decodeJSON(t, resp, &result)
	if result["count"] != 1 {
		t.Errorf("count = %d, want 1 (the info refresh should be filtered)", result["count"])
	}
}

func TestHandleNotificationMetadata(t *testing.T) {
	_, srv := newNotifTestServer(t)
	ts := newHTTPTestServer(t, srv)

	resp, err := http.Get(ts.URL + "/api/notifications/metadata")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var meta notificationMetadataResponse
	decodeJSON(t, resp, &meta)

	if len(meta.Categories) != len(notification.AllCategories()) {
		t.Errorf("categories = %d, want %d", len(meta.Categories), len(notification.AllCategories()))
	}
	if len(meta.DigestWindows) != len(notification.AllDigestWindows()) {
		t.Errorf("digest windows = %d, want %d", len(meta.DigestWindows), len(notification.AllDigestWindows()))
	}
}

func TestHandlePreferences_GetDefault(t *testing.T) {
	_, srv := newNotifTestServer(t)
	ts := newHTTPTestServer(t, srv)

	resp, err := http.Get(ts.URL + "/api/notifications/preferences")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var prefs notification.Preferences
	decodeJSON(t, resp, &prefs)
	if !prefs.Enabled {
		t.Error("default should be enabled")
	}
	for _, c := range notification.AllCategories() {
		cp, ok := prefs.Categories[c]
		if !ok {
			t.Fatalf("category %q missing from the default contract", c)
		}
		if cp.MinSeverity != notification.SeverityInfo {
			t.Errorf("category %q floor = %q, want %q", c, cp.MinSeverity, notification.SeverityInfo)
		}
	}
}

func TestHandlePreferences_Update(t *testing.T) {
	saveCalled := false
	cfg := &config.Config{NotificationPrefs: notification.DefaultPreferences()}
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, func(c *config.Config) error {
		saveCalled = true
		return nil
	}, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	ts := newHTTPTestServer(t, srv)

	newPrefs := notification.DefaultPreferences()
	newPrefs.MutedTypes = []string{"command.complete"}
	newPrefs.Categories[notification.CategorySecurity] = notification.CategoryPreference{
		Enabled: true, MinSeverity: notification.SeverityWarning, Desktop: true,
	}
	body, _ := json.Marshal(newPrefs)
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/notifications/preferences", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	var result notification.Preferences
	decodeJSON(t, resp, &result)
	sec := result.Categories[notification.CategorySecurity]
	if !sec.Desktop {
		t.Error("security desktop should be true")
	}
	if sec.MinSeverity != notification.SeverityWarning {
		t.Errorf("security floor = %q, want %q", sec.MinSeverity, notification.SeverityWarning)
	}
	if !saveCalled {
		t.Error("config save should have been called")
	}
}

// TestHandlePreferences_UpdateNormalizes proves a partial payload from an older
// client cannot leave the stored model half-populated.
func TestHandlePreferences_UpdateNormalizes(t *testing.T) {
	cfg := &config.Config{NotificationPrefs: notification.DefaultPreferences()}
	srv := NewWithDeps(cfg, &mockGit{}, &mockScanner{}, func(*config.Config) error { return nil },
		WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	ts := newHTTPTestServer(t, srv)

	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/notifications/preferences",
		strings.NewReader(`{"enabled":true,"digest":{"enabled":true,"window":"40h"}}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var result notification.Preferences
	decodeJSON(t, resp, &result)
	if result.Digest.Window != notification.DefaultDigestWindow {
		t.Errorf("window = %q, want the default %q", result.Digest.Window, notification.DefaultDigestWindow)
	}
	if len(result.Categories) != len(notification.AllCategories()) {
		t.Errorf("categories = %d, want a full map of %d", len(result.Categories), len(notification.AllCategories()))
	}
}

func TestHandleEventBusToStore(t *testing.T) {
	_, srv := newNotifTestServer(t)

	n := notification.New(notification.EventRefreshComplete, notification.SeverityInfo, "Bus test")
	srv.eventBus.Publish(notification.Event{Notification: n})

	srv.Close() // returns once the store has had every event

	if srv.notifStore.UnreadCount() != 1 {
		t.Errorf("unread = %d, want 1 (event should flow from bus to store)", srv.notifStore.UnreadCount())
	}
}

// TestTransientNotificationsAreNotStored proves a digest roll-up never lands in
// the archive: the notifications it summarises are already there, so persisting
// it too would double-count them in the panel.
func TestTransientNotificationsAreNotStored(t *testing.T) {
	_, srv := newNotifTestServer(t)

	srv.eventBus.Publish(notification.Event{Notification: notification.New(
		notification.DigestEventType(notification.CategoryRefresh),
		notification.SeverityInfo,
		"Git · 9 notifications",
		notification.AsTransient(),
	)})
	srv.Close() // returns once the store has had every event

	if got := srv.notifStore.UnreadCount(); got != 0 {
		t.Errorf("unread = %d, want 0 (a transient digest must not be persisted)", got)
	}
}

// newHTTPTestServer creates an httptest.Server from a Server instance.
func newHTTPTestServer(t *testing.T, srv *Server) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts
}

// TestNotificationPrefsIsRaceFree reproduces the shape that made this a crash
// rather than a wrong answer: the digester calls notificationPrefs on every
// published notification while HTTP handlers call it concurrently. Normalize
// writes into the maps it is given, so without a deep copy under the config
// lock these goroutines perform concurrent map writes — which aborts the
// process outright and cannot be recovered.
func TestNotificationPrefsIsRaceFree(t *testing.T) {
	_, srv := newNotifTestServer(t)

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				prefs := srv.notificationPrefs()
				if len(prefs.Categories) != len(notification.AllCategories()) {
					t.Errorf("categories = %d, want %d", len(prefs.Categories), len(notification.AllCategories()))
					return
				}
			}
		}()
	}
	wg.Wait()
}

// TestNotificationPrefsDoesNotMutateStoredConfig proves the read path is
// genuinely read-only — a nominally read-only accessor must not quietly rewrite
// the config it was asked to read.
func TestNotificationPrefsDoesNotMutateStoredConfig(t *testing.T) {
	cfg, srv := newNotifTestServer(t)

	cfg.NotificationPrefs.Categories[notification.Category("cluster")] = notification.CategoryPreference{Enabled: true}

	got := srv.notificationPrefs()

	if _, ok := got.Categories[notification.Category("cluster")]; ok {
		t.Error("the returned copy should have dropped the stale category")
	}
	if _, ok := cfg.NotificationPrefs.Categories[notification.Category("cluster")]; !ok {
		t.Error("reading preferences must not mutate the stored config")
	}
}

func TestHandleTestNotification(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		wantStatus  int
		wantDeliver bool
	}{
		{name: "refresh", body: `{"category":"refresh"}`, wantStatus: http.StatusOK, wantDeliver: true},
		{name: "security", body: `{"category":"security"}`, wantStatus: http.StatusOK, wantDeliver: true},
		{name: "command", body: `{"category":"command"}`, wantStatus: http.StatusOK, wantDeliver: true},
		{name: "system", body: `{"category":"system"}`, wantStatus: http.StatusOK, wantDeliver: true},
		{name: "deleted category is rejected", body: `{"category":"cluster"}`, wantStatus: http.StatusBadRequest},
		{name: "unknown category is rejected", body: `{"category":"nope"}`, wantStatus: http.StatusBadRequest},
		{name: "malformed body is rejected", body: `{`, wantStatus: http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, srv := newNotifTestServer(t)
			ts := newHTTPTestServer(t, srv)

			resp, err := http.Post(ts.URL+"/api/notifications/test", "application/json", strings.NewReader(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if tt.wantStatus != http.StatusOK {
				return
			}

			var result map[string]bool
			decodeJSON(t, resp, &result)
			if result["delivered"] != tt.wantDeliver {
				t.Errorf("delivered = %v, want %v", result["delivered"], tt.wantDeliver)
			}
		})
	}
}

// TestHandleTestNotification_ReportsSuppression is the point of the endpoint:
// when a category is off, the response has to say so rather than leaving the
// user staring at a screen where nothing happened.
func TestHandleTestNotification_ReportsSuppression(t *testing.T) {
	cfg, srv := newNotifTestServer(t)
	ts := newHTTPTestServer(t, srv)

	cfg.NotificationPrefs.Categories[notification.CategorySecurity] = notification.CategoryPreference{
		Enabled: false, MinSeverity: notification.SeverityInfo,
	}

	resp, err := http.Post(ts.URL+"/api/notifications/test", "application/json",
		strings.NewReader(`{"category":"security"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var result map[string]bool
	decodeJSON(t, resp, &result)
	if result["delivered"] {
		t.Error("delivered = true, want false for a disabled category")
	}
	if result["desktop"] {
		t.Error("desktop = true, want false for a disabled category")
	}
}

// TestServerCloseStopsNotificationPersistence covers the writer that used to
// outlive Close: the store's bus subscription kept saving into the config
// directory, which in tests is a TempDir about to be removed.
func TestServerCloseStopsNotificationPersistence(t *testing.T) {
	_, srv := newNotifTestServer(t)
	publish := func(title string) {
		notification.PublishIfBus(srv.EventBus(), notification.New(
			notification.EventRefreshComplete, notification.SeverityInfo, title))
	}

	publish("before close")
	srv.Close()
	publish("after close")

	if got := srv.EventBus().SubscriberCount(); got != 0 {
		t.Errorf("subscribers after Close = %d, want 0", got)
	}
	items, _, err := srv.notifStore.List(notification.ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Title != "before close" {
		t.Errorf("persisted = %+v, want only the notification published before Close", items)
	}
}

func TestNotificationAdditionalBranches(t *testing.T) {
	srv := NewWithDeps(&config.Config{NotificationPrefs: notification.DefaultPreferences()}, &mockGit{}, &mockScanner{}, func(*config.Config) error { return errors.New("save prefs") }, WithPluginDirs(t.TempDir(), t.TempDir()))
	t.Cleanup(func() { srv.Close() })
	tests := []struct {
		name   string
		method string
		path   string
		body   string
		want   int
	}{
		{name: "delete invalid json", method: http.MethodDelete, path: "/api/notifications", body: `{`, want: http.StatusBadRequest},
		{name: "delete empty ids", method: http.MethodDelete, path: "/api/notifications", body: `{"ids":[]}`, want: http.StatusBadRequest},
		{name: "prefs invalid json", method: http.MethodPut, path: "/api/notifications/preferences", body: `{`, want: http.StatusBadRequest},
		{name: "prefs save error", method: http.MethodPut, path: "/api/notifications/preferences", body: `{"enabled":true}`, want: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requireStatus(t, serveRecorder(srv, tt.method, tt.path, tt.body), tt.want)
		})
	}
}
