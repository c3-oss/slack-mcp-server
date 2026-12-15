package handler

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/c3-oss/slack-mcp-server/pkg/provider"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/slack-go/slack"
	"go.uber.org/zap"
)

const (
	conversationsOpenTool = "conversations_open"
	openConversationEnv   = "SLACK_MCP_OPEN_CONVERSATION_TOOL"

	// maxOpenConversationUsers is Slack's limit for the other people in a
	// group direct message.
	maxOpenConversationUsers = 8
)

// OpenConversationToolSwitchedOn reports whether SLACK_MCP_OPEN_CONVERSATION_TOOL
// is true, 1 or yes.
func OpenConversationToolSwitchedOn() bool {
	return isTruthyEnv(openConversationEnv)
}

// checkOpenToolEnabled accepts SLACK_MCP_OPEN_CONVERSATION_TOOL=true, 1 or yes,
// or an exact listing of conversations_open in SLACK_MCP_ENABLED_TOOLS when the
// variable is empty. Any other value, such as false, disables the tool.
func checkOpenToolEnabled() error {
	if value := os.Getenv(openConversationEnv); value != "" {
		if !OpenConversationToolSwitchedOn() {
			return fmt.Errorf("%s must be set to 'true', '1', or 'yes' to enable conversations_open", openConversationEnv)
		}
		return nil
	}
	for _, enabledTool := range strings.Split(os.Getenv(enabledToolsEnv), ",") {
		if strings.TrimSpace(enabledTool) == conversationsOpenTool {
			return nil
		}
	}
	return fmt.Errorf("by default, the %s tool is disabled. Set %s to true, 1 or yes to enable it", conversationsOpenTool, openConversationEnv)
}

// ConversationsOpenHandler opens, or resumes, a direct message with one user or
// a group direct message with two to eight, and returns the channel ID.
func (ch *ConversationsHandler) ConversationsOpenHandler(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	ch.logger.Debug("ConversationsOpenHandler called", zap.Any("params", request.Params))

	if ready, err := ch.apiProvider.IsReady(); !ready {
		ch.logger.Error("API provider not ready", zap.Error(err))
		return nil, err
	}
	if err := checkOpenToolEnabled(); err != nil {
		return nil, err
	}

	userIDs, err := ch.resolveOpenUsers(ctx, request.GetString("users", ""))
	if err != nil {
		return nil, err
	}

	channelID, alreadyOpen, err := ch.openChannelWith(ctx, userIDs)
	if err != nil {
		ch.logger.Error("Slack OpenConversationContext failed", zap.Error(err))
		return nil, err
	}

	kind := "direct message"
	if len(userIDs) > 1 {
		kind = "group direct message"
	}
	return mcp.NewToolResultText(fmt.Sprintf("Opened %s %s with %s (already_open=%v)", kind, channelID, strings.Join(userIDs, ", "), alreadyOpen)), nil
}

// resolveOpenUsers turns the comma-separated users parameter, which holds user
// IDs, @handles or emails, into distinct user IDs.
func (ch *ConversationsHandler) resolveOpenUsers(ctx context.Context, raw string) ([]string, error) {
	var userIDs []string
	seen := map[string]bool{}
	for _, token := range strings.Split(raw, ",") {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		userID, err := ch.resolveUserRef(ctx, token)
		if err != nil {
			return nil, err
		}
		if !seen[userID] {
			seen[userID] = true
			userIDs = append(userIDs, userID)
		}
	}
	if len(userIDs) == 0 {
		return nil, errors.New("users must be a comma-separated list of Slack user IDs, @handles or emails")
	}
	if len(userIDs) > maxOpenConversationUsers {
		return nil, fmt.Errorf("a group direct message holds at most %d other users, got %d", maxOpenConversationUsers, len(userIDs))
	}
	return userIDs, nil
}

