package conceptdesigner

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	agent "github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/agents"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/modelrouter"
	"github.com/FRESH-DEV-NZ/fresh-studio/services/orchestrator/internal/promptloader"
)

func TestRun(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request modelrouter.ChatRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode request: %v", err)
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		if r.URL.Path != "/api/chat" || request.Format != "json" || request.Think == nil || *request.Think || len(request.Messages) != 2 {
			t.Errorf("unexpected request: %s %+v", r.URL.Path, request)
		}
		response := modelrouter.ChatResponse{
			Model: "test-model",
			Message: modelrouter.Message{
				Content: `{"title":"Test","genre":"Puzzle","core_gameplay_loop":["Solve puzzles"],"target_audience":"Everyone","unique_hook":"Living puzzles","mechanics":[{"name":"Rotate","description":"Rotate puzzle pieces"}],"progression":"New puzzles","target_session_minutes":5,"development_complexity":"Low"}`,
			},
		}
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	defer server.Close()

	root := t.TempDir()
	promptDir := filepath.Join(root, "prompts")

	if err := os.MkdirAll(promptDir, 0755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(
		filepath.Join(promptDir, "concept_designer.md"),
		[]byte("Design a game"),
		0600,
	); err != nil {
		t.Fatal(err)
	}
	client, err := modelrouter.NewClient(server.URL, "test-model")
	if err != nil {
		t.Fatal(err)
	}
	designer := NewConceptDesigner(client, promptloader.New(promptDir))

	result, err := designer.Run(context.Background(), agent.Task{ID: "task-1", Objective: "Make a puzzle"})
	if err != nil {
		t.Fatal(err)
	}
	if result.TaskID != "task-1" || result.Agent != designer.Name() || result.Status != "completed" || result.Model != "test-model" {
		t.Fatalf("unexpected result: %+v", result)
	}
	var concept GameConcept
	if err := json.Unmarshal(result.Output, &concept); err != nil {
		t.Fatal(err)
	}
	if concept.Title != "Test" || concept.TargetSessionMinutes != 5 {
		t.Fatalf("unexpected concept: %+v", concept)
	}
}

func TestRunRequiresObjective(t *testing.T) {
	designer := NewConceptDesigner(nil, nil)
	_, err := designer.Run(context.Background(), agent.Task{Objective: " "})
	if err == nil || !strings.Contains(err.Error(), "task objective is required") {
		t.Fatalf("expected objective error, got %v", err)
	}
}

func TestGameConceptValidate(t *testing.T) {
	validConcept := GameConcept{
		Title: "Gravity Gates",
		Genre: "Puzzle",
		CoreGameplayLoop: []string{
			"Manipulate gravity",
			"Solve environmental puzzles",
		},
		TargetAudience: "Casual puzzle players",
		UniqueHook:     "Players can reverse gravity",
		Mechanics: []Mechanic{
			{
				Name:        "Gravity Shift",
				Description: "Reverse the direction of gravity",
			},
		},
		Progression:           "Increasingly difficult levels",
		TargetSessionMinutes:  10,
		DevelopmentComplexity: "Medium",
	}

	tests := []struct {
		name        string
		modify      func(*GameConcept)
		expectError bool
	}{
		{
			name:        "valid concept",
			modify:      func(c *GameConcept) {},
			expectError: false,
		},
		{
			name: "missing title",
			modify: func(c *GameConcept) {
				c.Title = ""
			},
			expectError: true,
		},
		{
			name: "missing genre",
			modify: func(c *GameConcept) {
				c.Genre = ""
			},
			expectError: true,
		},
		{
			name: "empty gameplay loop",
			modify: func(c *GameConcept) {
				c.CoreGameplayLoop = nil
			},
			expectError: true,
		},
		{
			name: "blank gameplay loop step",
			modify: func(c *GameConcept) {
				c.CoreGameplayLoop = []string{" "}
			},
			expectError: true,
		},
		{
			name: "missing target audience",
			modify: func(c *GameConcept) {
				c.TargetAudience = ""
			},
			expectError: true,
		},
		{
			name: "missing unique hook",
			modify: func(c *GameConcept) {
				c.UniqueHook = ""
			},
			expectError: true,
		},
		{
			name: "no mechanics",
			modify: func(c *GameConcept) {
				c.Mechanics = nil
			},
			expectError: true,
		},
		{
			name: "mechanic missing name",
			modify: func(c *GameConcept) {
				c.Mechanics[0].Name = ""
			},
			expectError: true,
		},
		{
			name: "mechanic missing description",
			modify: func(c *GameConcept) {
				c.Mechanics[0].Description = ""
			},
			expectError: true,
		},
		{
			name: "missing progression",
			modify: func(c *GameConcept) {
				c.Progression = ""
			},
			expectError: true,
		},
		{
			name: "zero session duration",
			modify: func(c *GameConcept) {
				c.TargetSessionMinutes = 0
			},
			expectError: true,
		},
		{
			name: "session duration exceeds limit",
			modify: func(c *GameConcept) {
				c.TargetSessionMinutes = 121
			},
			expectError: true,
		},
		{
			name: "invalid development complexity",
			modify: func(c *GameConcept) {
				c.DevelopmentComplexity = "Extreme"
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			concept := validConcept

			// Copy the slices so each test can modify its own data.
			concept.CoreGameplayLoop = append(
				[]string(nil),
				validConcept.CoreGameplayLoop...,
			)
			concept.Mechanics = append(
				[]Mechanic(nil),
				validConcept.Mechanics...,
			)

			tt.modify(&concept)

			err := concept.Validate()

			if tt.expectError && err == nil {
				t.Fatal("expected validation error, got nil")
			}

			if !tt.expectError && err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}
}

func newTestDesigner(t *testing.T, response modelrouter.ChatResponse) *ConceptDesigner {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	client, err := modelrouter.NewClient(server.URL, "test-model")
	if err != nil {
		t.Fatal(err)
	}

	promptDir := t.TempDir()

	if err := os.WriteFile(
		filepath.Join(promptDir, "concept_designer.md"),
		[]byte("Design a game"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	return NewConceptDesigner(client, promptloader.New(promptDir))
}

func TestRunInvalidModelResponses(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{
			name:    "malformed JSON",
			content: `{"title": "Broken"`,
		},
		{
			name: "missing required fields",
			content: `{
				"title": "Incomplete",
				"genre": "Puzzle"
			}`,
		},
		{
			name: "unexpected JSON field",
			content: `{
				"title": "Test",
				"genre": "Puzzle",
				"core_gameplay_loop": ["Solve puzzles"],
				"target_audience": "Everyone",
				"unique_hook": "Living puzzles",
				"mechanics": [{"name":"Rotate","description":"Rotate pieces"}],
				"progression": "New levels",
				"target_session_minutes": 5,
				"development_complexity": "Low",
				"unexpected_field": "Something else"
			}`,
		},
		{
			name: "additional content after JSON",
			content: `{
				"title": "Test",
				"genre": "Puzzle",
				"core_gameplay_loop": ["Solve puzzles"],
				"target_audience": "Everyone",
				"unique_hook": "Living puzzles",
				"mechanics": [{"name":"Rotate","description":"Rotate pieces"}],
				"progression": "New levels",
				"target_session_minutes": 5,
				"development_complexity": "Low"
			} Extra text`,
		},
		{
			name:    "empty response content",
			content: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			designer := newTestDesigner(t, modelrouter.ChatResponse{
				Model: "test-model",
				Message: modelrouter.Message{
					Content: tt.content,
				},
			})

			_, err := designer.Run(
				context.Background(),
				agent.Task{
					ID:        "test-task",
					Objective: "Create a puzzle game",
				},
			)

			if err == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}
}

func TestRunRequiresModelClient(t *testing.T) {
	root := t.TempDir()

	if err := os.WriteFile(
		filepath.Join(root, "concept_designer.md"),
		[]byte("Design a game"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	designer := NewConceptDesigner(nil, promptloader.New(root))

	_, err := designer.Run(context.Background(), agent.Task{
		Objective: "Create a puzzle game",
	})

	if err == nil || !strings.Contains(err.Error(), "model client is nil") {
		t.Fatalf("expected model client error, got %v", err)
	}
}

func TestRunRequiresPromptLoader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("model should not be called when prompt loader is nil")
	}))
	defer server.Close()

	client, err := modelrouter.NewClient(server.URL, "test-model")
	if err != nil {
		t.Fatal(err)
	}

	designer := NewConceptDesigner(client, nil)

	_, err = designer.Run(context.Background(), agent.Task{
		Objective: "Create a puzzle game",
	})

	if err == nil || !strings.Contains(err.Error(), "prompt loader is nil") {
		t.Fatalf("expected prompt loader error, got %v", err)
	}
}

func TestRunPromptLoadingFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("model should not be called when prompt loading fails")
	}))
	defer server.Close()

	client, err := modelrouter.NewClient(server.URL, "test-model")
	if err != nil {
		t.Fatal(err)
	}

	// Create an empty prompt directory.
	promptDir := t.TempDir()

	designer := NewConceptDesigner(client, promptloader.New(promptDir))

	_, err = designer.Run(context.Background(), agent.Task{
		Objective: "Create a puzzle game",
	})

	if err == nil || !strings.Contains(err.Error(), "load concept designer prompt") {
		t.Fatalf("expected prompt loading error, got %v", err)
	}
}

func TestRunModelRequestFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Ollama unavailable", http.StatusInternalServerError)
	}))
	defer server.Close()

	promptDir := t.TempDir()

	if err := os.WriteFile(
		filepath.Join(promptDir, "concept_designer.md"),
		[]byte("Design a game"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	client, err := modelrouter.NewClient(server.URL, "test-model")
	if err != nil {
		t.Fatal(err)
	}

	designer := NewConceptDesigner(client, promptloader.New(promptDir))

	_, err = designer.Run(context.Background(), agent.Task{
		Objective: "Create a puzzle game",
	})

	if err == nil {
		t.Fatal("expected model request error, got nil")
	}

	if !strings.Contains(err.Error(), "generate game concept") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunModelRequestCancelled(t *testing.T) {
	requestStarted := make(chan struct{})
	releaseHandler := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(requestStarted)

		// Keep the handler alive until the test releases it.
		<-releaseHandler

		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	promptDir := t.TempDir()

	if err := os.WriteFile(
		filepath.Join(promptDir, "concept_designer.md"),
		[]byte("Design a game"),
		0600,
	); err != nil {
		t.Fatal(err)
	}

	client, err := modelrouter.NewClient(server.URL, "test-model")
	if err != nil {
		t.Fatal(err)
	}

	designer := NewConceptDesigner(client, promptloader.New(promptDir))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)

	go func() {
		_, err := designer.Run(ctx, agent.Task{
			ID:        "cancel-test",
			Objective: "Create a puzzle game",
		})
		done <- err
	}()

	// Wait until the server receives the request.
	<-requestStarted

	// Cancel the request.
	cancel()

	// Release the server handler so it cannot block server shutdown.
	close(releaseHandler)

	err = <-done

	if err == nil {
		t.Fatal("expected cancellation error, got nil")
	}

	if !strings.Contains(strings.ToLower(err.Error()), "cancel") {
		t.Fatalf("expected cancellation-related error, got %v", err)
	}
}
