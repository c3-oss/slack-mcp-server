package handler

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/c3-oss/slack-mcp-server/pkg/provider"
	"github.com/c3-oss/slack-mcp-server/pkg/provider/edge"
	"github.com/slack-go/slack"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// fakeDMClient is the Slack workspace behind the direct message tests. It
// records every conversations.open call and every message and draft sent.
type fakeDMClient struct {
	provider.SlackAPI

	listed  []slack.Channel     // what conversations.list returns
	users   []slack.User        // what the users search knows
	opens   map[string]string   // user key -> channel ID conversations.open returns
	openErr error               // conversations.open fails with this
	openLog []openCall          // every conversations.open call
	posts   []postedMessage     // every chat.postMessage call
	drafts  []edge.DraftInput   // every drafts.create call
	updates []edge.DraftInput   // every drafts.update call
	searchQ []string            // every users search query
	already map[string]struct{} // user keys whose conversation is already open
	noName  bool                // conversations.open returns a group DM without a name
}

type openCall struct {
	users    []string
	returnIM bool
}

type postedMessage struct{ channel string }

func (f *fakeDMClient) GetConversationsContext(_ context.Context, _ *slack.GetConversationsParameters) ([]slack.Channel, string, error) {
	return f.listed, "", nil
}

func (f *fakeDMClient) OpenConversationContext(_ context.Context, params *slack.OpenConversationParameters) (*slack.Channel, bool, bool, error) {
	f.openLog = append(f.openLog, openCall{users: append([]string(nil), params.Users...), returnIM: params.ReturnIM})
	if f.openErr != nil {
		return nil, false, false, f.openErr
	}
	key := strings.Join(params.Users, ",")
	id, ok := f.opens[key]
	if !ok {
		return nil, false, false, errors.New("user_not_found")
	}
	var channel slack.Channel
	channel.ID = id
	if len(params.Users) == 1 {
		channel.IsIM = true
		channel.User = params.Users[0]
	} else {
		channel.IsMpIM = true
		channel.Name = "mpdm-" + strings.ToLower(strings.Join(params.Users, "--")) + "-1"
		channel.NameNormalized = channel.Name
		if f.noName {
			channel.Name, channel.NameNormalized = "", ""
		}
	}
	_, already := f.already[key]
	return &channel, false, already, nil
}

func (f *fakeDMClient) PostMessageContext(_ context.Context, channel string, _ ...slack.MsgOption) (string, string, error) {
	f.posts = append(f.posts, postedMessage{channel: channel})
	return channel, "1700000000.000100", nil
}

func (f *fakeDMClient) UsersSearch(_ context.Context, query string, _ int) ([]slack.User, error) {
	f.searchQ = append(f.searchQ, query)
	var found []slack.User
	for _, user := range f.users {
		if strings.Contains(strings.ToLower(user.Name+" "+user.RealName+" "+user.Profile.Email), strings.ToLower(query)) {
			found = append(found, user)
		}
	}
	return found, nil
}

func (f *fakeDMClient) DraftsCreate(_ context.Context, input edge.DraftInput) (edge.Draft, error) {
	f.drafts = append(f.drafts, input)
	return edge.Draft{ID: "Dr1", Destinations: []edge.DraftDestination{{ChannelID: input.ChannelID}}}, nil
}

func (f *fakeDMClient) DraftsList(_ context.Context, _ *bool, _ int, _ string) (edge.DraftsListResponse, error) {
	return edge.DraftsListResponse{Drafts: []edge.Draft{{
		ID: "Dr1", LastUpdatedTs: "1700000000.000001",
		Destinations: []edge.DraftDestination{{ChannelID: "D111"}},
	}}}, nil
}

func (f *fakeDMClient) DraftsUpdate(_ context.Context, draftID, _ string, input edge.DraftInput) (edge.Draft, error) {
	f.updates = append(f.updates, input)
	return edge.Draft{ID: draftID, Destinations: []edge.DraftDestination{{ChannelID: input.ChannelID}}}, nil
}

