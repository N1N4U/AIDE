package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"reflect"
	"strings"

	aide "github.com/N1N4U/AIDE"
	appservice "github.com/N1N4U/AIDE/internal/app"
	"github.com/wailsapp/wails/v3/pkg/application"
)

var (
	version  = "0.2.0-dev"
	buildSHA = ""
)

func main() {
	svc := appservice.NewService(version, buildSHA)

	distFS, err := fs.Sub(aide.UIAssets, "ui/dist")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load embedded ui/dist: %v\n", err)
		os.Exit(1)
	}
	fileServer := http.FileServer(http.FS(distFS))

	mux := http.NewServeMux()
	mux.HandleFunc("/api/", makeRPCHandler(svc))
	mux.Handle("/", fileServer)

	wailsApp := application.New(application.Options{
		Name:        "AIDE",
		Description: "Agentic IDE with Versioned Context Git, Lean FTS5 Mode, Rules & BYOS Providers",
		Icon:        aide.AppIcon,
		Services: []application.Service{
			application.NewService(svc),
		},
		Assets: application.AssetOptions{
			Handler: mux,
		},
	})

	wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "AIDE",
		Width:  1440,
		Height: 880,
		URL:    "/",
	})

	if err := wailsApp.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "aide error: %v\n", err)
		os.Exit(1)
	}
}

type rpcRequest struct {
	Args []json.RawMessage `json:"args"`
}

type rpcResponse struct {
	OK    bool   `json:"ok"`
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

func makeRPCHandler(svc *appservice.Service) http.HandlerFunc {
	val := reflect.ValueOf(svc)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			_ = json.NewEncoder(w).Encode(rpcResponse{OK: false, Error: "POST required"})
			return
		}
		methodName := strings.TrimPrefix(r.URL.Path, "/api/")
		m := val.MethodByName(methodName)
		if !m.IsValid() {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(rpcResponse{OK: false, Error: "unknown method: " + methodName})
			return
		}
		var req rpcRequest
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&req)
		}
		mt := m.Type()
		in := make([]reflect.Value, mt.NumIn())
		for i := 0; i < mt.NumIn(); i++ {
			argVal := reflect.New(mt.In(i))
			if i < len(req.Args) && len(req.Args[i]) > 0 {
				if err := json.Unmarshal(req.Args[i], argVal.Interface()); err != nil {
					w.WriteHeader(http.StatusBadRequest)
					_ = json.NewEncoder(w).Encode(rpcResponse{OK: false, Error: fmt.Sprintf("arg %d: %v", i, err)})
					return
				}
			}
			in[i] = argVal.Elem()
		}
		out := m.Call(in)
		var data any
		var errStr string
		switch len(out) {
		case 1:
			if out[0].Type().Implements(reflect.TypeOf((*error)(nil)).Elem()) {
				if !out[0].IsNil() {
					errStr = out[0].Interface().(error).Error()
				}
			} else {
				data = out[0].Interface()
			}
		case 2:
			data = out[0].Interface()
			if !out[1].IsNil() {
				errStr = out[1].Interface().(error).Error()
			}
		}
		if errStr != "" {
			_ = json.NewEncoder(w).Encode(rpcResponse{OK: false, Error: errStr})
			return
		}
		_ = json.NewEncoder(w).Encode(rpcResponse{OK: true, Data: data})
	}
}
