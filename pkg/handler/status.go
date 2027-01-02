package handler

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/c3-oss/slack-mcp-server/pkg/provider"
	"github.com/gocarina/gocsv"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/slack-go/slack"
	"go.uber.org/zap"
)

const (
	usersSetStatusTool = "users_set_status"
	statusToolEnv      = "SLACK_MCP_STATUS_TOOL"

	// maxStatusTextRunes is Slack's limit for a custom status text.
	maxStatusTextRunes = 100
	// maxStatusExpiresInMinutes keeps expires_in_minutes within one year.
	maxStatusExpiresInMinutes = 365 * 24 * 60
)

// statusEmojiPattern matches :name: and :name::skin-tone-N: emoji codes.
var statusEmojiPattern = regexp.MustCompile(`^:[A-Za-z0-9_+'\-]+(::skin-tone-[2-6])?:$`)

// statusEmojiNamePattern matches a bare emoji name such as palm_tree.
var statusEmojiNamePattern = regexp.MustCompile(`^[A-Za-z0-9_+'\-]+$`)

// statusNow is the clock used for expires_in_minutes; tests replace it.
var statusNow = time.Now

// statusAPI is the part of the Slack client the status tool uses.
type statusAPI interface {
	SetUserCustomStatusContext(ctx context.Context, statusText, statusEmoji string, statusExpiration int64) error
	GetUserProfileContext(ctx context.Context, params *slack.GetUserProfileParameters) (*slack.UserProfile, error)
}

// StatusHandler implements users_set_status.
type StatusHandler struct {
	slack  func() statusAPI
	logger *zap.Logger
}

// NewStatusHandler wires users_set_status to the API provider.
func NewStatusHandler(apiProvider *provider.ApiProvider, logger *zap.Logger) *StatusHandler {
	return &StatusHandler{
		slack:  func() statusAPI { return apiProvider.Slack() },
		logger: logger,
	}
}

// StatusRow is the CSV row users_set_status returns: the status Slack reports
// after the change. StatusExpiration is an RFC 3339 time, or empty when the
// status does not expire.
type StatusRow struct {
	StatusText       string `csv:"StatusText"`
	StatusEmoji      string `csv:"StatusEmoji"`
	StatusExpiration string `csv:"StatusExpiration"`
}

// statusParams is a validated users_set_status request.
type statusParams struct {
	text       string
	emoji      string
	expiration int64 // Unix seconds, 0 = never
}

// StatusToolSwitchedOn reports whether SLACK_MCP_STATUS_TOOL is true, 1 or yes.
func StatusToolSwitchedOn() bool {
	return isTruthyEnv(statusToolEnv)
}

// checkStatusToolEnabled accepts SLACK_MCP_STATUS_TOOL=true, 1 or yes, or an
// exact listing of users_set_status in SLACK_MCP_ENABLED_TOOLS when the
// variable is empty. Any other value, such as false, disables the tool.
func checkStatusToolEnabled() error {
	if value := os.Getenv(statusToolEnv); value != "" {
		if !StatusToolSwitchedOn() {
			return fmt.Errorf("%s must be set to 'true', '1', or 'yes' to enable users_set_status", statusToolEnv)
		}
		return nil
	}
	for _, enabledTool := range strings.Split(os.Getenv(enabledToolsEnv), ",") {
		if strings.TrimSpace(enabledTool) == usersSetStatusTool {
			return nil
		}
	}
	return fmt.Errorf("by default, the %s tool is disabled. Set %s to true, 1 or yes to enable it", usersSetStatusTool, statusToolEnv)
}

