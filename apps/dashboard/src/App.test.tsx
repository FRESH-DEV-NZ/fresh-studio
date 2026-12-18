import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import App from "./App";
import { api, type ConceptResult, type Project, type Task } from "./api";

const project: Project = { id: "p1", name: "Gravity Garden", description: "A puzzle game", status: "planning", created_at: "2026-12-18T10:00:00Z", updated_at: "2026-12-18T10:00:00Z" };
const task: Task = { id: "t1", project_id: "p1", title: "Design levels", description: "Three levels", assigned_agent: "", status: "pending" };
const score = { score: 6, reasoning: "Needs more detail" };
const result: ConceptResult = {
  task_id: "input", agent: "concept_designer", status: "completed", model: "local-model", evaluation_id: "e1",
  output: { title: "Living Garden", genre: "Puzzle", unique_hook: "Plants react to gravity", core_gameplay_loop: ["Rotate", "Grow"], target_audience: "Puzzle players", mechanics: [{ name: "Rotate", description: "Rotate the garden" }], progression: "New plants", target_session_minutes: 5, development_complexity: "Low" },
  evaluation: { model: "local-model", originality: score, feasibility: score, engagement: score, completeness: score, average: 6, decision: "revision_required", revision_guidance: ["Clarify progression"] },
};

beforeEach(() => {
  vi.spyOn(api, "health").mockResolvedValue({ status: "healthy" });
  vi.spyOn(api, "projects").mockResolvedValue([]);
});
afterEach(() => vi.restoreAllMocks());

describe("dashboard", () => {
  it("creates a project and task and updates progress", async () => {
    const user = userEvent.setup();
    vi.spyOn(api, "createProject").mockResolvedValue(project);
    vi.spyOn(api, "project").mockResolvedValue(project);
    vi.spyOn(api, "tasks").mockResolvedValue([]);
    vi.spyOn(api, "createTask").mockResolvedValue(task);
    vi.spyOn(api, "updateTask").mockResolvedValue({ ...task, status: "completed" });
    render(<App />);
    expect(await screen.findByText("A fresh start")).toBeInTheDocument();
    await user.type(screen.getByLabelText("Project name"), "Gravity Garden");
    await user.type(screen.getByLabelText("Description"), "A puzzle game");
    await user.click(screen.getByRole("button", { name: "Create project" }));
    await screen.findByRole("heading", { name: "Add a task" });
    expect(api.createProject).toHaveBeenCalledWith("Gravity Garden", "A puzzle game");
    await user.type(screen.getByLabelText("Task title"), "Design levels");
    await user.type(screen.getByLabelText("Task description"), "Three levels");
    await user.click(screen.getByRole("button", { name: "Add task" }));
    await screen.findByRole("heading", { name: "Design levels" });
    await user.selectOptions(screen.getByLabelText("Status for Design levels"), "completed");
    expect(await screen.findByText("1 / 1 tasks completed")).toBeInTheDocument();
    expect(api.updateTask).toHaveBeenCalledWith("t1", "completed");
  });

  it("keeps concept requests alive across navigation and displays revision guidance", async () => {
    const user = userEvent.setup();
    let resolve!: (value: ConceptResult) => void;
    vi.spyOn(api, "generate").mockReturnValue(new Promise(done => { resolve = done; }));
    render(<App />);
    await user.click(screen.getByRole("button", { name: "Concept lab" }));
    await user.type(screen.getByLabelText("Objective"), "Design a puzzle");
    await user.type(screen.getByLabelText(/Constraints/), "Keyboard\nSmall scope");
    await user.click(screen.getByRole("button", { name: "Generate concept" }));
    expect(api.generate).toHaveBeenCalledWith(expect.objectContaining({ objective: "Design a puzzle", constraints: ["Keyboard", "Small scope"] }));
    await user.click(screen.getByRole("button", { name: "Studio activity" }));
    expect(screen.getByLabelText("Concept workflow in progress")).toBeInTheDocument();
    resolve(result);
    await waitFor(() => expect(screen.queryByLabelText("Concept workflow in progress")).not.toBeInTheDocument());
    await user.click(screen.getByRole("button", { name: "Concept lab" }));
    expect(screen.getByRole("heading", { name: "Living Garden" })).toBeVisible();
    expect(screen.getByText("Clarify progression")).toBeVisible();
    expect(screen.getByText("revision required")).toBeVisible();
    expect(screen.getByText("e1")).toBeVisible();
  });

  it("loads saved evaluations and reports missing records", async () => {
    const user = userEvent.setup();
    vi.spyOn(api, "evaluation").mockRejectedValueOnce(new Error("Concept evaluation not found")).mockResolvedValueOnce({
      id: "e1", task: { id: "input", objective: "Puzzle", context: "", constraints: [] },
      concept: result.output, concept_model: result.model, evaluation: result.evaluation, created_at: "2026-12-18T10:00:00Z",
    });
    render(<App />);
    await user.click(screen.getByRole("button", { name: "Concept lab" }));
    await user.type(screen.getByLabelText("Evaluation ID"), "e1");
    await user.click(screen.getByRole("button", { name: "Open evaluation" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Concept evaluation not found");
    await user.click(screen.getByRole("button", { name: "Open evaluation" }));
    expect(await screen.findByRole("heading", { name: "Living Garden" })).toBeVisible();
  });

  it("surfaces API errors without inventing success", async () => {
    const user = userEvent.setup();
    vi.mocked(api.projects).mockRejectedValue(new Error("Database unavailable"));
    vi.spyOn(api, "generate").mockRejectedValue(new Error("Concept designer is busy"));
    render(<App />);
    expect(await screen.findByRole("alert")).toHaveTextContent("Database unavailable");
    await user.click(screen.getByRole("button", { name: "Concept lab" }));
    await user.type(screen.getByLabelText("Objective"), "Design a puzzle");
    await user.click(screen.getByRole("button", { name: "Generate concept" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Concept designer is busy");
    expect(screen.queryByRole("heading", { name: "Living Garden" })).not.toBeInTheDocument();
  });
});
