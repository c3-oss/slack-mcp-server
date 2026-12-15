package handler

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/slack-go/slack"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type fakeStatusAPI struct {
	setCalls []fakeStatusSet
	profile  *slack.UserProfile
	setErr   error
	getErr   error
}

type fakeStatusSet struct {
	text, emoji string
	expiration  int64
}

func (f *fakeStatusAPI) SetUserCustomStatusContext(_ context.Context, text, emoji string, expiration int64) error {
	f.setCalls = append(f.setCalls, fakeStatusSet{text, emoji, expiration})
	return f.setErr
}

func (f *fakeStatusAPI) GetUserProfileContext(_ context.Context, _ *slack.GetUserProfileParameters) (*slack.UserProfile, error) {
	return f.profile, f.getErr
}

func newTestStatusHandler(api *fakeStatusAPI) *StatusHandler {
	return &StatusHandler{slack: func() statusAPI { return api }, logger: zap.NewNop()}
}

func TestUnitParseStatusParams(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	cases := []struct {
		name    string
		args    map[string]any
		want    statusParams
		wantErr string
	}{
		{"text and emoji", map[string]any{"status_text": " On vacation ", "status_emoji": ":palm_tree:"}, statusParams{text: "On vacation", emoji: ":palm_tree:"}, ""},
		{"text only", map[string]any{"status_text": "Focus"}, statusParams{text: "Focus"}, ""},
		{"emoji only", map[string]any{"status_emoji": ":coffee:"}, statusParams{emoji: ":coffee:"}, ""},
		{"bare emoji name gets colons", map[string]any{"status_emoji": "palm_tree"}, statusParams{emoji: ":palm_tree:"}, ""},
		{"skin tone emoji", map[string]any{"status_emoji": ":wave::skin-tone-3:"}, statusParams{emoji: ":wave::skin-tone-3:"}, ""},
		{"minutes", map[string]any{"status_text": "Lunch", "expires_in_minutes": float64(45)}, statusParams{text: "Lunch", expiration: 1_700_000_000 + 45*60}, ""},
		{"zero minutes means never", map[string]any{"status_text": "Lunch", "expires_in_minutes": float64(0)}, statusParams{text: "Lunch"}, ""},
		{"unix time", map[string]any{"status_text": "Away", "expires_at": float64(1_700_003_600)}, statusParams{text: "Away", expiration: 1_700_003_600}, ""},
		{"zero unix time means never", map[string]any{"status_text": "Away", "expires_at": float64(0)}, statusParams{text: "Away"}, ""},
		{"clear", map[string]any{"clear": true}, statusParams{}, ""},
		{"clear with empty strings", map[string]any{"clear": true, "status_text": "", "status_emoji": "", "expires_in_minutes": float64(0)}, statusParams{}, ""},
		{"nothing to set", map[string]any{}, statusParams{}, "provide status_text"},
		{"clear false and nothing else", map[string]any{"clear": false}, statusParams{}, "provide status_text"},
		{"clear with text", map[string]any{"clear": true, "status_text": "x"}, statusParams{}, "clear cannot be combined"},
		{"clear with expiration", map[string]any{"clear": true, "expires_at": float64(1_700_003_600)}, statusParams{}, "clear cannot be combined"},
		{"both expirations zero", map[string]any{"status_text": "x", "expires_in_minutes": float64(0), "expires_at": float64(0)}, statusParams{text: "x"}, ""},
		{"minutes with zero unix time", map[string]any{"status_text": "x", "expires_in_minutes": float64(5), "expires_at": float64(0)}, statusParams{text: "x", expiration: 1_700_000_000 + 5*60}, ""},
		{"zero minutes with unix time", map[string]any{"status_text": "x", "expires_in_minutes": float64(0), "expires_at": float64(1_700_003_600)}, statusParams{text: "x", expiration: 1_700_003_600}, ""},
		{"both expirations", map[string]any{"status_text": "x", "expires_in_minutes": float64(5), "expires_at": float64(1_700_003_600)}, statusParams{}, "not both"},
		{"fractional minutes", map[string]any{"status_text": "x", "expires_in_minutes": 1.5}, statusParams{}, "whole number"},
		{"negative minutes", map[string]any{"status_text": "x", "expires_in_minutes": float64(-1)}, statusParams{}, "whole number"},
		{"too many minutes", map[string]any{"status_text": "x", "expires_in_minutes": float64(525601)}, statusParams{}, "whole number"},
		{"past unix time", map[string]any{"status_text": "x", "expires_at": float64(1_600_000_000)}, statusParams{}, "in the future"},
		{"negative unix time", map[string]any{"status_text": "x", "expires_at": float64(-5)}, statusParams{}, "Unix time"},
		{"text too long", map[string]any{"status_text": strings.Repeat("a", 101)}, statusParams{}, "at most 100"},
		{"bad emoji", map[string]any{"status_text": "x", "status_emoji": ":not an emoji:"}, statusParams{}, "must look like"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseStatusParams(draftsRequest(tc.args), now)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, *got)
		})
	}
	t.Run("hundred characters are allowed", func(t *testing.T) {
		got, err := parseStatusParams(draftsRequest(map[string]any{"status_text": strings.Repeat("é", 100)}), now)
		require.NoError(t, err)
		assert.Len(t, []rune(got.text), 100)
	})
}

