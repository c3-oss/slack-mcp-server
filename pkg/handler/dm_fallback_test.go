package handler

import (
	"context"
	"errors"
	"testing"

	"github.com/c3-oss/slack-mcp-server/pkg/provider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func addMessage(h *ConversationsHandler, channel string) error {
	_, err := h.ConversationsAddMessageHandler(context.Background(), draftsRequest(map[string]any{"channel_id": channel, "text": "hello"}))
	return err
}

func TestUnitAddMessageOpensMissingDM(t *testing.T) {
	t.Run("cached DM is used and nothing is opened", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "true")
		require.NoError(t, addMessage(h, "@alice"))
		require.NoError(t, addMessage(h, "U111"))
		assert.Equal(t, []postedMessage{{"D111"}, {"D111"}}, client.posts)
		assert.Empty(t, client.openLog)
	})

	t.Run("@person without a DM opens one and remembers it", func(t *testing.T) {
		client, p, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "true")
		require.NoError(t, addMessage(h, "@bob"))
		assert.Equal(t, [][]string{{"U222"}}, client.openedUsers())
		assert.True(t, client.openLog[0].returnIM)
		assert.Equal(t, []postedMessage{{"D222"}}, client.posts)

		cached := p.ProvideChannelsMaps()
		assert.Equal(t, "D222", cached.ChannelsInv["@bob"])
		assert.Equal(t, provider.Channel{ID: "D222", Name: "@bob", IsIM: true, IsPrivate: true, User: "U222", MemberCount: 2, Purpose: "DM with Bob B"}, cached.Channels["D222"])

		require.NoError(t, addMessage(h, "@bob"))
		require.NoError(t, addMessage(h, "U222"))
		assert.Len(t, client.openLog, 1, "the next calls find the DM in the cache")
		assert.Equal(t, []postedMessage{{"D222"}, {"D222"}, {"D222"}}, client.posts)
	})

	t.Run("user ID without a DM opens one", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "true")
		require.NoError(t, addMessage(h, "U333"))
		assert.Equal(t, [][]string{{"U333"}}, client.openedUsers())
		assert.Equal(t, []postedMessage{{"D333"}}, client.posts)
	})

	t.Run("a failed open stops an @person but a user ID goes to Slack as before", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "true")
		client.openErr = errors.New("missing_scope")
		err := addMessage(h, "@bob")
		require.ErrorContains(t, err, "missing_scope")
		assert.Empty(t, client.posts)
		require.NoError(t, addMessage(h, "U333"))
		assert.Equal(t, []postedMessage{{"U333"}}, client.posts)
	})

	t.Run("unknown @person is not found and nothing is opened", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "true")
		require.ErrorContains(t, addMessage(h, "@nobody"), "not found")
		assert.Empty(t, client.openLog)
		assert.Empty(t, client.posts)
	})

	t.Run("channels and group DM names resolve as before", func(t *testing.T) {
		client, p, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "true")
		p.RememberChannel(provider.Channel{ID: "C1", Name: "#general"})
		p.RememberChannel(provider.Channel{ID: "G9", Name: "@mpdm-a--b-1", IsMpIM: true})
		require.NoError(t, addMessage(h, "#general"))
		require.NoError(t, addMessage(h, "@mpdm-a--b-1"))
		require.NoError(t, addMessage(h, "C42"))
		assert.Equal(t, []postedMessage{{"C1"}, {"G9"}, {"C42"}}, client.posts)
		assert.Empty(t, client.openLog)
	})
}

func TestUnitOpenDMRespectsChannelPolicy(t *testing.T) {
	t.Run("an allowlist refuses a new DM and opens nothing", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "C1,D111")
		require.ErrorContains(t, addMessage(h, "@bob"), "not found")
		require.ErrorContains(t, addMessage(h, "U333"), "not allowed")
		assert.Empty(t, client.openLog)
		assert.Empty(t, client.posts)
		require.NoError(t, addMessage(h, "@alice"), "a listed DM still works")
		assert.Equal(t, []postedMessage{{"D111"}}, client.posts)
	})

	t.Run("an allowlist refuses a cached DM that is not listed", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "C1")
		require.ErrorContains(t, addMessage(h, "@alice"), "not allowed")
		assert.Empty(t, client.posts)
	})

	t.Run("a denylist lets a new DM through and refuses a denied ID", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "!D111,!D333")
		require.NoError(t, addMessage(h, "@bob"))
		require.ErrorContains(t, addMessage(h, "@alice"), "not allowed")
		require.ErrorContains(t, addMessage(h, "U333"), "not allowed")
		assert.Equal(t, []postedMessage{{"D222"}}, client.posts)
	})

	t.Run("the tool still has to be enabled", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		require.ErrorContains(t, addMessage(h, "@bob"), "disabled")
		assert.Empty(t, client.openLog)
	})

	t.Run("an explicitly enabled tool allows every channel", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv(enabledToolsEnv, "conversations_add_message")
		require.NoError(t, addMessage(h, "@bob"))
		assert.Equal(t, []postedMessage{{"D222"}}, client.posts)
	})

	t.Run("does not need conversations_open to be enabled", func(t *testing.T) {
		_, _, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "true")
		t.Setenv(openConversationEnv, "")
		require.NoError(t, addMessage(h, "@bob"))
	})
}

