package handler

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/c3-oss/slack-mcp-server/pkg/provider/edge"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/slack-go/slack"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type fakeDraftsAPI struct {
	listResponse edge.DraftsListResponse
	listByCursor map[string]edge.DraftsListResponse
	err          error

	listCalls   int
	listActive  *bool
	listLimit   int
	listLimits  []int
	listCursors []string
	createCalls []edge.DraftInput
	updateCalls []fakeDraftUpdate
	deleteCalls []fakeDraftDelete
}

type fakeDraftUpdate struct {
	draftID, timestamp string
	input              edge.DraftInput
}

type fakeDraftDelete struct {
	draftID, timestamp string
}

func (f *fakeDraftsAPI) DraftsList(_ context.Context, isActive *bool, limit int, cursor string) (edge.DraftsListResponse, error) {
	f.listCalls++
	f.listActive, f.listLimit = isActive, limit
	f.listLimits = append(f.listLimits, limit)
	f.listCursors = append(f.listCursors, cursor)
	if f.listByCursor != nil {
		return f.listByCursor[cursor], f.err
	}
	return f.listResponse, f.err
}

func draftListPage(drafts []edge.Draft, hasMore bool, nextCursor string) edge.DraftsListResponse {
	response := edge.DraftsListResponse{Drafts: drafts, HasMore: hasMore}
	response.ResponseMetadata.NextCursor = nextCursor
	return response
}

func (f *fakeDraftsAPI) DraftsCreate(_ context.Context, input edge.DraftInput) (edge.Draft, error) {
	f.createCalls = append(f.createCalls, input)
	return edge.Draft{ID: "Dr1", LastUpdatedTs: "1700000000.0000001", Destinations: []edge.DraftDestination{{ChannelID: input.ChannelID}}}, f.err
}

func (f *fakeDraftsAPI) DraftsUpdate(_ context.Context, draftID, timestamp string, input edge.DraftInput) (edge.Draft, error) {
	f.updateCalls = append(f.updateCalls, fakeDraftUpdate{draftID: draftID, timestamp: timestamp, input: input})
	return edge.Draft{ID: draftID, LastUpdatedTs: "1700000000.0000002", Destinations: []edge.DraftDestination{{ChannelID: input.ChannelID}}}, f.err
}

func (f *fakeDraftsAPI) DraftsDelete(_ context.Context, draftID, timestamp string) error {
	f.deleteCalls = append(f.deleteCalls, fakeDraftDelete{draftID: draftID, timestamp: timestamp})
	return f.err
}

func newTestDraftsHandler(api *fakeDraftsAPI) *DraftsHandler {
	return &DraftsHandler{
		slack:  func() draftsAPI { return api },
		logger: zap.NewNop(),
		channelName: func(channelID string) string {
			if channelID == "C1" {
				return "#general"
			}
			return channelID
		},
		resolveChannel: func(_ context.Context, channel string, _ func(string) bool) (string, error) {
			switch channel {
			case "#general":
				return "C1", nil
			case "#unknown":
				return "", errors.New("channel \"#unknown\" not found")
			}
			return channel, nil
		},
	}
}

func draftsRequest(args map[string]any) mcp.CallToolRequest {
	var request mcp.CallToolRequest
	request.Params.Arguments = args
	return request
}

func resultText(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	require.NotNil(t, result)
	require.Len(t, result.Content, 1)
	text, ok := result.Content[0].(mcp.TextContent)
	require.True(t, ok)
	return text.Text
}

func clearDraftsEnv(t *testing.T) {
	t.Helper()
	t.Setenv("SLACK_MCP_DRAFTS_TOOL", "")
	t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "")
	t.Setenv("SLACK_MCP_ENABLED_TOOLS", "")
}

func TestUnitDraftTextExtractsRichText(t *testing.T) {
	var raw json.RawMessage = []byte(`[ {"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"hello "},{"type":"text","text":"world"}]}]} ]`)
	assert.Equal(t, "hello world", draftText(raw))

	bullet := json.RawMessage(`[{"type":"rich_text","elements":[{"type":"rich_text_list","style":"bullet","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"bullet"}]}]}]}]`)
	assert.Equal(t, "bullet", draftText(bullet))

	linkText := json.RawMessage(`[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"link","url":"https://example.com","text":"Example"}]}]}]`)
	assert.Equal(t, "Example", draftText(linkText))

	linkURL := json.RawMessage(`[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"link","url":"https://example.com/only"}]}]}]`)
	assert.Equal(t, "https://example.com/only", draftText(linkURL))
}

func TestUnitDraftTextRendersMentionsAsTokens(t *testing.T) {
	raw := json.RawMessage(`[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[` +
		`{"type":"text","text":"ask "},{"type":"user","user_id":"U123ABC"},{"type":"text","text":" in "},{"type":"channel","channel_id":"C456DEF"},` +
		`{"type":"text","text":" cc "},{"type":"usergroup","usergroup_id":"S789GHI"},{"type":"text","text":" "},{"type":"broadcast","range":"here"}]}]}]`)
	assert.Equal(t, "ask <@U123ABC> in <#C456DEF> cc <!subteam^S789GHI> <!here>", draftText(raw))

	// Elements without an ID are skipped rather than rendered as empty tokens.
	assert.Equal(t, "a", draftText(json.RawMessage(`[{"type":"rich_text_section","elements":[{"type":"text","text":"a"},{"type":"user"},{"type":"broadcast"}]}]`)))
}

func TestUnitDraftMentionsRoundTrip(t *testing.T) {
	const original = "ask <@U123ABC> in <#C456DEF> cc <!subteam^S789GHI> <!here>\nsecond line"
	blocks, err := json.Marshal(buildForwardCommentBlocks(original))
	require.NoError(t, err)
	assert.Equal(t, original, draftText(blocks))
}

