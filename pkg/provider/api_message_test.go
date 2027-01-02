package provider

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/slack-go/slack"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnitMessageEditsAndDeletes(t *testing.T) {
	const ts = "1700000000.123456"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "C123", r.FormValue("channel"))
		assert.Equal(t, ts, r.FormValue("ts"))
		switch r.URL.Path {
		case "/chat.update":
			assert.Equal(t, "replacement", r.FormValue("text"))
		case "/chat.delete":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"ok":false,"error":"cant_delete_message"}`)
			return
		default:
			t.Errorf("unexpected Slack method %s", r.URL.Path)
		}
		io.WriteString(w, `{"ok":true,"channel":"C123","ts":"1700000000.123456"}`)
	}))
	defer server.Close()
	c := &MCPSlackClient{slackClient: slack.New("test", slack.OptionAPIURL(server.URL+"/"))}
	channel, timestamp, _, err := c.UpdateMessageContext(t.Context(), "C123", ts, slack.MsgOptionText("replacement", false))
	require.NoError(t, err)
	assert.Equal(t, "C123", channel)
	assert.Equal(t, ts, timestamp)
	_, _, err = c.DeleteMessageContext(t.Context(), "C123", ts)
	require.ErrorContains(t, err, "cant_delete_message")
}

func TestUnitOpenConversation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/conversations.open", r.URL.Path)
		assert.Equal(t, "U1,U2", r.FormValue("users"))
		assert.Equal(t, "true", r.FormValue("return_im"))
		assert.Empty(t, r.FormValue("channel"))
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"ok":true,"already_open":true,"channel":{"id":"G123","is_mpim":true}}`)
	}))
	defer server.Close()
	c := &MCPSlackClient{slackClient: slack.New("test", slack.OptionAPIURL(server.URL+"/"))}
	channel, noOp, alreadyOpen, err := c.OpenConversationContext(t.Context(), &slack.OpenConversationParameters{Users: []string{"U1", "U2"}, ReturnIM: true})
	require.NoError(t, err)
	assert.Equal(t, "G123", channel.ID)
	assert.True(t, channel.IsMpIM)
	assert.False(t, noOp)
	assert.True(t, alreadyOpen)
}
