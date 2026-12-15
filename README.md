[![Tests][tests-shield]][tests-url]
[![Release][release-shield]][release-url]
[![GitHub tag][tag-shield]][tag-url]

# `slack-mcp-server`

> Slack conversations, search and tools for MCP clients

Connect an MCP client to Slack over stdio, SSE or HTTP. Browse threads, search messages and review unread conversations.

> [!IMPORTANT]
> We need your support! Each month, over 30,000 engineers visit this repository, and more than 9,000 are already using it.
>
> If you appreciate the work our [contributors](https://github.com/c3-oss/slack-mcp-server/graphs/contributors) have put into this project, please consider giving the repository a star.

[tests-shield]: https://img.shields.io/github/actions/workflow/status/c3-oss/slack-mcp-server/unit-tests.yaml?label=tests&logo=github&style=flat-square
[tests-url]: https://github.com/c3-oss/slack-mcp-server/actions/workflows/unit-tests.yaml
[release-shield]: https://img.shields.io/github/actions/workflow/status/c3-oss/slack-mcp-server/release.yml?label=release&logo=github&style=flat-square
[release-url]: https://github.com/c3-oss/slack-mcp-server/actions/workflows/release.yml
[tag-shield]: https://img.shields.io/github/tag/c3-oss/slack-mcp-server.svg?logo=git&logoColor=FFF&style=flat-square
[tag-url]: https://github.com/c3-oss/slack-mcp-server/tags


## Analytics demo

![Analytics](images/feature-1.gif)


## Message demo

![Add Message](images/feature-2.gif)


## Features
- **Stealth and OAuth Modes**: Run the server without requiring additional permissions or bot installations (stealth mode), or use secure OAuth tokens for access without needing to refresh or extract tokens from the browser (OAuth mode).
- **Enterprise Workspaces Support**: Possibility to integrate with Enterprise Slack setups.
- **Channel and Thread Support with `#Name` `@Lookup`**: Fetch messages from channels and threads, including activity messages, and retrieve channels using their names (e.g., #general) as well as their IDs.
- **Smart History**: Fetch messages with pagination by date (d1, 7d, 1m) or message count.
- **Unread Messages**: Get all unread messages across channels efficiently with priority sorting (DMs > partner channels > internal), @mention filtering, and mark-as-read support.
- **Search Messages**: Search messages in channels, threads, and DMs using various filters like date, user, and content.
- **Safe Message Posting**: The `conversations_add_message` tool is disabled by default for safety. Enable it via an environment variable, with optional channel restrictions.
- **Native Message Forwarding**: The `conversations_forward_message` tool uses Slack's native embedded quote card without exposing the source permalink in message text. It requires browser session (`xoxc`/`xoxd`) authentication and is disabled by default.
- **Draft Messages**: The `drafts_list`, `drafts_create`, `drafts_update`, and `drafts_delete` tools manage Slack drafts. They require browser session (`xoxc`/`xoxd`) authentication, and the write tools are disabled by default.
- **Own status**: The `users_set_status` tool sets or clears your Slack status, with an optional expiry. It is disabled by default.
- **DM and Group DM support**: Retrieve direct messages and group direct messages.
- **Embedded user information**: Embed user information in messages, for better context.
- **Cache support**: Cache users and channels for faster access.
- **Stdio/SSE/HTTP Transports & Proxy Support**: Use the server with any MCP client that supports Stdio, SSE or HTTP transports, and configure it to route outgoing requests through a proxy if needed.


## Project history

This repository continues from [korotovsky/slack-mcp-server v1.3.0](https://github.com/korotovsky/slack-mcp-server/releases/tag/v1.3.0)

Releases after that tag are published by c3-oss. The Go module is `github.com/c3-oss/slack-mcp-server`, the npm package is `@c3-oss/slack-mcp-server`, and the container image is `ghcr.io/c3-oss/slack-mcp-server`. GoReleaser publishes GitHub releases with an SPDX SBOM, and npm packages use trusted publishing via OIDC. This distribution does not publish the DXT package.

- **v1.4.0:** `conversations_add_message` uploads files when `SLACK_MCP_FILES_UPLOAD_TOOL` is enabled. Every uploaded file must be inside a directory listed in `SLACK_MCP_FILES_UPLOAD_PATHS`.
- **v1.4.1:** Go modules are current, including patches for transitive CVEs.
- **v1.5.0:** `conversations_forward_message` forwards a message through Slack `chat.shareMessage`. It requires `xoxc`/`xoxd` authentication and stays off unless `SLACK_MCP_FORWARD_MESSAGE_TOOL` allows the destination.
- **v1.6.0:** `drafts_list`, `drafts_create`, `drafts_update`, and `drafts_delete` require `xoxc`/`xoxd` authentication. Write tools stay off unless `SLACK_MCP_DRAFTS_TOOL` allows the channel. A `date_scheduled` draft is sent by Slack, and that destination must also be allowed by the same rule as `conversations_add_message` (`SLACK_MCP_ADD_MESSAGE_TOOL`).
- **v1.7.0:** `saved_list` lists Saved and To-dos. `drafts_list` returns one row per destination, nested rich text, and later pages. Go modules include the `golang.org/x/net` fix, and the container image builds with Go 1.26.
- **v1.8.0** added channel-specific controls for editing and deleting messages.
- **v1.9.0** added Slack mentions to drafts. Listing and updating a draft preserves those mentions.
- **v1.10.0** added private file uploads to drafts. See [Drafts with attachments](docs/03-configuration-and-usage.md#drafts-with-attachments) for the upload modes and an example.
- **v1.10.1** updates the Slack and MCP libraries, other Go dependencies and the Docker login action. The [documentation index](docs/README.md) links to setup and usage guides.


## Tools

### 1. conversations_history:
Get messages from the channel (or DM) by channel_id, the last row/column in the response is used as 'cursor' parameter for pagination if not empty
- **Parameters:**
  - `channel_id` (string, required):     - `channel_id` (string): ID of the channel in format Cxxxxxxxxxx or its name starting with `#...` or `@...` aka `#general` or `@username_dm`.
  - `include_activity_messages` (boolean, default: false): If true, the response will include activity messages such as `channel_join` or `channel_leave`. Default is boolean false.
  - `cursor` (string, optional): Cursor for pagination. Use the value of the last row and column in the response as next_cursor field returned from the previous request.
  - `limit` (string, default: "1d"): Limit of messages to fetch in format of maximum ranges of time (e.g. 1d - 1 day, 1w - 1 week, 30d - 30 days, 90d - 90 days which is a default limit for free tier history) or number of messages (e.g. 50). Must be empty when 'cursor' is provided.

### 2. conversations_replies:
Get a thread of messages posted to a conversation by channelID and `thread_ts`, the last row/column in the response is used as `cursor` parameter for pagination if not empty.
- **Parameters:**
  - `channel_id` (string, required): ID of the channel in format `Cxxxxxxxxxx` or its name starting with `#...` or `@...` aka `#general` or `@username_dm`.
  - `thread_ts` (string, required): Unique identifier of either a thread’s parent message or a message in the thread. ts must be the timestamp in format `1234567890.123456` of an existing message with 0 or more replies.
  - `include_activity_messages` (boolean, default: false): If true, the response will include activity messages such as 'channel_join' or 'channel_leave'. Default is boolean false.
  - `cursor` (string, optional): Cursor for pagination. Use the value of the last row and column in the response as next_cursor field returned from the previous request.
  - `limit` (string, default: "1d"): Limit of messages to fetch in format of maximum ranges of time (e.g. 1d - 1 day, 1w - 1 week, 30d - 30 days, 90d - 90 days which is a default limit for free tier history) or number of messages (e.g. 50). Must be empty when 'cursor' is provided.

### 3. conversations_add_message
Add a message to a public channel, private channel, or direct message (DM, or IM) conversation by channel_id and thread_ts.

> **Note:** Posting messages is disabled by default for safety. To enable, set the `SLACK_MCP_ADD_MESSAGE_TOOL` environment variable. If set to a comma-separated list of channel IDs, posting is enabled only for those specific channels. See the Environment Variables section below for details.

File uploads are enabled with `SLACK_MCP_FILES_UPLOAD_TOOL` set to `true`, `1`, or `yes`. Every uploaded file must be inside a directory listed in `SLACK_MCP_FILES_UPLOAD_PATHS`. The value `drafts` enables uploads for `drafts_create` and `drafts_update` only and leaves this tool without `file_paths`. Uploading here posts the message at once.

- **Parameters:**
  - `channel_id` (string, required): ID of the channel in format `Cxxxxxxxxxx` or its name starting with `#...` or `@...` aka `#general` or `@username_dm`.
  - `thread_ts` (string, optional): Unique identifier of either a thread’s parent message or a message in the thread_ts must be the timestamp in format `1234567890.123456` of an existing message with 0 or more replies. Optional, if not provided the message will be added to the channel itself, otherwise it will be added to the thread.
  - `text` (string, optional): Message text in the specified content_type format. Example: 'Hello, world!' for text/plain or '# Hello, world!' for text/markdown.
  - `content_type` (string, default: "text/markdown"): Content type of the message. Default is 'text/markdown'. Allowed values: 'text/markdown', 'text/plain'.
  - `blocks` (string, optional): Raw Slack Block Kit JSON array for rich message formatting.
  - `file_paths` (array of strings, optional): Absolute paths of files to attach. This parameter is available when file uploads are enabled. At least one of `text`, `blocks`, or `file_paths` is required.

### conversations_edit_message and conversations_delete_message

Both tools require `channel_id` and the target message's `timestamp` (for example, `1700000000.123456`). For a thread reply, use the reply's timestamp. Editing accepts the same `text`, `content_type`, and `blocks` inputs as posting. Slack enforces the authenticated user's or bot's permission to change the message.

### 4. conversations_forward_message
Forward an existing message to another Slack conversation as a native embedded quote card. Slack preserves the original author, blocks, and message actions inside the forwarded attachment; the source permalink is not added to the visible message text.

> **Note:** Native forwarding uses Slack's internal `chat.shareMessage` endpoint and requires browser session authentication with both `SLACK_MCP_XOXC_TOKEN` and `SLACK_MCP_XOXD_TOKEN`. It is unavailable with `xoxp` or `xoxb` tokens. The tool is disabled by default; enable it with `SLACK_MCP_FORWARD_MESSAGE_TOOL=true`, a destination-channel allowlist, or by explicitly listing it in `SLACK_MCP_ENABLED_TOOLS`.

- **Parameters:**
  - `source_permalink` (string, optional): Slack message permalink in the form `https://workspace.slack.com/archives/CHANNEL_ID/pTIMESTAMP`. Use this instead of `source_channel_id` and `source_timestamp`.
  - `source_channel_id` (string, optional): Source channel ID or a name beginning with `#` or `@`. Required with `source_timestamp` when `source_permalink` is omitted.
  - `source_timestamp` (string, optional): Source message timestamp in `1234567890.123456` format. Required with `source_channel_id` when `source_permalink` is omitted.
  - `destination_channel_id` (string, required): Destination channel ID or a name beginning with `#` or `@`.
  - `comment` (string, optional): Comment displayed above the forwarded quote. Slack-style user mentions such as `<@U123ABC>` are preserved as rich-text mentions.

### 5. conversations_search_messages
Search messages in a public channel, private channel, or direct message (DM, or IM) conversation using filters. All filters are optional, if not provided then search_query is required.

> **Note**: This tool is not available when using bot tokens (`xoxb-*`). Bot tokens cannot use the `search.messages` API.
- **Parameters:**
  - `search_query` (string, optional): Search query to filter messages. Example: 'marketing report' or full URL of Slack message e.g. 'https://slack.com/archives/C1234567890/p1234567890123456', then the tool will return a single message matching given URL, herewith all other parameters will be ignored.
  - `filter_in_channel` (string, optional): Filter messages in a specific channel by its ID or name. Example: `C1234567890` or `#general`. If not provided, all channels will be searched.
  - `filter_in_im_or_mpim` (string, optional): Filter messages in a direct message (DM) or multi-person direct message (MPIM) conversation by its ID or name. Example: `D1234567890` or `@username_dm`. If not provided, all DMs and MPIMs will be searched.
  - `filter_users_with` (string, optional): Filter messages with a specific user by their ID or display name in threads and DMs. Example: `U1234567890` or `@username`. If not provided, all threads and DMs will be searched.
  - `filter_users_from` (string, optional): Filter messages from a specific user by their ID or display name. Example: `U1234567890` or `@username`. If not provided, all users will be searched.
  - `filter_date_before` (string, optional): Filter messages sent before a specific date in format `YYYY-MM-DD`. Example: `2023-10-01`, `July`, `Yesterday` or `Today`. If not provided, all dates will be searched.
  - `filter_date_after` (string, optional): Filter messages sent after a specific date in format `YYYY-MM-DD`. Example: `2023-10-01`, `July`, `Yesterday` or `Today`. If not provided, all dates will be searched.
  - `filter_date_on` (string, optional): Filter messages sent on a specific date in format `YYYY-MM-DD`. Example: `2023-10-01`, `July`, `Yesterday` or `Today`. If not provided, all dates will be searched.
  - `filter_date_during` (string, optional): Filter messages sent during a specific period in format `YYYY-MM-DD`. Example: `July`, `Yesterday` or `Today`. If not provided, all dates will be searched.
  - `filter_threads_only` (boolean, default: false): If true, the response will include only messages from threads. Default is boolean false.
  - `cursor` (string, default: ""): Cursor for pagination. Use the value of the last row and column in the response as next_cursor field returned from the previous request.
  - `limit` (number, default: 20): The maximum number of items to return. Must be an integer between 1 and 100.

### 6. channels_list:
Get list of channels
- **Parameters:**
  - `channel_types` (string, required): Comma-separated channel types. Allowed values: `mpim`, `im`, `public_channel`, `private_channel`. Example: `public_channel,private_channel,im`
  - `sort` (string, optional): Type of sorting. Allowed values: `popularity` - sort by number of members/participants in each channel.
  - `limit` (number, default: 100): The maximum number of items to return. Must be an integer between 1 and 1000 (maximum 999).
  - `cursor` (string, optional): Cursor for pagination. Use the value of the last row and column in the response as next_cursor field returned from the previous request.

### 7. reactions_add:
Add an emoji reaction to a message in a public channel, private channel, or direct message (DM, or IM) conversation.

> **Note:** Adding reactions is disabled by default for safety. To enable, set the `SLACK_MCP_REACTION_TOOL` environment variable. If set to a comma-separated list of channel IDs, reactions are enabled only for those specific channels. See the Environment Variables section below for details.

- **Parameters:**
  - `channel_id` (string, required): ID of the channel in format `Cxxxxxxxxxx` or its name starting with `#...` or `@...` aka `#general` or `@username_dm`.
  - `timestamp` (string, required): Timestamp of the message to add reaction to, in format `1234567890.123456`.
  - `emoji` (string, required): The name of the emoji to add as a reaction (without colons). Example: `thumbsup`, `heart`, `rocket`.

### 8. reactions_remove:
Remove an emoji reaction from a message in a public channel, private channel, or direct message (DM, or IM) conversation.

> **Note:** Removing reactions follows the same permission model as `reactions_add`. To enable, set the `SLACK_MCP_REACTION_TOOL` environment variable.

- **Parameters:**
  - `channel_id` (string, required): ID of the channel in format `Cxxxxxxxxxx` or its name starting with `#...` or `@...` aka `#general` or `@username_dm`.
  - `timestamp` (string, required): Timestamp of the message to remove reaction from, in format `1234567890.123456`.
  - `emoji` (string, required): The name of the emoji to remove as a reaction (without colons). Example: `thumbsup`, `heart`, `rocket`.

### 9. users_search:
Search for users by name, email, or display name. Returns user details and DM channel ID if available.

> **Note:** For OAuth tokens (`xoxp`/`xoxb`), this tool searches the local users cache using pattern matching. For browser session tokens (`xoxc`/`xoxd`), it uses the Slack edge API for real-time search.

- **Parameters:**
  - `query` (string, required): Search query - matches against real name, display name, username, or email.
  - `limit` (number, default: 10): Maximum number of results to return (1-100).

- **Returns:** CSV with fields:
  - `UserID`: User ID (e.g., `U1234567890`)
  - `UserName`: Slack username
  - `RealName`: User's real name
  - `DisplayName`: User's display name
  - `Email`: User's email address
  - `Title`: User's job title
  - `DMChannelID`: DM channel ID if available in cache (for quick messaging)

### users_set_status
Set or clear your own Slack status (the emoji and short text next to your name) through `users.profile.set`. Returns the status Slack reports after the change.

> **Note:** This tool is disabled by default; enable it with `SLACK_MCP_STATUS_TOOL=true` or list `users_set_status` in `SLACK_MCP_ENABLED_TOOLS`. Browser session tokens (`xoxc`/`xoxd`) work as they are. A user token (`xoxp`) needs the `users.profile:write` scope. Bot tokens (`xoxb`) cannot set a status, so the tool is not registered for them.

- **Parameters:**
  - `status_text` (string, optional): Status text, at most 100 characters.
  - `status_emoji` (string, optional): Emoji code such as `:palm_tree:`. With text only, Slack shows `:speech_balloon:`.
  - `expires_in_minutes` (number, optional): Clear the status after this many minutes from now (a whole number, up to one year). `0` or omitted means it never expires.
  - `expires_at` (number, optional): Clear the status at this Unix time in seconds, in the future. Use either this or `expires_in_minutes`.
  - `clear` (boolean, default: false): Remove the current status. Cannot be combined with the other parameters.

  At least one of `status_text`, `status_emoji` or `clear` is required.

- **Returns:** CSV with fields `StatusText`, `StatusEmoji` and `StatusExpiration` (RFC 3339, empty when the status does not expire).

### 10. usergroups_list:
List all user groups (subteams) in the workspace.

- **Parameters:**
  - `include_users` (boolean, default: false): Include list of user IDs in each group.
  - `include_count` (boolean, default: true): Include user count for each group.
  - `include_disabled` (boolean, default: false): Include disabled/archived groups.

- **Returns:** CSV with fields: id, name, handle, description, user_count, is_external

> **Required OAuth scopes:** `usergroups:read`

### 11. usergroups_create:
Create a new user group in the workspace.

- **Parameters:**
  - `name` (string, required): Name of the user group (e.g., "Engineering Team").
  - `handle` (string, optional): Mention handle without @ (e.g., "engineering"). If not provided, Slack will auto-generate one.
  - `description` (string, optional): Purpose or description of the group.
  - `channels` (string, optional): Comma-separated channel IDs for default channels where group mentions will be highlighted.

- **Returns:** JSON with created group details (id, name, handle, description)

> **Required OAuth scopes:** `usergroups:write`

### 12. usergroups_update:
Update an existing user group's metadata.

- **Parameters:**
  - `usergroup_id` (string, required): ID of the user group (e.g., "S1234567890").
  - `name` (string, optional): New name for the group.
  - `handle` (string, optional): New mention handle.
  - `description` (string, optional): New description.
  - `channels` (string, optional): New default channels (comma-separated IDs). This replaces existing default channels.

- **Returns:** JSON with updated group details

> **Required OAuth scopes:** `usergroups:write`

### 13. usergroups_users_update:
Update the members of a user group. This replaces all existing members.

- **Parameters:**
  - `usergroup_id` (string, required): ID of the user group (e.g., "S1234567890").
  - `users` (string, required): Comma-separated user IDs to set as members (e.g., "U123,U456,U789").

- **Returns:** JSON with updated group details including new user list

> **Required OAuth scopes:** `usergroups:write`

### 14. usergroups_me:
Manage your user group membership: list groups you're in, join a group, or leave a group.

- **Parameters:**
  - `action` (string, required): Action to perform - `list` to see your groups, `join` to add yourself, `leave` to remove yourself.
  - `usergroup_id` (string, optional): ID of the user group (e.g., "S1234567890"). Required for `join` and `leave` actions.

- **Returns:**
  - For `list`: CSV with groups you're a member of
  - For `join`/`leave`: JSON with result message and updated group info

> **Required OAuth scopes:** `usergroups:read` (for list), `usergroups:read` + `usergroups:write` (for join/leave)

### 15. conversations_unreads
Get unread messages across all channels efficiently. Uses a single API call to identify channels with unreads, then fetches only those messages. Results are prioritized: DMs > partner channels (Slack Connect) > internal channels.

> **Note:** This tool works best with browser session tokens (`xoxc`/`xoxd`), which use the efficient `client.counts` API. For standard OAuth tokens (`xoxp`), a fallback method using `conversations.info` is used, which requires one API call per channel and may be slower for large workspaces. Not available with bot tokens (`xoxb`).

- **Parameters:**
  - `include_messages` (boolean, default: true): If true, returns the actual unread messages. If false, returns only a summary of channels with unreads.
  - `channel_types` (string, default: "all"): Filter by channel type: `all`, `dm` (direct messages), `group_dm` (group DMs), `partner` (externally shared channels), `internal` (regular workspace channels).
  - `max_channels` (number, default: 50): Maximum number of channels to fetch unreads from.
  - `max_messages_per_channel` (number, default: 10): Maximum messages to fetch per channel.
  - `mentions_only` (boolean, default: false): If true, only returns channels where you have @mentions. Note: This filter only works with browser tokens; OAuth tokens will return all unread channels.

### 16. conversations_mark
Mark a channel or DM as read.

> **Note:** Marking messages as read is disabled by default for safety. To enable, set the `SLACK_MCP_MARK_TOOL` environment variable to `true` or `1`. See the Environment Variables section below for details.

- **Parameters:**
  - `channel_id` (string, required): ID of the channel in format `Cxxxxxxxxxx` or its name starting with `#...` or `@...` (e.g., `#general`, `@username`).
  - `ts` (string, optional): Timestamp of the message to mark as read up to. If not provided, marks all messages as read.

### 17. saved_list
List the authenticated user's Saved items and To-dos. Saved items have no due date. To-dos have a due date. Each row includes the item metadata and, by default, the saved message text. Reminder items include their description. An empty view returns the list counts (`saved_no_due_date_count`, `todo_count`, and the other totals).

> **Note:** This tool requires browser session tokens (`xoxc`/`xoxd`). It is not available with standard OAuth (`xoxp`) or bot (`xoxb`) tokens.

- **Parameters:**
  - `filter` (string, default `"all"`): View to list: `"all"` (Saved and To-dos), `"saved"` (Saved), `"to_do"` (To-dos), `"completed"`, `"archived"`.
  - `limit` (number, default `50`): Maximum number of items to return. Auto-paginates. `all` includes Saved and To-dos, and keeps items from both tabs when the two lists are longer than `limit`.
  - `include_messages` (boolean, default `true`): When true, fetches the saved message text. Reminder text is included either way.
  - `max_messages_per_item` (number, default `5`): Max messages read when the saved item is a thread reply.

### 18. saved_update
Update a Saved item or To-do: mark it completed, set a due date, or both. A due date places the item in To-dos. Clearing the due date places it in Saved. Use `item_id` and `ts` values from `saved_list` output.

> **Note:** This tool requires browser session tokens (`xoxc`/`xoxd`). It is not available with standard OAuth (`xoxp`) or bot (`xoxb`) tokens.

- **Parameters:**
  - `item_id` (string, required): Channel/DM ID where the saved message lives (from `saved_list` output).
  - `ts` (string, required): Message timestamp of the saved item (from `saved_list` output).
  - `mark` (string, optional): Set to `"completed"` to mark the item as done.
  - `date_due` (number, optional): Unix timestamp for due date/reminder. Set to `0` to clear.

### 19. saved_clear_completed
Clear every completed To-do. This removes all items with `state="completed"`.

> **Note:** This tool requires browser session tokens (`xoxc`/`xoxd`). It is not available with standard OAuth (`xoxp`) or bot (`xoxb`) tokens.

- **Parameters:** None.

### 20. drafts_list
List the authenticated user's unsent message drafts. Returns CSV with columns `DraftID`, `ChannelID`, `ChannelName`, `ThreadTs`, `Broadcast`, `Text`, `FileIDs`, `LastUpdatedTs`, `DateScheduled`, `DateCreated`, `IsSent`. Each destination is its own row, and the draft-level columns are repeated on every destination row. A draft with no destinations produces one row with empty `ChannelID`, `ChannelName`, and `ThreadTs` and `Broadcast` false. User, channel, user group and `@here`/`@channel`/`@everyone` mentions in `Text` are written as the Slack tokens `<@U…>`, `<#C…>`, `<!subteam^S…>` and `<!here>`; links keep their label, or their URL when they have none. Use `DraftID` and `LastUpdatedTs` for `drafts_update` and `drafts_delete`.

`limit` is the maximum number of drafts to return. Later pages are requested until that maximum is reached, Slack returns no further cursor, or a cursor repeats. Omitting `limit` still requests later pages, with no client maximum. A trailing line `draft_list_truncated` means Slack reported more drafts without a cursor.

> **Note:** This tool requires browser session tokens (`xoxc`/`xoxd`). It is not available with standard OAuth (`xoxp`) or bot (`xoxb`) tokens.

- **Parameters:**
  - `is_active` (boolean, optional): Only return active (unsent) drafts.
  - `limit` (number, optional): Maximum number of drafts to return. Later pages are requested until the maximum is reached. Omit it for no maximum.

### 21. drafts_create
Create a draft addressed to a channel, DM, or thread. The draft appears in the conversation composer for the user to review and send. Returns the created draft as a CSV row.

> **Note:** This tool requires browser session tokens (`xoxc`/`xoxd`). It is not available with standard OAuth (`xoxp`) or bot (`xoxb`) tokens. It is disabled by default; see `SLACK_MCP_DRAFTS_TOOL`.

- **Parameters:**
  - `channel_id` (string, required): Channel ID (`Cxxxxxxxxxx`, `Dxxxxxxxxxx`) or a name starting with `#` or `@` (e.g., `#general`, `@username`).
  - `text` (string, required): Draft message text. Slack-style tokens become rich-text mentions: `<@U123ABC>` (user), `<#C123ABC>` (channel), `<!subteam^S123ABC>` (user group), `<!here>`, `<!channel>`, `<!everyone>` (an optional `|label` after the ID or name is ignored), and `<https://example.com|label>` (link). Text without tokens is stored as plain text, newlines included. A plain `@name` is not looked up.
  - `thread_ts` (string, optional): Parent message timestamp, to draft a thread reply.
  - `broadcast` (boolean, default `false`): Also send the thread reply to the channel when posted. Only used with `thread_ts`.
  - `file_ids` (string, optional): Comma-separated IDs of already uploaded files to attach.
  - `file_paths` (optional array of strings) accepts absolute paths inside allowed directories. See [Drafts with attachments](docs/03-configuration-and-usage.md#drafts-with-attachments) for upload modes, retention and scheduling rules.
  - `date_scheduled` (string, optional): Unix timestamp in seconds. **Slack sends the draft automatically at this time**, so the channel must also be allowed by `SLACK_MCP_ADD_MESSAGE_TOOL` (or `conversations_add_message` must be explicitly enabled).

### 22. drafts_update
Replace the text and destination of an existing draft. Returns the updated draft as a CSV row. The draft is looked up first: every current destination must be allowed by `SLACK_MCP_DRAFTS_TOOL`, and an already scheduled draft can only target a channel allowed by `SLACK_MCP_ADD_MESSAGE_TOOL`.

> **Note:** This tool requires browser session tokens (`xoxc`/`xoxd`). It is not available with standard OAuth (`xoxp`) or bot (`xoxb`) tokens. It is disabled by default; see `SLACK_MCP_DRAFTS_TOOL`.

- **Parameters:**
  - `draft_id` (string, required): `DraftID` from `drafts_list` output.
  - `client_last_updated_ts` (string, required): `LastUpdatedTs` from `drafts_list` output. Padding to Slack's 7-decimal precision is automatic.
  - `channel_id` (string, required): Destination channel ID or `#name`/`@username`.
  - `text` (string, required): New draft text. To keep existing attachments, pass their IDs in `file_ids`. The same Slack-style tokens as in `drafts_create` become mentions. `drafts_list` returns mentions as these tokens, so passing a listed text back keeps them.
  - `thread_ts` (string, optional): Parent message timestamp, to make it a thread reply.
  - `broadcast` (boolean, default `false`): Also send the thread reply to the channel when posted. Only used with `thread_ts`.
  - `file_ids` (string, optional): Comma-separated IDs of already uploaded files to attach.
  - `file_paths` (optional array of strings) accepts absolute paths inside allowed directories. See [Drafts with attachments](docs/03-configuration-and-usage.md#drafts-with-attachments) for upload modes, retention and scheduling rules.

### 23. drafts_delete
Delete a draft. With an allow-all `SLACK_MCP_DRAFTS_TOOL` policy and an explicit `client_last_updated_ts`, the draft is deleted directly. Otherwise it is looked up first, and deletion is refused when the draft is not found, its destination is unknown, or any of its destination channels is not allowed.

> **Note:** This tool requires browser session tokens (`xoxc`/`xoxd`). It is not available with standard OAuth (`xoxp`) or bot (`xoxb`) tokens. It is disabled by default; see `SLACK_MCP_DRAFTS_TOOL`.

- **Parameters:**
  - `draft_id` (string, required): `DraftID` from `drafts_list` output.
  - `client_last_updated_ts` (string, optional): `LastUpdatedTs` from `drafts_list` output. Looked up automatically when omitted.

Draft write tools (`drafts_create`, `drafts_update`, `drafts_delete`) are controlled by `SLACK_MCP_DRAFTS_TOOL`: `true`, `1`, or `yes` enables all channels; a comma-separated list of channel IDs is an allowlist; `!`-prefixed IDs form a denylist. When it is empty, a write tool is only available if listed by exact name in `SLACK_MCP_ENABLED_TOOLS`. Slack keeps one active draft per conversation, so creating a draft replaces any existing draft in the same conversation.


## Resources

The Slack MCP Server exposes two special directory resources for easy access to workspace metadata:

### 1. `slack://<workspace>/channels` — Directory of Channels

Fetches a CSV directory of all channels in the workspace, including public channels, private channels, DMs, and group DMs.

- **URI:** `slack://<workspace>/channels`
- **Format:** `text/csv`
- **Fields:**
  - `id`: Channel ID (e.g., `C1234567890`)
  - `name`: Channel name (e.g., `#general`, `@username_dm`)
  - `topic`: Channel topic (if any)
  - `purpose`: Channel purpose/description
  - `memberCount`: Number of members in the channel

### 2. `slack://<workspace>/users` — Directory of Users

Fetches a CSV directory of all users in the workspace.

- **URI:** `slack://<workspace>/users`
- **Format:** `text/csv`
- **Fields:**
  - `userID`: User ID (e.g., `U1234567890`)
  - `userName`: Slack username (e.g., `john`)
  - `realName`: User’s real name (e.g., `John Doe`)


## Setup guide

[Documentation index](docs/README.md) · [Tool reference](#tools)

- [Authentication Setup](docs/01-authentication-setup.md)
- [Installation](docs/02-installation.md)
- [Configuration and Usage](docs/03-configuration-and-usage.md)

### Environment Variables (Quick Reference)

| Variable                          | Required? | Default                   | Description                                                                                                                                                                                                                                                                               |
|-----------------------------------|-----------|---------------------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `SLACK_MCP_XOXC_TOKEN`            | Yes*      | `nil`                     | Slack browser token (`xoxc-...`)                                                                                                                                                                                                                                                          |
| `SLACK_MCP_XOXD_TOKEN`            | Yes*      | `nil`                     | Slack browser cookie `d` (`xoxd-...`)                                                                                                                                                                                                                                                     |
| `SLACK_MCP_XOXP_TOKEN`            | Yes*      | `nil`                     | User OAuth token (`xoxp-...`) — alternative to xoxc/xoxd                                                                                                                                                                                                                                  |
| `SLACK_MCP_XOXB_TOKEN`            | Yes*      | `nil`                     | Bot token (`xoxb-...`) — alternative to xoxp/xoxc/xoxd. Bot has limited access (invited channels only, no search)                                                                                                                                                                         |
| `SLACK_MCP_PORT`                  | No        | `13080`                   | Port for the MCP server to listen on                                                                                                                                                                                                                                                      |
| `SLACK_MCP_HOST`                  | No        | `127.0.0.1`               | Host for the MCP server to listen on                                                                                                                                                                                                                                                      |
| `SLACK_MCP_API_KEY`               | No        | `nil`                     | Bearer token for SSE and HTTP transports                                                                                                                                                                                                                                                            |
| `SLACK_MCP_PROXY`                 | No        | `nil`                     | Proxy URL for outgoing requests                                                                                                                                                                                                                                                           |
| `SLACK_MCP_USER_AGENT`            | No        | `nil`                     | Custom User-Agent (for Enterprise Slack environments)                                                                                                                                                                                                                                     |
| `SLACK_MCP_CUSTOM_TLS`            | No        | `nil`                     | Send custom TLS-handshake to Slack servers based on `SLACK_MCP_USER_AGENT` or default User-Agent. (for Enterprise Slack environments)                                                                                                                                                     |
| `SLACK_MCP_SERVER_CA`             | No        | `nil`                     | Path to CA certificate                                                                                                                                                                                                                                                                    |
| `SLACK_MCP_SERVER_CA_TOOLKIT`     | No        | `nil`                     | Inject HTTPToolkit CA certificate to root trust-store for MitM debugging                                                                                                                                                                                                                  |
| `SLACK_MCP_SERVER_CA_INSECURE`    | No        | `false`                   | Trust all insecure requests (NOT RECOMMENDED)                                                                                                                                                                                                                                             |
| `SLACK_MCP_DRAFTS_TOOL`           | No        | `nil`                     | Enable draft write tools with true/allowlist/!denylist; empty requires explicit enabled-tools listing. Session auth only; scheduled drafts also require `SLACK_MCP_ADD_MESSAGE_TOOL`. |
| `SLACK_MCP_ADD_MESSAGE_TOOL`      | No        | `nil`                     | Enable message posting via `conversations_add_message` by setting it to `true` for all channels, a comma-separated list of channel IDs to whitelist specific channels, or use `!` before a channel ID to allow all except specified ones. If empty, the tool is only registered when explicitly listed in `SLACK_MCP_ENABLED_TOOLS`. |
| `SLACK_MCP_EDIT_MESSAGE_TOOL` | No | unset | Enable message editing for listed channel IDs (e.g. `C123,D456`), all except `!`-prefixed IDs, or all channels with `true` or `1`. |
| `SLACK_MCP_DELETE_MESSAGE_TOOL` | No | unset | Enable message deletion independently, using the same syntax as editing. |
| `SLACK_MCP_FORWARD_MESSAGE_TOOL`  | No        | `nil`                     | Enable native forwarding via `conversations_forward_message` for `xoxc`/`xoxd` sessions. Set to `true` for all destination channels, a comma-separated destination-channel allowlist, or a `!`-prefixed denylist. If empty, the tool is only registered when explicitly listed in `SLACK_MCP_ENABLED_TOOLS`. |
| `SLACK_MCP_STATUS_TOOL`           | No        | `nil`                     | Enable `users_set_status` to set or clear your own Slack status by setting it to `true`, `1` or `yes`. Works with `xoxc`/`xoxd` sessions; `xoxp` needs the `users.profile:write` scope and `xoxb` cannot set a status. If empty, the tool is only registered when explicitly listed in `SLACK_MCP_ENABLED_TOOLS`. |
| `SLACK_MCP_ADD_MESSAGE_MARK`      | No        | `nil`                     | When `conversations_add_message` is enabled (via `SLACK_MCP_ADD_MESSAGE_TOOL` or `SLACK_MCP_ENABLED_TOOLS`), setting this to `true` will automatically mark sent messages as read.                                                                                                        |
| `SLACK_MCP_ADD_MESSAGE_UNFURLING` | No        | `nil`                     | For messages without `file_paths`, enable Slack link unfurling or set a comma-separated domain whitelist such as `github.com,slack.com`. If text contains whitelisted and unknown domains, unfurling is disabled.                                                |
| `SLACK_MCP_FILES_UPLOAD_TOOL`     | No        | `nil`                     | Enable the `file_paths` parameter: `true`, `1`, or `yes` for `conversations_add_message`, `drafts_create` and `drafts_update`; `drafts` for the two draft tools only. Empty or any other value disables uploads.                                                                                                                   |
| `SLACK_MCP_FILES_UPLOAD_PATHS`    | No        | `nil`                     | Comma-separated absolute directories whose files may be uploaded. Files in nested directories are allowed; resolved paths must remain inside an allowed directory.                                                       |
| `SLACK_MCP_REACTION_TOOL`        | No        | `nil`                     | Enable `reactions_add` and `reactions_remove` tools by setting to `true` for all channels, a comma-separated list of channel IDs to whitelist specific channels, or use `!` before a channel ID to allow all except specified ones. If empty, the tools are only registered when explicitly listed in `SLACK_MCP_ENABLED_TOOLS`. |
| `SLACK_MCP_ATTACHMENT_TOOL`      | No        | `nil`                     | Enable the `attachment_get_data` tool by setting to `true`, `1`, or `yes`. Does not support channel-level restrictions. If empty, the tool is only registered when explicitly listed in `SLACK_MCP_ENABLED_TOOLS`. |
| `SLACK_MCP_MARK_TOOL`             | No        | `nil`                     | Enable the `conversations_mark` tool by setting to `true` or `1`. Disabled by default to prevent accidental marking of messages as read.                                                                                                                                                  |
| `SLACK_MCP_USERS_CACHE`           | No        | `~/Library/Caches/slack-mcp-server/users_cache.json` (macOS)<br>`~/.cache/slack-mcp-server/users_cache.json` (Linux)<br>`%LocalAppData%/slack-mcp-server/users_cache.json` (Windows) | Path to the users cache file. Used to cache Slack user information to avoid repeated API calls on startup. |
| `SLACK_MCP_CHANNELS_CACHE`        | No        | `~/Library/Caches/slack-mcp-server/channels_cache_v2.json` (macOS)<br>`~/.cache/slack-mcp-server/channels_cache_v2.json` (Linux)<br>`%LocalAppData%/slack-mcp-server/channels_cache_v2.json` (Windows) | Path to the channels cache file. Used to cache Slack channel information to avoid repeated API calls on startup. |
| `SLACK_MCP_LOG_LEVEL`             | No        | `info`                    | Log-level for stdout or stderr. Valid values are: `debug`, `info`, `warn`, `error`, `panic` and `fatal`                                                                                                                                                                                   |
| `SLACK_MCP_GOVSLACK`              | No        | `nil`                     | Set to `true` to enable [GovSlack](https://slack.com/solutions/govslack) mode. Routes API calls to `slack-gov.com` endpoints instead of `slack.com` for FedRAMP-compliant government workspaces.                                                                                          |
| `SLACK_MCP_ENABLED_TOOLS`         | No        | `nil`                     | Comma-separated list of tools to register. If empty, all read-only tools and usergroups tools are registered; write tools (`conversations_add_message`, `conversations_edit_message`, `conversations_delete_message`, `conversations_forward_message`, `reactions_add`, `reactions_remove`, `attachment_get_data`, `users_set_status`, `drafts_create`, `drafts_update`, `drafts_delete`) require their specific env var OR must be explicitly listed here. An explicitly listed message tool allows all channels when its own channel policy is empty. Configured channel restrictions still apply. Available tools: `conversations_history`, `conversations_replies`, `conversations_add_message`, `conversations_edit_message`, `conversations_delete_message`, `conversations_forward_message`, `reactions_add`, `reactions_remove`, `attachment_get_data`, `conversations_search_messages`, `conversations_unreads`, `conversations_mark`, `conversations_leave`, `conversations_join`, `channels_list`, `channels_me`, `usergroups_list`, `usergroups_me`, `usergroups_create`, `usergroups_update`, `usergroups_users_update`, `users_search`, `users_set_status`, `saved_list`, `saved_update`, `saved_clear_completed`, `drafts_list`, `drafts_create`, `drafts_update`, `drafts_delete`. |

*You need one of: `xoxp` (user), `xoxb` (bot), or both `xoxc`/`xoxd` tokens for authentication.

### Limitations matrix & Cache

| Users Cache        | Channels Cache     | Limitations                                                                                                                                                                                                                                                                                                                  |
|--------------------|--------------------|------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| :x:                | :x:                | No cache, No LLM context enhancement with user data, tool `channels_list` will be fully not functional. Tools `conversations_*` will have limited capabilities and you won't be able to search messages by `@userHandle` or `#channel-name`, getting messages by `@userHandle` or `#channel-name` won't be available either. |
| :white_check_mark: | :x:                | No channels cache, tool `channels_list` will be fully not functional. Tools `conversations_*` will have limited capabilities and you won't be able to search messages by `@userHandle` or `#channel-name`, getting messages by `@userHandle` or `#channel-name` won't be available either.                                   |
| :white_check_mark: | :white_check_mark: | No limitations, fully functional Slack MCP Server.                                                                                                                                                                                                                                                                           |

### Debugging Tools

```bash
# Run the inspector with stdio transport
npx @modelcontextprotocol/inspector go run ./cmd/slack-mcp-server --transport stdio

# View logs
tail -n 20 -f ~/Library/Logs/Claude/mcp*.log
```


## Security

- Never share API tokens
- Keep .env files secure and private


## License

Licensed under MIT - see [LICENSE](LICENSE) file. This is not an official Slack product.
