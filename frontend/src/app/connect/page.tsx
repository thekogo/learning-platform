import type { Metadata } from "next";

import { ClientTabs } from "@/components/connect/client-tabs";
import { ConnectionIndicator } from "@/components/connect/connection-indicator";
import { DemoControls } from "@/components/connect/demo-controls";
import { Card, PageHeader } from "@/components/ui";
import { MCP_ENDPOINT } from "@/lib/clients";

export const metadata: Metadata = {
  title: "Connect your Agent",
  description:
    "Point your AI client at the platform's MCP server. The indicator on this page tells you the moment it works.",
};

export default function ConnectPage() {
  return (
    <>
      <PageHeader
        eyebrow="Step one"
        title="Connect your Agent"
        description="Your Agent writes the Roadmaps, Milestones and Quizzes; this site keeps track of what you studied and how it went. Nothing appears here until an Agent is attached."
      />

      <div className="space-y-8">
        <ConnectionIndicator />

        <DemoControls />

        <section aria-labelledby="setup-heading">
          <h2 id="setup-heading" className="mb-3 text-sm font-semibold tracking-tight">
            Set up your client
          </h2>
          <ClientTabs />
        </section>

        <section aria-labelledby="trouble-heading" className="grid gap-4 md:grid-cols-2">
          <h2 id="trouble-heading" className="sr-only">
            Troubleshooting
          </h2>

          <Card className="p-5">
            <h3 className="text-sm font-semibold">Nothing has happened yet</h3>
            <ul className="mt-2 space-y-1.5 text-sm leading-relaxed text-muted-foreground">
              <li>
                The indicator only turns green after you approve the browser window your client
                opens. Adding the server is not the same as authorising it.
              </li>
              <li>
                Make sure you signed in there with the same account you are using here.
              </li>
              <li>
                Restart the client after adding the server. Some clients only read their config at
                startup.
              </li>
            </ul>
          </Card>

          <Card className="p-5">
            <h3 className="text-sm font-semibold">Using a different client</h3>
            <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
              Any client that speaks the Model Context Protocol over streamable HTTP will work. Give
              it this endpoint and let it run the OAuth flow:
            </p>
            <p className="mt-3 rounded-lg border border-border bg-muted px-3 py-2 font-mono text-xs break-all">
              {MCP_ENDPOINT}
            </p>
          </Card>
        </section>
      </div>
    </>
  );
}
