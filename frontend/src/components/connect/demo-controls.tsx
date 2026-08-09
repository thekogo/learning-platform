"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";

import { CLIENT_GUIDES } from "@/lib/clients";
import { IS_MOCK } from "@/lib/env";
import { Button, Spinner } from "@/components/ui";

/**
 * Mock mode only. Fakes the one event the Connect page exists to detect, so the
 * transition can be seen without installing anything.
 */
export function DemoControls() {
  const queryClient = useQueryClient();
  const [busy, setBusy] = useState<"connect" | "reset" | null>(null);
  const [client, setClient] = useState(CLIENT_GUIDES[0].name);

  if (!IS_MOCK) return null;

  async function run(action: "connect" | "reset") {
    setBusy(action);
    try {
      const { resetDemoState, simulateAgentConnect } = await import("@/mocks/demo");
      if (action === "connect") await simulateAgentConnect(client);
      else await resetDemoState();
      await queryClient.invalidateQueries();
    } finally {
      setBusy(null);
    }
  }

  return (
    <aside className="rounded-xl border border-dashed border-warning/50 bg-warning-soft/60 p-4">
      <h2 className="text-sm font-semibold text-warning">Demo controls</h2>
      <p className="mt-1 text-xs leading-relaxed text-foreground/75">
        There is no backend yet. These fake the events the real one will send, so the live
        indicator and the empty states can be seen working.
      </p>

      <div className="mt-3 flex flex-wrap items-end gap-3">
        <div>
          <label htmlFor="demo-client" className="block text-xs font-medium text-foreground/80">
            Connect as
          </label>
          <select
            id="demo-client"
            value={client}
            onChange={(event) => setClient(event.target.value)}
            className="mt-1 rounded-lg border border-input bg-card px-2.5 py-1.5 text-sm"
          >
            {CLIENT_GUIDES.map((guide) => (
              <option key={guide.id} value={guide.name}>
                {guide.name}
              </option>
            ))}
          </select>
        </div>

        <Button variant="primary" onClick={() => void run("connect")} disabled={busy !== null}>
          {busy === "connect" ? <Spinner /> : null}
          Simulate an Agent connecting
        </Button>

        <Button variant="ghost" onClick={() => void run("reset")} disabled={busy !== null}>
          {busy === "reset" ? <Spinner /> : null}
          Reset demo account
        </Button>
      </div>
    </aside>
  );
}
