# fresh-studio

a fun game studio

### React dashboard

Start the Go orchestrator from the repository root (Ollama and `OLLAMA_MODEL`
must be configured as described below):

```powershell
go run .\services\orchestrator
```

In another PowerShell window, from the repository root:

```powershell
Set-Location .\apps\dashboard
npm ci
npm run dev
```

Open the localhost URL printed by Vite (normally http://127.0.0.1:5173).
The dashboard and its development/preview proxy listen locally. `/api` requests
are forwarded to the existing orchestrator on `127.0.0.1:8080`; no CORS changes
or new backend endpoints are needed.

The UI supports:
- Listing, creating and inspecting projects.
- Listing and creating project tasks, manually updating task status, and
  visualising completed-task counts.
- Generating concepts and displaying all concept fields, evaluation scores,
  reasoning, revision guidance and the saved evaluation ID.
- Retrieving evaluations by ID (the API has no evaluation-list endpoint).
- Checking API health and viewing actions observed during this browser session.

Activity is not a server-wide agent log, and progress does not imply autonomous
agent execution. Generation/evaluation is shown as a single indeterminate step
because the API does not expose intermediate stages. Concepts are not linked to
projects. Keep returned evaluation IDs to reopen them later; session activity
and in-flight UI state are not retained across page reloads. Game preview is
deferred. No demo games or simulated agent activity are included.

From `apps\dashboard`, run `npm test` and `npm run build` to validate the UI.
`npm run preview` serves the production build with the same local API proxy.
For other hosting, configure an equivalent same-origin `/api` reverse proxy;
the static build does not include the Go server.

### a proposed architecture (thanks to Chat GPT)

Go	go1.27.4 windows/amd64
Git	2.49.0.windows.1
Node.js	v22.22.2
npm	10.9.7
Ollama	0.40.16

```
ai-game-studio/
│
├── apps/
│   ├── dashboard/
│   └── game-preview/
│
├── services/
│   ├── api/
│   ├── orchestrator/
│   ├── agent-runtime/
│   ├── model-router/
│   └── evaluator/
│
├── packages/
│   ├── contracts/
│   ├── game-core/
│   ├── game-ui/
│   └── game-testing/
│
├── agents/
│   ├── creative-director/
│   ├── game-designer/
│   ├── engineer/
│   ├── art-director/
│   ├── qa/
│   └── reviewer/
│
├── templates/
│   ├── word-game/
│   ├── puzzle/
│   ├── arcade/
│   └── endless-runner/
│
├── games/
│
├── infrastructure/
│
└── docs/
```


### Check a local Ollama model

Create a `.env` file in the repository root with an already installed model:

```dotenv
OLLAMA_MODEL=qwen3.5:2b
OLLAMA_HOST=http://localhost:11434
```

Run `ollama list` to see installed models, then run this command from the
repository root:

```powershell
go run .\services\orchestrator\cmd\modelcheck
```

The command loads `.env` from the current working directory. Existing process
environment variables take precedence, and can be used without a `.env` file.

### Generate a game concept

Start the orchestrator from the repository root, with the Ollama settings above
and Ollama running:

```powershell
go run .\services\orchestrator
```

In another PowerShell window, send a task:

```powershell
$task = @{
    id = "example-1"
    objective = "Design a casual puzzle game"
    context = "For mobile players"
    constraints = @("Short sessions")
} | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri http://localhost:8080/concepts -ContentType "application/json" -Body $task
```

The response contains the agent result and its concept in `output`, plus an
`evaluation_id` and `evaluation`. The same configured Ollama model scores
originality, feasibility, engagement, and completeness from 1 to 10, with
reasoning. The server computes the decision: an average of at least 7 and no
score below 5 passes; otherwise the decision is `revision_required` and
actionable revision guidance is returned. A weak concept is still returned for
review, but is not automatically revised or approved. These scores are
subjective model assessments, not proof of originality or feasibility.
The response's top-level `status` describes generation; check
`evaluation.decision` before using the concept.
Generation and evaluation requests explicitly disable Ollama thinking mode to
reduce empty or incomplete structured responses and limit runtime. This may
affect output quality for models that support thinking mode.

Each evaluation and its task and concept snapshots are stored separately in
SQLite, including the generator and evaluator model names. Retrieve a record
with `GET /concept-evaluations/{evaluation_id}`. These snapshots are not linked
to the existing project/task records; the request's `id` is only a caller-supplied
identifier. Evaluation or storage failures fail the request rather than returning
an unevaluated success.

Generation, evaluation and storage share a six-minute deadline; each Ollama
request also has a three-minute limit. Only one concept can be processed at a
time; concurrent requests receive HTTP 429. The server listens on localhost only
and has no authentication. It requires `OLLAMA_MODEL` at startup; it does not
download models.

### Test concept evaluation

`go test ./...` runs deterministic tests with mock Ollama responses, including
score thresholds, revision guidance, API failures and SQLite persistence.
To additionally exercise representative puzzle and arcade tasks and fixture
concepts against already-installed local evaluator models, start Ollama and run:

```powershell
$env:FRESH_STUDIO_LIVE_OLLAMA_TESTS = "1"
$env:FRESH_STUDIO_TEST_MODELS = "qwen3.5:2b"
go test -timeout 30m -count=1 -v .\services\orchestrator\internal\conceptevaluator -run TestLiveOllamaConceptEvaluation
```

Set `FRESH_STUDIO_TEST_MODELS` to a comma-separated list to test multiple
installed models. The test respects `OLLAMA_HOST`, uses a three-minute deadline
per model/prompt pair, and does not download models. Model output is
nondeterministic; the live test checks that evaluation produces valid results,
not that any particular score is assigned. It tests evaluation independently of
concept generation.

To test the complete generation, evaluation and SQLite persistence flow with
the same model settings, run:

```powershell
go test -timeout 30m -count=1 -v .\services\orchestrator\internal\api -run TestLiveOllamaConceptPipeline
```

Set the same `FRESH_STUDIO_LIVE_OLLAMA_TESTS` and `FRESH_STUDIO_TEST_MODELS`
environment variables shown above. The test uses a temporary database.
