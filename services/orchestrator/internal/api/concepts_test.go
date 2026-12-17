package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/agents"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/agents/conceptdesigner"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/conceptevaluator"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/database"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/modelrouter"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/promptloader"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/store"
)

type testAgent struct {
	run func(context.Context, agent.Task) (*agent.Result, error)
}

func (a testAgent) Name() string { return "test" }

func (a testAgent) Run(ctx context.Context, task agent.Task) (*agent.Result, error) {
	return a.run(ctx, task)
}

type testEvaluator struct {
	run func(context.Context, agent.Task, conceptdesigner.GameConcept) (*conceptevaluator.Evaluation, error)
}

func (e testEvaluator) Evaluate(ctx context.Context, task agent.Task, concept conceptdesigner.GameConcept) (*conceptevaluator.Evaluation, error) {
	return e.run(ctx, task, concept)
}

func testStore(t *testing.T) *store.Store {
	t.Helper()
	db, err := database.New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	return store.New(db)
}

func testMux(s *store.Store, designer agent.Agent, evaluator ConceptEvaluator) *http.ServeMux {
	mux := http.NewServeMux()
	NewHandler(s, designer, evaluator).RegisterRoutes(mux)
	return mux
}

func TestCreateConceptEndToEnd(t *testing.T) {
	for _, tt := range []struct {
		name, model, objective, scores, decision string
	}{
		{"creative puzzle passes", "puzzle-model", "Make a puzzle", `{"originality":{"score":8,"reasoning":"Distinct mechanic"},"feasibility":{"score":7,"reasoning":"Small scope"},"engagement":{"score":7,"reasoning":"Clear loop"},"completeness":{"score":6,"reasoning":"Detailed enough"},"revision_guidance":[]}`, "passed"},
		{"weak arcade needs revision", "arcade-model", "Make an arcade game", `{"originality":{"score":4,"reasoning":"Familiar hook"},"feasibility":{"score":9,"reasoning":"Small scope"},"engagement":{"score":8,"reasoning":"Clear loop"},"completeness":{"score":8,"reasoning":"Detailed"},"revision_guidance":["Add a distinctive central mechanic"]}`, "revision_required"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			ollama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request modelrouter.ChatRequest
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Errorf("decode model request: %v", err)
					http.Error(w, "bad request", http.StatusBadRequest)
					return
				}
				calls++
				if r.URL.Path != "/api/chat" || request.Format != "json" || request.Model != tt.model || len(request.Messages) != 2 || !strings.Contains(request.Messages[1].Content, tt.objective) {
					t.Errorf("unexpected model request: %s %+v", r.URL.Path, request)
				}
				if calls == 1 && (request.Think == nil || *request.Think) {
					t.Error("concept generation must disable thinking")
				}
				response := modelrouter.ChatResponse{Model: tt.model, Message: modelrouter.Message{
					Content: `{"title":"Test","genre":"Puzzle","core_gameplay_loop":["Solve"],"target_audience":"Everyone","unique_hook":"Living puzzles","mechanics":[{"name":"Rotate","description":"Rotate puzzle pieces"}],"progression":"New puzzles","target_session_minutes":5,"development_complexity":"Low"}`,
				}}
				if calls == 2 {
					response.Message.Content = tt.scores
					if request.Think == nil || *request.Think || !strings.Contains(request.Messages[1].Content, `"title":"Test"`) || !strings.Contains(request.Messages[0].Content, "originality") {
						t.Errorf("evaluation did not receive concept or evaluator prompt")
					}
				}
				if err := json.NewEncoder(w).Encode(response); err != nil {
					t.Errorf("encode response: %v", err)
				}
			}))
			defer ollama.Close()
			client, err := modelrouter.NewClient(ollama.URL, tt.model)
			if err != nil {
				t.Fatal(err)
			}
			prompts := promptloader.New(filepath.Join("..", "..", "..", "..", "prompts"))
			mux := testMux(testStore(t), conceptdesigner.NewConceptDesigner(client, prompts), conceptevaluator.New(client, prompts))
			rec := httptest.NewRecorder()
			body, err := json.Marshal(agent.Task{ID: "task-1", Objective: tt.objective, Constraints: []string{"Short sessions"}})
			if err != nil {
				t.Fatal(err)
			}
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/concepts", strings.NewReader(string(body))))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			var result struct {
				agent.Result
				EvaluationID string                      `json:"evaluation_id"`
				Evaluation   conceptevaluator.Evaluation `json:"evaluation"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			var concept conceptdesigner.GameConcept
			if err := json.Unmarshal(result.Output, &concept); err != nil {
				t.Fatal(err)
			}
			if calls != 2 || result.TaskID != "task-1" || result.Status != "completed" || result.Model != tt.model || concept.Title != "Test" || result.Evaluation.Decision != tt.decision || result.EvaluationID == "" {
				t.Fatalf("unexpected result: %+v, concept: %+v", result, concept)
			}
			get := httptest.NewRecorder()
			mux.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/concept-evaluations/"+result.EvaluationID, nil))
			var saved store.ConceptEvaluation
			if get.Code != http.StatusOK {
				t.Fatalf("get status = %d, body = %s", get.Code, get.Body.String())
			}
			if err := json.Unmarshal(get.Body.Bytes(), &saved); err != nil {
				t.Fatal(err)
			}
			if saved.Task.Objective != tt.objective || len(saved.Task.Constraints) != 1 || saved.Concept.Title != concept.Title || saved.ConceptModel != tt.model || saved.Evaluation.Model != tt.model || saved.Evaluation.Decision != tt.decision || saved.CreatedAt.IsZero() {
				t.Fatalf("unexpected saved evaluation: %+v", saved)
			}
			if tt.decision == "revision_required" && len(saved.Evaluation.RevisionGuidance) == 0 {
				t.Fatal("missing revision guidance")
			}
		})
	}
}

func TestCreateConceptErrors(t *testing.T) {
	for _, tt := range []struct {
		name   string
		body   string
		err    error
		status int
	}{
		{"invalid JSON", `{`, nil, http.StatusBadRequest},
		{"unknown field", `{"objective":"test","extra":true}`, nil, http.StatusBadRequest},
		{"missing objective", `{"objective":" "}`, nil, http.StatusBadRequest},
		{"agent failure", `{"objective":"test"}`, errors.New("model unavailable"), http.StatusInternalServerError},
		{"timeout", `{"objective":"test"}`, context.DeadlineExceeded, http.StatusGatewayTimeout},
	} {
		t.Run(tt.name, func(t *testing.T) {
			designer := testAgent{run: func(ctx context.Context, task agent.Task) (*agent.Result, error) {
				if tt.err == nil {
					t.Error("agent called for invalid request")
				}
				return nil, tt.err
			}}
			rec := httptest.NewRecorder()
			testMux(nil, designer, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/concepts", strings.NewReader(tt.body)))
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tt.status, rec.Body.String())
			}
		})
	}
}

func TestCreateConceptLimitsConcurrency(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	designer := testAgent{run: func(ctx context.Context, task agent.Task) (*agent.Result, error) {
		close(started)
		<-release
		return &agent.Result{Status: "completed", Output: json.RawMessage(`{}`)}, nil
	}}
	evaluator := testEvaluator{run: func(context.Context, agent.Task, conceptdesigner.GameConcept) (*conceptevaluator.Evaluation, error) {
		return nil, errors.New("test completed")
	}}
	mux := testMux(nil, designer, evaluator)
	done := make(chan struct{})
	go func() {
		defer close(done)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/concepts", strings.NewReader(`{"objective":"first"}`)))
	}()
	<-started
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/concepts", strings.NewReader(`{"objective":"second"}`)))
	close(release)
	<-done
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}
}

func TestCreateConceptLimitsConcurrencyDuringEvaluation(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	designer := testAgent{run: func(context.Context, agent.Task) (*agent.Result, error) {
		return &agent.Result{Model: "generator", Output: json.RawMessage(`{}`)}, nil
	}}
	evaluator := testEvaluator{run: func(context.Context, agent.Task, conceptdesigner.GameConcept) (*conceptevaluator.Evaluation, error) {
		close(started)
		<-release
		return &conceptevaluator.Evaluation{Model: "evaluator", Decision: "passed"}, nil
	}}
	mux := testMux(testStore(t), designer, evaluator)
	done := make(chan int, 1)
	go func() {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/concepts", strings.NewReader(`{"objective":"first"}`)))
		done <- rec.Code
	}()
	<-started
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/concepts", strings.NewReader(`{"objective":"second"}`)))
	close(release)
	firstStatus := <-done
	if rec.Code != http.StatusTooManyRequests || firstStatus != http.StatusOK {
		t.Fatalf("first status = %d, second status = %d", firstStatus, rec.Code)
	}
}

func TestCreateConceptEvaluationFailures(t *testing.T) {
	designer := testAgent{run: func(context.Context, agent.Task) (*agent.Result, error) {
		return &agent.Result{Model: "generator", Output: json.RawMessage(`{}`)}, nil
	}}
	for _, tt := range []struct {
		name      string
		err       error
		nilResult bool
		status    int
	}{
		{"model failure", errors.New("model unavailable"), false, http.StatusInternalServerError},
		{"evaluation timeout", context.DeadlineExceeded, false, http.StatusGatewayTimeout},
		{"empty evaluation", nil, true, http.StatusInternalServerError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := testEvaluator{run: func(context.Context, agent.Task, conceptdesigner.GameConcept) (*conceptevaluator.Evaluation, error) {
				if tt.nilResult {
					return nil, nil
				}
				return nil, tt.err
			}}
			rec := httptest.NewRecorder()
			testMux(nil, designer, evaluator).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/concepts", strings.NewReader(`{"objective":"test"}`)))
			if rec.Code != tt.status {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestCreateConceptStorageFailureAndMissingEvaluation(t *testing.T) {
	db, err := database.New(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	s := store.New(db)
	designer := testAgent{run: func(context.Context, agent.Task) (*agent.Result, error) {
		return &agent.Result{Model: "generator", Output: json.RawMessage(`{}`)}, nil
	}}
	evaluator := testEvaluator{run: func(context.Context, agent.Task, conceptdesigner.GameConcept) (*conceptevaluator.Evaluation, error) {
		return &conceptevaluator.Evaluation{Decision: "passed"}, nil
	}}
	mux := testMux(s, designer, evaluator)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/concept-evaluations/missing", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing evaluation status = %d", rec.Code)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/concepts", strings.NewReader(`{"objective":"test"}`)))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "store concept evaluation") {
		t.Fatalf("storage failure status = %d body = %s", rec.Code, rec.Body.String())
	}
}
