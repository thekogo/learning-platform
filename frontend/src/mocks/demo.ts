/**
 * Demo-only escape hatches. Not part of docs/api-contract.md and never reached
 * in live mode — they exist so the Connect page can be shown doing its job
 * without a real Agent on the other end.
 */

import { API_BASE_URL } from "@/lib/env";

export async function simulateAgentConnect(clientName: string): Promise<void> {
  await fetch(`${API_BASE_URL}/__mock__/agent-connect`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ client_name: clientName }),
  });
}

export async function resetDemoState(): Promise<void> {
  await fetch(`${API_BASE_URL}/__mock__/reset`, { method: "POST" });
}
