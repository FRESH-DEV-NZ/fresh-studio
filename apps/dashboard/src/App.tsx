import { useEffect, useRef, useState, type FormEvent } from "react";
import { api, statuses, type Concept, type Evaluation, type Project, type Task, type TaskStatus } from "./api";

function message(error: unknown) { return error instanceof Error ? error.message : "An unexpected error occurred."; }
function label(value: string) { return value.replaceAll("_", " "); }
function ErrorNotice({ error }: { error: string }) { return error ? <p className="notice error" role="alert">{error}</p> : null; }
type Activity = { id: number; text: string; time: string };
type View = "projects" | "concepts" | "activity";

export default function App() {
  const [view, setView] = useState<View>("projects");
  const [health, setHealth] = useState("Checking connection");
  const [healthError, setHealthError] = useState("");
  const [events, setEvents] = useState<Activity[]>([]);
  const sequence = useRef(0);
  const [runState, setRunState] = useState("Idle");
  const [result, setResult] = useState<{ concept: Concept; evaluation: Evaluation; id: string; model: string } | null>(null);
  const [generating, setGenerating] = useState(false);
  const [generationError, setGenerationError] = useState("");

  function record(text: string) {
    const event = { id: ++sequence.current, text, time: new Date().toLocaleTimeString() };
    setEvents(previous => [event, ...previous].slice(0, 100));
  }
  async function checkHealth() {
    setHealthError("");
    setHealth("Checking connection");
    try {
      const response = await api.health();
      setHealth(response.status === "healthy" ? "API connected" : `API status: ${response.status}`);
    } catch (error) { setHealth("API unavailable"); setHealthError(message(error)); }
  }
  useEffect(() => { void checkHealth(); }, []);

  async function generate(input: Parameters<typeof api.generate>[0]) {
    setGenerating(true); setGenerationError(""); setResult(null);
    setRunState("Generating and evaluating");
    record("Concept generation and evaluation requested.");
    try {
      const response = await api.generate(input);
      setResult({ concept: response.output, evaluation: response.evaluation, id: response.evaluation_id, model: response.model });
      setRunState(response.evaluation.decision === "passed" ? "Passed" : "Revision required");
      record(`Concept workflow finished: ${label(response.evaluation.decision)}. Model: ${response.model}.`);
    } catch (error) {
      const text = message(error);
      setGenerationError(text); setRunState("Failed"); record(`Concept workflow failed: ${text}`);
    } finally { setGenerating(false); }
  }
  return <div className="shell">
    <aside className="sidebar">
      <a className="brand" href="#projects" onClick={() => setView("projects")}><span className="brand-icon">F</span> fresh<span>studio</span></a>
      <p className="eyebrow">YOUR LOCAL GAME STUDIO</p>
      <nav aria-label="Studio">
        {(["projects", "concepts", "activity"] as const).map(item => <button key={item} aria-current={view === item ? "page" : undefined} onClick={() => setView(item)}>{item === "projects" ? "Projects" : item === "concepts" ? "Concept lab" : "Studio activity"}</button>)}
      </nav>
      <div className="sidebar-bottom"><span className="dot" /> Local-first workspace<p>Powered by your Ollama models.<br />No cloud inference.</p></div>
    </aside>
    <main>
      <header className="topbar"><span>Workspace / {view === "concepts" ? "Concept lab" : label(view)}</span><button className="connection" onClick={() => void checkHealth()} title="Check API connection">{health}</button></header>
      <ErrorNotice error={healthError} />
      {view === "projects" && <Projects record={record} />}
      <div hidden={view !== "concepts"}><ConceptLab generate={generate} generating={generating} error={generationError} result={result} setResult={setResult} record={record} /></div>
      {view === "activity" && <>
        <PageHeading eyebrow="STUDIO OPERATIONS" title="Studio activity" description="Actions observed in this browser session. This is not a server-wide agent log." />
        <section className="panel"><h2>Concept workflow</h2><p className="badge">{runState}</p><p>The API returns generation and evaluation together. Individual agent stages, token progress, and remote jobs are not exposed.</p>{generating && <progress aria-label="Concept workflow in progress" />}</section>
        <section className="panel"><h2>Session activity</h2>{events.length === 0 ? <p className="muted">No activity yet. Create a project or generate a concept to get started.</p> : <ol className="activity">{events.map(event => <li key={event.id}><time>{event.time}</time><span>{event.text}</span></li>)}</ol>}</section>
      </>}
    </main>
  </div>;
}

function PageHeading({ eyebrow, title, description }: { eyebrow: string; title: string; description: string }) {
  return <div className="page-heading"><p className="eyebrow">{eyebrow}</p><h1>{title}</h1><p>{description}</p></div>;
}