func TestUnitUsersSetStatusHandler(t *testing.T) {
	t.Setenv(statusToolEnv, "true")
	t.Setenv(enabledToolsEnv, "")
	frozen := time.Unix(1_700_000_000, 0)
	statusNow = func() time.Time { return frozen }
	t.Cleanup(func() { statusNow = time.Now })

	t.Run("sets the status and returns what Slack reports", func(t *testing.T) {
		api := &fakeStatusAPI{profile: &slack.UserProfile{StatusText: "On vacation", StatusEmoji: ":palm_tree:", StatusExpiration: 1_700_003_600}}
		result, err := newTestStatusHandler(api).UsersSetStatusHandler(t.Context(), draftsRequest(map[string]any{
			"status_text": "On vacation", "status_emoji": ":palm_tree:", "expires_in_minutes": float64(60),
		}))
		require.NoError(t, err)
		assert.Equal(t, []fakeStatusSet{{"On vacation", ":palm_tree:", 1_700_003_600}}, api.setCalls)
		assert.Equal(t, "StatusText,StatusEmoji,StatusExpiration\nOn vacation,:palm_tree:,2023-11-14T23:13:20Z\n", resultText(t, result))
	})

	t.Run("clear sends empty text, emoji and no expiration", func(t *testing.T) {
		api := &fakeStatusAPI{profile: &slack.UserProfile{}}
		result, err := newTestStatusHandler(api).UsersSetStatusHandler(t.Context(), draftsRequest(map[string]any{"clear": true}))
		require.NoError(t, err)
		assert.Equal(t, []fakeStatusSet{{"", "", 0}}, api.setCalls)
		assert.Equal(t, "StatusText,StatusEmoji,StatusExpiration\n,,\n", resultText(t, result))
	})

	t.Run("invalid input does not call Slack", func(t *testing.T) {
		api := &fakeStatusAPI{}
		_, err := newTestStatusHandler(api).UsersSetStatusHandler(t.Context(), draftsRequest(map[string]any{}))
		require.Error(t, err)
		assert.Empty(t, api.setCalls)
	})

	t.Run("Slack errors are returned", func(t *testing.T) {
		api := &fakeStatusAPI{setErr: errors.New("missing_scope")}
		_, err := newTestStatusHandler(api).UsersSetStatusHandler(t.Context(), draftsRequest(map[string]any{"status_text": "x"}))
		require.ErrorContains(t, err, "missing_scope")

		api = &fakeStatusAPI{getErr: errors.New("ratelimited")}
		_, err = newTestStatusHandler(api).UsersSetStatusHandler(t.Context(), draftsRequest(map[string]any{"status_text": "x"}))
		require.ErrorContains(t, err, "status was set")
	})

	t.Run("false, 0 and other values do not enable it", func(t *testing.T) {
		for _, value := range []string{"false", "0", "no", "off"} {
			t.Setenv(statusToolEnv, value)
			t.Setenv(enabledToolsEnv, "")
			api := &fakeStatusAPI{profile: &slack.UserProfile{}}
			_, err := newTestStatusHandler(api).UsersSetStatusHandler(t.Context(), draftsRequest(map[string]any{"status_text": "x"}))
			require.ErrorContains(t, err, "must be set to", value)
			assert.Empty(t, api.setCalls, value)
			assert.False(t, StatusToolSwitchedOn(), value)
		}
		for _, value := range []string{"true", "1", "yes", "TRUE"} {
			t.Setenv(statusToolEnv, value)
			assert.True(t, StatusToolSwitchedOn(), value)
		}
		t.Setenv(statusToolEnv, "")
		assert.False(t, StatusToolSwitchedOn())
	})

	t.Run("disabled without the env var or an explicit listing", func(t *testing.T) {
		t.Setenv(statusToolEnv, "")
		api := &fakeStatusAPI{profile: &slack.UserProfile{}}
		_, err := newTestStatusHandler(api).UsersSetStatusHandler(t.Context(), draftsRequest(map[string]any{"status_text": "x"}))
		require.ErrorContains(t, err, "disabled")
		assert.Empty(t, api.setCalls)

		t.Setenv(enabledToolsEnv, usersSetStatusTool)
		_, err = newTestStatusHandler(api).UsersSetStatusHandler(t.Context(), draftsRequest(map[string]any{"status_text": "x"}))
		require.NoError(t, err)
	})
}
