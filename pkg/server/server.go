package server

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/c3-oss/slack-mcp-server/pkg/handler"
	"github.com/c3-oss/slack-mcp-server/pkg/provider"
	"github.com/c3-oss/slack-mcp-server/pkg/server/auth"
	"github.com/c3-oss/slack-mcp-server/pkg/text"
	"github.com/c3-oss/slack-mcp-server/pkg/version"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"go.uber.org/zap"
)

type MCPServer struct {
	server *server.MCPServer
	logger *zap.Logger
}

const (
	ToolConversationsHistory        = "conversations_history"
	ToolConversationsReplies        = "conversations_replies"
	ToolConversationsAddMessage     = "conversations_add_message"
	ToolConversationsEditMessage    = "conversations_edit_message"
	ToolConversationsDeleteMessage  = "conversations_delete_message"
	ToolConversationsForwardMessage = "conversations_forward_message"
	ToolReactionsAdd                = "reactions_add"
	ToolReactionsRemove             = "reactions_remove"
	ToolAttachmentGetData           = "attachment_get_data"
	ToolConversationsSearchMessages = "conversations_search_messages"
	ToolConversationsUnreads        = "conversations_unreads"
	ToolConversationsMark           = "conversations_mark"
	ToolConversationsLeave          = "conversations_leave"
	ToolConversationsJoin           = "conversations_join"
	ToolChannelsList                = "channels_list"
	ToolChannelsMe                  = "channels_me"
	ToolUsergroupsList              = "usergroups_list"
	ToolUsergroupsMe                = "usergroups_me"
	ToolUsergroupsCreate            = "usergroups_create"
	ToolUsergroupsUpdate            = "usergroups_update"
	ToolUsergroupsUsersUpdate       = "usergroups_users_update"
	ToolUsersSearch                 = "users_search"
	ToolUsersSetStatus              = "users_set_status"
	ToolSavedList                   = "saved_list"
	ToolSavedUpdate                 = "saved_update"
	ToolSavedClearCompleted         = "saved_clear_completed"
	ToolDraftsList                  = "drafts_list"
	ToolDraftsCreate                = "drafts_create"
	ToolDraftsUpdate                = "drafts_update"
	ToolDraftsDelete                = "drafts_delete"
)

var ValidToolNames = []string{
	ToolConversationsHistory,
	ToolConversationsReplies,
	ToolConversationsAddMessage,
	ToolConversationsEditMessage,
	ToolConversationsDeleteMessage,
	ToolConversationsForwardMessage,
	ToolReactionsAdd,
	ToolReactionsRemove,
	ToolAttachmentGetData,
	ToolConversationsSearchMessages,
	ToolConversationsUnreads,
	ToolConversationsMark,
	ToolConversationsLeave,
	ToolConversationsJoin,
	ToolChannelsList,
	ToolChannelsMe,
	ToolUsergroupsList,
	ToolUsergroupsMe,
	ToolUsergroupsCreate,
	ToolUsergroupsUpdate,
	ToolUsergroupsUsersUpdate,
	ToolUsersSearch,
	ToolUsersSetStatus,
	ToolSavedList,
	ToolSavedUpdate,
	ToolSavedClearCompleted,
	ToolDraftsList,
	ToolDraftsCreate,
	ToolDraftsUpdate,
	ToolDraftsDelete,
}

func ValidateEnabledTools(tools []string) error {
	validToolSet := make(map[string]bool, len(ValidToolNames))
	for _, name := range ValidToolNames {
		validToolSet[name] = true
	}

	var invalidTools []string
	for _, tool := range tools {
		if !validToolSet[tool] {
			invalidTools = append(invalidTools, tool)
		}
	}
	if len(invalidTools) > 0 {
		return fmt.Errorf("invalid tool name(s): %s. Valid tools are: %s",
			strings.Join(invalidTools, ", "),
			strings.Join(ValidToolNames, ", "))
	}
	return nil
}

func isSessionAuthProviderForKinds(isBot, isOAuth bool) bool {
	return !isBot && !isOAuth
}

func isSessionAuthProvider(p *provider.ApiProvider) bool {
	return isSessionAuthProviderForKinds(p.IsBotToken(), p.IsOAuth())
}

func shouldAddTool(name string, enabledTools []string, envVarName string) bool {
	if envVarName == "" {
		if len(enabledTools) == 0 {
			return true
		}
		return slices.Contains(enabledTools, name)
	}

	if len(enabledTools) > 0 && slices.Contains(enabledTools, name) {
		return true
	}

	if len(enabledTools) == 0 {
		return os.Getenv(envVarName) != ""
	}

	return false
}

// draftMentionTokensHelp is shared by the text parameter of drafts_create and
// drafts_update. drafts_list returns mentions as the same tokens.
const draftMentionTokensHelp = "Slack-style tokens become rich-text mentions: <@U123ABC> for a user, <#C123ABC> for a channel, <!subteam^S123ABC> for a user group, <!here>, <!channel> and <!everyone>, and <https://example.com|label> for a link. drafts_list returns mentions as the same tokens."

func messageContentOptions() []mcp.ToolOption {
	return []mcp.ToolOption{
		mcp.WithString("text",
			mcp.Description("Message text in specified content_type format. Example: 'Hello, world!' for text/plain or '# Hello, world!' for text/markdown."),
		),
		mcp.WithString("content_type",
			mcp.DefaultString("text/markdown"),
			mcp.Description("Content type of the message. Default is 'text/markdown'. Allowed values: 'text/markdown', 'text/plain'. Ignored when blocks is provided."),
		),
		mcp.WithString("blocks",
			mcp.Description("Raw Slack Block Kit JSON array for rich message formatting (rich_text lists, code blocks, etc.). When provided, this takes precedence over text/content_type for rendering. The text parameter can supply the notification fallback text."),
		),
	}
}

