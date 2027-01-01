package app

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

func (s *Service) ValidateAttachments(dir string, paths []string) ([]string, error) {
	root, err := registeredRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	valid := make([]string, 0, len(paths))
	for _, path := range paths {
		if _, err := root.Stat(path); err != nil {
			return nil, fmt.Errorf("attachment %s is outside the workspace or unavailable: %w", path, err)
		}
		valid = append(valid, filepath.ToSlash(path))
	}
	return valid, nil
}

func (s *Service) attachmentContext(dir string, paths []string) (string, error) {
	root, err := registeredRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	var context strings.Builder
	remaining := 24000
	for _, path := range paths {
		file, err := root.Open(path)
		if err != nil {
			return "", err
		}
		info, err := file.Stat()
		if err != nil {
			file.Close()
			return "", err
		}
		fmt.Fprintf(&context, "\n\nUser attachment %q\n", path)
		if info.Mode().IsRegular() && remaining > 0 && info.Size() <= int64(remaining) {
			data, err := io.ReadAll(io.LimitReader(file, int64(remaining)+1))
			if err != nil {
				file.Close()
				return "", err
			}
			if len(data) <= remaining && utf8.Valid(data) && !strings.ContainsRune(string(data), 0) {
				context.Write(data)
				remaining -= len(data)
			}
		}
		file.Close()
	}
	return context.String(), nil
}
