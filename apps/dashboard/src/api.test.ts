import { afterEach, expect, it, vi } from "vitest";
import { api } from "./api";

afterEach(() => vi.unstubAllGlobals());

it("normalises null project and task lists from Go", async () => {
  vi.stubGlobal("fetch", vi.fn().mockImplementation(() => Promise.resolve(new Response("null"))));
  expect(await api.projects()).toEqual([]);
  expect(await api.tasks("project")).toEqual([]);
});

it("preserves backend error messages including busy and timeout responses", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response('{"error":"Concept designer is busy"}', { status: 429 })));
  await expect(api.generate({ id: "x", objective: "Puzzle", context: "", constraints: [] })).rejects.toThrow("Concept designer is busy");
});

it("handles non-JSON proxy failures and network errors explicitly", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("Bad gateway", { status: 502 })));
  await expect(api.projects()).rejects.toThrow("HTTP 502");
  vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("fetch failed")));
  await expect(api.projects()).rejects.toThrow("Cannot reach the studio API");
});

it("sends the task status update to the existing endpoint", async () => {
  const fetch = vi.fn().mockResolvedValue(new Response('{"id":"task"}'));
  vi.stubGlobal("fetch", fetch);
  await api.updateTask("task", "completed");
  expect(fetch).toHaveBeenCalledWith("/api/tasks/task", expect.objectContaining({ method: "PATCH", body: '{"status":"completed"}' }));
});
