package app

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/N1N4U/AIDE/internal/contextgit"
	"github.com/google/uuid"
)

var initialThreadLock sync.Mutex

func (s *Service) UpdateThread(dir, thread, action, title string) (contextgit.ThreadMeta, error) {
	var meta contextgit.ThreadMeta
	path, err := threadPath(thread, "meta.json")
	if err != nil {
		return meta, err
	}
	if !turnLock.TryLock() {
		return meta, errors.New("finish the active chat turn before changing threads")
	}
	defer turnLock.Unlock()
	root, err := registeredRoot(dir)
	if err != nil {
		return meta, err
	}
	defer root.Close()
	data, err := root.ReadFile(path)
	if err != nil {
		return meta, err
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return meta, err
	}
	if meta.Deleted && action != "restore" {
		return meta, errors.New("thread is in trash")
	}
	switch action {
	case "pin":
		meta.Pinned = !meta.Pinned
	case "unread":
		meta.Unread = !meta.Unread
	case "archive":
		meta.Archived = true
	case "restore":
		meta.Archived = false
		meta.Deleted = false
	case "trash":
		meta.Deleted = true
	case "retitle":
		meta.Retitle = true
	case "rename":
		title = strings.Join(strings.Fields(title), " ")
		if title == "" || len([]rune(title)) > 100 {
			return meta, errors.New("enter a title between 1 and 100 characters")
		}
		meta.Title = title
		meta.Retitle = false
	default:
		return meta, errors.New("unknown thread operation")
	}
	meta.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	data, err = json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return meta, err
	}
	temp := path + "." + uuid.NewString() + ".tmp"
	defer root.Remove(temp)
	if err := root.WriteFile(temp, append(data, '\n'), 0644); err != nil {
		return meta, err
	}
	return meta, root.Rename(temp, path)
}

func threadIsAvailable(root *os.Root, id string) error {
	seen := map[string]bool{}
	for id != "" {
		if seen[id] {
			return errors.New("thread has an invalid parent cycle")
		}
		seen[id] = true
		path, err := threadPath(id, "meta.json")
		if err != nil {
			return err
		}
		data, err := root.ReadFile(path)
		if err != nil {
			return err
		}
		var meta contextgit.ThreadMeta
		if err := json.Unmarshal(data, &meta); err != nil {
			return err
		}
		if meta.Deleted || meta.Archived {
			return errors.New("restore the thread before starting a turn")
		}
		id = meta.ParentID
	}
	return nil
}
func ensureInitialThread(dir string) error {
	initialThreadLock.Lock()
	defer initialThreadLock.Unlock()
	root, err := registeredRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	initial := ".ai/threads/default"
	if _, err := root.Stat(initial + "/meta.json"); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	title := "General"
	if _, err := root.Stat(initial); errors.Is(err, os.ErrNotExist) {
		threads, err := contextgit.ListThreads(root.Name())
		if err != nil || len(threads) > 0 {
			return err
		}
		title = "New Thread"
	} else if err != nil {
		return err
	}
	if err := root.MkdirAll(initial, 0755); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	data, err := json.MarshalIndent(contextgit.ThreadMeta{ID: "default", Title: title, CreatedAt: now, UpdatedAt: now}, "", "  ")
	if err != nil {
		return err
	}
	temp := initial + "/meta." + uuid.NewString() + ".tmp"
	defer root.Remove(temp)
	if err := root.WriteFile(temp, append(data, '\n'), 0644); err != nil {
		return err
	}
	return root.Rename(temp, initial+"/meta.json")
}