func TestUnitReadAndEditPathsNeverOpenDMs(t *testing.T) {
	client, _, h := newDMFixture(t)
	t.Setenv("SLACK_MCP_EDIT_MESSAGE_TOOL", "true")
	t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "true")
	t.Setenv("SLACK_MCP_DELETE_MESSAGE_TOOL", "true")
	t.Setenv("SLACK_MCP_REACTION_TOOL", "true")
	ctx := context.Background()

	_, err := h.ConversationsHistoryHandler(ctx, draftsRequest(map[string]any{"channel_id": "@bob", "limit": "1d"}))
	require.ErrorContains(t, err, "not found")
	_, err = h.ConversationsRepliesHandler(ctx, draftsRequest(map[string]any{"channel_id": "@bob", "thread_ts": "1700000000.000100", "limit": "1d"}))
	require.ErrorContains(t, err, "not found")
	_, err = h.ConversationsEditMessageHandler(ctx, draftsRequest(map[string]any{"channel_id": "@bob", "timestamp": "1700000000.000100", "text": "x"}))
	require.ErrorContains(t, err, "not found")
	_, err = h.ConversationsDeleteMessageHandler(ctx, draftsRequest(map[string]any{"channel_id": "@bob", "timestamp": "1700000000.000100"}))
	require.ErrorContains(t, err, "not found")
	_, err = h.ReactionsAddHandler(ctx, draftsRequest(map[string]any{"channel_id": "@bob", "timestamp": "1700000000.000100", "emoji": "tada"}))
	require.ErrorContains(t, err, "not found")
	_, _, err = h.messageTarget(ctx, draftsRequest(map[string]any{"channel_id": "U333", "timestamp": "1700000000.000100"}), "conversations_edit_message", "SLACK_MCP_EDIT_MESSAGE_TOOL")
	require.NoError(t, err)

	assert.Empty(t, client.openLog, "only the send paths may open a conversation")
}

func newTestDraftsHandlerWithDMs(p *provider.ApiProvider, h *ConversationsHandler) *DraftsHandler {
	return NewDraftsHandler(p, zap.NewNop(), h)
}

func TestUnitDraftsOpenMissingDM(t *testing.T) {
	t.Run("drafts_create to @person opens the DM", func(t *testing.T) {
		client, p, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "true")
		_, err := newTestDraftsHandlerWithDMs(p, h).DraftsCreateHandler(context.Background(), draftsRequest(map[string]any{"channel_id": "@bob", "text": "later"}))
		require.NoError(t, err)
		assert.Equal(t, [][]string{{"U222"}}, client.openedUsers())
		require.Len(t, client.drafts, 1)
		assert.Equal(t, "D222", client.drafts[0].ChannelID)
	})

	t.Run("drafts_update to @person opens the DM", func(t *testing.T) {
		client, p, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "true")
		_, err := newTestDraftsHandlerWithDMs(p, h).DraftsUpdateHandler(context.Background(), draftsRequest(map[string]any{
			"draft_id": "Dr1", "client_last_updated_ts": "1700000000.000001", "channel_id": "@bob", "text": "changed",
		}))
		require.NoError(t, err)
		assert.Equal(t, [][]string{{"U222"}}, client.openedUsers())
		require.Len(t, client.updates, 1)
		assert.Equal(t, "D222", client.updates[0].ChannelID)
	})

	t.Run("a drafts allowlist refuses a new DM", func(t *testing.T) {
		client, p, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "D111")
		_, err := newTestDraftsHandlerWithDMs(p, h).DraftsCreateHandler(context.Background(), draftsRequest(map[string]any{"channel_id": "@bob", "text": "later"}))
		require.ErrorContains(t, err, "not found")
		assert.Empty(t, client.openLog)
		assert.Empty(t, client.drafts)
	})

	t.Run("a drafts denylist refuses a denied DM", func(t *testing.T) {
		client, p, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "!D222")
		_, err := newTestDraftsHandlerWithDMs(p, h).DraftsCreateHandler(context.Background(), draftsRequest(map[string]any{"channel_id": "@bob", "text": "later"}))
		require.ErrorContains(t, err, "not allowed")
		assert.Empty(t, client.drafts)
	})
}