// resolveUserRef resolves a user ID, @handle, username, display name, real
// name or email to a user ID. A user ID is used as given, and Slack rejects an
// unknown one when the conversation is opened. Any other reference must match
// exactly one user: a partial match is never taken, because the result decides
// who gets the conversation.
func (ch *ConversationsHandler) resolveUserRef(ctx context.Context, ref string) (string, error) {
	query := strings.TrimSpace(strings.TrimPrefix(ref, "@"))
	if slackUserIDPattern.MatchString(query) {
		return query, nil
	}
	if query == "" {
		return "", fmt.Errorf("invalid user %q", ref)
	}
	if userID, ok := ch.cachedUserID(query); ok {
		return userID, nil
	}

	matches, err := ch.apiProvider.SearchUsers(ctx, query, 5)
	if err != nil {
		return "", fmt.Errorf("failed to resolve user %q: %w", ref, err)
	}
	var exact []slack.User
	var candidates []string
	for _, match := range matches {
		if match.Deleted {
			continue
		}
		if strings.EqualFold(match.Name, query) ||
			strings.EqualFold(match.Profile.DisplayName, query) ||
			strings.EqualFold(match.RealName, query) ||
			strings.EqualFold(match.Profile.Email, query) {
			exact = append(exact, match)
		}
		candidates = append(candidates, fmt.Sprintf("%s (%s)", match.Name, match.ID))
	}
	switch {
	case len(exact) == 1:
		return exact[0].ID, nil
	case len(exact) > 1:
		return "", fmt.Errorf("ambiguous user %q matched %d users, use a user ID (Uxxxxxxxxxx) instead", ref, len(exact))
	case len(candidates) == 0:
		return "", fmt.Errorf("no Slack user found matching %q", ref)
	default:
		return "", fmt.Errorf("no user matches %q exactly; similar users: %s. Use a user ID (Uxxxxxxxxxx) instead", ref, strings.Join(candidates, ", "))
	}
}

// openChannelWith calls conversations.open for the users and remembers the
// resulting channel in the channels cache, so the next lookup finds it.
func (ch *ConversationsHandler) openChannelWith(ctx context.Context, userIDs []string) (channelID string, alreadyOpen bool, err error) {
	opened, _, alreadyOpen, err := ch.apiProvider.Slack().OpenConversationContext(ctx, &slack.OpenConversationParameters{Users: userIDs, ReturnIM: true})
	if err != nil {
		return "", false, err
	}
	if opened == nil || opened.ID == "" {
		return "", false, errors.New("Slack did not return a channel for the conversation")
	}
	ch.rememberOpenedChannel(opened, userIDs)
	return opened.ID, alreadyOpen, nil
}

// rememberOpenedChannel puts a channel returned by conversations.open into the
// channels cache under the name a refresh would give it: @username for a direct
// message, @mpdm-... for a group direct message.
func (ch *ConversationsHandler) rememberOpenedChannel(opened *slack.Channel, userIDs []string) {
	var users map[string]slack.User
	if cache := ch.apiProvider.ProvideUsersMap(); cache != nil {
		users = cache.Users
	}

	channel := provider.Channel{
		ID:        opened.ID,
		IsPrivate: true,
	}
	if len(userIDs) == 1 {
		channel.IsIM = true
		channel.User = userIDs[0]
		channel.MemberCount = 2
		if user, ok := users[channel.User]; ok {
			channel.Name = "@" + user.Name
			channel.Purpose = "DM with " + user.RealName
		} else {
			channel.Name = "@" + channel.User
			channel.Purpose = "DM with " + channel.User
		}
	} else {
		name := opened.NameNormalized
		if name == "" {
			name = opened.Name
		}
		names := make([]string, 0, len(userIDs))
		for _, id := range userIDs {
			if user, ok := users[id]; ok {
				names = append(names, user.RealName)
			} else {
				names = append(names, id)
			}
		}
		channel.IsMpIM = true
		if name != "" {
			channel.Name = "@" + name
		}
		channel.MemberCount = len(userIDs) + 1
		channel.Purpose = "Group DM with " + strings.Join(names, ", ")
	}
	ch.apiProvider.RememberChannel(channel)
}

// cachedUserID returns the ID of the cached user with this exact username.
func (ch *ConversationsHandler) cachedUserID(username string) (string, bool) {
	cache := ch.apiProvider.ProvideUsersMap()
	if cache == nil {
		return "", false
	}
	id, ok := cache.UsersInv[username]
	if !ok || cache.Users[id].Deleted {
		return "", false
	}
	return id, true
}
