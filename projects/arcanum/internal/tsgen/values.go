package tsgen

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/constant"
	"go/types"
	"regexp"
	"strings"

	"udit.ca/arcanum/internal/familiar"
	"udit.ca/arcanum/internal/notification"
)

// constantEntry gives one Go string or number constant its name in TypeScript.
type constantEntry struct {
	goConst string
	name    string
	tsType  string // annotation; the literal's own type when empty
}

// valueFile is one generated file of values that code reads when it loads. Kept
// apart from the types, so that reading one brings nothing else along.
type valueFile struct {
	name      string
	imports   string // names from ./typesFrom
	typesFrom string
	constants []constantEntry
	// computed returns what Go works out at run time rather than declares, if
	// there is any of that.
	computed func() (string, error)
}

var valueFiles = []valueFile{
	{
		name: "familiarValues",
		constants: []constantEntry{
			{"familiar.EventFamiliarChanged", "NOTIFICATION_FAMILIAR_CHANGED", ""},
			{"notification.EventPRRefreshComplete", "NOTIFICATION_PR_REFRESH_COMPLETE", ""},
			{"server.codeSessionLive", "SESSION_LIVE_CODE", ""},
		},
		computed: familiarValues,
	},
	{
		name: "jobValues",
		constants: []constantEntry{
			{"jobs.MaxCommands", "MAX_RUNNING_COMMAND_JOBS", ""},
			{"jobs.MaxSessions", "MAX_AGENT_SESSIONS", ""},
			{"jobs.MaxFixes", "MAX_FIX_JOBS", ""},
			{"server.codeJobsUnavailable", "JOBS_UNAVAILABLE_CODE", ""},
		},
	},
	{
		name:      "notificationValues",
		imports:   "DigestWindow, NotificationCategory, NotificationPreferences, Severity",
		typesFrom: "notifications",
		constants: []constantEntry{
			{"notification.EventSessionWaiting", "NOTIFICATION_SESSION_WAITING", ""},
			{"notification.EventJobEnded", "NOTIFICATION_JOB_ENDED", ""},
			{"notification.EventCommandComplete", "NOTIFICATION_COMMAND_COMPLETE", ""},
			{"notification.EventRebaseHandedOver", "NOTIFICATION_REBASE_HANDED_OVER", ""},
			{"notification.EventRebaseResolved", "NOTIFICATION_REBASE_RESOLVED", ""},
			{"notification.EventRebaseRolledBack", "NOTIFICATION_REBASE_ROLLED_BACK", ""},
			{"familiar.SessionWaitingCategory", "SESSION_WAITING_CATEGORY", "NotificationCategory"},
			{"notification.EventDigestSuffix", "DIGEST_SUFFIX", ""},
			{"notification.DefaultDigestWindow", "DEFAULT_DIGEST_WINDOW", "DigestWindow"},
			{"notification.CurrentSchemaVersion", "CURRENT_SCHEMA_VERSION", ""},
		},
		computed: notificationValues,
	},
}

func (f valueFile) render(src *source) (string, error) {
	var out strings.Builder
	if f.imports != "" {
		_, _ = fmt.Fprintf(&out, "\nimport type { %s } from './%s';\n", f.imports, f.typesFrom)
	}
	for _, c := range f.constants {
		text, err := c.render(src)
		if err != nil {
			return "", fmt.Errorf("%s: %w", c.goConst, err)
		}
		out.WriteString("\n" + text)
	}
	if f.computed != nil {
		computed, err := f.computed()
		if err != nil {
			return "", err
		}
		out.WriteString(computed)
	}
	return out.String(), nil
}

func (c constantEntry) render(src *source) (string, error) {
	obj, err := src.lookup(c.goConst)
	if err != nil {
		return "", err
	}
	value, ok := obj.(*types.Const)
	if !ok {
		return "", errors.New("not a constant")
	}
	literal := value.Val().ExactString()
	if value.Val().Kind() == constant.String {
		literal = quote(constant.StringVal(value.Val()))
	}
	annotation := ""
	if c.tsType != "" {
		annotation = ": " + c.tsType
	}
	doc := src.declDoc(obj, c.name)
	return jsDoc(doc, "") + fmt.Sprintf("export const %s%s = %s;\n", c.name, annotation, literal), nil
}

func familiarValues() (string, error) {
	return "\n/** Worktree states, most urgent first. */\n" +
		fmt.Sprintf("export const WORKTREE_STATES = %s as const;\n", list(familiar.WorktreeStates())), nil
}

func notificationValues() (string, error) {
	var labels strings.Builder
	for _, c := range notification.AllCategories() {
		_, _ = fmt.Fprintf(&labels, "  %s: %s,\n", c, quote(notification.CategoryLabel(c)))
	}
	preferences, err := objectLiteral(notification.DefaultPreferences())
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`
/** Every category, in the order they are shown. */
export const ALL_CATEGORIES: NotificationCategory[] = %s;

/** The display name of each category. */
export const CATEGORY_LABELS: Record<NotificationCategory, string> = {
%s};

/**
 * The severities offered as a min-severity floor, least to most severe. Success
 * is absent: it is a valence, not a magnitude, and has a switch of its own
 * (CategoryPreference.includeSuccess).
 */
export const SEVERITY_FLOORS: Severity[] = %s;

/** The digest windows on offer, shortest first. */
export const DIGEST_WINDOWS: DigestWindow[] = %s;

/** The preferences of a new install, as a new object each time. */
export function defaultNotificationPreferences(): NotificationPreferences {
  return %s;
}
`, list(notification.AllCategories()), labels.String(), list(notification.AllSeverityFloors()),
		list(notification.AllDigestWindows()), preferences), nil
}

// list is an array literal of strings.
func list[S ~string](values []S) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = quote(string(v))
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

var (
	jsonKey    = regexp.MustCompile(`(?m)^(\s*)"([A-Za-z_]\w*)":`)
	jsonString = regexp.MustCompile(`"([^"'\\]*)"`)
)

// objectLiteral is v as JSON with the quotes of TypeScript, laid out as the body
// of a function returns it.
func objectLiteral(v any) (string, error) {
	data, err := json.MarshalIndent(v, "  ", "  ")
	if err != nil {
		return "", err
	}
	return jsonString.ReplaceAllString(jsonKey.ReplaceAllString(string(data), "$1$2:"), "'$1'"), nil
}
