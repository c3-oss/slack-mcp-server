# Configuration and usage

[Documentation index](README.md)

You can configure the MCP server using command line arguments and environment variables.

## Using Cursor Installer

The MCP server can be installed using the Cursor One-Click method.

Below are prepared configurations:

 - `npx` and `xoxc/xoxd` method: [![Install MCP Server](https://cursor.com/deeplink/mcp-install-light.svg)](cursor://anysphere.cursor-deeplink/mcp/install?name=slack-mcp-server&config=eyJjb21tYW5kIjogIm5weCAteSBAYzMtb3NzL3NsYWNrLW1jcC1zZXJ2ZXJAbGF0ZXN0IC0tdHJhbnNwb3J0IHN0ZGlvIiwiZW52IjogeyJTTEFDS19NQ1BfWE9YQ19UT0tFTiI6ICJ4b3hjLS4uLiIsICJTTEFDS19NQ1BfWE9YRF9UT0tFTiI6ICJ4b3hkLS4uLiJ9LCJkaXNhYmxlZCI6IGZhbHNlLCJhdXRvQXBwcm92ZSI6IFtdfQ%3D%3D)
 - `npx` and `xoxp` method: [![Install MCP Server](https://cursor.com/deeplink/mcp-install-light.svg)](cursor://anysphere.cursor-deeplink/mcp/install?name=slack-mcp-server&config=eyJjb21tYW5kIjogIm5weCAteSBAYzMtb3NzL3NsYWNrLW1jcC1zZXJ2ZXJAbGF0ZXN0IC0tdHJhbnNwb3J0IHN0ZGlvIiwiZW52IjogeyJTTEFDS19NQ1BfWE9YUF9UT0tFTiI6ICJ4b3hwLS4uLiJ9LCJkaXNhYmxlZCI6IGZhbHNlLCJhdXRvQXBwcm92ZSI6IFtdfQ%3D%3D)
 - `npx` and `xoxb` method: [![Install MCP Server](https://cursor.com/deeplink/mcp-install-light.svg)](cursor://anysphere.cursor-deeplink/mcp/install?name=slack-mcp-server&config=eyJjb21tYW5kIjogIm5weCAteSBAYzMtb3NzL3NsYWNrLW1jcC1zZXJ2ZXJAbGF0ZXN0IC0tdHJhbnNwb3J0IHN0ZGlvIiwiZW52IjogeyJTTEFDS19NQ1BfWE9YQl9UT0tFTiI6ICJ4b3hiLS4uLiJ9LCJkaXNhYmxlZCI6IGZhbHNlLCJhdXRvQXBwcm92ZSI6IFtdfQ%3D%3D)

> [!IMPORTANT]
> Remember to replace tokens in the configuration with your own tokens, as they are just examples.

## Using npx

If you have npm installed, this is the fastest way to get started with `slack-mcp-server` on Claude Desktop.

Open your `claude_desktop_config.json` and add the mcp server to the list of `mcpServers`:

> [!WARNING]  
> If you are using Enterprise Slack, you may set `SLACK_MCP_USER_AGENT` environment variable to match your browser's User-Agent string from where you extracted `xoxc` and `xoxd` and enable `SLACK_MCP_CUSTOM_TLS` to enable custom TLS-handshakes to start to look like a real browser. This is required for the server to work properly in some environments with higher security policies.

**Option 1: Using XOXP Token**
``` json
{
  "mcpServers": {
    "slack": {
      "command": "npx",
      "args": [
        "-y",
        "@c3-oss/slack-mcp-server@latest",
        "--transport",
        "stdio"
      ],
      "env": {
        "SLACK_MCP_XOXP_TOKEN": "xoxp-..."
      }
    }
  }
}
```

**Option 2: Using XOXB Token (Bot)**
``` json
{
  "mcpServers": {
    "slack": {
      "command": "npx",
      "args": [
        "-y",
        "@c3-oss/slack-mcp-server@latest",
        "--transport",
        "stdio"
      ],
      "env": {
        "SLACK_MCP_XOXB_TOKEN": "xoxb-..."
      }
    }
  }
}
```

**Option 3: Using XOXC/XOXD Tokens**
``` json
{
  "mcpServers": {
    "slack": {
      "command": "npx",
      "args": [
        "-y",
        "@c3-oss/slack-mcp-server@latest",
        "--transport",
        "stdio"
      ],
      "env": {
        "SLACK_MCP_XOXC_TOKEN": "xoxc-...",
        "SLACK_MCP_XOXD_TOKEN": "xoxd-..."
      }
    }
  }
}
```

<details>
<summary>Or, stdio transport with docker.</summary>

**Option 1: Using XOXP Token**
```json
{
  "mcpServers": {
    "slack": {
      "command": "docker",
      "args": [
        "run",
        "-i",
        "--rm",
        "-e",
        "SLACK_MCP_XOXP_TOKEN",
        "ghcr.io/c3-oss/slack-mcp-server",
        "--transport",
        "stdio"
      ],
      "env": {
        "SLACK_MCP_XOXP_TOKEN": "xoxp-..."
      }
    }
  }
}
```

**Option 2: Using XOXC/XOXD Tokens**
```json
{
  "mcpServers": {
    "slack": {
      "command": "docker",
      "args": [
        "run",
        "-i",
        "--rm",
        "-e",
        "SLACK_MCP_XOXC_TOKEN",
        "-e",
        "SLACK_MCP_XOXD_TOKEN",
        "ghcr.io/c3-oss/slack-mcp-server",
        "--transport",
        "stdio"
      ],
      "env": {
        "SLACK_MCP_XOXC_TOKEN": "xoxc-...",
        "SLACK_MCP_XOXD_TOKEN": "xoxd-..."
      }
    }
  }
}
```

Please see [Docker](#using-docker) for more information.
</details>

## Using npx with `sse` transport:

In case you would like to run it in `sse` mode, then you  should use `mcp-remote` wrapper for Claude Desktop and deploy/expose MCP server somewhere e.g. with `ngrok` or `docker-compose`.

```json
{
  "mcpServers": {
    "slack": {
      "command": "npx",
      "args": [
        "-y",
        "mcp-remote",
        "https://x.y.z.q:3001/sse",
        "--header",
        "Authorization: Bearer ${SLACK_MCP_API_KEY}"
      ],
      "env": {
        "SLACK_MCP_API_KEY": "my-$$e-$ecret"
      }
    }
  }
}
```

<details>
<summary>Or, sse transport for Windows.</summary>

```json
{
  "mcpServers": {
    "slack": {
      "command": "C:\\Progra~1\\nodejs\\npx.cmd",
      "args": [
        "-y",
        "mcp-remote",
        "https://x.y.z.q:3001/sse",
        "--header",
        "Authorization: Bearer ${SLACK_MCP_API_KEY}"
      ],
      "env": {
        "SLACK_MCP_API_KEY": "my-$$e-$ecret"
      }
    }
  }
}
```
</details>

## TLS and Exposing to the Internet

There are several reasons why you might need to setup HTTPS for your SSE.
- `mcp-remote` is capable to handle only https schemes;
- it is generally a good practice to use TLS for any service exposed to the internet;

You could use `ngrok`:

```bash
ngrok http 3001
```

and then use the endpoint `https://903d-xxx-xxxx-xxxx-10b4.ngrok-free.app` for your `mcp-remote` argument.

## Using Docker

For detailed information about all environment variables, see [Environment Variables](https://github.com/c3-oss/slack-mcp-server?tab=readme-ov-file#environment-variables).

```bash
export SLACK_MCP_XOXC_TOKEN=xoxc-...
export SLACK_MCP_XOXD_TOKEN=xoxd-...

docker pull ghcr.io/c3-oss/slack-mcp-server:latest
docker run -i --rm \
  -e SLACK_MCP_XOXC_TOKEN \
  -e SLACK_MCP_XOXD_TOKEN \
  ghcr.io/c3-oss/slack-mcp-server:latest --transport stdio
```

Or, the docker-compose way:

```bash
wget -O docker-compose.yml https://github.com/c3-oss/slack-mcp-server/releases/latest/download/docker-compose.yml
wget -O .env https://github.com/c3-oss/slack-mcp-server/releases/latest/download/default.env.dist
nano .env # Edit .env file with your tokens from step 1 of the setup guide
docker network create app-tier
docker-compose up -d
```

## Console Arguments

| Argument                    | Required ? | Description                                                                                                                                                                                                         |
|-----------------------------|------------|---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `--transport` or `-t`       | Yes        | Select transport for the MCP Server, possible values are: `stdio`, `sse`                                                                                                                                            |
| `--enabled-tools` or `-e`   | No         | Comma-separated list of tools to register. If not set, all tools are registered. Runtime permissions (e.g., `SLACK_MCP_ADD_MESSAGE_TOOL`) are still enforced. Available tools: `conversations_history`, `conversations_replies`, `conversations_add_message`, `conversations_open`, `conversations_edit_message`, `conversations_delete_message`, `conversations_forward_message`, `reactions_add`, `reactions_remove`, `attachment_get_data`, `conversations_search_messages`, `conversations_join`, `conversations_leave`, `conversations_unreads`, `conversations_mark`, `channels_list`, `channels_me`, `usergroups_list`, `usergroups_me`, `usergroups_create`, `usergroups_update`, `usergroups_users_update`, `users_search`, `saved_list`, `saved_update`, `saved_clear_completed`, `drafts_list`, `drafts_create`, `drafts_update`, `drafts_delete`. |

Draft tools (`drafts_list`, `drafts_create`, `drafts_update`, `drafts_delete`) require browser session authentication (`xoxc`/`xoxd`). Use IDs and timestamps from `drafts_list`; the server pads `client_last_updated_ts`. Scheduled drafts are SENT by Slack at the scheduled time and require the destination channel to be allowed by `SLACK_MCP_ADD_MESSAGE_TOOL` (or `conversations_add_message` explicitly enabled). With an allow-all drafts policy and an explicit delete timestamp, `drafts_delete` deletes directly; otherwise it looks up the draft and refuses if missing, the destination is unknown, or the channel is not allowed. `SLACK_MCP_DRAFTS_TOOL` accepts `true`/`1`/`yes`, comma-separated allowlists, or `!` denylists; when empty, write tools require exact-name listing in `SLACK_MCP_ENABLED_TOOLS`.

## Environment Variables

| Variable                          | Required? | Default                   | Description                                                                                                                                                                                                                                                                               |
|-----------------------------------|-----------|---------------------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `SLACK_MCP_XOXC_TOKEN`            | Yes*      | `nil`                     | Slack browser token (`xoxc-...`)                                                                                                                                                                                                                                                          |
| `SLACK_MCP_XOXD_TOKEN`            | Yes*      | `nil`                     | Slack browser cookie `d` (`xoxd-...`)                                                                                                                                                                                                                                                     |
| `SLACK_MCP_XOXP_TOKEN`            | Yes*      | `nil`                     | User OAuth token (`xoxp-...`) — alternative to xoxc/xoxd                                                                                                                                                                                                                                  |
| `SLACK_MCP_PORT`                  | No        | `13080`                   | Port for the MCP server to listen on                                                                                                                                                                                                                                                      |
| `SLACK_MCP_HOST`                  | No        | `127.0.0.1`               | Host for the MCP server to listen on                                                                                                                                                                                                                                                      |
| `SLACK_MCP_API_KEY`           | No        | `nil`                     | Bearer token for SSE and HTTP transports                                                                                                                                                                                                                                                            |
| `SLACK_MCP_PROXY`                 | No        | `nil`                     | Proxy URL for outgoing requests                                                                                                                                                                                                                                                           |
| `SLACK_MCP_USER_AGENT`            | No        | `nil`                     | Custom User-Agent (for Enterprise Slack environments)                                                                                                                                                                                                                                     |
| `SLACK_MCP_CUSTOM_TLS`            | No        | `nil`                     | Send custom TLS-handshake to Slack servers based on `SLACK_MCP_USER_AGENT` or default User-Agent. (for Enterprise Slack environments)                                                                                                                                                     |
| `SLACK_MCP_SERVER_CA`             | No        | `nil`                     | Path to CA certificate                                                                                                                                                                                                                                                                    |
| `SLACK_MCP_SERVER_CA_TOOLKIT`     | No        | `nil`                     | Inject HTTPToolkit CA certificate to root trust-store for MitM debugging                                                                                                                                                                                                                  |
| `SLACK_MCP_SERVER_CA_INSECURE`    | No        | `false`                   | Trust all insecure requests (NOT RECOMMENDED)                                                                                                                                                                                                                                             |
| `SLACK_MCP_DRAFTS_TOOL`           | No        | `nil`                     | Enable draft writes for all channels (`true`/`1`/`yes`), an allowlist, or `!` denylist. Session authentication only; scheduled drafts additionally require the destination to be allowed by `SLACK_MCP_ADD_MESSAGE_TOOL`. Empty means explicit `SLACK_MCP_ENABLED_TOOLS` listing is required. |

| `SLACK_MCP_ADD_MESSAGE_TOOL`      | No        | `nil`                     | Enable message posting via `conversations_add_message` by setting it to `true` for all channels, a comma-separated list of channel IDs to whitelist specific channels, or use `!` before a channel ID to allow all except specified ones. If empty, the tool is only registered when explicitly listed in `SLACK_MCP_ENABLED_TOOLS`. |
| `SLACK_MCP_EDIT_MESSAGE_TOOL` | No | unset | Enable message editing for listed channel IDs (e.g. `C123,D456`), all except `!`-prefixed IDs, or all channels with `true` or `1`. |
| `SLACK_MCP_DELETE_MESSAGE_TOOL` | No | unset | Enable message deletion independently, using the same syntax as editing. |
| `SLACK_MCP_FORWARD_MESSAGE_TOOL`  | No        | `nil`                     | Enable native message forwarding via `conversations_forward_message`. This tool requires `xoxc`/`xoxd` session auth. Set to `true` for all destination channels, a comma-separated destination-channel allowlist, or a `!`-prefixed denylist. If empty, the tool is only registered when explicitly listed in `SLACK_MCP_ENABLED_TOOLS`. |
| `SLACK_MCP_OPEN_CONVERSATION_TOOL` | No        | `nil`                     | Enable `conversations_open`, which opens or resumes a direct message or a group direct message and returns its channel ID. Set to `true`, `1` or `yes`; there are no channel restrictions. If empty, the tool is only registered when explicitly listed in `SLACK_MCP_ENABLED_TOOLS`. It is not needed to send to a person: see [Sending to a person without a direct message](#sending-to-a-person-without-a-direct-message). |
| `SLACK_MCP_ADD_MESSAGE_MARK`      | No        | `nil`                     | When `conversations_add_message` is enabled (via `SLACK_MCP_ADD_MESSAGE_TOOL` or `SLACK_MCP_ENABLED_TOOLS`), setting this to `true` will automatically mark sent messages as read.                                                                                                        |
| `SLACK_MCP_ADD_MESSAGE_UNFURLING` | No        | `nil`                     | For messages without `file_paths`, enable Slack link unfurling or set a comma-separated domain whitelist such as `github.com,slack.com`. If text contains whitelisted and unknown domains, unfurling is disabled.                                                |
| `SLACK_MCP_FILES_UPLOAD_TOOL`     | No        | `nil`                     | Enable the `file_paths` parameter: `true`, `1`, or `yes` for `conversations_add_message`, `drafts_create` and `drafts_update`; `drafts` for the two draft tools only. Empty or any other value disables uploads.                                                                                                                   |
| `SLACK_MCP_FILES_UPLOAD_PATHS`    | No        | `nil`                     | Comma-separated absolute directories whose files may be uploaded. Files in nested directories are allowed; resolved paths must remain inside an allowed directory.                                                       |
| `SLACK_MCP_USERS_CACHE`           | No        | `.users_cache.json`       | Path to the users cache file. Used to cache Slack user information to avoid repeated API calls on startup.                                                                                                                                                                                |
| `SLACK_MCP_CHANNELS_CACHE`        | No        | `.channels_cache_v2.json` | Path to the channels cache file. Used to cache Slack channel information to avoid repeated API calls on startup.                                                                                                                                                                          |
| `SLACK_MCP_CACHE_TTL`             | No        | `24h`                     | Cache time-to-live. Supports duration format (`24h`, `30m`) or seconds (`3600`). Set to `0` to disable TTL (cache forever). When the cache expires, stale data is served immediately while a background refresh fetches fresh data.                                                       |
| `SLACK_MCP_MIN_REFRESH_INTERVAL`  | No        | `30s`                     | Minimum interval between forced cache refreshes. Prevents API abuse from repeated force-refresh requests. Supports duration format (`30s`, `1m`) or seconds (`60`). Set to `0` to disable rate limiting.                                                                                  |
| `SLACK_MCP_LOG_LEVEL`             | No        | `info`                    | Log-level for stdout or stderr. Valid values are: `debug`, `info`, `warn`, `error`, `panic` and `fatal`                                                                                                                                                                                   |
| `SLACK_MCP_ENABLED_TOOLS`         | No        | `nil`                     | Comma-separated list of tools to register. If empty, all read-only tools and usergroups tools are registered; write tools (`conversations_add_message`, `conversations_open`, `conversations_edit_message`, `conversations_delete_message`, `conversations_forward_message`, `reactions_add`, `reactions_remove`, `attachment_get_data`, `drafts_create`, `drafts_update`, `drafts_delete`) require their specific env var to be set OR must be explicitly listed here. An explicitly listed message tool allows all channels when its own channel policy is empty. Configured channel restrictions still apply. Available tools: `conversations_history`, `conversations_replies`, `conversations_add_message`, `conversations_open`, `conversations_edit_message`, `conversations_delete_message`, `conversations_forward_message`, `reactions_add`, `reactions_remove`, `attachment_get_data`, `conversations_search_messages`, `conversations_join`, `conversations_leave`, `conversations_unreads`, `conversations_mark`, `channels_list`, `channels_me`, `usergroups_list`, `usergroups_me`, `usergroups_create`, `usergroups_update`, `usergroups_users_update`, `users_search`, `saved_list`, `saved_update`, `saved_clear_completed`, `drafts_list`, `drafts_create`, `drafts_update`, `drafts_delete`. |

## Tool Registration and Permissions

### Overview

Tools are controlled at two levels:
- **Registration** (`SLACK_MCP_ENABLED_TOOLS`) — determines which tools are visible to MCP clients
- **Runtime permissions** (tool-specific env vars like `SLACK_MCP_ADD_MESSAGE_TOOL`) — channel restrictions for write tools

Write tools (`conversations_add_message`, `conversations_open`, `conversations_edit_message`, `conversations_delete_message`, `conversations_forward_message`, `reactions_add`, `reactions_remove`, `attachment_get_data`) are **not registered by default** to prevent accidental exposure. To enable them, you must either:
1. Set their specific environment variable (e.g., `SLACK_MCP_ADD_MESSAGE_TOOL`), or
2. Explicitly list them in `SLACK_MCP_ENABLED_TOOLS`

Usergroups tools (`usergroups_list`, `usergroups_me`, `usergroups_create`, `usergroups_update`, `usergroups_users_update`) are **registered by default**. They require appropriate OAuth scopes (`usergroups:read` for read operations, `usergroups:write` for write operations).

### Examples

**Example 1: Read-only mode (default)**

By default, only read-only tools are available. No write tools are registered.

```json
{
  "env": {
    "SLACK_MCP_XOXP_TOKEN": "xoxp-..."
  }
}
```

**Example 2: Enable messaging to specific channels**

Use `SLACK_MCP_ADD_MESSAGE_TOOL` to enable messaging with channel restrictions:

```json
{
  "env": {
    "SLACK_MCP_XOXP_TOKEN": "xoxp-...",
    "SLACK_MCP_ADD_MESSAGE_TOOL": "C123456789,C987654321"
  }
}
```

**Example 3: Enable file uploads from allowed directories**

Enable uploads on the existing message tool and list the directories that contain uploadable files:

```json
{
  "env": {
    "SLACK_MCP_ADD_MESSAGE_TOOL": "C123456789",
    "SLACK_MCP_FILES_UPLOAD_TOOL": "true",
    "SLACK_MCP_FILES_UPLOAD_PATHS": "/absolute/reports,/absolute/exports"
  }
}
```

For a draft-only configuration, see [Drafts with attachments](#drafts-with-attachments).

**Example 4: Enable native message forwarding**

Native forwarding requires browser-session authentication. The tool accepts either a Slack permalink or an explicit source channel and timestamp, then posts Slack's embedded forward card without leaving the permalink in the message text.

```json
{
  "env": {
    "SLACK_MCP_XOXC_TOKEN": "xoxc-...",
    "SLACK_MCP_XOXD_TOKEN": "xoxd-...",
    "SLACK_MCP_FORWARD_MESSAGE_TOOL": "C123456789,C987654321"
  }
}
```

**Example 5: Enable messaging without channel restrictions**

Use `SLACK_MCP_ENABLED_TOOLS` to register write tools without restrictions:

```json
{
  "env": {
    "SLACK_MCP_XOXP_TOKEN": "xoxp-...",
    "SLACK_MCP_ENABLED_TOOLS": "conversations_history,conversations_add_message,reactions_add"
  }
}
```

**Example 6: Minimal read-only setup**

Expose only specific tools:

```json
{
  "env": {
    "SLACK_MCP_XOXP_TOKEN": "xoxp-...",
    "SLACK_MCP_ENABLED_TOOLS": "channels_list,conversations_history"
  }
}
```

### Behavior Matrix

| `ENABLED_TOOLS` | Tool-specific env var | Write tool registered? | Channel restrictions |
|-----------------|----------------------|------------------------|---------------------|
| empty/not set   | not set              | No                     | N/A                 |
| empty/not set   | `true`               | Yes                    | None                |
| empty/not set   | `C123,C456`          | Yes                    | Only listed channels |
| includes tool   | not set              | Yes                    | None                |
| includes tool   | `C123,C456`          | Yes                    | Only listed channels |
| excludes tool   | any                  | No                     | N/A                 |

## Sending to a person without a direct message

`conversations_add_message`, `drafts_create` and `drafts_update` accept `@username` or a user ID (`U…`, `W…`) as `channel_id`. When the channels cache has no direct message with that person yet, the server calls `conversations.open` for that one user, uses the channel ID Slack returns and adds the conversation to the cache, so the next call finds it. Without this a first message to `@username` fails with `channel "@username" not found`.

- The fallback needs no extra setting. It is part of sending, which the caller has already enabled with `SLACK_MCP_ADD_MESSAGE_TOOL` or `SLACK_MCP_DRAFTS_TOOL`. `SLACK_MCP_OPEN_CONVERSATION_TOOL` only controls the `conversations_open` tool.
- The channel policy applies to the resolved channel ID. A channel allowlist cannot name a direct message that does not exist yet, so under an allowlist the server opens nothing and a person without a cached direct message is refused. A `!` denylist still lets new direct messages through.
- A user ID that is itself named in the policy keeps its old result: a `!`-denied ID is refused without opening anything, and an ID in an allowlist is sent as given.
- Only the sending tools open a conversation. Reading tools (`conversations_history`, `conversations_replies`, search and the like), edit, delete and reactions never do.
- `@username` is the Slack username as `users_search` returns it. A user ID that cannot be opened, for example because the token lacks the `im:write` scope, is sent to Slack unchanged, as before. An `@username` that cannot be opened is an error.
- To start a group direct message, or to get the channel ID first, use `conversations_open`.

## Drafts with attachments

To prepare a draft for review, enable draft writes for its destination and choose a directory on the server. Replace the sample channel and path with your own values.

```sh
export SLACK_MCP_DRAFTS_TOOL=C123ABC
export SLACK_MCP_FILES_UPLOAD_TOOL=drafts
export SLACK_MCP_FILES_UPLOAD_PATHS=/absolute/reports
```

| Upload mode | Message uploads | Draft uploads |
| --- | --- | --- |
| Unset, `false` or unrecognized | No | No |
| `drafts` | No | Yes |
| `true`, `1` or `yes` | Yes | Yes |

Since v1.10.0, existing installations using `true`, `1` or `yes` also allow uploads on enabled draft tools. In `drafts` mode, scheduled drafts cannot include `file_paths` or `file_ids` because Slack sends them automatically.

Pass these arguments to `drafts_create` to attach a private file and mention a teammate.

```json
{
  "channel_id": "C123ABC",
  "text": "Please review the report, <@U123ABC>.",
  "file_paths": ["/absolute/reports/summary.pdf"]
}
```

Use `drafts_list` before editing. Pass `DraftID` and `LastUpdatedTs` as `draft_id` and `client_last_updated_ts` to `drafts_update` along with the destination and text. Keep the mention tokens in the text. For labeled links the CSV shows only the label, so supply the URL again to preserve the link.

Updating replaces all attachments. Pass the comma-separated `FileIDs` as `file_ids` to keep them. New uploads follow those IDs. Files stay private until the draft is sent. If a draft write fails after upload, a private file may remain unattached. Retrying uploads the file again.
