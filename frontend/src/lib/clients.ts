import { MCP_SERVER_NAME, MCP_URL } from "./env";

/**
 * How each supported client is pointed at the MCP server.
 *
 * Every entry carries one complete, copyable thing — no "…" and no placeholder
 * the Learner has to work out. Phase-0 tested Claude Code only; the other two
 * are marked so the page does not promise more than was verified.
 */

export interface ClientGuide {
  id: string;
  /** The value `/api/connection-status` is expected to report for this client. */
  name: string;
  tagline: string;
  snippetLabel: string;
  snippet: string;
  steps: string[];
  note?: string;
  verified: boolean;
}

export const CLIENT_GUIDES: ClientGuide[] = [
  {
    id: "claude-code",
    name: "Claude Code",
    tagline: "One command in your terminal, then authorise in the CLI.",
    snippetLabel: "Terminal",
    snippet: `claude mcp add --transport http ${MCP_SERVER_NAME} ${MCP_URL}`,
    steps: [
      "Run the command above in any terminal.",
      "Start Claude Code and run /mcp — it will open a browser window to authorise this account.",
      "Approve access. The indicator on this page turns green by itself.",
    ],
    note: "Verified against Claude Code 2.1.226 during Phase 0.",
    verified: true,
  },
  {
    id: "claude-desktop",
    name: "Claude Desktop",
    tagline: "Add it as a custom connector — no config file to edit.",
    snippetLabel: "Connector URL",
    snippet: MCP_URL,
    steps: [
      "Open Claude Desktop, then Settings → Connectors.",
      "Choose Add custom connector and paste the URL above.",
      "Sign in when the browser window opens, and approve access.",
    ],
    note: "Not yet verified end to end — Claude Desktop was untested in Phase 0.",
    verified: false,
  },
  {
    id: "cursor",
    name: "Cursor",
    tagline: "One block in your MCP config file.",
    snippetLabel: "~/.cursor/mcp.json",
    snippet: `{
  "mcpServers": {
    "${MCP_SERVER_NAME}": {
      "url": "${MCP_URL}"
    }
  }
}`,
    steps: [
      "Open Cursor Settings → MCP → Add new MCP server, or edit ~/.cursor/mcp.json directly.",
      "Paste the block above. If the file already has mcpServers, add the inner entry to it.",
      "Reload Cursor and authorise in the browser window it opens.",
    ],
    note: "Not yet verified end to end — Cursor was untested in Phase 0.",
    verified: false,
  },
];

export const MCP_ENDPOINT = MCP_URL;
