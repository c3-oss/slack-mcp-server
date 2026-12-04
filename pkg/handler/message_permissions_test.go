package handler

import (
	"testing"

	"github.com/c3-oss/slack-mcp-server/pkg/provider"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestUnitMessageWritePermissions(t *testing.T) {
	p := &provider.ApiProvider{}
	p.SkipCache()
	h := NewConversationsHandler(p, zap.NewNop())
	const edit = "conversations_edit_message"
	const del = "conversations_delete_message"
	const editEnv = "SLACK_MCP_EDIT_MESSAGE_TOOL"
	const deleteEnv = "SLACK_MCP_DELETE_MESSAGE_TOOL"
	t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "true")
	t.Setenv(editEnv, "")
	t.Setenv(deleteEnv, "")
	t.Setenv(enabledToolsEnv, edit+"_extra")
	args := map[string]any{"channel_id": "D123", "timestamp": "1700000000.123456"}
	req := draftsRequest(args)
	_, err := h.ConversationsEditMessageHandler(t.Context(), req)
	require.ErrorContains(t, err, "disabled")
	t.Setenv(enabledToolsEnv, edit)
	channel, ts, err := h.messageTarget(t.Context(), req, edit, editEnv)
	require.NoError(t, err)
	require.Equal(t, "D123", channel)
	require.Equal(t, args["timestamp"], ts)
	_, err = h.ConversationsDeleteMessageHandler(t.Context(), req)
	require.ErrorContains(t, err, "disabled")
	t.Setenv(editEnv, "C123,C456")
	_, err = h.ConversationsEditMessageHandler(t.Context(), req)
	require.ErrorContains(t, err, "not allowed")
	t.Setenv(deleteEnv, "!C123,!D123")
	_, err = h.ConversationsDeleteMessageHandler(t.Context(), req)
	require.ErrorContains(t, err, "not allowed")
	t.Setenv(deleteEnv, "true")
	_, _, err = h.messageTarget(t.Context(), req, del, deleteEnv)
	require.NoError(t, err)
	args["channel_id"] = "C456"
	_, err = h.ConversationsEditMessageHandler(t.Context(), req)
	require.ErrorContains(t, err, "text or blocks")
	args["text"] = "   "
	_, err = h.ConversationsEditMessageHandler(t.Context(), req)
	require.ErrorContains(t, err, "text or blocks")
	args["text"] = "---"
	_, err = h.ConversationsEditMessageHandler(t.Context(), req)
	require.ErrorContains(t, err, "empty message")
	delete(args, "text")
	args["timestamp"] = "invalid"
	_, err = h.ConversationsDeleteMessageHandler(t.Context(), req)
	require.ErrorContains(t, err, "timestamp")
}
