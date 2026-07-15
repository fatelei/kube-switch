// Package kubeconfig manages named kubeconfig files and the active config link.
package kubeconfig

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	// ErrNotFound indicates that a named kubeconfig does not exist.
	ErrNotFound = errors.New("kubeconfig not found")
	// ErrInvalidName indicates that a name is unsafe for use as a filename.
	ErrInvalidName = errors.New("invalid configuration name")
	// ErrInvalidConfig indicates that a source file does not look like a kubeconfig.
	ErrInvalidConfig = errors.New("invalid kubeconfig")
	// ErrCurrentConfig indicates that the selected kubeconfig cannot be removed.
	ErrCurrentConfig = errors.New("cannot remove the active kubeconfig")
)

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// Store describes the files that kube-switch manages.
type Store struct {
	ConfigDir  string
	ActivePath string
	BackupDir  string
}

// Config describes a saved kubeconfig.
type Config struct {
	Name    string
	Path    string
	Current bool
	Context string
}

// Add copies source to the store under name after a lightweight kubeconfig check.
func (s Store) Add(name, source string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("%w: %q", ErrInvalidName, name)
	}
	if err := validateKubeconfig(source); err != nil {
		return err
	}
	if err := os.MkdirAll(s.ConfigDir, 0o700); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	from, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("open source: %w", err)
	}
	defer from.Close()

	to, err := os.OpenFile(s.path(name), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("create saved config: %w", err)
	}
	_, copyErr := io.Copy(to, from)
	closeErr := to.Close()
	if copyErr != nil {
		return fmt.Errorf("copy config: %w", copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close saved config: %w", closeErr)
	}
	return nil
}

// List returns all saved configs in name order.
func (s Store) List() ([]Config, error) {
	entries, err := os.ReadDir(s.ConfigDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read config directory: %w", err)
	}
	active, _ := s.activeTarget()
	configs := make([]Config, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".yaml" {
			continue
		}
		path := filepath.Join(s.ConfigDir, entry.Name())
		name := strings.TrimSuffix(entry.Name(), ".yaml")
		configs = append(configs, Config{
			Name:    name,
			Path:    path,
			Current: active == path,
			Context: currentContext(path),
		})
	}
	sort.Slice(configs, func(i, j int) bool { return configs[i].Name < configs[j].Name })
	return configs, nil
}

// Use atomically switches the active kubeconfig to the saved config named name.
func (s Store) Use(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("%w: %q", ErrInvalidName, name)
	}
	target := s.path(name)
	if _, err := os.Stat(target); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: %s", ErrNotFound, name)
	} else if err != nil {
		return fmt.Errorf("check saved config: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.ActivePath), 0o700); err != nil {
		return fmt.Errorf("create kube directory: %w", err)
	}
	if err := s.backupUnmanagedActive(); err != nil {
		return err
	}

	temporary := s.ActivePath + ".kube-switch-tmp"
	if err := os.Remove(temporary); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove stale temporary link: %w", err)
	}
	absoluteTarget, err := filepath.Abs(target)
	if err != nil {
		return fmt.Errorf("resolve config path: %w", err)
	}
	if err := os.Symlink(absoluteTarget, temporary); err != nil {
		return fmt.Errorf("create config link: %w", err)
	}
	if err := os.Rename(temporary, s.ActivePath); err != nil {
		_ = os.Remove(temporary)
		return fmt.Errorf("activate config: %w", err)
	}
	return nil
}

// Current returns the active saved kubeconfig.
func (s Store) Current() (Config, error) {
	target, err := s.activeTarget()
	if err != nil {
		return Config{}, err
	}
	if target == "" {
		return Config{}, fmt.Errorf("%w: no managed config is active", ErrNotFound)
	}
	name := strings.TrimSuffix(filepath.Base(target), ".yaml")
	return Config{Name: name, Path: target, Current: true, Context: currentContext(target)}, nil
}

// Remove deletes a saved kubeconfig unless it is active.
func (s Store) Remove(name string) error {
	if !validName.MatchString(name) {
		return fmt.Errorf("%w: %q", ErrInvalidName, name)
	}
	target := s.path(name)
	active, _ := s.activeTarget()
	if active == target {
		return fmt.Errorf("%w: %s", ErrCurrentConfig, name)
	}
	if err := os.Remove(target); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: %s", ErrNotFound, name)
	} else if err != nil {
		return fmt.Errorf("remove config: %w", err)
	}
	return nil
}

func (s Store) path(name string) string { return filepath.Join(s.ConfigDir, name+".yaml") }

func (s Store) activeTarget() (string, error) {
	info, err := os.Lstat(s.ActivePath)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("inspect active config: %w", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return "", nil
	}
	target, err := filepath.EvalSymlinks(s.ActivePath)
	if err != nil {
		return "", fmt.Errorf("resolve active config: %w", err)
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return "", fmt.Errorf("resolve active config path: %w", err)
	}
	configDir, err := filepath.EvalSymlinks(s.ConfigDir)
	if errors.Is(err, os.ErrNotExist) {
		configDir, err = filepath.Abs(s.ConfigDir)
	}
	if err != nil {
		return "", fmt.Errorf("resolve config directory: %w", err)
	}
	rel, err := filepath.Rel(configDir, target)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.Dir(rel) != "." || filepath.Ext(rel) != ".yaml" {
		return "", nil
	}
	return s.path(strings.TrimSuffix(rel, ".yaml")), nil
}

func (s Store) backupUnmanagedActive() error {
	info, err := os.Lstat(s.ActivePath)
	if errors.Is(err, os.ErrNotExist) || info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect existing config: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("existing kubeconfig is not a regular file")
	}
	if err := os.MkdirAll(s.BackupDir, 0o700); err != nil {
		return fmt.Errorf("create backup directory: %w", err)
	}
	backup := filepath.Join(s.BackupDir, "config-"+time.Now().UTC().Format("20060102T150405.000000000Z")+".yaml")
	from, err := os.Open(s.ActivePath)
	if err != nil {
		return fmt.Errorf("open existing config: %w", err)
	}
	defer from.Close()
	to, err := os.OpenFile(backup, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create backup: %w", err)
	}
	_, copyErr := io.Copy(to, from)
	closeErr := to.Close()
	if copyErr != nil {
		return fmt.Errorf("copy backup: %w", copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close backup: %w", closeErr)
	}
	return nil
}

func validateKubeconfig(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open source: %w", err)
	}
	defer file.Close()
	hasVersion, hasClusters := false, false
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		hasVersion = hasVersion || strings.HasPrefix(line, "apiVersion:")
		hasClusters = hasClusters || line == "clusters:"
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read source: %w", err)
	}
	if !hasVersion || !hasClusters {
		return ErrInvalidConfig
	}
	return nil
}

func currentContext(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if value, ok := strings.CutPrefix(line, "current-context:"); ok {
			return strings.Trim(strings.TrimSpace(value), "\"'")
		}
	}
	return ""
}
