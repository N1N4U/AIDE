package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/N1N4U/AIDE/internal/contextgit"
	"github.com/N1N4U/AIDE/internal/providers"
)

var validThread = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)
var turnLock sync.Mutex
var turnProgress sync.Map

type runningTurn struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	text   strings.Builder
}

func (s *Service) ReadTurnProgress(dir, thread string) string {
	active, ok := turnProgress.Load(dir + "\x00" + thread)
	if !ok {
		return ""
	}
	turn := active.(*runningTurn)
	turn.mu.Lock()
	defer turn.mu.Unlock()
	return turn.text.String()
}

func (s *Service) CancelThreadTurn(dir, thread string) {
	if active, ok := turnProgress.Load(dir + "\x00" + thread); ok {
		active.(*runningTurn).cancel()
	}
}

type ChatMessage struct {
	ID       string `json:"id"`
	Role     string `json:"role"`
	Text     string `json:"text"`
	Time     string `json:"time"`
	Provider string `json:"provider,omitempty"`
}

type ThreadTurn struct {
	Messages []ChatMessage `json:"messages"`
	Warning  string        `json:"warning,omitempty"`
}

func threadPath(thread, name string) (string, error) {
	if !validThread.MatchString(thread) {
		return "", errors.New("invalid thread ID")
	}
	return ".ai/threads/" + thread + "/" + name, nil
}

func (s *Service) LoadThreadMessages(dir, thread string) ([]ChatMessage, error) {
	path, err := threadPath(thread, "messages.jsonl")
	if err != nil {
		return nil, err
	}
	root, err := registeredRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	data, err := root.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var messages []ChatMessage
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var message ChatMessage
		if err := json.Unmarshal([]byte(line), &message); err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	return messages, nil
}

func (s *Service) RunThreadTurn(dir, thread, provider, role, prompt, model, effort string) (ThreadTurn, error) {
	if !turnLock.TryLock() {
		return ThreadTurn{}, errors.New("another provider turn is running")
	}
	defer turnLock.Unlock()
	var result ThreadTurn
	path, err := threadPath(thread, "messages.jsonl")
	if err != nil {
		return result, err
	}
	root, err := registeredRoot(dir)
	if err != nil {
		return result, err
	}
	defer root.Close()
	history, err := s.LoadThreadMessages(dir, thread)
	if err != nil {
		return result, err
	}
	snapshot, err := s.BuildSnapshot(dir, role)
	if err != nil {
		return result, err
	}
	var input strings.Builder
	input.WriteString(snapshot)
	handoff, err := threadPath(thread, "handoff.md")
	if err != nil {
		return result, err
	}
	if data, err := root.ReadFile(handoff); err == nil && len(data) <= 16000 {
		fmt.Fprintf(&input, "\n\nThread handoff\n%s", data)
	}
	metaPath, _ := threadPath(thread, "meta.json")
	if data, err := root.ReadFile(metaPath); err == nil {
		var meta contextgit.ThreadMeta
		if json.Unmarshal(data, &meta) == nil {
			budget := 16000
			for _, node := range meta.ActiveNodes {
				if !validThread.MatchString(node) {
					continue
				}
				content, err := root.ReadFile(".ai/graph/nodes/" + node + ".md")
				if err == nil && len(content) <= budget {
					fmt.Fprintf(&input, "\n\nContext node %s\n%s", node, content)
					budget -= len(content)
				}
			}
		}
	}
	start := len(history)
	for budget := 24000; start > 0; {
		budget -= len(history[start-1].Text)
		if budget < 0 {
			break
		}
		start--
	}
	for _, message := range history[start:] {
		fmt.Fprintf(&input, "\n\nPrevious %s message\n%s", message.Role, message.Text)
	}
	fmt.Fprintf(&input, "\n\nCurrent user request\n%s", prompt)

	if err := root.MkdirAll(strings.TrimSuffix(path, "messages.jsonl"), 0755); err != nil {
		return result, err
	}
	file, err := root.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return result, err
	}
	defer file.Close()
	encoder := json.NewEncoder(file)
	now := time.Now()
	user := ChatMessage{ID: fmt.Sprint(now.UnixNano()), Role: "user", Text: prompt, Time: now.Format("15:04")}
	if err := encoder.Encode(user); err != nil {
		return result, err
	}
	if len(history) == 0 {
		if data, err := root.ReadFile(metaPath); err == nil {
			var meta contextgit.ThreadMeta
			if json.Unmarshal(data, &meta) == nil && meta.Title == "New Thread" {
				title := []rune(strings.Join(strings.Fields(prompt), " "))
				if len(title) > 64 {
					title = append(title[:61], '.', '.', '.')
				}
				if len(title) > 0 {
					meta.Title = string(title)
					meta.UpdatedAt = now.UTC().Format(time.RFC3339)
					if encoded, err := json.MarshalIndent(meta, "", "  "); err == nil {
						_ = root.WriteFile(metaPath, append(encoded, '\n'), 0o644)
					}
				}
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	active := &runningTurn{cancel: cancel}
	key := dir + "\x00" + thread
	turnProgress.Store(key, active)
	defer turnProgress.Delete(key)
	output, err := providers.RunPrompt(ctx, provider, dir, role, input.String(), func(event providers.CanonicalEvent) {
		if event.Type == "text_delta" {
			active.mu.Lock()
			active.text.WriteString(event.Text)
			active.mu.Unlock()
		}
	}, model, effort)
	if err != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		return result, err
	}
	now = time.Now()
	assistant := ChatMessage{ID: fmt.Sprint(now.UnixNano()), Role: "assistant", Text: output, Time: now.Format("15:04"), Provider: provider}
	if err := encoder.Encode(assistant); err != nil {
		return result, err
	}
	result.Messages = append(history, user, assistant)
	if _, err := s.Checkpoint(dir, "auto: "+provider+"/"+role+" turn", nil); err != nil {
		result.Warning = "Checkpoint failed: " + err.Error()
	}
	return result, nil
}
func (s *Service) CreateWorkspaceThread(dir, id, parent string) (contextgit.ThreadMeta, error) {
	if !validThread.MatchString(id) || (parent != "" && !validThread.MatchString(parent)) {
		return contextgit.ThreadMeta{}, errors.New("invalid thread ID")
	}
	root, err := registeredRoot(dir)
	if err != nil {
		return contextgit.ThreadMeta{}, err
	}
	defer root.Close()
	if parent != "" {
		if _, err := root.Stat(".ai/threads/" + parent + "/meta.json"); err != nil {
			return contextgit.ThreadMeta{}, err
		}
	}
	return contextgit.CreateChildThread(dir, id, "New Thread", parent, nil)
}