// UsersSetStatusHandler sets or clears the authenticated user's Slack status
// through users.profile.set and returns the status users.profile.get reports
// afterwards.
func (h *StatusHandler) UsersSetStatusHandler(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	h.logger.Debug("UsersSetStatusHandler called", zap.Any("params", request.Params))

	if err := checkStatusToolEnabled(); err != nil {
		return nil, err
	}
	params, err := parseStatusParams(request, statusNow())
	if err != nil {
		return nil, err
	}

	if err := h.slack().SetUserCustomStatusContext(ctx, params.text, params.emoji, params.expiration); err != nil {
		h.logger.Error("SetUserCustomStatusContext failed", zap.Error(err))
		return nil, fmt.Errorf("failed to set status: %w", err)
	}

	profile, err := h.slack().GetUserProfileContext(ctx, &slack.GetUserProfileParameters{})
	if err != nil {
		h.logger.Error("GetUserProfileContext failed", zap.Error(err))
		return nil, fmt.Errorf("status was set, but reading it back failed: %w", err)
	}
	return marshalStatusRow(statusRowFromProfile(profile))
}

// parseStatusParams validates the request. now is the reference time for
// expires_in_minutes.
func parseStatusParams(request mcp.CallToolRequest, now time.Time) (*statusParams, error) {
	if request.GetBool("clear", false) {
		if request.GetString("status_text", "") != "" || request.GetString("status_emoji", "") != "" ||
			request.GetFloat("expires_in_minutes", 0) != 0 || request.GetFloat("expires_at", 0) != 0 {
			return nil, errors.New("clear cannot be combined with status_text, status_emoji, expires_in_minutes or expires_at")
		}
		return &statusParams{}, nil
	}

	text := strings.TrimSpace(request.GetString("status_text", ""))
	emoji := strings.TrimSpace(request.GetString("status_emoji", ""))
	if text == "" && emoji == "" {
		return nil, errors.New("provide status_text, status_emoji or both, or set clear=true to remove the status")
	}
	if utf8.RuneCountInString(text) > maxStatusTextRunes {
		return nil, fmt.Errorf("status_text must be at most %d characters", maxStatusTextRunes)
	}
	if emoji != "" {
		if statusEmojiNamePattern.MatchString(emoji) {
			emoji = ":" + emoji + ":"
		}
		if !statusEmojiPattern.MatchString(emoji) {
			return nil, fmt.Errorf("status_emoji must look like :palm_tree:, got %q", emoji)
		}
	}

	// A value of 0 means "never", the same as leaving the parameter out, so
	// clients that fill in defaults can send both expiry parameters as 0.
	minutes := request.GetFloat("expires_in_minutes", 0)
	at := request.GetFloat("expires_at", 0)
	var expiration int64
	switch {
	case minutes != 0 && at != 0:
		return nil, errors.New("use either expires_in_minutes or expires_at, not both")
	case minutes != 0:
		if minutes != math.Trunc(minutes) || minutes < 0 || minutes > maxStatusExpiresInMinutes {
			return nil, fmt.Errorf("expires_in_minutes must be a whole number from 0 (never) to %d", maxStatusExpiresInMinutes)
		}
		expiration = now.Add(time.Duration(minutes) * time.Minute).Unix()
	case at != 0:
		if at != math.Trunc(at) || at < 0 {
			return nil, errors.New("expires_at must be a Unix time in seconds, or 0 for never")
		}
		expiration = int64(at)
		if expiration <= now.Unix() {
			return nil, errors.New("expires_at must be in the future")
		}
	}

	return &statusParams{text: text, emoji: emoji, expiration: expiration}, nil
}

func statusRowFromProfile(profile *slack.UserProfile) StatusRow {
	if profile == nil {
		return StatusRow{}
	}
	row := StatusRow{StatusText: profile.StatusText, StatusEmoji: profile.StatusEmoji}
	if profile.StatusExpiration > 0 {
		row.StatusExpiration = time.Unix(int64(profile.StatusExpiration), 0).UTC().Format(time.RFC3339)
	}
	return row
}

func marshalStatusRow(row StatusRow) (*mcp.CallToolResult, error) {
	csvBytes, err := gocsv.MarshalBytes(&[]StatusRow{row})
	if err != nil {
		return nil, err
	}
	return mcp.NewToolResultText(string(csvBytes)), nil
}