func TestUnitDraftsOpenOnlyAfterTheChecksThatCanRefuse(t *testing.T) {
	t.Run("drafts_update looks the draft up before opening a DM", func(t *testing.T) {
		client, p, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "true")
		_, err := newTestDraftsHandlerWithDMs(p, h).DraftsUpdateHandler(context.Background(), draftsRequest(map[string]any{
			"draft_id": "Unknown", "client_last_updated_ts": "1700000000.000001", "channel_id": "@bob", "text": "changed",
		}))
		require.ErrorContains(t, err, "draft_not_found")
		assert.Empty(t, client.openLog)
	})

	t.Run("a scheduled draft opens nothing when the add-message policy cannot allow a new DM", func(t *testing.T) {
		client, p, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "true")
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "C1")
		_, err := newTestDraftsHandlerWithDMs(p, h).DraftsCreateHandler(context.Background(), draftsRequest(map[string]any{
			"channel_id": "@bob", "text": "later", "date_scheduled": "1900000000",
		}))
		require.ErrorContains(t, err, "not found")
		_, err = newTestDraftsHandlerWithDMs(p, h).DraftsCreateHandler(context.Background(), draftsRequest(map[string]any{
			"channel_id": "U333", "text": "later", "date_scheduled": "1900000000",
		}))
		require.ErrorContains(t, err, "must also be allowed")
		assert.Empty(t, client.openLog)
		assert.Empty(t, client.drafts)
	})

	t.Run("a scheduled draft to a new person opens the DM when both policies allow it", func(t *testing.T) {
		client, p, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "true")
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "true")
		_, err := newTestDraftsHandlerWithDMs(p, h).DraftsCreateHandler(context.Background(), draftsRequest(map[string]any{
			"channel_id": "@bob", "text": "later", "date_scheduled": "1900000000",
		}))
		require.NoError(t, err)
		assert.Equal(t, [][]string{{"U222"}}, client.openedUsers())
	})
}

func TestUnitUserIDsNamedInAPolicyKeepTheirResult(t *testing.T) {
	t.Run("a denied user ID is refused without opening, cached DM or not", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "!U333,!U111")
		require.ErrorContains(t, addMessage(h, "U333"), "not allowed")
		require.ErrorContains(t, addMessage(h, "U111"), "not allowed")
		assert.Empty(t, client.openLog)
		assert.Empty(t, client.posts)
		require.NoError(t, addMessage(h, "U222"), "other IDs still resolve")
		assert.Equal(t, []postedMessage{{"D222"}}, client.posts)
	})

	t.Run("an allowed user ID is sent as given", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "U111,U333")
		require.NoError(t, addMessage(h, "U111"))
		require.NoError(t, addMessage(h, "U333"))
		require.ErrorContains(t, addMessage(h, "U222"), "not allowed")
		assert.Equal(t, []postedMessage{{"U111"}, {"U333"}}, client.posts)
		assert.Empty(t, client.openLog)
	})

	t.Run("the same holds for drafts", func(t *testing.T) {
		client, p, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "!U333")
		_, err := newTestDraftsHandlerWithDMs(p, h).DraftsCreateHandler(context.Background(), draftsRequest(map[string]any{"channel_id": "U333", "text": "x"}))
		require.ErrorContains(t, err, "not allowed")
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "U333")
		_, err = newTestDraftsHandlerWithDMs(p, h).DraftsCreateHandler(context.Background(), draftsRequest(map[string]any{"channel_id": "U333", "text": "x"}))
		require.NoError(t, err)
		assert.Empty(t, client.openLog)
		require.Len(t, client.drafts, 1)
		assert.Equal(t, "U333", client.drafts[0].ChannelID)
	})

	t.Run("a policy that allows nothing opens nothing", func(t *testing.T) {
		client, _, h := newDMFixture(t)
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "yes")
		require.ErrorContains(t, addMessage(h, "@bob"), "not found")
		require.ErrorContains(t, addMessage(h, "U333"), "not allowed")
		assert.Empty(t, client.openLog)
	})
}
