package handler

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"
)

// cachedChannelID returns the ID cached for a channel name such as #general or
// @username.
func (ch *ConversationsHandler) cachedChannelID(name string) (string, bool) {
	cache := ch.apiProvider.ProvideChannelsMaps()
	if cache == nil {
		return "", false
	}
	id, ok := cache.ChannelsInv[name]
	return id, ok
}

// cachedIMWith returns the ID of the cached direct message with a user.
func (ch *ConversationsHandler) cachedIMWith(userID string) (string, bool) {
	cache := ch.apiProvider.ProvideChannelsMaps()
	if cache == nil {
		return "", false
	}
	for id, channel := range cache.Channels {
		if channel.IsIM && channel.User == userID {
			return id, true
		}
	}
	return "", false
}

// newDMProbeID is an ID no conversation has. Asking a policy about it tells
// whether the policy could allow a direct message that does not exist yet.
const newDMProbeID = "D00000000NEW"

// resolveWriteChannelID resolves a destination for a tool that sends to it.
// It behaves like resolveChannelID, and when the destination is a person with
// no direct message in the cache (@username, or a user ID) it opens one with
// conversations.open and remembers it. The write tools call it so that sending
// to a new person works the way it does in Slack. Read tools use
// resolveChannelID and never open a conversation.
//
// permits tells whether the tool's channel policy allows an ID. The caller
// still checks the resulting ID, so permits only decides what is worth opening:
//   - A policy that cannot allow a direct message that does not exist yet, such
//     as an allowlist, opens nothing, and a user ID is left as given.
//   - A user ID the policy denies is left as given, so the caller refuses it
//     without opening anything. A user ID named in a policy therefore keeps
//     the result it had before this fallback existed.
func (ch *ConversationsHandler) resolveWriteChannelID(ctx context.Context, channel string, permits func(channelID string) bool) (string, error) {
	channel = strings.TrimSpace(channel)
	mayOpen := permits(newDMProbeID)

	switch {
	case strings.HasPrefix(channel, "@"):
		if id, ok := ch.cachedChannelID(channel); ok {
			return id, nil
		}
		if userID, ok := ch.cachedUserID(strings.TrimPrefix(channel, "@")); ok {
			if id, ok := ch.cachedIMWith(userID); ok {
				return id, nil
			}
			if mayOpen {
				id, _, err := ch.openChannelWith(ctx, []string{userID})
				if err != nil {
					return "", fmt.Errorf("no direct message with %q yet and opening one failed: %w", channel, err)
				}
				return id, nil
			}
		}
	case slackUserIDPattern.MatchString(channel):
		if !mayOpen || !permits(channel) {
			return channel, nil
		}
		if id, ok := ch.cachedIMWith(channel); ok {
			return id, nil
		}
		id, _, err := ch.openChannelWith(ctx, []string{channel})
		if err == nil {
			return id, nil
		}
		// Before this fallback a user ID went to Slack unchanged, and Slack
		// may accept it. Keep that when the conversation cannot be opened.
		ch.logger.Warn("Could not open a direct message, using the user ID as given",
			zap.String("user_id", channel), zap.Error(err))
		return channel, nil
	}
	return ch.resolveChannelID(ctx, channel)
}
