export const statuses = ["pending", "in_progress", "completed", "failed", "cancelled"] as const;
export type TaskStatus = (typeof statuses)[number];
export interface Project {
  id: string;
  name: string;
  description: string;
  status: string;
  created_at: string;
  updated_at: string;
}
export interface Task {
  id: string;
  project_id: string;
  title: string;
  description: string;
  assigned_agent: string;
  status: TaskStatus;
}
export interface ConceptInput {
  id: string;
  objective: string;
  context: string;
  constraints: string[];
}
export interface Concept {
  title: string;
  genre: string;
  core_gameplay_loop: string[];
  target_audience: string;
  unique_hook: string;
  mechanics: { name: string; description: string }[];
  progression: string;
  target_session_minutes: number;
  development_complexity: string;
}
export interface Score { score: number; reasoning: string }
export interface Evaluation {
  model: string;
  originality: Score;
  feasibility: Score;
  engagement: Score;
  completeness: Score;
  average: number;
  decision: "passed" | "revision_required";
  revision_guidance: string[];
}
export interface ConceptResult {
  task_id: string;
  agent: string;
  status: string;
  model: string;
  output: Concept;
  evaluation_id: string;
  evaluation: Evaluation;
}
export interface EvaluationRecord {
  id: string;
  task: ConceptInput;
  concept: Concept;
  concept_model: string;
  evaluation: Evaluation;
  created_at: string;
}

async function request<T>(path: string, method = "GET", body?: unknown, signal?: AbortSignal): Promise<T> {
  let response: Response;
  try {
    response = await fetch(`/api${path}`, {
      method, signal,
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (error) {
    if (signal?.aborted) throw error;
    throw new Error("Cannot reach the studio API. Check that the orchestrator and dashboard proxy are running.");
  }
  if (!response.ok) {
    const text = await response.text();
    let message = `Request failed (HTTP ${response.status}). Check the orchestrator and dashboard terminal logs.`;
    try {
      const payload: unknown = JSON.parse(text);
      if (typeof payload === "object" && payload !== null && "error" in payload && typeof payload.error === "string") message = payload.error;
    } catch { /* Proxy errors may not be JSON. */ }
    throw new Error(message);
  }
  return response.json() as Promise<T>;
}

export const api = {
  health: () => request<{ status: string }>("/health"),
  projects: () => request<Project[] | null>("/projects").then(items => items ?? []),
  project: (id: string, signal?: AbortSignal) => request<Project>(`/projects/${encodeURIComponent(id)}`, "GET", undefined, signal),
  createProject: (name: string, description: string) => request<Project>("/projects", "POST", { name, description }),
  tasks: (id: string, signal?: AbortSignal) => request<Task[] | null>(`/projects/${encodeURIComponent(id)}/tasks`, "GET", undefined, signal).then(items => items ?? []),
  createTask: (id: string, title: string, description: string) => request<Task>(`/projects/${encodeURIComponent(id)}/tasks`, "POST", { title, description }),
  updateTask: (id: string, status: TaskStatus) => request<Task>(`/tasks/${encodeURIComponent(id)}`, "PATCH", { status }),
  generate: (input: ConceptInput) => request<ConceptResult>("/concepts", "POST", input),
  evaluation: (id: string) => request<EvaluationRecord>(`/concept-evaluations/${encodeURIComponent(id)}`),
};