func filesUploadToolOptions() []mcp.ToolOption {
	if !handler.FilesUploadForMessages() {
		return nil
	}
	return []mcp.ToolOption{
		mcp.WithArray("file_paths",
			mcp.WithStringItems(mcp.Description("Absolute path to a local file inside a directory allowed by SLACK_MCP_FILES_UPLOAD_PATHS.")),
			mcp.Description("Files to attach to the message. All paths must be absolute and inside an allowed upload directory."),
		),
	}
}

// newDraftWriteTool builds drafts_create or drafts_update and adds file_paths
// when file uploads are enabled for drafts.
func newDraftWriteTool(name string, options ...mcp.ToolOption) mcp.Tool {
	return mcp.NewTool(name, append(options, draftFilesUploadToolOptions()...)...)
}

// draftFilesUploadToolOptions adds file_paths to drafts_create and
// drafts_update when SLACK_MCP_FILES_UPLOAD_TOOL is drafts, true, 1 or yes.
func draftFilesUploadToolOptions() []mcp.ToolOption {
	if !handler.FilesUploadForDrafts() {
		return nil
	}
	return []mcp.ToolOption{
		mcp.WithArray("file_paths",
			mcp.WithStringItems(mcp.Description("Absolute path to a local file inside a directory allowed by SLACK_MCP_FILES_UPLOAD_PATHS.")),
			mcp.Description("Local files to upload and attach to the draft. The files stay private until the draft is sent. All paths must be absolute and inside an allowed upload directory. Their file IDs are added to file_ids. drafts_update replaces the draft's files with file_ids plus these uploads, so pass the existing FileIDs from drafts_list to keep them. If the draft call fails after the upload, the private uploaded file stays unattached and a retry uploads again. With SLACK_MCP_FILES_UPLOAD_TOOL=drafts a scheduled draft cannot carry files."),
		),
	}
}

