package maa

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"maa-backend/internal/model/dto"
)

func TestExecuteLoadsDownloadedActivityTasksBeforeConnecting(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "resource"), 0755); err != nil {
		t.Fatal(err)
	}
	base := `{"DS-7":{"algorithm":"JustReturn"}}`
	global := `{"DS-7":{"text":["DS-7"]}}`
	cacheLayers := map[string]string{
		filepath.Join(root, "cache"):                                   base,
		filepath.Join(root, "cache", "resource", "global", "YoStarJP"): global,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/resource/tasks.json":
			fmt.Fprint(w, base)
		case "/resource/global/YoStarJP/resource/tasks.json":
			fmt.Fprint(w, global)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	oldAPI, oldLoad, oldConnect := activityTasksAPI, asstLoadResource, asstConnect
	t.Cleanup(func() { activityTasksAPI, asstLoadResource, asstConnect = oldAPI, oldLoad, oldConnect })
	activityTasksAPI = server.URL + "/"
	loaded := make(map[string]bool)
	asstLoadResource = func(args ...uintptr) (uintptr, uintptr, error) {
		path := CharPtr2String(args[0])
		if want, ok := cacheLayers[path]; ok {
			data, err := os.ReadFile(filepath.Join(path, "resource", "tasks", "tasks.json"))
			if err != nil || string(data) != want {
				t.Fatalf("wrong navigation data for %s: %s, %v", path, data, err)
			}
		}
		loaded[path] = true
		return 1, 0, nil
	}
	asstConnect = func(...uintptr) (uintptr, uintptr, error) {
		for path := range cacheLayers {
			if !loaded[path] {
				t.Errorf("connected before loading %s", path)
			}
		}
		return 0, 0, nil // Stop before interacting with any game tasks.
	}
	m := &Maa{cfg: &Asst{ResourcePath: root, ClientType: "YoStarJP"}}
	tasks := []dto.Tasker{&dto.TaskFight{Enable: true, Stage: "DS-7"}}
	if err := m.Execute(context.Background(), tasks); !errors.Is(err, ErrorAsstConnect) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestActivityUpdateKeepsCacheOnFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"unavailable", http.StatusServiceUnavailable, "offline"},
		{"truncated JSON", http.StatusOK, `{"DS-8":`},
		{"unexpected JSON", http.StatusOK, `{"message":"unavailable"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			t.Cleanup(server.Close)
			oldAPI := activityTasksAPI
			t.Cleanup(func() { activityTasksAPI = oldAPI })
			activityTasksAPI = server.URL + "/"
			root := t.TempDir()
			path := filepath.Join(root, "cache", "resource", "tasks.json")
			previous := `{"DS-7":{"algorithm":"JustReturn"}}`
			if _, err := replaceTasksCache(path, []byte(previous)); err != nil {
				t.Fatal(err)
			}
			if err := refreshActivityTasks(context.Background(), root, "Official"); err == nil {
				t.Fatal("invalid update was accepted")
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != previous {
				t.Fatalf("existing cache was changed: %s, %v", data, err)
			}
		})
	}
}
