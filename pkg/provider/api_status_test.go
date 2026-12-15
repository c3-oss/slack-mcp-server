package provider

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/slack-go/slack"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The status goes to users.profile.set as the profile field with status_text,
// status_emoji and status_expiration. A clear must keep the empty strings and
// the zero expiration instead of omitting them.
func TestUnitSetUserCustomStatusPayload(t *testing.T) {
	var (
		mu       sync.Mutex
		profiles []string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/users.profile.set", r.URL.Path)
		assert.Empty(t, r.FormValue("user"), "the status of the authenticated user is set without a user field")
		mu.Lock()
		profiles = append(profiles, r.FormValue("profile"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"ok":true,"profile":{}}`)
	}))
	defer server.Close()
	c := &MCPSlackClient{slackClient: slack.New("xoxc-test", slack.OptionAPIURL(server.URL+"/"))}
	require.NoError(t, c.SetUserCustomStatusContext(t.Context(), "", "", 0))
	require.NoError(t, c.SetUserCustomStatusContext(t.Context(), "On vacation", ":palm_tree:", 1_700_003_600))
	assert.Equal(t, []string{
		`{"status_text":"","status_emoji":"","status_expiration":0}`,
		`{"status_text":"On vacation","status_emoji":":palm_tree:","status_expiration":1700003600}`,
	}, profiles)
}

func TestUnitGetUserProfileStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/users.profile.get", r.URL.Path)
		assert.Empty(t, r.FormValue("user"))
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"ok":true,"profile":{"status_text":"Lunch","status_emoji":":fork_and_knife:","status_expiration":1700003600}}`)
	}))
	defer server.Close()
	c := &MCPSlackClient{slackClient: slack.New("xoxc-test", slack.OptionAPIURL(server.URL+"/"))}
	profile, err := c.GetUserProfileContext(t.Context(), &slack.GetUserProfileParameters{})
	require.NoError(t, err)
	assert.Equal(t, "Lunch", profile.StatusText)
	assert.Equal(t, ":fork_and_knife:", profile.StatusEmoji)
	assert.Equal(t, 1_700_003_600, profile.StatusExpiration)
}