func (f *fakeDMClient) openedUsers() [][]string {
	var calls [][]string
	for _, call := range f.openLog {
		calls = append(calls, call.users)
	}
	return calls
}

func testUser(id, name, realName string) slack.User {
	user := slack.User{ID: id, Name: name, RealName: realName}
	user.Profile.Email = name + "@example.com"
	return user
}

// newDMFixture builds a workspace with two people: alice, who has a DM that is
// in the channels cache, and bob, who has none. The handler reads and writes
// through a provider on top of the fake.
func newDMFixture(t *testing.T) (*fakeDMClient, *provider.ApiProvider, *ConversationsHandler) {
	t.Helper()
	for _, env := range []string{"SLACK_MCP_ADD_MESSAGE_TOOL", "SLACK_MCP_EDIT_MESSAGE_TOOL", "SLACK_MCP_DRAFTS_TOOL", openConversationEnv, enabledToolsEnv} {
		t.Setenv(env, "")
	}
	alice, bob := testUser("U111", "alice", "Alice A"), testUser("U222", "bob", "Bob B")
	var aliceIM slack.Channel
	aliceIM.ID, aliceIM.IsIM, aliceIM.User = "D111", true, "U111"
	client := &fakeDMClient{
		listed: []slack.Channel{aliceIM},
		users:  []slack.User{alice, bob},
		opens:  map[string]string{"U222": "D222", "U333": "D333", "U111,U222": "G123", "U111,U222,U333": "G456"},
	}
	p := provider.NewWithClient("stdio", client, zap.NewNop())
	for _, user := range []slack.User{alice, bob} {
		p.ProvideUsersMap().Users[user.ID] = user
		p.ProvideUsersMap().UsersInv[user.Name] = user.ID
	}
	p.RememberChannel(provider.Channel{ID: "D111", Name: "@alice", IsIM: true, IsPrivate: true, User: "U111"})
	return client, p, NewConversationsHandler(p, zap.NewNop())
}

func openUsers(t *testing.T, h *ConversationsHandler, users string) (string, error) {
	t.Helper()
	result, err := h.ConversationsOpenHandler(context.Background(), draftsRequest(map[string]any{"users": users}))
	if err != nil {
		return "", err
	}
	return resultText(t, result), nil
}