function Projects({ record }: { record: (text: string) => void }) {
  const [projects, setProjects] = useState<Project[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [selected, setSelected] = useState("");
  const [saving, setSaving] = useState(false);
  async function load() {
    setLoading(true); setError("");
    try { setProjects(await api.projects()); } catch (error) { setError(message(error)); }
    finally { setLoading(false); }
  }
  useEffect(() => { void load(); }, []);
  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    setSaving(true); setError("");
    try {
      const project = await api.createProject(String(data.get("name")).trim(), String(data.get("description")).trim());
      setProjects(previous => [project, ...previous]); setSelected(project.id); form.reset();
      record(`Project created: ${project.name}.`);
    } catch (error) { setError(message(error)); } finally { setSaving(false); }
  }
  return <>
    <PageHeading eyebrow="BUILD SOMETHING PLAYABLE" title="Your projects" description="A home for your next game idea. Organise the work, then bring the concept to life." />
    <div className="section-title"><h2>Project workspace <span className="count">{projects.length}</span></h2><button className="secondary" disabled={loading} onClick={() => void load()}>Refresh projects</button></div>
    <ErrorNotice error={error} />
    <div className="workspace-grid">
      <section>
        {loading ? <p role="status">Loading projects...</p> : projects.length === 0 ? !error && <div className="panel empty"><h2>A fresh start</h2><p>Create your first project to organise tasks for your game.</p></div> : <div className="project-grid">{projects.map(project => <button className={`project-card ${selected === project.id ? "selected" : ""}`} key={project.id} onClick={() => setSelected(project.id)} aria-pressed={selected === project.id}><span className="project-mark">{project.name.charAt(0).toUpperCase()}</span><span className="badge">{label(project.status)}</span><h3>{project.name}</h3><p>{project.description || "No description yet."}</p><small>Created {new Date(project.created_at).toLocaleDateString()}</small></button>)}</div>}
      </section>
      <form className="panel" onSubmit={event => void create(event)}><h2>New project</h2><label>Project name<input name="name" required maxLength={200} placeholder="e.g. Gravity Garden" /></label><label>Description<textarea name="description" rows={3} placeholder="What's the idea?" /></label><button disabled={saving || loading}>{saving ? "Creating..." : "Create project"}</button></form>
    </div>
    {selected && <ProjectDetails key={selected} id={selected} record={record} />}
  </>;
}