func TestUnitDraftInputFromRequestBuildsMentionBlocks(t *testing.T) {
	input := draftInputFromRequest(draftsRequest(map[string]any{}), "C1", "hi <@U123ABC>")
	encoded, err := json.Marshal(input.Blocks)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"hi "},{"type":"user","user_id":"U123ABC"}]}]}]`, string(encoded))
}

func TestUnitDraftTextToleratesUnexpectedBlocks(t *testing.T) {
	assert.Equal(t, "", draftText(json.RawMessage(`{"unexpected":true}`)))
	assert.Equal(t, "", draftText(json.RawMessage(`not-json`)))
	assert.Equal(t, "", draftText(nil))
}

func TestUnitDraftsListHandler(t *testing.T) {
	clearDraftsEnv(t)
	api := &fakeDraftsAPI{listResponse: edge.DraftsListResponse{Drafts: []edge.Draft{
		{
			ID:            "Dr1",
			LastUpdatedTs: "1700000000.1234567",
			Destinations: []edge.DraftDestination{
				{ChannelID: "C1", ThreadTS: "1.2", Broadcast: true},
				{ChannelID: "C2", ThreadTS: "3.4"},
			},
			Blocks:        json.RawMessage(`[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"hi"}]}]}]`),
			FileIDs:       []string{"F1", "F2"},
			DateScheduled: "1700000100",
			DateCreated:   "1700000000",
		},
		{ID: "Dr2", Destinations: []edge.DraftDestination{{ChannelID: "C9"}}},
		{ID: "Dr3"},
	}}}
	handler := newTestDraftsHandler(api)

	t.Run("forwards filters and renders CSV", func(t *testing.T) {
		result, err := handler.DraftsListHandler(context.Background(), draftsRequest(map[string]any{"is_active": true, "limit": float64(5)}))
		require.NoError(t, err)
		require.NotNil(t, api.listActive)
		assert.True(t, *api.listActive)
		assert.Equal(t, 5, api.listLimit)
		assert.Equal(t,
			"DraftID,ChannelID,ChannelName,ThreadTs,Broadcast,Text,FileIDs,LastUpdatedTs,DateScheduled,DateCreated,IsSent\n"+
				"Dr1,C1,#general,1.2,true,hi,\"F1,F2\",1700000000.1234567,1700000100,1700000000,false\n"+
				"Dr1,C2,C2,3.4,false,hi,\"F1,F2\",1700000000.1234567,1700000100,1700000000,false\n"+
				"Dr2,C9,C9,,false,,,,,,false\n"+
				"Dr3,,,,false,,,,,,false\n",
			resultText(t, result))
	})

	t.Run("unset filters are not forwarded", func(t *testing.T) {
		_, err := handler.DraftsListHandler(context.Background(), draftsRequest(map[string]any{}))
		require.NoError(t, err)
		assert.Nil(t, api.listActive)
		assert.Equal(t, 0, api.listLimit)
	})

	t.Run("slack error is surfaced", func(t *testing.T) {
		failing := newTestDraftsHandler(&fakeDraftsAPI{err: errors.New("invalid_auth")})
		_, err := failing.DraftsListHandler(context.Background(), draftsRequest(map[string]any{}))
		assert.ErrorContains(t, err, "invalid_auth")
	})
}

func TestUnitDraftsListPagination(t *testing.T) {
	clearDraftsEnv(t)
	draft := func(id string) edge.Draft {
		return edge.Draft{ID: id, Destinations: []edge.DraftDestination{{ChannelID: "C9"}}}
	}
	assertTruncatedLine := func(t *testing.T, text string) {
		t.Helper()
		assert.True(t, strings.HasSuffix(text, "\n"+draftListTruncated+"\n"), text)
		assert.NotContains(t, strings.TrimSuffix(text, draftListTruncated+"\n"), draftListTruncated)
	}

	t.Run("follows next_cursor and requests the remaining limit", func(t *testing.T) {
		api := &fakeDraftsAPI{listByCursor: map[string]edge.DraftsListResponse{
			"":   draftListPage([]edge.Draft{draft("Dr1"), draft("Dr2")}, true, "c2"),
			"c2": draftListPage([]edge.Draft{draft("Dr3"), draft("Dr4")}, true, "c3"),
		}}
		result, err := newTestDraftsHandler(api).DraftsListHandler(context.Background(), draftsRequest(map[string]any{"is_active": false, "limit": float64(3)}))
		require.NoError(t, err)
		assert.Equal(t, []string{"", "c2"}, api.listCursors)
		assert.Equal(t, []int{3, 1}, api.listLimits)
		require.NotNil(t, api.listActive)
		assert.False(t, *api.listActive)
		text := resultText(t, result)
		assert.Contains(t, text, "Dr1,")
		assert.Contains(t, text, "Dr2,")
		assert.Contains(t, text, "Dr3,")
		assert.NotContains(t, text, "Dr4,")
		assert.NotContains(t, text, draftListTruncated)
	})

	t.Run("requests a second page when no maximum is set", func(t *testing.T) {
		api := &fakeDraftsAPI{listByCursor: map[string]edge.DraftsListResponse{
			"":   draftListPage([]edge.Draft{draft("Dr1")}, true, "c2"),
			"c2": draftListPage([]edge.Draft{draft("Dr2")}, false, ""),
		}}
		result, err := newTestDraftsHandler(api).DraftsListHandler(context.Background(), draftsRequest(map[string]any{}))
		require.NoError(t, err)
		assert.Equal(t, []string{"", "c2"}, api.listCursors)
		assert.Equal(t, []int{0, 0}, api.listLimits)
		text := resultText(t, result)
		assert.Contains(t, text, "Dr1,")
		assert.Contains(t, text, "Dr2,")
		assert.NotContains(t, text, draftListTruncated)
	})

	t.Run("appends draft_list_truncated when has_more has no cursor", func(t *testing.T) {
		api := &fakeDraftsAPI{listResponse: draftListPage([]edge.Draft{draft("Dr1")}, true, "")}
		result, err := newTestDraftsHandler(api).DraftsListHandler(context.Background(), draftsRequest(map[string]any{"limit": float64(5)}))
		require.NoError(t, err)
		assert.Equal(t, []int{5}, api.listLimits)
		assert.Equal(t, []string{""}, api.listCursors)
		text := resultText(t, result)
		assert.Contains(t, text, "Dr1,")
		assertTruncatedLine(t, text)
	})

	t.Run("does not mark truncation once the requested maximum is reached", func(t *testing.T) {
		api := &fakeDraftsAPI{listResponse: draftListPage([]edge.Draft{draft("Dr1")}, true, "")}
		result, err := newTestDraftsHandler(api).DraftsListHandler(context.Background(), draftsRequest(map[string]any{"limit": float64(1)}))
		require.NoError(t, err)
		assert.Equal(t, 1, api.listCalls)
		assert.NotContains(t, resultText(t, result), draftListTruncated)
	})

	t.Run("stops when a cursor repeats without a truncation line", func(t *testing.T) {
		api := &fakeDraftsAPI{listByCursor: map[string]edge.DraftsListResponse{
			"":   draftListPage([]edge.Draft{draft("Dr1")}, true, "c2"),
			"c2": draftListPage([]edge.Draft{draft("Dr2")}, true, "c2"),
		}}
		result, err := newTestDraftsHandler(api).DraftsListHandler(context.Background(), draftsRequest(map[string]any{}))
		require.NoError(t, err)
		assert.Equal(t, []string{"", "c2"}, api.listCursors)
		text := resultText(t, result)
		assert.Contains(t, text, "Dr1,")
		assert.Contains(t, text, "Dr2,")
		assert.NotContains(t, text, draftListTruncated)
	})
}

func TestUnitDraftsCreateHandler(t *testing.T) {
	baseArgs := func() map[string]any {
		return map[string]any{"channel_id": "C1", "text": "hello"}
	}

	t.Run("maps input and returns the created draft", func(t *testing.T) {
		clearDraftsEnv(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "true")
		api := &fakeDraftsAPI{}
		args := baseArgs()
		args["channel_id"] = "#general"
		args["thread_ts"] = "1.2"
		args["broadcast"] = true
		args["file_ids"] = " F1, ,F2 "
		result, err := newTestDraftsHandler(api).DraftsCreateHandler(context.Background(), draftsRequest(args))
		require.NoError(t, err)
		require.Len(t, api.createCalls, 1)
		assert.Equal(t, edge.DraftInput{ChannelID: "C1", Text: "hello", Blocks: buildForwardCommentBlocks("hello"), ThreadTS: "1.2", Broadcast: true, FileIDs: []string{"F1", "F2"}}, api.createCalls[0])
		assert.Contains(t, resultText(t, result), "Dr1,C1,#general")
	})

	t.Run("allowlist of IDs accepts a channel given by name", func(t *testing.T) {
		clearDraftsEnv(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "C1")
		api := &fakeDraftsAPI{}
		args := baseArgs()
		args["channel_id"] = "#general"
		_, err := newTestDraftsHandler(api).DraftsCreateHandler(context.Background(), draftsRequest(args))
		require.NoError(t, err)
		assert.Len(t, api.createCalls, 1)
	})

	rejected := []struct {
		name        string
		env         map[string]string
		args        map[string]any
		errContains string
	}{
		{name: "disabled by default", env: map[string]string{}, args: baseArgs(), errContains: "drafts_create tool is disabled"},
		{name: "only drafts_list enabled", env: map[string]string{"SLACK_MCP_ENABLED_TOOLS": "drafts_list"}, args: baseArgs(), errContains: "drafts_create tool is disabled"},
		{name: "channel outside allowlist", env: map[string]string{"SLACK_MCP_DRAFTS_TOOL": "C2"}, args: baseArgs(), errContains: "not allowed for channel \"C1\""},
		{name: "channel in denylist", env: map[string]string{"SLACK_MCP_DRAFTS_TOOL": "!C1"}, args: baseArgs(), errContains: "not allowed for channel \"C1\""},
		{name: "missing text", env: map[string]string{"SLACK_MCP_DRAFTS_TOOL": "true"}, args: map[string]any{"channel_id": "C1"}, errContains: "required"},
		{name: "unknown channel name", env: map[string]string{"SLACK_MCP_DRAFTS_TOOL": "true"}, args: map[string]any{"channel_id": "#unknown", "text": "x"}, errContains: "not found"},
		{
			name:        "scheduling without add-message permission",
			env:         map[string]string{"SLACK_MCP_DRAFTS_TOOL": "true"},
			args:        map[string]any{"channel_id": "C1", "text": "x", "date_scheduled": "1800000000"},
			errContains: "SLACK_MCP_ADD_MESSAGE_TOOL",
		},
		{
			name:        "scheduling to a channel outside the add-message allowlist",
			env:         map[string]string{"SLACK_MCP_DRAFTS_TOOL": "true", "SLACK_MCP_ADD_MESSAGE_TOOL": "C2"},
			args:        map[string]any{"channel_id": "C1", "text": "x", "date_scheduled": "1800000000"},
			errContains: "SLACK_MCP_ADD_MESSAGE_TOOL",
		},
		{
			name:        "scheduling when add-message is the literal channel yes",
			env:         map[string]string{"SLACK_MCP_DRAFTS_TOOL": "true", "SLACK_MCP_ADD_MESSAGE_TOOL": "yes"},
			args:        map[string]any{"channel_id": "C1", "text": "x", "date_scheduled": "1800000000"},
			errContains: "SLACK_MCP_ADD_MESSAGE_TOOL",
		},
	}
	for _, tc := range rejected {
		t.Run("rejects: "+tc.name, func(t *testing.T) {
			clearDraftsEnv(t)
			for key, value := range tc.env {
				t.Setenv(key, value)
			}
			api := &fakeDraftsAPI{}
			_, err := newTestDraftsHandler(api).DraftsCreateHandler(context.Background(), draftsRequest(tc.args))
			assert.ErrorContains(t, err, tc.errContains)
			assert.Empty(t, api.createCalls)
			assert.Zero(t, api.listCalls)
		})
	}

	t.Run("enabled only via enabled tools list", func(t *testing.T) {
		clearDraftsEnv(t)
		t.Setenv("SLACK_MCP_ENABLED_TOOLS", "drafts_list, drafts_create")
		api := &fakeDraftsAPI{}
		_, err := newTestDraftsHandler(api).DraftsCreateHandler(context.Background(), draftsRequest(baseArgs()))
		require.NoError(t, err)
		assert.Len(t, api.createCalls, 1)
	})

	t.Run("scheduling allowed when add-message permits the channel", func(t *testing.T) {
		clearDraftsEnv(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "true")
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "C1")
		api := &fakeDraftsAPI{}
		args := baseArgs()
		args["date_scheduled"] = "1800000000"
		_, err := newTestDraftsHandler(api).DraftsCreateHandler(context.Background(), draftsRequest(args))
		require.NoError(t, err)
		require.Len(t, api.createCalls, 1)
		assert.Equal(t, "1800000000", api.createCalls[0].DateScheduled)
	})

	t.Run("scheduling allowed when add-message is enabled for every channel", func(t *testing.T) {
		clearDraftsEnv(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "true")
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "true")
		api := &fakeDraftsAPI{}
		args := baseArgs()
		args["date_scheduled"] = "1800000000"
		_, err := newTestDraftsHandler(api).DraftsCreateHandler(context.Background(), draftsRequest(args))
		require.NoError(t, err)
		assert.Len(t, api.createCalls, 1)
	})

	t.Run("scheduling allowed when add-message is listed in enabled tools", func(t *testing.T) {
		clearDraftsEnv(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "true")
		t.Setenv("SLACK_MCP_ENABLED_TOOLS", "conversations_add_message")
		api := &fakeDraftsAPI{}
		args := baseArgs()
		args["date_scheduled"] = "1800000000"
		_, err := newTestDraftsHandler(api).DraftsCreateHandler(context.Background(), draftsRequest(args))
		require.NoError(t, err)
		assert.Len(t, api.createCalls, 1)
	})

	t.Run("slack error is surfaced", func(t *testing.T) {
		clearDraftsEnv(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "true")
		api := &fakeDraftsAPI{err: errors.New("channel_not_found")}
		_, err := newTestDraftsHandler(api).DraftsCreateHandler(context.Background(), draftsRequest(baseArgs()))
		assert.ErrorContains(t, err, "channel_not_found")
	})
}

func TestUnitDraftsFileUploads(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "report.txt")
	require.NoError(t, os.WriteFile(file, []byte("report"), 0o600))

	setup := func(t *testing.T, mode string) (*DraftsHandler, *fakeDraftsAPI, *[][]uploadFile) {
		clearDraftsEnv(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "true")
		t.Setenv("SLACK_MCP_FILES_UPLOAD_TOOL", mode)
		t.Setenv("SLACK_MCP_FILES_UPLOAD_PATHS", root)
		api := &fakeDraftsAPI{listResponse: draftListPage([]edge.Draft{{ID: "Dr1", LastUpdatedTs: "1.2", Destinations: []edge.DraftDestination{{ChannelID: "C1"}}}}, false, "")}
		h := newTestDraftsHandler(api)
		var uploads [][]uploadFile
		h.uploadFiles = func(_ context.Context, files []uploadFile) ([]string, error) {
			uploads = append(uploads, files)
			return []string{"FNEW"}, nil
		}
		return h, api, &uploads
	}

	t.Run("create uploads files and merges their IDs with file_ids", func(t *testing.T) {
		h, api, uploads := setup(t, "drafts")
		_, err := h.DraftsCreateHandler(context.Background(), draftsRequest(map[string]any{"channel_id": "C1", "text": "see file", "file_ids": "F1", "file_paths": []any{file}}))
		require.NoError(t, err)
		require.Len(t, *uploads, 1)
		assert.Equal(t, "report.txt", (*uploads)[0][0].name)
		require.Len(t, api.createCalls, 1)
		assert.Equal(t, []string{"F1", "FNEW"}, api.createCalls[0].FileIDs)
	})

	t.Run("update uploads files and merges their IDs", func(t *testing.T) {
		h, api, _ := setup(t, "true")
		_, err := h.DraftsUpdateHandler(context.Background(), draftsRequest(map[string]any{"draft_id": "Dr1", "client_last_updated_ts": "1.2000000", "channel_id": "C1", "text": "see file", "file_ids": "FOLD1,FOLD2", "file_paths": []any{file}}))
		require.NoError(t, err)
		require.Len(t, api.updateCalls, 1)
		assert.Equal(t, []string{"FOLD1", "FOLD2", "FNEW"}, api.updateCalls[0].input.FileIDs)
	})

	t.Run("stale edit does not upload or change the draft", func(t *testing.T) {
		h, api, uploads := setup(t, "drafts")
		_, err := h.DraftsUpdateHandler(context.Background(), draftsRequest(map[string]any{"draft_id": "Dr1", "channel_id": "C1", "text": "edited", "file_paths": []any{file}, "client_last_updated_ts": "1.1"}))
		require.ErrorContains(t, err, "refresh drafts_list")
		assert.Empty(t, *uploads)
		assert.Empty(t, api.updateCalls)
	})
	t.Run("reject null and mixed paths", func(t *testing.T) {
		for _, v := range []any{nil, []any{file, 1}} {
			_, err := draftFilePaths(draftsRequest(map[string]any{"file_paths": v}))
			require.Error(t, err)
		}
	})
	t.Run("mention and two private files survive the same update", func(t *testing.T) {
		h, api, _ := setup(t, "drafts")
		second := filepath.Join(root, "notes.txt")
		require.NoError(t, os.WriteFile(second, []byte("notes"), 0600))
		client := &uploadTestSlackClient{failUploadAt: 1}
		h.uploadFiles = func(ctx context.Context, files []uploadFile) ([]string, error) {
			return uploadPrivateFiles(ctx, client, files)
		}
		const text = "cc <@U123ABC>"
		req := draftsRequest(map[string]any{"draft_id": "Dr1", "client_last_updated_ts": "1.2", "channel_id": "C1", "text": text, "file_paths": []any{file, second}, "file_ids": "FOLD"})
		_, err := h.DraftsUpdateHandler(context.Background(), req)
		require.Error(t, err)
		require.Empty(t, api.updateCalls)
		require.Nil(t, client.completeParams)
		client = &uploadTestSlackClient{failUploadAt: -1}
		_, err = h.DraftsUpdateHandler(context.Background(), req)
		require.NoError(t, err)
		require.Len(t, api.updateCalls, 1)
		input := api.updateCalls[0].input
		assert.Equal(t, []string{"FOLD", "F0", "F1"}, input.FileIDs)
		assert.Empty(t, client.completeParams.Channel)
		blocks, err := json.Marshal(input.Blocks)
		require.NoError(t, err)
		assert.Contains(t, string(blocks), `"user_id":"U123ABC"`)
		assert.Equal(t, text, draftText(blocks))
	})
	t.Run("no file_paths uploads nothing", func(t *testing.T) {
		h, api, uploads := setup(t, "drafts")
		_, err := h.DraftsCreateHandler(context.Background(), draftsRequest(map[string]any{"channel_id": "C1", "text": "plain"}))
		require.NoError(t, err)
		assert.Empty(t, *uploads)
		assert.Empty(t, api.createCalls[0].FileIDs)
	})

	t.Run("refused when uploads are off, before any upload or draft call", func(t *testing.T) {
		h, api, uploads := setup(t, "")
		_, err := h.DraftsCreateHandler(context.Background(), draftsRequest(map[string]any{"channel_id": "C1", "text": "x", "file_paths": []any{file}}))
		assert.ErrorContains(t, err, "disabled for drafts")
		assert.Empty(t, *uploads)
		assert.Empty(t, api.createCalls)
	})

	t.Run("refused outside the allowed directories", func(t *testing.T) {
		h, api, uploads := setup(t, "drafts")
		outside := filepath.Join(t.TempDir(), "outside.txt")
		require.NoError(t, os.WriteFile(outside, []byte("x"), 0o600))
		_, err := h.DraftsCreateHandler(context.Background(), draftsRequest(map[string]any{"channel_id": "C1", "text": "x", "file_paths": []any{outside}}))
		assert.ErrorContains(t, err, "outside")
		assert.Empty(t, *uploads)
		assert.Empty(t, api.createCalls)
	})

	t.Run("channel policy is checked before the upload", func(t *testing.T) {
		h, api, uploads := setup(t, "drafts")
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "C2")
		_, err := h.DraftsCreateHandler(context.Background(), draftsRequest(map[string]any{"channel_id": "C1", "text": "x", "file_paths": []any{file}}))
		assert.ErrorContains(t, err, "not allowed")
		assert.Empty(t, *uploads)
		assert.Empty(t, api.createCalls)
	})

	t.Run("file_paths that is not an array is an error, not silently dropped", func(t *testing.T) {
		h, api, uploads := setup(t, "drafts")
		for _, bad := range []any{file, []any{file, 1}, 5} {
			_, err := h.DraftsCreateHandler(context.Background(), draftsRequest(map[string]any{"channel_id": "C1", "text": "x", "file_paths": bad}))
			assert.ErrorContains(t, err, "file_paths must be an array of strings")
		}
		_, err := h.DraftsUpdateHandler(context.Background(), draftsRequest(map[string]any{"draft_id": "Dr1", "client_last_updated_ts": "1.2", "channel_id": "C1", "text": "x", "file_paths": file}))
		assert.ErrorContains(t, err, "file_paths must be an array of strings")
		assert.Empty(t, *uploads)
		assert.Empty(t, api.createCalls)
		assert.Empty(t, api.updateCalls)
	})

	t.Run("upload failure creates no draft", func(t *testing.T) {
		h, api, _ := setup(t, "drafts")
		h.uploadFiles = func(context.Context, []uploadFile) ([]string, error) { return nil, errors.New("upload failed") }
		_, err := h.DraftsCreateHandler(context.Background(), draftsRequest(map[string]any{"channel_id": "C1", "text": "x", "file_paths": []any{file}}))
		assert.ErrorContains(t, err, "upload failed")
		assert.Empty(t, api.createCalls)
	})
}

func TestUnitDraftsScheduledDraftsCarryNoFilesInDraftsMode(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "report.txt")
	require.NoError(t, os.WriteFile(file, []byte("report"), 0o600))

	setup := func(t *testing.T, mode string, existing edge.Draft) (*DraftsHandler, *fakeDraftsAPI, *int) {
		clearDraftsEnv(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "true")
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "true")
		t.Setenv("SLACK_MCP_FILES_UPLOAD_TOOL", mode)
		t.Setenv("SLACK_MCP_FILES_UPLOAD_PATHS", root)
		existing.ID, existing.LastUpdatedTs = "Dr1", "1.2"
		existing.Destinations = []edge.DraftDestination{{ChannelID: "C1"}}
		api := &fakeDraftsAPI{listResponse: draftListPage([]edge.Draft{existing}, false, "")}
		h := newTestDraftsHandler(api)
		uploaded := 0
		h.uploadFiles = func(_ context.Context, files []uploadFile) ([]string, error) {
			uploaded += len(files)
			return []string{"FNEW"}, nil
		}
		return h, api, &uploaded
	}
	scheduled := edge.Draft{DateScheduled: edge.DraftTimestamp("1800000000")}
	create := func(h *DraftsHandler, extra map[string]any) error {
		args := map[string]any{"channel_id": "C1", "text": "x", "date_scheduled": "1800000000"}
		for k, v := range extra {
			args[k] = v
		}
		_, err := h.DraftsCreateHandler(context.Background(), draftsRequest(args))
		return err
	}
	update := func(h *DraftsHandler, extra map[string]any) error {
		args := map[string]any{"draft_id": "Dr1", "client_last_updated_ts": "1.2", "channel_id": "C1", "text": "x"}
		for k, v := range extra {
			args[k] = v
		}
		_, err := h.DraftsUpdateHandler(context.Background(), draftsRequest(args))
		return err
	}

	t.Run("create with a schedule and file_paths is refused before any upload", func(t *testing.T) {
		h, api, uploaded := setup(t, "drafts", edge.Draft{})
		assert.ErrorContains(t, create(h, map[string]any{"file_paths": []any{file}}), "cannot carry files")
		assert.Zero(t, *uploaded)
		assert.Empty(t, api.createCalls)
	})

	t.Run("create with a schedule and file_ids is refused", func(t *testing.T) {
		h, api, uploaded := setup(t, "drafts", edge.Draft{})
		assert.ErrorContains(t, create(h, map[string]any{"file_ids": "F1"}), "cannot carry files")
		assert.Zero(t, *uploaded)
		assert.Empty(t, api.createCalls)
	})

	t.Run("update of an already scheduled draft with file_paths is refused before any upload", func(t *testing.T) {
		h, api, uploaded := setup(t, "drafts", scheduled)
		assert.ErrorContains(t, update(h, map[string]any{"file_paths": []any{file}}), "cannot carry files")
		assert.Zero(t, *uploaded)
		assert.Empty(t, api.updateCalls)
	})

	t.Run("update of an already scheduled draft with file_ids is refused", func(t *testing.T) {
		h, api, uploaded := setup(t, "drafts", scheduled)
		assert.ErrorContains(t, update(h, map[string]any{"file_ids": "F1"}), "cannot carry files")
		assert.Zero(t, *uploaded)
		assert.Empty(t, api.updateCalls)
	})

	t.Run("update of a draft that has files and a schedule keeps the refusal", func(t *testing.T) {
		h, api, _ := setup(t, "drafts", edge.Draft{DateScheduled: edge.DraftTimestamp("1800000000"), FileIDs: []string{"F1"}})
		assert.ErrorContains(t, update(h, map[string]any{"file_ids": "F1"}), "cannot carry files")
		assert.Empty(t, api.updateCalls)
	})

	t.Run("a scheduled draft without files is still allowed", func(t *testing.T) {
		h, api, _ := setup(t, "drafts", scheduled)
		require.NoError(t, create(h, nil))
		require.NoError(t, update(h, nil))
		assert.Len(t, api.createCalls, 1)
		assert.Len(t, api.updateCalls, 1)
	})

	t.Run("an unscheduled draft keeps files in drafts mode", func(t *testing.T) {
		h, api, uploaded := setup(t, "drafts", edge.Draft{})
		_, err := h.DraftsCreateHandler(context.Background(), draftsRequest(map[string]any{"channel_id": "C1", "text": "x", "file_paths": []any{file}, "file_ids": "F1"}))
		require.NoError(t, err)
		assert.Equal(t, 1, *uploaded)
		assert.Equal(t, []string{"F1", "FNEW"}, api.createCalls[0].FileIDs)
	})

	t.Run("true mode keeps today's behaviour", func(t *testing.T) {
		h, api, uploaded := setup(t, "true", scheduled)
		require.NoError(t, create(h, map[string]any{"file_paths": []any{file}}))
		require.NoError(t, update(h, map[string]any{"file_ids": "F1"}))
		assert.Equal(t, 1, *uploaded)
		assert.Len(t, api.createCalls, 1)
		assert.Len(t, api.updateCalls, 1)
	})

	t.Run("uploads off keeps today's behaviour for file_ids", func(t *testing.T) {
		h, api, uploaded := setup(t, "", scheduled)
		require.NoError(t, create(h, map[string]any{"file_ids": "F1"}))
		require.NoError(t, update(h, map[string]any{"file_ids": "F1"}))
		assert.Zero(t, *uploaded)
		assert.Len(t, api.createCalls, 1)
		assert.Len(t, api.updateCalls, 1)
	})
}

func TestUnitUploadPrivateFilesCompletesWithoutChannel(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "note.txt")
	require.NoError(t, os.WriteFile(file, []byte("note"), 0o600))
	t.Setenv("SLACK_MCP_FILES_UPLOAD_TOOL", "drafts")
	t.Setenv("SLACK_MCP_FILES_UPLOAD_PATHS", root)
	files, err := validateDraftUploadPaths([]string{file})
	require.NoError(t, err)

	client := &uploadTestSlackClient{failUploadAt: -1}
	ids, err := uploadPrivateFiles(context.Background(), client, files)
	require.NoError(t, err)
	assert.Equal(t, []string{"F0"}, ids)
	require.NotNil(t, client.completeParams)
	assert.Empty(t, client.completeParams.Channel)
	assert.Empty(t, client.completeParams.Channels)
	assert.Empty(t, client.completeParams.ThreadTimestamp)
	assert.Empty(t, client.completeParams.InitialComment)
	assert.Nil(t, client.completeParams.Blocks.BlockSet)
	assert.Equal(t, []slack.FileSummary{{ID: "F0", Title: "note.txt"}}, client.completeParams.Files)
}

func TestUnitDraftsUpdateHandler(t *testing.T) {
	baseArgs := func() map[string]any {
		return map[string]any{"draft_id": "Dr1", "client_last_updated_ts": "1700000000.1", "channel_id": "C1", "text": "edited"}
	}

	t.Run("maps input and returns the updated draft", func(t *testing.T) {
		clearDraftsEnv(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "C1")
		api := &fakeDraftsAPI{listResponse: edge.DraftsListResponse{Drafts: []edge.Draft{
			{ID: "Dr1", LastUpdatedTs: "1700000000.1", Destinations: []edge.DraftDestination{{ChannelID: "C1"}}},
		}}}
		args := baseArgs()
		args["file_ids"] = "F1"
		result, err := newTestDraftsHandler(api).DraftsUpdateHandler(context.Background(), draftsRequest(args))
		require.NoError(t, err)
		require.Len(t, api.updateCalls, 1)
		assert.Equal(t, fakeDraftUpdate{
			draftID:   "Dr1",
			timestamp: "1700000000.1",
			input:     edge.DraftInput{ChannelID: "C1", Text: "edited", Blocks: buildForwardCommentBlocks("edited"), FileIDs: []string{"F1"}},
		}, api.updateCalls[0])
		assert.Contains(t, resultText(t, result), "Dr1,C1,#general")
		assert.Equal(t, draftLookupLimit, api.listLimit)
	})

	for _, missing := range []string{"draft_id", "client_last_updated_ts", "channel_id", "text"} {
		t.Run("rejects missing "+missing, func(t *testing.T) {
			clearDraftsEnv(t)
			t.Setenv("SLACK_MCP_DRAFTS_TOOL", "true")
			api := &fakeDraftsAPI{}
			args := baseArgs()
			delete(args, missing)
			_, err := newTestDraftsHandler(api).DraftsUpdateHandler(context.Background(), draftsRequest(args))
			assert.ErrorContains(t, err, "required")
			assert.Empty(t, api.updateCalls)
		})
	}

	t.Run("rejects channel outside allowlist", func(t *testing.T) {
		clearDraftsEnv(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "C2")
		api := &fakeDraftsAPI{}
		_, err := newTestDraftsHandler(api).DraftsUpdateHandler(context.Background(), draftsRequest(baseArgs()))
		assert.ErrorContains(t, err, "not allowed")
		assert.Empty(t, api.updateCalls)
	})

	t.Run("rejects when disabled", func(t *testing.T) {
		clearDraftsEnv(t)
		api := &fakeDraftsAPI{}
		_, err := newTestDraftsHandler(api).DraftsUpdateHandler(context.Background(), draftsRequest(baseArgs()))
		assert.ErrorContains(t, err, "drafts_update tool is disabled")
		assert.Empty(t, api.updateCalls)
	})

	scheduledDraft := edge.DraftsListResponse{Drafts: []edge.Draft{{
		ID:            "Dr1",
		LastUpdatedTs: "1700000000.1",
		Destinations:  []edge.DraftDestination{{ChannelID: "C1"}},
		DateScheduled: "1800000000",
	}}}

	t.Run("rejects retargeting a scheduled draft to a channel add-message forbids", func(t *testing.T) {
		clearDraftsEnv(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "true")
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "C1")
		api := &fakeDraftsAPI{listResponse: scheduledDraft}
		args := baseArgs()
		args["channel_id"] = "C2"
		_, err := newTestDraftsHandler(api).DraftsUpdateHandler(context.Background(), draftsRequest(args))
		assert.ErrorContains(t, err, "SLACK_MCP_ADD_MESSAGE_TOOL")
		assert.Empty(t, api.updateCalls)
	})

	t.Run("allows editing a scheduled draft in a channel add-message permits", func(t *testing.T) {
		clearDraftsEnv(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "true")
		t.Setenv("SLACK_MCP_ADD_MESSAGE_TOOL", "C1")
		api := &fakeDraftsAPI{listResponse: scheduledDraft}
		_, err := newTestDraftsHandler(api).DraftsUpdateHandler(context.Background(), draftsRequest(baseArgs()))
		require.NoError(t, err)
		assert.Len(t, api.updateCalls, 1)
	})

	t.Run("rejects editing a draft whose current destination the policy forbids", func(t *testing.T) {
		clearDraftsEnv(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "!C1")
		api := &fakeDraftsAPI{listResponse: scheduledDraft}
		args := baseArgs()
		args["channel_id"] = "C2"
		_, err := newTestDraftsHandler(api).DraftsUpdateHandler(context.Background(), draftsRequest(args))
		assert.ErrorContains(t, err, "not allowed for channel \"C1\"")
		assert.Empty(t, api.updateCalls)
	})

	t.Run("rejects unknown draft", func(t *testing.T) {
		clearDraftsEnv(t)
		t.Setenv("SLACK_MCP_DRAFTS_TOOL", "true")
		api := &fakeDraftsAPI{}
		_, err := newTestDraftsHandler(api).DraftsUpdateHandler(context.Background(), draftsRequest(baseArgs()))
		assert.ErrorContains(t, err, "draft_not_found")
		assert.Empty(t, api.updateCalls)
	})
}

func TestUnitDraftsDeleteHandler(t *testing.T) {
	listed := edge.DraftsListResponse{Drafts: []edge.Draft{
		{ID: "Dr1", LastUpdatedTs: "1700000000.1234567", Destinations: []edge.DraftDestination{{ChannelID: "C1"}}},
		{ID: "Dr2", LastUpdatedTs: "1700000000.7654321"},
		{ID: "Dr3", LastUpdatedTs: "1700000000.3", Destinations: []edge.DraftDestination{{ChannelID: "C1"}, {ChannelID: "C2"}}},
	}}

	tests := []struct {
		name          string
		env           map[string]string
		args          map[string]any
		listResponse  *edge.DraftsListResponse
		listByCursor  map[string]edge.DraftsListResponse
		errContains   string
		wantListCalls int
		wantCursors   []string
		wantDelete    []fakeDraftDelete
	}{
		{
			name:       "allow-all policy with timestamp skips lookup",
			env:        map[string]string{"SLACK_MCP_DRAFTS_TOOL": "yes"},
			args:       map[string]any{"draft_id": "Dr1", "client_last_updated_ts": "1.5"},
			wantDelete: []fakeDraftDelete{{draftID: "Dr1", timestamp: "1.5"}},
		},
		{
			name:          "timestamp omitted is looked up",
			env:           map[string]string{"SLACK_MCP_DRAFTS_TOOL": "true"},
			args:          map[string]any{"draft_id": "Dr1"},
			wantListCalls: 1,
			wantDelete:    []fakeDraftDelete{{draftID: "Dr1", timestamp: "1700000000.1234567"}},
		},
		{
			name:          "restricted policy looks up destination even with timestamp",
			env:           map[string]string{"SLACK_MCP_DRAFTS_TOOL": "C1"},
			args:          map[string]any{"draft_id": "Dr1", "client_last_updated_ts": "1.5"},
			wantListCalls: 1,
			wantDelete:    []fakeDraftDelete{{draftID: "Dr1", timestamp: "1.5"}},
		},
		{
			name:          "restricted policy denies other channel",
			env:           map[string]string{"SLACK_MCP_DRAFTS_TOOL": "!C1"},
			args:          map[string]any{"draft_id": "Dr1", "client_last_updated_ts": "1.5"},
			errContains:   "not allowed for channel \"C1\"",
			wantListCalls: 1,
		},
		{
			name:          "restricted policy fails closed on unknown destination",
			env:           map[string]string{"SLACK_MCP_DRAFTS_TOOL": "!C9"},
			args:          map[string]any{"draft_id": "Dr2"},
			errContains:   "destination channel is unknown",
			wantListCalls: 1,
		},
		{
			name:          "restricted policy checks every destination",
			env:           map[string]string{"SLACK_MCP_DRAFTS_TOOL": "C1"},
			args:          map[string]any{"draft_id": "Dr3"},
			errContains:   "not allowed for channel \"C2\"",
			wantListCalls: 1,
		},
		{
			name:          "draft not found",
			env:           map[string]string{"SLACK_MCP_DRAFTS_TOOL": "true"},
			args:          map[string]any{"draft_id": "missing"},
			errContains:   "draft_not_found",
			wantListCalls: 1,
		},
		{
			name: "lookup stops when slack reports more drafts without a cursor",
			env:  map[string]string{"SLACK_MCP_DRAFTS_TOOL": "true"},
			args: map[string]any{"draft_id": "missing"},
			listResponse: &edge.DraftsListResponse{
				HasMore: true,
				Drafts:  []edge.Draft{{ID: "Dr1", LastUpdatedTs: "1700000000.1234567", Destinations: []edge.DraftDestination{{ChannelID: "C1"}}}},
			},
			errContains:   "draft_list_truncated",
			wantListCalls: 1,
		},
		{
			name: "lookup finds a draft on a later page",
			env:  map[string]string{"SLACK_MCP_DRAFTS_TOOL": "true"},
			args: map[string]any{"draft_id": "Dr9"},
			listByCursor: map[string]edge.DraftsListResponse{
				"": draftListPage([]edge.Draft{{
					ID: "Dr1", LastUpdatedTs: "1", Destinations: []edge.DraftDestination{{ChannelID: "C1"}},
				}}, true, "c2"),
				"c2": draftListPage([]edge.Draft{{
					ID: "Dr9", LastUpdatedTs: "1700000000.9", Destinations: []edge.DraftDestination{{ChannelID: "C1"}},
				}}, false, ""),
			},
			wantListCalls: 2,
			wantCursors:   []string{"", "c2"},
			wantDelete:    []fakeDraftDelete{{draftID: "Dr9", timestamp: "1700000000.9"}},
		},
		{
			name: "lookup stops when a cursor repeats",
			env:  map[string]string{"SLACK_MCP_DRAFTS_TOOL": "true"},
			args: map[string]any{"draft_id": "missing"},
			listByCursor: map[string]edge.DraftsListResponse{
				"": draftListPage([]edge.Draft{{
					ID: "Dr1", LastUpdatedTs: "1",
				}}, true, "c2"),
				"c2": draftListPage([]edge.Draft{{
					ID: "Dr1", LastUpdatedTs: "1",
				}}, true, "c2"),
			},
			errContains:   "draft_list_truncated",
			wantListCalls: 2,
			wantCursors:   []string{"", "c2"},
		},
		{
			name: "lookup returns not found after the last page",
			env:  map[string]string{"SLACK_MCP_DRAFTS_TOOL": "true"},
			args: map[string]any{"draft_id": "missing"},
			listByCursor: map[string]edge.DraftsListResponse{
				"": draftListPage([]edge.Draft{{
					ID: "Dr1", LastUpdatedTs: "1", Destinations: []edge.DraftDestination{{ChannelID: "C1"}},
				}}, true, "c2"),
				"c2": draftListPage([]edge.Draft{{
					ID: "Dr8", LastUpdatedTs: "2", Destinations: []edge.DraftDestination{{ChannelID: "C1"}},
				}}, false, ""),
			},
			errContains:   "draft_not_found",
			wantListCalls: 2,
			wantCursors:   []string{"", "c2"},
		},
		{
			name:        "disabled by default",
			env:         map[string]string{},
			args:        map[string]any{"draft_id": "Dr1"},
			errContains: "drafts_delete tool is disabled",
		},
		{
			name:        "missing draft id",
			env:         map[string]string{"SLACK_MCP_DRAFTS_TOOL": "true"},
			args:        map[string]any{},
			errContains: "draft_id is required",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clearDraftsEnv(t)
			for key, value := range tc.env {
				t.Setenv(key, value)
			}
			response := listed
			if tc.listResponse != nil {
				response = *tc.listResponse
			}
			api := &fakeDraftsAPI{listResponse: response, listByCursor: tc.listByCursor}
			result, err := newTestDraftsHandler(api).DraftsDeleteHandler(context.Background(), draftsRequest(tc.args))
			if tc.errContains != "" {
				assert.ErrorContains(t, err, tc.errContains)
			} else {
				require.NoError(t, err)
				assert.Equal(t, "draft deleted", resultText(t, result))
			}
			assert.Equal(t, tc.wantListCalls, api.listCalls)
			if tc.wantListCalls > 0 {
				assert.Equal(t, draftLookupLimit, api.listLimit)
				for _, limit := range api.listLimits {
					assert.Equal(t, draftLookupLimit, limit)
				}
			}
			if tc.wantCursors != nil {
				assert.Equal(t, tc.wantCursors, api.listCursors)
			} else if tc.wantListCalls > 0 {
				assert.Equal(t, []string{""}, api.listCursors)
			}
			assert.Equal(t, tc.wantDelete, api.deleteCalls)
		})
	}
}