func TestUnitConversationsOpen(t *testing.T) {
	t.Run("is disabled by default", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		_, err := openUsers(t, h, "U222")
		require.ErrorContains(t, err, "disabled")
		assert.Empty(t, client.openLog)
	})

	t.Run("false, 0 and other values do not enable it", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		for _, value := range []string{"false", "0", "no", "off"} {
			t.Setenv(openConversationEnv, value)
			_, err := openUsers(t, h, "U222")
			require.ErrorContains(t, err, "must be set to", value)
			assert.False(t, OpenConversationToolSwitchedOn(), value)
		}
		for _, value := range []string{"true", "1", "yes", "TRUE"} {
			t.Setenv(openConversationEnv, value)
			assert.True(t, OpenConversationToolSwitchedOn(), value)
		}
		t.Setenv(openConversationEnv, "")
		assert.False(t, OpenConversationToolSwitchedOn())
		assert.Empty(t, client.openLog)
	})

	t.Run("a group DM without a name is cached without a name key", func(t *testing.T) {
		client, p, h := newDMFixture(t)
		t.Setenv(openConversationEnv, "true")
		client.opens["U111,U333"] = "G789"
		client.noName = true
		_, err := openUsers(t, h, "U111,U333")
		require.NoError(t, err)
		cached := p.ProvideChannelsMaps()
		assert.True(t, cached.Channels["G789"].IsMpIM)
		assert.NotContains(t, cached.ChannelsInv, "@")
		assert.NotContains(t, cached.ChannelsInv, "")
	})

	t.Run("explicit listing enables it", func(t *testing.T) {
		_, _, h := newDMFixture(t)
		t.Setenv(enabledToolsEnv, conversationsOpenTool)
		_, err := openUsers(t, h, "U222")
		require.NoError(t, err)
	})

	t.Run("one user opens a DM", func(t *testing.T) {
		client, p, h := newDMFixture(t)
		t.Setenv(openConversationEnv, "true")
		text, err := openUsers(t, h, "U222")
		require.NoError(t, err)
		assert.Equal(t, "Opened direct message D222 with U222 (already_open=false)", text)
		assert.Equal(t, [][]string{{"U222"}}, client.openedUsers())
		assert.Equal(t, "D222", p.ProvideChannelsMaps().ChannelsInv["@bob"])
	})

	t.Run("several users open a group DM and it is remembered", func(t *testing.T) {
		client, p, h := newDMFixture(t)
		t.Setenv(openConversationEnv, "true")
		client.already = map[string]struct{}{"U111,U222": {}}
		text, err := openUsers(t, h, "@alice, bob@example.com")
		require.NoError(t, err)
		assert.Equal(t, "Opened group direct message G123 with U111, U222 (already_open=true)", text)
		assert.Equal(t, [][]string{{"U111", "U222"}}, client.openedUsers())
		cached := p.ProvideChannelsMaps()
		assert.Equal(t, "G123", cached.ChannelsInv["@mpdm-u111--u222-1"])
		assert.True(t, cached.Channels["G123"].IsMpIM)
	})

	t.Run("handles, emails and IDs resolve and repeats collapse", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv(openConversationEnv, "true")
		_, err := openUsers(t, h, "U111,@alice,alice@example.com,U222,U333")
		require.NoError(t, err)
		assert.Equal(t, [][]string{{"U111", "U222", "U333"}}, client.openedUsers())
		assert.Equal(t, []string{"alice@example.com"}, client.searchQ, "only the email needs a search")
	})

	t.Run("a partial match is not taken", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv(openConversationEnv, "true")
		_, err := openUsers(t, h, "ali")
		require.ErrorContains(t, err, "no user matches \"ali\" exactly")
		require.ErrorContains(t, err, "alice (U111)")
		assert.Empty(t, client.openLog)
	})

	t.Run("an ambiguous handle asks for an ID", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv(openConversationEnv, "true")
		twin := testUser("U444", "bob.two", "Bob B")
		client.users = append(client.users, twin)
		_, err := openUsers(t, h, "Bob B")
		require.ErrorContains(t, err, "ambiguous user")
		require.ErrorContains(t, err, "user ID")
		assert.Empty(t, client.openLog)
	})

	t.Run("an unknown user is an error", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv(openConversationEnv, "true")
		_, err := openUsers(t, h, "@nobody")
		require.ErrorContains(t, err, "no Slack user found")
		assert.Empty(t, client.openLog)
	})

	t.Run("deleted users do not match", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv(openConversationEnv, "true")
		gone := testUser("U555", "carol", "Carol C")
		gone.Deleted = true
		client.users = append(client.users, gone)
		_, err := openUsers(t, h, "carol@example.com")
		require.ErrorContains(t, err, "no Slack user found")
	})

	t.Run("empty and oversized lists are errors", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv(openConversationEnv, "true")
		_, err := openUsers(t, h, " , ")
		require.ErrorContains(t, err, "users must be")
		_, err = openUsers(t, h, "U1AA,U2AA,U3AA,U4AA,U5AA,U6AA,U7AA,U8AA,U9AA")
		require.ErrorContains(t, err, "at most 8")
		assert.Empty(t, client.openLog)
	})

	t.Run("Slack errors are returned", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv(openConversationEnv, "true")
		client.openErr = errors.New("user_not_found")
		_, err := openUsers(t, h, "U222")
		require.ErrorContains(t, err, "user_not_found")
	})
}