func NewMCPServer(provider *provider.ApiProvider, logger *zap.Logger, enabledTools []string) *MCPServer {
	s := server.NewMCPServer(
		"Slack MCP Server",
		version.Version,
		server.WithLogging(),
		server.WithRecovery(),
		server.WithToolHandlerMiddleware(buildErrorRecoveryMiddleware(logger)),
		server.WithToolHandlerMiddleware(buildLoggerMiddleware(logger)),
		server.WithToolHandlerMiddleware(auth.BuildMiddleware(provider.ServerTransport(), logger)),
	)

	conversationsHandler := handler.NewConversationsHandler(provider, logger)

	if shouldAddTool(ToolConversationsHistory, enabledTools, "") {
		s.AddTool(mcp.NewTool(ToolConversationsHistory,
			mcp.WithDescription("Get messages from the channel (or DM) by channel_id, the last row/column in the response is used as 'cursor' parameter for pagination if not empty"),
			mcp.WithTitleAnnotation("Get Conversation History"),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithString("channel_id",
				mcp.Required(),
				mcp.Description("    - `channel_id` (string): ID of the channel in format Cxxxxxxxxxx or its name starting with #... or @... aka #general or @username_dm."),
			),
			mcp.WithBoolean("include_activity_messages",
				mcp.Description("If true, the response will include activity messages such as 'channel_join' or 'channel_leave'. Default is boolean false."),
				mcp.DefaultBool(false),
			),
			mcp.WithString("cursor",
				mcp.Description("Cursor for pagination. Use the value of the last row and column in the response as next_cursor field returned from the previous request."),
			),
			mcp.WithString("limit",
				mcp.DefaultString("1d"),
				mcp.Description("Limit of messages to fetch in format of maximum ranges of time (e.g. 1d - 1 day, 1w - 1 week, 30d - 30 days, 90d - 90 days which is a default limit for free tier history) or number of messages (e.g. 50). Must be empty when 'cursor' is provided."),
			),
		), conversationsHandler.ConversationsHistoryHandler)
	}

	if shouldAddTool(ToolConversationsReplies, enabledTools, "") {
		s.AddTool(mcp.NewTool(ToolConversationsReplies,
			mcp.WithDescription("Get a thread of messages posted to a conversation by channelID and thread_ts, the last row/column in the response is used as 'cursor' parameter for pagination if not empty"),
			mcp.WithTitleAnnotation("Get Thread Replies"),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithString("channel_id",
				mcp.Required(),
				mcp.Description("ID of the channel in format Cxxxxxxxxxx or its name starting with #... or @... aka #general or @username_dm."),
			),
			mcp.WithString("thread_ts",
				mcp.Required(),
				mcp.Description("Unique identifier of either a thread's parent message or a message in the thread. ts must be the timestamp in format 1234567890.123456 of an existing message with 0 or more replies."),
			),
			mcp.WithBoolean("include_activity_messages",
				mcp.Description("If true, the response will include activity messages such as 'channel_join' or 'channel_leave'. Default is boolean false."),
				mcp.DefaultBool(false),
			),
			mcp.WithString("cursor",
				mcp.Description("Cursor for pagination. Use the value of the last row and column in the response as next_cursor field returned from the previous request."),
			),
			mcp.WithString("limit",
				mcp.DefaultString("1d"),
				mcp.Description("Limit of messages to fetch in format of maximum ranges of time (e.g. 1d - 1 day, 30d - 30 days, 90d - 90 days which is a default limit for free tier history) or number of messages (e.g. 50). Must be empty when 'cursor' is provided."),
			),
		), conversationsHandler.ConversationsRepliesHandler)
	}

	if shouldAddTool(ToolConversationsAddMessage, enabledTools, "SLACK_MCP_ADD_MESSAGE_TOOL") {
		messageToolOptions := []mcp.ToolOption{
			mcp.WithDescription("Add a message to a public channel, private channel, or direct message (DM, or IM) conversation by channel_id and thread_ts."),
			mcp.WithTitleAnnotation("Send Message"),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithString("channel_id",
				mcp.Required(),
				mcp.Description("ID of the channel in format Cxxxxxxxxxx or its name starting with #... or @... aka #general or @username_dm."),
			),
			mcp.WithString("thread_ts",
				mcp.Description("Unique identifier of either a thread's parent message or a message in the thread_ts must be the timestamp in format 1234567890.123456 of an existing message with 0 or more replies. Optional, if not provided the message will be added to the channel itself, otherwise it will be added to the thread."),
			),
		}
		messageToolOptions = append(messageToolOptions, messageContentOptions()...)
		messageToolOptions = append(messageToolOptions, filesUploadToolOptions()...)
		s.AddTool(mcp.NewTool(ToolConversationsAddMessage, messageToolOptions...), conversationsHandler.ConversationsAddMessageHandler)
	}

	messageTargetOptions := []mcp.ToolOption{
		mcp.WithDestructiveHintAnnotation(true),
		mcp.WithString("channel_id", mcp.Required(), mcp.Description("Channel ID or a conversation name beginning with # or @.")),
		mcp.WithString("timestamp", mcp.Required(), mcp.Description("Exact timestamp of the message to change, including for thread replies (1234567890.123456).")),
	}
	if shouldAddTool(ToolConversationsEditMessage, enabledTools, "SLACK_MCP_EDIT_MESSAGE_TOOL") {
		options := append(messageTargetOptions, mcp.WithTitleAnnotation("Edit Message"), mcp.WithDescription("Replace the text or blocks of an existing Slack message."))
		options = append(options, messageContentOptions()...)
		s.AddTool(mcp.NewTool(ToolConversationsEditMessage, options...), conversationsHandler.ConversationsEditMessageHandler)
	}
	if shouldAddTool(ToolConversationsDeleteMessage, enabledTools, "SLACK_MCP_DELETE_MESSAGE_TOOL") {
		options := append(messageTargetOptions, mcp.WithTitleAnnotation("Delete Message"), mcp.WithDescription("Delete an existing Slack message."))
		s.AddTool(mcp.NewTool(ToolConversationsDeleteMessage, options...), conversationsHandler.ConversationsDeleteMessageHandler)
	}

	// Native forwarding relies on the internal chat.shareMessage endpoint and
	// is only available through browser session authentication (xoxc/xoxd).
	if !provider.IsBotToken() && !provider.IsOAuth() && shouldAddTool(ToolConversationsForwardMessage, enabledTools, "SLACK_MCP_FORWARD_MESSAGE_TOOL") {
		s.AddTool(mcp.NewTool(ToolConversationsForwardMessage,
			mcp.WithDescription("Forward an existing Slack message as a native embedded quote card, with an optional comment and no visible source permalink. Provide either source_permalink or both source_channel_id and source_timestamp. Requires browser session authentication (xoxc/xoxd)."),
			mcp.WithTitleAnnotation("Forward Message"),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithString("source_permalink",
				mcp.Description("Slack message permalink in the form https://workspace.slack.com/archives/CHANNEL_ID/pTIMESTAMP. Use this instead of source_channel_id and source_timestamp."),
			),
			mcp.WithString("source_channel_id",
				mcp.Description("Source channel ID, or a channel name beginning with # or @. Required with source_timestamp when source_permalink is omitted."),
			),
			mcp.WithString("source_timestamp",
				mcp.Description("Timestamp of the source message in 1234567890.123456 format. Required with source_channel_id when source_permalink is omitted."),
			),
			mcp.WithString("destination_channel_id",
				mcp.Required(),
				mcp.Description("Destination channel ID, or a channel name beginning with # or @."),
			),
			mcp.WithString("comment",
				mcp.Description("Optional comment to display above the forwarded quote. Slack-style user mentions such as <@U123ABC> are preserved as rich-text mentions; the source permalink is never added to this text."),
			),
		), conversationsHandler.ConversationsForwardMessageHandler)
	}

	if shouldAddTool(ToolReactionsAdd, enabledTools, "SLACK_MCP_REACTION_TOOL") {
		s.AddTool(mcp.NewTool(ToolReactionsAdd,
			mcp.WithDescription("Add an emoji reaction to a message in a public channel, private channel, or direct message (DM, or IM) conversation."),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithString("channel_id",
				mcp.Required(),
				mcp.Description("ID of the channel in format Cxxxxxxxxxx or its name starting with #... or @... aka #general or @username_dm."),
			),
			mcp.WithString("timestamp",
				mcp.Required(),
				mcp.Description("Timestamp of the message to add reaction to, in format 1234567890.123456."),
			),
			mcp.WithString("emoji",
				mcp.Required(),
				mcp.Description("The name of the emoji to add as a reaction (without colons). Example: 'thumbsup', 'heart', 'rocket'."),
			),
		), conversationsHandler.ReactionsAddHandler)
	}

	if shouldAddTool(ToolReactionsRemove, enabledTools, "SLACK_MCP_REACTION_TOOL") {
		s.AddTool(mcp.NewTool(ToolReactionsRemove,
			mcp.WithDescription("Remove an emoji reaction from a message in a public channel, private channel, or direct message (DM, or IM) conversation."),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithString("channel_id",
				mcp.Required(),
				mcp.Description("ID of the channel in format Cxxxxxxxxxx or its name starting with #... or @... aka #general or @username_dm."),
			),
			mcp.WithString("timestamp",
				mcp.Required(),
				mcp.Description("Timestamp of the message to remove reaction from, in format 1234567890.123456."),
			),
			mcp.WithString("emoji",
				mcp.Required(),
				mcp.Description("The name of the emoji to remove as a reaction (without colons). Example: 'thumbsup', 'heart', 'rocket'."),
			),
		), conversationsHandler.ReactionsRemoveHandler)
	}

	if shouldAddTool(ToolAttachmentGetData, enabledTools, "SLACK_MCP_ATTACHMENT_TOOL") {
		s.AddTool(mcp.NewTool(ToolAttachmentGetData,
			mcp.WithDescription("Download an attachment's content by file ID. Returns file metadata and content (text files as-is, binary files as base64). Maximum file size is 5MB."),
			mcp.WithTitleAnnotation("Get Attachment Data"),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithString("file_id",
				mcp.Required(),
				mcp.Description("The ID of the attachment to download, in format Fxxxxxxxxxx. Attachment IDs (with filenames) can be found in the AttachmentIDs field of message metadata when FileCount > 0."),
			),
		), conversationsHandler.FilesGetHandler)
	}

	conversationsSearchTool := mcp.NewTool(ToolConversationsSearchMessages,
		mcp.WithDescription("Search messages in a public channel, private channel, or direct message (DM, or IM) conversation using filters. All filters are optional, if not provided then search_query is required."),
		mcp.WithTitleAnnotation("Search Messages"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithString("search_query",
			mcp.Description("Search query to filter messages. Example: 'marketing report' or full URL of Slack message e.g. 'https://slack.com/archives/C1234567890/p1234567890123456', then the tool will return a single message matching given URL, herewith all other parameters will be ignored."),
		),
		mcp.WithString("filter_in_channel",
			mcp.Description("Filter messages in a specific public/private channel by its ID or name. Example: 'C1234567890', 'G1234567890', or '#general'. If not provided, all channels will be searched."),
		),
		mcp.WithString("filter_in_im_or_mpim",
			mcp.Description("Filter messages in a direct message (DM) or multi-person direct message (MPIM) conversation by its ID or name. Example: 'D1234567890' or '@username_dm'. If not provided, all DMs and MPIMs will be searched."),
		),
		mcp.WithString("filter_users_with",
			mcp.Description("Filter messages with a specific user by their ID or display name in threads and DMs. Example: 'U1234567890' or '@username'. If not provided, all threads and DMs will be searched."),
		),
		mcp.WithString("filter_users_from",
			mcp.Description("Filter messages from a specific user by their ID or display name. Example: 'U1234567890' or '@username'. If not provided, all users will be searched."),
		),
		mcp.WithString("filter_date_before",
			mcp.Description("Filter messages sent before a specific date in format 'YYYY-MM-DD'. Example: '2023-10-01', 'July', 'Yesterday' or 'Today'. If not provided, all dates will be searched."),
		),
		mcp.WithString("filter_date_after",
			mcp.Description("Filter messages sent after a specific date in format 'YYYY-MM-DD'. Example: '2023-10-01', 'July', 'Yesterday' or 'Today'. If not provided, all dates will be searched."),
		),
		mcp.WithString("filter_date_on",
			mcp.Description("Filter messages sent on a specific date in format 'YYYY-MM-DD'. Example: '2023-10-01', 'July', 'Yesterday' or 'Today'. If not provided, all dates will be searched."),
		),
		mcp.WithString("filter_date_during",
			mcp.Description("Filter messages sent during a specific period in format 'YYYY-MM-DD'. Example: 'July', 'Yesterday' or 'Today'. If not provided, all dates will be searched."),
		),
		mcp.WithBoolean("filter_threads_only",
			mcp.Description("If true, the response will include only messages from threads. Default is boolean false."),
		),
		mcp.WithString("cursor",
			mcp.DefaultString(""),
			mcp.Description("Cursor for pagination. Use the value of the last row and column in the response as next_cursor field returned from the previous request."),
		),
		mcp.WithNumber("limit",
			mcp.DefaultNumber(20),
			mcp.Description("The maximum number of items to return. Must be an integer between 1 and 100."),
		),
	)
	// Only register search tool for non-bot tokens (bot tokens cannot use search.messages API)
	if !provider.IsBotToken() && shouldAddTool(ToolConversationsSearchMessages, enabledTools, "") {
		s.AddTool(conversationsSearchTool, conversationsHandler.ConversationsSearchHandler)
	}

	if shouldAddTool(ToolUsersSearch, enabledTools, "") {
		s.AddTool(mcp.NewTool(ToolUsersSearch,
			mcp.WithDescription("Search for users by name, email, display name, or Slack user ID. If a Slack user ID is provided (e.g. U07VCEPP4N5), the user is looked up directly. Returns user details and DM channel ID if available."),
			mcp.WithTitleAnnotation("Search Users"),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithString("query",
				mcp.Required(),
				mcp.Description("Search query - matches against real name, display name, username, email, or a Slack user ID (e.g. U07VCEPP4N5)."),
			),
			mcp.WithNumber("limit",
				mcp.DefaultNumber(10),
				mcp.Description("Maximum number of results to return (1-100). Default is 10."),
			),
		), conversationsHandler.UsersSearchHandler)
	}

	// Setting a status writes to the user's own profile. Bot tokens cannot do
	// that, and a user token needs the users.profile:write scope.
	if !provider.IsBotToken() && (slices.Contains(enabledTools, ToolUsersSetStatus) || (len(enabledTools) == 0 && handler.StatusToolSwitchedOn())) {
		statusHandler := handler.NewStatusHandler(provider, logger)
		s.AddTool(mcp.NewTool(ToolUsersSetStatus,
			mcp.WithDescription("Set or clear the authenticated user's own Slack status (the emoji and short text shown next to the name) through users.profile.set. Returns the status after the change. Browser session tokens (xoxc/xoxd) work as they are; a user token (xoxp) needs the users.profile:write scope."),
			mcp.WithTitleAnnotation("Set Status"),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithString("status_text",
				mcp.Description("Status text, at most 100 characters, e.g. 'On vacation'. With only an emoji, the text is left empty."),
			),
			mcp.WithString("status_emoji",
				mcp.Description("Status emoji as a code, e.g. ':palm_tree:'. With only text, Slack shows ':speech_balloon:'."),
			),
			mcp.WithNumber("expires_in_minutes",
				mcp.Description("Clear the status after this many minutes from now (a whole number, up to one year). 0 or omitted means it never expires. Do not combine with expires_at."),
			),
			mcp.WithNumber("expires_at",
				mcp.Description("Clear the status at this Unix time in seconds, which must be in the future. 0 or omitted means it never expires. Do not combine with expires_in_minutes."),
			),
			mcp.WithBoolean("clear",
				mcp.Description("If true, remove the current status. Cannot be combined with the other parameters."),
				mcp.DefaultBool(false),
			),
		), statusHandler.UsersSetStatusHandler)
	}

	// Register unreads tool - gets all unread messages across channels efficiently.
	// Bot tokens (xoxb) don't support unread tracking, so exclude them (same pattern as search tool).
	if !provider.IsBotToken() && shouldAddTool(ToolConversationsUnreads, enabledTools, "") {
		s.AddTool(mcp.NewTool(ToolConversationsUnreads,
			mcp.WithDescription("Get unread messages across all channels. With browser session tokens (xoxc/xoxd), uses a single API call for complete results. With OAuth user tokens (xoxp), scans a subset of channels per type (limited by max_channels) — results may be partial on large workspaces. Results are prioritized: DMs > group DMs > partner channels > internal channels."),
			mcp.WithTitleAnnotation("Get Unread Messages"),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithBoolean("include_messages",
				mcp.Description("If true (default), returns the actual unread messages. If false, returns only a summary of channels with unreads."),
				mcp.DefaultBool(true),
			),
			mcp.WithString("channel_types",
				mcp.Description("Filter by channel type: 'all' (default), 'dm' (direct messages), 'group_dm' (group DMs), 'partner' (ext-* channels), 'internal' (other channels)."),
				mcp.DefaultString("all"),
			),
			mcp.WithNumber("max_channels",
				mcp.Description("Maximum number of channels to fetch unreads from. Default is 50."),
				mcp.DefaultNumber(50),
			),
			mcp.WithNumber("max_messages_per_channel",
				mcp.Description("Maximum messages to fetch per channel. Default is 10."),
				mcp.DefaultNumber(10),
			),
			mcp.WithBoolean("mentions_only",
				mcp.Description("If true, only returns channels where you have @mentions. Default is false."),
				mcp.DefaultBool(false),
			),
			mcp.WithBoolean("include_muted",
				mcp.Description("If true, includes muted channels in results. Default is false (muted channels are excluded, matching Slack app behavior)."),
				mcp.DefaultBool(false),
			),
		), conversationsHandler.ConversationsUnreadsHandler)
	}

	// Register mark tool - marks a channel as read
	if shouldAddTool(ToolConversationsMark, enabledTools, "") {
		s.AddTool(mcp.NewTool(ToolConversationsMark,
			mcp.WithDescription("Mark a channel or DM as read. If no timestamp is provided, marks all messages as read."),
			mcp.WithTitleAnnotation("Mark as Read"),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithString("channel_id",
				mcp.Required(),
				mcp.Description("ID of the channel in format Cxxxxxxxxxx or its name starting with #... or @... (e.g., #general, @username)."),
			),
			mcp.WithString("ts",
				mcp.Description("Timestamp of the message to mark as read up to. If not provided, marks all messages as read."),
			),
		), conversationsHandler.ConversationsMarkHandler)
	}

	if shouldAddTool(ToolConversationsLeave, enabledTools, "") {
		s.AddTool(mcp.NewTool(ToolConversationsLeave,
			mcp.WithDescription("Leave a channel, group conversation, or DM. Cannot leave the #general channel."),
			mcp.WithTitleAnnotation("Leave Channel"),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithString("channel_id",
				mcp.Required(),
				mcp.Description("ID of the channel in format Cxxxxxxxxxx or its name starting with #... or @... (e.g., #general, @username)."),
			),
		), conversationsHandler.ConversationsLeaveHandler)
	}

	if shouldAddTool(ToolConversationsJoin, enabledTools, "") {
		s.AddTool(mcp.NewTool(ToolConversationsJoin,
			mcp.WithDescription("Join a public channel. Use channels_list or channels_me to find channel IDs."),
			mcp.WithTitleAnnotation("Join Channel"),
			mcp.WithIdempotentHintAnnotation(true),
			mcp.WithString("channel_id",
				mcp.Required(),
				mcp.Description("ID of the channel in format Cxxxxxxxxxx or its name starting with #... (e.g., #general)."),
			),
		), conversationsHandler.ConversationsJoinHandler)
	}
	channelsHandler := handler.NewChannelsHandler(provider, logger)
	usergroupsHandler := handler.NewUsergroupsHandler(provider, logger)

	if shouldAddTool(ToolChannelsList, enabledTools, "") {
		s.AddTool(mcp.NewTool(ToolChannelsList,
			mcp.WithDescription("Get list of channels"),
			mcp.WithTitleAnnotation("List Channels"),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithString("channel_types",
				mcp.Required(),
				mcp.Description("Comma-separated channel types. Allowed values: 'mpim', 'im', 'public_channel', 'private_channel'. Example: 'public_channel,private_channel,im'"),
			),
			mcp.WithString("sort",
				mcp.Description("Type of sorting. Allowed values: 'popularity' - sort by number of members/participants in each channel."),
			),
			mcp.WithNumber("limit",
				mcp.DefaultNumber(100),
				mcp.Description("The maximum number of items to return. Must be an integer between 1 and 1000 (maximum 999)."), // context fix for cursor: https://github.com/c3-oss/slack-mcp-server/issues/7
			),
			mcp.WithString("cursor",
				mcp.Description("Cursor for pagination. Use the value of the last row and column in the response as next_cursor field returned from the previous request."),
			),
			mcp.WithString("query",
				mcp.Description("Optional keyword to filter channels. Case-insensitive substring match against the fields specified by query_targets. Example: 'marketing' returns channels like #marketing, #marketing-ops."),
			),
			mcp.WithString("query_targets",
				mcp.DefaultString("name"),
				mcp.Description("Comma-separated list of fields to match the query against. Allowed values: 'name', 'topic', 'purpose'. Example: 'name,topic,purpose' to search all fields. Default is 'name'."),
			),
		), channelsHandler.ChannelsHandler)
	}

	if shouldAddTool(ToolChannelsMe, enabledTools, "") {
		s.AddTool(mcp.NewTool(ToolChannelsMe,
			mcp.WithDescription("List channels you are a member of. Unlike channels_list which returns all workspace channels, this returns only channels you have joined. Useful on large workspaces where channels_list returns thousands of results."),
			mcp.WithTitleAnnotation("My Channels"),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithString("channel_types",
				mcp.Description("Comma-separated channel types. Allowed values: 'mpim', 'im', 'public_channel', 'private_channel'. Default: 'public_channel,private_channel'."),
			),
			mcp.WithNumber("limit",
				mcp.DefaultNumber(100),
				mcp.Description("Maximum number of items to return (1-999)."),
			),
			mcp.WithString("cursor",
				mcp.Description("Cursor for pagination."),
			),
		), channelsHandler.ChannelsMeHandler)
	}

	// User groups tools
	if shouldAddTool(ToolUsergroupsList, enabledTools, "") {
		s.AddTool(mcp.NewTool(ToolUsergroupsList,
			mcp.WithDescription("List all user groups (subteams) in the Slack workspace. User groups are mention groups like @engineering or @design that notify all members. Use this to discover available groups, check group membership counts, or find a group's ID before joining/updating it. Returns CSV with columns: id, name, handle, description, user_count, is_external."),
			mcp.WithTitleAnnotation("List User Groups"),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithBoolean("include_users",
				mcp.Description("Include list of user IDs in each group. Default is false."),
				mcp.DefaultBool(false),
			),
			mcp.WithBoolean("include_count",
				mcp.Description("Include user count for each group. Default is true."),
				mcp.DefaultBool(true),
			),
			mcp.WithBoolean("include_disabled",
				mcp.Description("Include disabled/archived groups. Default is false."),
				mcp.DefaultBool(false),
			),
		), usergroupsHandler.UsergroupsListHandler)
	}

	if shouldAddTool(ToolUsergroupsMe, enabledTools, "") {
		s.AddTool(mcp.NewTool(ToolUsergroupsMe,
			mcp.WithDescription("Manage your own user group membership. Use action='list' to see which groups you belong to. Use action='join' with a usergroup_id to add yourself to a group (e.g., to receive @mentions). Use action='leave' with a usergroup_id to remove yourself. This is the easiest way to join/leave groups without needing to know the full member list."),
			mcp.WithTitleAnnotation("My User Groups"),
			mcp.WithString("action",
				mcp.Required(),
				mcp.Description("Action to perform: 'list' returns CSV of groups you're a member of, 'join' adds you to a group, 'leave' removes you from a group."),
			),
			mcp.WithString("usergroup_id",
				mcp.Description("ID of the user group (starts with 'S', e.g., 'S0123456789'). Required for 'join' and 'leave' actions. Get IDs from usergroups_list."),
			),
		), usergroupsHandler.UsergroupsMeHandler)
	}

	if shouldAddTool(ToolUsergroupsCreate, enabledTools, "") {
		s.AddTool(mcp.NewTool(ToolUsergroupsCreate,
			mcp.WithDescription("Create a new user group (mention group) in the Slack workspace. After creation, use usergroups_users_update to add members, or users can join themselves with usergroups_me. The handle becomes the @mention (e.g., handle='engineering' creates @engineering)."),
			mcp.WithTitleAnnotation("Create User Group"),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithString("name",
				mcp.Required(),
				mcp.Description("Display name of the user group (e.g., 'Engineering Team', 'Design Squad')."),
			),
			mcp.WithString("handle",
				mcp.Description("The @mention handle without the @ symbol (e.g., 'engineering' for @engineering). Keep it short and lowercase. If omitted, Slack auto-generates one from the name."),
			),
			mcp.WithString("description",
				mcp.Description("Purpose or description shown in group details (e.g., 'Backend and frontend engineers')."),
			),
			mcp.WithString("channels",
				mcp.Description("Comma-separated channel IDs where this group is commonly mentioned. Members get suggestions to join these channels."),
			),
		), usergroupsHandler.UsergroupsCreateHandler)
	}

	if shouldAddTool(ToolUsergroupsUpdate, enabledTools, "") {
		s.AddTool(mcp.NewTool(ToolUsergroupsUpdate,
			mcp.WithDescription("Update a user group's metadata: name, handle (@mention), description, or default channels. Does NOT change members - use usergroups_users_update for that. At least one field must be provided."),
			mcp.WithTitleAnnotation("Update User Group"),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithString("usergroup_id",
				mcp.Required(),
				mcp.Description("ID of the user group to update (starts with 'S', e.g., 'S0123456789'). Get IDs from usergroups_list."),
			),
			mcp.WithString("name",
				mcp.Description("New display name for the group."),
			),
			mcp.WithString("handle",
				mcp.Description("New @mention handle (without @). Changing this changes how users mention the group."),
			),
			mcp.WithString("description",
				mcp.Description("New description for the group."),
			),
			mcp.WithString("channels",
				mcp.Description("New default channel IDs (comma-separated). Replaces existing default channels."),
			),
		), usergroupsHandler.UsergroupsUpdateHandler)
	}

	if shouldAddTool(ToolUsergroupsUsersUpdate, enabledTools, "") {
		s.AddTool(mcp.NewTool(ToolUsergroupsUsersUpdate,
			mcp.WithDescription("Replace all members of a user group with a new list. WARNING: This completely replaces the member list - any user not in the 'users' parameter will be removed. To add/remove just yourself, use usergroups_me instead. To add a single user without removing others, first get current members from usergroups_list with include_users=true, then call this with the combined list."),
			mcp.WithTitleAnnotation("Update User Group Members"),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithString("usergroup_id",
				mcp.Required(),
				mcp.Description("ID of the user group (starts with 'S', e.g., 'S0123456789'). Get IDs from usergroups_list."),
			),
			mcp.WithString("users",
				mcp.Required(),
				mcp.Description("Comma-separated user IDs that will become the COMPLETE member list (e.g., 'U0123456789,U9876543210'). All current members not in this list will be removed."),
			),
		), usergroupsHandler.UsergroupsUsersUpdateHandler)
	}

	// Drafts are browser-session webclient tools (xoxc/xoxd only).
	if isSessionAuthProvider(provider) {
		draftsHandler := handler.NewDraftsHandler(provider, logger, conversationsHandler)
		if shouldAddTool(ToolDraftsList, enabledTools, "") {
			s.AddTool(mcp.NewTool(ToolDraftsList,
				mcp.WithDescription("List Slack drafts. Each destination is its own CSV row. limit is the maximum number of drafts returned; later pages are requested until that maximum is reached or Slack provides no further cursor. A trailing draft_list_truncated line means Slack reported more drafts without a cursor. This requires session authentication (xoxc/xoxd). Use the DraftID, timestamps, and destination channel IDs returned here for update/delete."),
				mcp.WithTitleAnnotation("List Drafts"), mcp.WithReadOnlyHintAnnotation(true),
				mcp.WithBoolean("is_active", mcp.Description("Only return active (unsent) drafts.")),
				mcp.WithNumber("limit", mcp.Description("Maximum number of drafts to return. Later pages are requested until the maximum is reached. Zero or omitted means no maximum.")),
			), draftsHandler.DraftsListHandler)
		}
		if shouldAddTool(ToolDraftsCreate, enabledTools, "SLACK_MCP_DRAFTS_TOOL") {
			s.AddTool(newDraftWriteTool(ToolDraftsCreate,
				mcp.WithDescription("Create a draft. A date_scheduled draft will be SENT by Slack at that time and requires the channel to be allowed by SLACK_MCP_ADD_MESSAGE_TOOL."), mcp.WithTitleAnnotation("Create Draft"), mcp.WithDestructiveHintAnnotation(true),
				mcp.WithString("channel_id", mcp.Required(), mcp.Description("Channel ID, or a channel name beginning with # or @.")),
				mcp.WithString("text", mcp.Required(), mcp.Description("Draft message text. "+draftMentionTokensHelp)), mcp.WithString("thread_ts", mcp.Description("Optional parent thread timestamp.")),
				mcp.WithBoolean("broadcast", mcp.Description("Broadcast a threaded reply when posted.")), mcp.WithString("file_ids", mcp.Description("Comma-separated uploaded file IDs.")), mcp.WithString("date_scheduled", mcp.Description("Optional Unix seconds; Slack will send the draft at this time.")),
			), draftsHandler.DraftsCreateHandler)
		}
		if shouldAddTool(ToolDraftsUpdate, enabledTools, "SLACK_MCP_DRAFTS_TOOL") {
			s.AddTool(newDraftWriteTool(ToolDraftsUpdate,
				mcp.WithDescription("Update a draft using the ID and timestamp from drafts_list. The server pads client_last_updated_ts to Slack's required precision. The draft is looked up first: all its current destinations must be allowed by SLACK_MCP_DRAFTS_TOOL, and an already scheduled draft may only target a channel allowed by SLACK_MCP_ADD_MESSAGE_TOOL. Session authentication (xoxc/xoxd) only."), mcp.WithTitleAnnotation("Update Draft"), mcp.WithDestructiveHintAnnotation(true),
				mcp.WithString("draft_id", mcp.Required(), mcp.Description("Draft ID from drafts_list.")), mcp.WithString("client_last_updated_ts", mcp.Required(), mcp.Description("LastUpdatedTs from drafts_list.")), mcp.WithString("channel_id", mcp.Required(), mcp.Description("Destination channel ID or #name/@user.")), mcp.WithString("text", mcp.Required(), mcp.Description("Updated draft text. "+draftMentionTokensHelp+" Keep the tokens from drafts_list in the text to keep the mentions in the draft.")), mcp.WithString("thread_ts", mcp.Description("Optional parent thread timestamp.")), mcp.WithBoolean("broadcast", mcp.Description("Broadcast a threaded reply when posted.")), mcp.WithString("file_ids", mcp.Description("Comma-separated uploaded file IDs.")),
			), draftsHandler.DraftsUpdateHandler)
		}
		if shouldAddTool(ToolDraftsDelete, enabledTools, "SLACK_MCP_DRAFTS_TOOL") {
			s.AddTool(mcp.NewTool(ToolDraftsDelete,
				mcp.WithDescription("Delete a draft using session authentication (xoxc/xoxd). With an allow-all policy and an explicit timestamp it deletes directly; otherwise it looks up the draft and refuses if it is not found, its destination is unknown, or its channel is not allowed."), mcp.WithTitleAnnotation("Delete Draft"), mcp.WithDestructiveHintAnnotation(true),
				mcp.WithString("draft_id", mcp.Required(), mcp.Description("Draft ID from drafts_list.")), mcp.WithString("client_last_updated_ts", mcp.Description("Optional timestamp from drafts_list; otherwise it is looked up.")),
			), draftsHandler.DraftsDeleteHandler)
		}
	}

	// Register saved items tools — Saved and To-dos lists.
	// Requires browser session tokens (xoxc/xoxd); not available for bot or OAuth tokens.
	if !provider.IsBotToken() && !provider.IsOAuth() && shouldAddTool(ToolSavedList, enabledTools, "") {
		savedHandler := handler.NewSavedHandler(provider, logger, conversationsHandler)
		s.AddTool(mcp.NewTool(ToolSavedList,
			mcp.WithDescription("List the authenticated user's Saved items and To-dos. Saved items have no due date. To-dos have a due date. Returns metadata and, by default, the saved message text. An empty view returns the list counts. Requires browser session tokens (xoxc/xoxd)."),
			mcp.WithTitleAnnotation("List Saved Items"),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithString("filter",
				mcp.Description("View to list: 'all' (Saved and To-dos, default), 'saved' (Saved, no due date), 'to_do' (To-dos), 'completed', 'archived'."),
				mcp.DefaultString("all"),
			),
			mcp.WithNumber("limit",
				mcp.Description("Maximum number of items to return. Auto-paginates. Default is 50."),
				mcp.DefaultNumber(50),
			),
			mcp.WithBoolean("include_messages",
				mcp.Description("If true (default), fetches the saved message text. Reminder text is included either way. If false, message rows omit the message text."),
				mcp.DefaultBool(true),
			),
			mcp.WithNumber("max_messages_per_item",
				mcp.Description("Max messages to fetch per saved item (for thread replies). Default is 5."),
				mcp.DefaultNumber(5),
			),
		), savedHandler.SavedListHandler)

		if shouldAddTool(ToolSavedUpdate, enabledTools, "") {
			s.AddTool(mcp.NewTool(ToolSavedUpdate,
				mcp.WithDescription("Update a Saved item or To-do: mark it completed, set a due date, or both. A due date places the item in To-dos. Use item_id and ts from saved_list. Requires browser session tokens (xoxc/xoxd)."),
				mcp.WithTitleAnnotation("Update Saved Item"),
				mcp.WithDestructiveHintAnnotation(true),
				mcp.WithString("item_id",
					mcp.Required(),
					mcp.Description("Channel/DM ID where the saved message lives (from saved_list output)."),
				),
				mcp.WithString("ts",
					mcp.Required(),
					mcp.Description("Message timestamp of the saved item (from saved_list output)."),
				),
				mcp.WithString("mark",
					mcp.Description("Set to 'completed' to mark the item as done."),
				),
				mcp.WithNumber("date_due",
					mcp.Description("Unix timestamp for due date/reminder. Set to 0 to clear."),
				),
			), savedHandler.SavedUpdateHandler)
		}

		if shouldAddTool(ToolSavedClearCompleted, enabledTools, "") {
			s.AddTool(mcp.NewTool(ToolSavedClearCompleted,
				mcp.WithDescription("Clear every completed To-do. This removes all items with state='completed'."),
				mcp.WithTitleAnnotation("Clear Completed Saved Items"),
				mcp.WithDestructiveHintAnnotation(true),
			), savedHandler.SavedClearCompletedHandler)
		}
	}

	logger.Info("Authenticating with Slack API...",
		zap.String("context", "console"),
	)
	ar, err := provider.Slack().AuthTest()
	if err != nil {
		logger.Fatal("Failed to authenticate with Slack",
			zap.String("context", "console"),
			zap.Error(err),
		)
	}

	logger.Info("Successfully authenticated with Slack",
		zap.String("context", "console"),
		zap.String("team", ar.Team),
		zap.String("user", ar.User),
		zap.String("enterprise", ar.EnterpriseID),
		zap.String("url", ar.URL),
	)

	ws, err := text.Workspace(ar.URL)
	if err != nil {
		logger.Fatal("Failed to parse workspace from URL",
			zap.String("context", "console"),
			zap.String("url", ar.URL),
			zap.Error(err),
		)
	}

	s.AddResource(mcp.NewResource(
		"slack://"+ws+"/channels",
		"Directory of Slack channels",
		mcp.WithResourceDescription("This resource provides a directory of Slack channels."),
		mcp.WithMIMEType("text/csv"),
	), channelsHandler.ChannelsResource)

	s.AddResource(mcp.NewResource(
		"slack://"+ws+"/users",
		"Directory of Slack users",
		mcp.WithResourceDescription("This resource provides a directory of Slack users."),
		mcp.WithMIMEType("text/csv"),
	), conversationsHandler.UsersResource)

	return &MCPServer{
		server: s,
		logger: logger,
	}
}

func (s *MCPServer) ServeSSE(addr string) *server.SSEServer {
	s.logger.Info("Creating SSE server",
		zap.String("context", "console"),
		zap.String("version", version.Version),
		zap.String("build_time", version.BuildTime),
		zap.String("commit_hash", version.CommitHash),
		zap.String("address", addr),
	)
	return server.NewSSEServer(s.server,
		server.WithBaseURL(fmt.Sprintf("http://%s", addr)),
		server.WithSSEContextFunc(func(ctx context.Context, r *http.Request) context.Context {
			ctx = auth.AuthFromRequest(s.logger)(ctx, r)

			return ctx
		}),
	)
}

func (s *MCPServer) ServeHTTP(addr string) *server.StreamableHTTPServer {
	s.logger.Info("Creating HTTP server",
		zap.String("context", "console"),
		zap.String("version", version.Version),
		zap.String("build_time", version.BuildTime),
		zap.String("commit_hash", version.CommitHash),
		zap.String("address", addr),
	)
	return server.NewStreamableHTTPServer(s.server,
		server.WithEndpointPath("/mcp"),
		server.WithHTTPContextFunc(func(ctx context.Context, r *http.Request) context.Context {
			ctx = auth.AuthFromRequest(s.logger)(ctx, r)

			return ctx
		}),
	)
}

func (s *MCPServer) ServeStdio() error {
	s.logger.Info("Starting STDIO server",
		zap.String("version", version.Version),
		zap.String("build_time", version.BuildTime),
		zap.String("commit_hash", version.CommitHash),
	)
	err := server.ServeStdio(s.server)
	if err != nil {
		s.logger.Error("STDIO server error", zap.Error(err))
	}
	return err
}

// buildErrorRecoveryMiddleware converts tool handler errors into MCP tool results
// with isError=true, allowing LLMs to see the error and retry with different parameters.
// Without this, errors become JSON-RPC -32603 protocol errors that crash MCP clients.
func buildErrorRecoveryMiddleware(logger *zap.Logger) server.ToolHandlerMiddleware {
	return func(next server.ToolHandlerFunc) server.ToolHandlerFunc {
		return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			res, err := next(ctx, req)
			if err != nil {
				logger.Warn("Tool call returned error, converting to isError tool result",
					zap.String("tool", req.Params.Name),
					zap.Error(err),
				)
				return mcp.NewToolResultError(err.Error()), nil
			}
			return res, nil
		}
	}
}

func buildLoggerMiddleware(logger *zap.Logger) server.ToolHandlerMiddleware {
	return func(next server.ToolHandlerFunc) server.ToolHandlerFunc {
		return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			logger.Info("Request received",
				zap.String("tool", req.Params.Name),
				zap.Any("params", req.Params),
			)

			startTime := time.Now()

			res, err := next(ctx, req)

			duration := time.Since(startTime)

			logger.Info("Request finished",
				zap.String("tool", req.Params.Name),
				zap.Duration("duration", duration),
			)

			return res, err
		}
	}
}
