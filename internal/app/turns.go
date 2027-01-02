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
	"github.com/N1N4U/AIDE/internal/router"
	"github.com/N1N4U/AIDE/internal/settings"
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
	activity   []string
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

func (s *Service) ReadTurnActivity(dir, thread string) []string {
	active, ok := turnProgress.Load(dir + "\x00" + thread)
	if !ok {
		return nil
	}
	turn := active.(*runningTurn)
	turn.mu.Lock()
	defer turn.mu.Unlock()
	return append([]string(nil), turn.activity...)
}

func (s *Service) CancelThreadTurn(dir, thread string) {
	if active, ok := turnProgress.Load(dir + "\x00" + thread); ok {
		active.(*runningTurn).cancel()
	}
}

type ChatMessage struct {
	Activity    []string `json:"activity,omitempty"`
	Attachments []string `json:"attachments,omitempty"`
	ID          string   `json:"id"`
	Role        string   `json:"role"`
	Text        string   `json:"text"`
	Time        string   `json:"time"`
	Provider    string   `json:"provider,omitempty"`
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

func (s *Service) RunThreadTurn(dir, thread, provider, role, prompt, model, effort string, attachments []string) (ThreadTurn, error) {
	if !turnLock.TryLock() {
		return ThreadTurn{}, errors.New("another provider turn is running")
	}
	defer turnLock.Unlock()
	var result ThreadTurn
	if thread == "default" {
		if err := ensureInitialThread(dir); err != nil {
			return result, err
		}
	}
	path, err := threadPath(thread, "messages.jsonl")
	if err != nil {
		return result, err
	}
	root, err := registeredRoot(dir)
	if err != nil {
		return result, err
	}
	defer root.Close()
	if err := threadIsAvailable(root, thread); err != nil {
		return result, err
	}
	history, err := s.LoadThreadMessages(dir, thread)
	if err != nil {
		return result, err
	}
	// True mid-thread handoff: when switching providers inside the same thread,
	// generate a fresh structured handoff.md packet BEFORE assembling the prompt
	// so the new provider's very first turn receives it.
	if last := len(history) - 1; last >= 0 {
		prevProvider := ""
		for i := last; i >= 0; i-- {
			if history[i].Role == "assistant" && history[i].Provider != "" {
				prevProvider = history[i].Provider
				break
			}
		}
		if prevProvider != "" && prevProvider != provider {
			summaryGoal := prompt
			if len(summaryGoal) > 200 {
				summaryGoal = summaryGoal[:200] + "…"
			}
			nodes, _ := contextgit.ListNodes(dir)
			nodeIDs := make([]string, 0, len(nodes))
			for _, n := range nodes {
				if len(nodeIDs) < 6 {
					nodeIDs = append(nodeIDs, n.ID)
				}
			}
			_, _ = router.BuildHandoff(dir, thread, summaryGoal, role, "Continue seamlessly from "+prevProvider, nodeIDs)
		}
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
	contextEnd := input.Len()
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
		if len(message.Attachments) > 0 {
			fmt.Fprintf(&input, "\nAttached paths: %q", message.Attachments)
		}
	}
	requestStart := input.Len()
	var titleMeta contextgit.ThreadMeta
	if data, err := root.ReadFile(metaPath); err == nil {
		_ = json.Unmarshal(data, &titleMeta)
	}
	wantsTitle := titleMeta.Title == "New Thread" || titleMeta.Retitle
	if wantsTitle {
		input.WriteString("\n\nFor this new thread, put a short descriptive title on the first line starting with AIDE-TITLE: in your answer. Then respond normally. Do not include secrets or paths in the title.")
	}
	fmt.Fprintf(&input, "\n\nCurrent user request\n%s", prompt)
	if len(attachments) > 20 {
		return result, errors.New("attach at most 20 paths")
	}
	if len(attachments) > 0 {
		content, err := s.attachmentContext(dir, attachments)
		if err != nil {
			return result, err
		}
		input.WriteString(content)
	}
	baseline, baselineErr := contextgit.DetectDrift(dir)
	if baselineErr == nil && len(baseline.Added)+len(baseline.Modified)+len(baseline.Deleted) > 0 {
		_, baselineErr = s.Checkpoint(dir, "Workspace changes present before the agent turn", nil)
	}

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
	user := ChatMessage{ID: fmt.Sprint(now.UnixNano()), Role: "user", Text: prompt, Attachments: attachments, Time: now.Format("15:04")}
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

	var antigravitySession string
	sessionPath := ".ai/cache/" + thread + ".agy-session"
	providerDriver := provider
	providerInst, hasProviderInst := providers.GetInstance(provider)
	if hasProviderInst {
		providerDriver = providerInst.Driver
	}
	if providerDriver == "antigravity" {
		selection := providers.ACPSelection{Model: model, Effort: effort, OnSession: func(id string) {
			antigravitySession = id
		}}
		if hasProviderInst {
			selection.BinaryPath = providerInst.BinaryPath
			selection.Env = providers.BuildProcessEnv(providerInst)
		}
		if last := len(history) - 1; last >= 0 && history[last].Role == "assistant" && history[last].Provider == provider {
			if data, err := root.ReadFile(sessionPath); err == nil {
				var previous struct{ ID, MessageID string }
				if json.Unmarshal(data, &previous) == nil && previous.MessageID == history[last].ID {
					selection.ResumeID = previous.ID
					selection.ResumePrompt = input.String()[:contextEnd] + input.String()[requestStart:]
				}
			}
		}
		err = providers.RunAntigravity(ctx, dir, input.String(), onText, func(req providers.PermissionRequest) string {
			if !req.Question {
				if cfg, cerr := settings.Load(); cerr == nil {
					if autoID := autoApproveOption(cfg.PermissionMode, req); autoID != "" {
						return autoID
					}
				}
			}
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
		}, selection)
	} else {
		permMode := "supervised"
		if cfg, cerr := settings.Load(); cerr == nil {
			permMode = cfg.PermissionMode
		}
		_, err = providers.RunPrompt(ctx, provider, dir, role, input.String(), func(event providers.CanonicalEvent) {
			if event.Type == "text_delta" {
				onText(event.Text)
			} else if event.Type == "activity" {
				active.mu.Lock()
				if len(active.activity) < 60 {
					active.activity = append(active.activity, event.Text)
				}
				active.mu.Unlock()
			}
		}, model, effort, permMode)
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
		titleMeta.Retitle = false
		titleMeta.UpdatedAt = now.UTC().Format(time.RFC3339)
		if data, err := json.MarshalIndent(titleMeta, "", "  "); err == nil {
			if err := root.WriteFile(metaPath, append(data, '\n'), 0644); err != nil {
				result.Warning = "Could not save thread title: " + err.Error()
			}
		}
	}
	active.mu.Lock()
	output := active.text.String()
	activity := append([]string(nil), active.activity...)
	active.mu.Unlock()
	assistant := ChatMessage{ID: fmt.Sprint(now.UnixNano()), Role: "assistant", Text: output, Activity: activity, Time: now.Format("15:04"), Provider: provider}
	if err := encoder.Encode(assistant); err != nil {
		return result, err
	}
	if antigravitySession != "" {
		data, err := json.Marshal(struct{ ID, MessageID string }{antigravitySession, assistant.ID})
		if err == nil && root.MkdirAll(".ai/cache", 0700) == nil {
			_ = root.WriteFile(sessionPath, data, 0600)
		}
	}
	result.Messages = append(history, user, assistant)
	if baselineErr != nil {
		result.Warning = strings.TrimSpace(result.Warning + " Automatic checkpoint skipped: " + baselineErr.Error())
	} else {
		drift, err := contextgit.DetectDrift(dir)
		if err == nil && len(drift.Added)+len(drift.Modified)+len(drift.Deleted) > 0 {
			_, err = s.Checkpoint(dir, "Workspace changes observed during "+provider+"/"+role+" turn", nil)
		}
		if err != nil {
			result.Warning = strings.TrimSpace(result.Warning + " Checkpoint failed: " + err.Error())
		}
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
		if err := threadIsAvailable(root, parent); err != nil {
			return contextgit.ThreadMeta{}, err
		}
	}
	return contextgit.CreateChildThread(dir, id, "New Thread", parent, nil)
}

func autoApproveOption(mode string, req providers.PermissionRequest) string {
	findAllow := func() string {
		for _, opt := range req.Options {
			if opt.Kind == "allow_once" {
				return opt.ID
			}
		}
		return ""
	}
	title := strings.ToLower(req.Title)
	switch mode {
	case "full_access":
		return findAllow()
	case "auto_accept_edits":
		for _, kw := range []string{"edit", "write", "patch", "create", "replace", "update file"} {
			if strings.Contains(title, kw) {
				return findAllow()
			}
		}
	case "auto":
		destructive := []string{"rm ", "remove-item", "del ", "rmdir", "git push", "git reset", "format", "drop "}
		for _, bad := range destructive {
			if strings.Contains(title, bad) {
				return ""
			}
		}
		return findAllow()
	}
	return ""
}
