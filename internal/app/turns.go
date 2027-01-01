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
	"github.com/google/uuid"
)

var validThread = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,80}$`)
var turnLock sync.Mutex
var turnProgress sync.Map

type runningTurn struct {
	mu         sync.Mutex
	cancel     context.CancelFunc
	text       strings.Builder
	permission *pendingPermission
}

type PermissionCard struct {
	Question bool                         `json:"question"`
	ID       string                       `json:"id"`
	Title    string                       `json:"title"`
	Options  []providers.PermissionOption `json:"options"`
}
type pendingPermission struct {
	card     PermissionCard
	selected chan string
}

func (s *Service) ReadTurnPermission(dir, thread string) *PermissionCard {
	active, ok := turnProgress.Load(dir + "\x00" + thread)
	if !ok {
		return nil
	}
	turn := active.(*runningTurn)
	turn.mu.Lock()
	defer turn.mu.Unlock()
	if turn.permission == nil {
		return nil
	}
	return &turn.permission.card
}
func (s *Service) RespondTurnPermission(dir, thread, id, option string) error {
	active, ok := turnProgress.Load(dir + "\x00" + thread)
	if !ok {
		return errors.New("turn is closed")
	}
	turn := active.(*runningTurn)
	turn.mu.Lock()
	defer turn.mu.Unlock()
	request := turn.permission
	if request == nil || request.card.ID != id {
		return errors.New("permission request is closed")
	}
	if option != "" {
		found := false
		for _, candidate := range request.card.Options {
			if candidate.ID == option {
				found = true
				break
			}
		}
		if !found {
			return errors.New("unknown permission option")
		}
	}
	turn.permission = nil
	request.selected <- option
	return nil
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
	var titleMeta contextgit.ThreadMeta
	if data, err := root.ReadFile(metaPath); err == nil {
		_ = json.Unmarshal(data, &titleMeta)
	}
	wantsTitle := titleMeta.Title == "New Thread"
	if wantsTitle {
		input.WriteString("\n\nFor this new thread, put a short descriptive title on the first line starting with AIDE-TITLE: in your answer. Then respond normally. Do not include secrets or paths in the title.")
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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	active := &runningTurn{cancel: cancel}
	key := dir + "\x00" + thread
	turnProgress.Store(key, active)
	defer turnProgress.Delete(key)
	var generatedTitle string
	waitingTitle := wantsTitle
	titleBuffer := ""
	flushTitle := func(line string) {
		if title, ok := strings.CutPrefix(strings.TrimSpace(line), "AIDE-TITLE:"); ok {
			candidate := []rune(strings.Join(strings.Fields(title), " "))
			if len(candidate) > 64 {
				candidate = append(candidate[:61], '.', '.', '.')
			}
			if len(candidate) > 0 {
				generatedTitle = string(candidate)
			}
			return
		}
		active.text.WriteString(line)
	}
	onText := func(text string) {
		active.mu.Lock()
		defer active.mu.Unlock()
		if waitingTitle {
			titleBuffer += text
			line, remainder, found := strings.Cut(titleBuffer, "\n")
			if !found && len(titleBuffer) <= 512 {
				return
			}
			if found {
				flushTitle(line + "\n")
			} else {
				active.text.WriteString(line)
			}
			text = remainder
			waitingTitle = false
			titleBuffer = ""
		}
		active.text.WriteString(text)
	}

	if provider == "antigravity" {
		err = providers.RunAntigravity(ctx, dir, input.String(), onText, func(req providers.PermissionRequest) string {
			pending := &pendingPermission{card: PermissionCard{ID: uuid.NewString(), Title: req.Title, Question: req.Question, Options: req.Options}, selected: make(chan string, 1)}
			active.mu.Lock()
			active.permission = pending
			active.mu.Unlock()
			select {
			case decision := <-pending.selected:
				return decision
			case <-ctx.Done():
				return ""
			}
		})
	} else {
		_, err = providers.RunPrompt(ctx, provider, dir, role, input.String(), func(event providers.CanonicalEvent) {
			if event.Type == "text_delta" {
				onText(event.Text)
			}
		}, model, effort)
	}
	if waitingTitle {
		active.mu.Lock()
		flushTitle(titleBuffer)
		active.mu.Unlock()
	}

	if err != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		return result, err
	}
	now = time.Now()
	if generatedTitle != "" {
		titleMeta.Title = generatedTitle
		titleMeta.UpdatedAt = now.UTC().Format(time.RFC3339)
		if data, err := json.MarshalIndent(titleMeta, "", "  "); err == nil {
			if err := root.WriteFile(metaPath, append(data, '\n'), 0644); err != nil {
				result.Warning = "Could not save thread title: " + err.Error()
			}
		}
	}
	active.mu.Lock()
	output := active.text.String()
	active.mu.Unlock()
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
	if parent != "" && parent != "default" {
		if _, err := root.Stat(".ai/threads/" + parent + "/meta.json"); err != nil {
			return contextgit.ThreadMeta{}, err
		}
	}
	return contextgit.CreateChildThread(dir, id, "New Thread", parent, nil)
}
