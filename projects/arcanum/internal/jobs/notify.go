package jobs

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"udit.ca/arcanum/internal/auth"
	"udit.ca/arcanum/internal/config"
	"udit.ca/arcanum/internal/health"
)

const (
	// notifyTimeout is for telling the daemon, which nothing depends on.
	notifyTimeout = 2 * time.Second
	// maxPage is more than the dashboard's page has.
	maxPage = 1 << 20
)

var tokenInPage = regexp.MustCompile(`<meta name="` + auth.TokenMetaName + `" content="([^"]+)">`)

// NotifyDaemon returns a function for a Runner that tells the daemon of cfg, if
// it runs, that a job has changed. It is a hint only: the daemon looks at
// unfinished jobs by itself too, so an error is of no interest.
func NotifyDaemon(cfg *config.Config) func(ctx context.Context, id string) {
	client, base := health.Client(cfg), health.LocalBaseURL(cfg)
	return func(ctx context.Context, id string) {
		ctx, cancel := context.WithTimeout(ctx, notifyTimeout)
		defer cancel()
		token, ok := daemonToken(ctx, client, base)
		if !ok {
			return
		}
		_, _ = request(ctx, client, http.MethodPost, base+"/api/jobs/"+url.PathEscape(id)+"/changed", token)
	}
}

// daemonToken takes the token of the running daemon from its page, where any
// local client finds it. It is new at every start of the daemon.
func daemonToken(ctx context.Context, client *http.Client, base string) (string, bool) {
	page, err := request(ctx, client, http.MethodGet, base+"/", "")
	if err != nil {
		return "", false
	}
	match := tokenInPage.FindSubmatch(page)
	if match == nil {
		return "", false
	}
	return string(match[1]), true
}

func request(ctx context.Context, client *http.Client, method, target, token string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	return io.ReadAll(io.LimitReader(resp.Body, maxPage))
}