function ProjectDetails({ id, record }: { id: string; record: (text: string) => void }) {
  const [project, setProject] = useState<Project | null>(null);
  const [tasks, setTasks] = useState<Task[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [refresh, setRefresh] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setLoading(true); setError("");
    Promise.all([api.project(id, controller.signal), api.tasks(id, controller.signal)])
      .then(([project, tasks]) => { if (!controller.signal.aborted) { setProject(project); setTasks(tasks); } })
      .catch(error => { if (!controller.signal.aborted) setError(message(error)); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [id, refresh]);
  async function create(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    setBusy(true); setError("");
    try {
      const task = await api.createTask(id, String(data.get("title")).trim(), String(data.get("description")).trim());
      setTasks(previous => [task, ...previous]); form.reset(); record(`Task created: ${task.title}.`);
    } catch (error) { setError(message(error)); } finally { setBusy(false); }
  }
  async function update(task: Task, status: TaskStatus) {
    setBusy(true); setError("");
    try {
      const updated = await api.updateTask(task.id, status);
      setTasks(previous => previous.map(item => item.id === updated.id ? updated : item));
      record(`Task "${task.title}" marked ${label(status)}.`);
    } catch (error) { setError(message(error)); } finally { setBusy(false); }
  }
  const completed = tasks.filter(task => task.status === "completed").length;
  return <section className="panel project-detail">
    <div className="section-title"><h2>{project?.name ?? "Project details"}</h2><button className="secondary" disabled={loading || busy} onClick={() => setRefresh(value => value + 1)}>Refresh tasks</button></div>
    <ErrorNotice error={error} />
    {loading ? <p role="status">Loading project tasks...</p> : project && <>
      <p>{project.description}</p>
      <div className="progress-summary"><span>{completed} / {tasks.length} tasks completed</span><progress aria-label="Completed project tasks" value={completed} max={tasks.length || 1} /></div>
      <div className="status-summary">{statuses.map(status => <span key={status}>{label(status)} <strong>{tasks.filter(task => task.status === status).length}</strong></span>)}</div>
      <p className="muted">Task statuses are manually managed. They do not start agents or represent an automated pipeline.</p>
      {tasks.length === 0 ? <p>No tasks yet. Add the first step below.</p> : <ul className="tasks">{tasks.map(task => <li key={task.id}><div><h3>{task.title}</h3><p>{task.description}</p><small>Agent: {task.assigned_agent || "Unassigned"}</small></div><label>Status for {task.title}<select value={task.status} disabled={busy} onChange={event => void update(task, event.target.value as TaskStatus)}>{statuses.map(status => <option key={status} value={status}>{label(status)}</option>)}</select></label></li>)}</ul>}
      <form className="task-form" onSubmit={event => void create(event)}><h3>Add a task</h3><label>Task title<input name="title" required maxLength={200} /></label><label>Task description<textarea name="description" rows={2} /></label><button disabled={busy}>{busy ? "Saving..." : "Add task"}</button></form>
    </>}
  </section>;
}

type ViewerResult = { concept: Concept; evaluation: Evaluation; id: string; model: string };
function ConceptLab({ generate, generating, error, result, setResult, record }: {
  generate: (input: Parameters<typeof api.generate>[0]) => Promise<void>;
  generating: boolean; error: string; result: ViewerResult | null;
  setResult: (result: ViewerResult) => void; record: (text: string) => void;
}) {
  const [lookupError, setLookupError] = useState("");
  const [loading, setLoading] = useState(false);
  async function lookup(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const id = String(new FormData(event.currentTarget).get("evaluationId")).trim();
    setLoading(true); setLookupError("");
    try {
      const response = await api.evaluation(id);
      setResult({ concept: response.concept, evaluation: response.evaluation, id: response.id, model: response.concept_model });
      record(`Saved concept evaluation opened: ${response.id}.`);
    } catch (error) { setLookupError(message(error)); } finally { setLoading(false); }
  }
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    void generate({
      id: crypto.randomUUID(), objective: String(data.get("objective")).trim(),
      context: String(data.get("context")).trim(),
      constraints: String(data.get("constraints")).split("\n").map(line => line.trim()).filter(Boolean),
    });
  }
  return <>
    <PageHeading eyebrow="FROM A SPARK TO A GAME" title="Concept lab" description="Describe your idea. Your local model designs a concept and evaluates its potential." />
    <div className="workspace-grid">
      <form className="panel" onSubmit={submit}><h2>Design a game concept</h2><fieldset disabled={generating || loading}><label>Objective<textarea name="objective" required rows={3} placeholder="Design a casual puzzle game..." /></label><label>Additional context<textarea name="context" rows={2} placeholder="Audience, platform, inspiration..." /></label><label>Constraints <small>One per line</small><textarea name="constraints" rows={3} placeholder={"Keyboard controls\nSmall indie scope"} /></label><button type="submit">{generating ? "Generating and evaluating..." : "Generate concept"}</button></fieldset><p className="muted">May take up to six minutes. Only one request runs at a time. Concepts are not linked to projects.</p></form>
      <section className="panel"><h2>Open a saved evaluation</h2><p>Paste the evaluation ID returned by a previous request. The API does not expose a history listing.</p><form onSubmit={event => void lookup(event)}><label>Evaluation ID<input name="evaluationId" required /></label><button className="secondary" disabled={loading || generating}>{loading ? "Opening..." : "Open evaluation"}</button></form><ErrorNotice error={lookupError} /><div className="callout"><h3>A second look at every idea</h3><p>Originality, feasibility, engagement, and completeness. Pass: average at least 7/10, with no category below 5.</p><p>Scores are model opinions, not guarantees of originality or feasibility.</p></div></section>
    </div>
    <ErrorNotice error={error} />
    {generating && <section className="panel" role="status"><h2>Your local studio is working</h2><progress aria-label="Generating and evaluating concept" /><p>Waiting for generation, evaluation, and storage. The API does not report individual stages. You can browse other screens while waiting; reloading the page loses this request's UI state.</p></section>}
    {result && <ConceptViewer result={result} />}
  </>;
}

function ConceptViewer({ result }: { result: ViewerResult }) {
  const { concept, evaluation } = result;
  return <article className="panel concept-viewer">
    <p className="eyebrow">GAME CONCEPT</p><div className="section-title"><h2>{concept.title}</h2><span className={`badge ${evaluation.decision === "passed" ? "passed" : "revision"}`}>{label(evaluation.decision)}</span></div>
    <p className="hook">{concept.unique_hook}</p>
    <div className="status-summary"><span>{concept.genre}</span><span>{concept.target_session_minutes} minute sessions</span><span>{concept.development_complexity} complexity</span></div>
    <div className="concept-grid"><section><h3>Core gameplay loop</h3><ol>{concept.core_gameplay_loop.map((step, index) => <li key={index}>{step}</li>)}</ol></section><section><h3>Audience</h3><p>{concept.target_audience}</p><h3>Progression</h3><p>{concept.progression}</p></section></div>
    <h3>Mechanics</h3><div className="concept-grid">{concept.mechanics.map((mechanic, index) => <section className="callout" key={index}><h3>{mechanic.name}</h3><p>{mechanic.description}</p></section>)}</div>
    <div className="section-title"><h3>Concept evaluation</h3><strong>Average {evaluation.average.toFixed(2)} / 10</strong></div>
    <div className="score-grid">{(["originality", "feasibility", "engagement", "completeness"] as const).map(category => <section className="score" key={category}><h4>{category}</h4><strong>{evaluation[category].score}<small> / 10</small></strong><meter aria-label={category} min={0} max={10} value={evaluation[category].score} /><p>{evaluation[category].reasoning}</p></section>)}</div>
    {evaluation.revision_guidance.length > 0 && <section className="callout"><h3>Revision guidance</h3><ul>{evaluation.revision_guidance.map((text, index) => <li key={index}>{text}</li>)}</ul></section>}
    <footer><p>Generator: {result.model} / Evaluator: {evaluation.model}</p><p>Evaluation ID: <code>{result.id}</code></p><p className="muted">Keep this ID to retrieve the saved result later. Revision guidance does not automatically revise or approve a concept.</p></footer>
  </article>;
}
