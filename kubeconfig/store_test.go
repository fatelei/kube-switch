package kubeconfig

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const validConfig = `apiVersion: v1
kind: Config
clusters:
- name: local
  cluster:
    server: https://127.0.0.1:6443
contexts:
- name: local
  context:
    cluster: local
    user: local
current-context: local
users:
- name: local
  user:
    token: test
`

func newTestStore(t *testing.T) Store {
	t.Helper()
	root := t.TempDir()
	return Store{
		ConfigDir:  filepath.Join(root, "configs"),
		ActivePath: filepath.Join(root, "config"),
		BackupDir:  filepath.Join(root, "backups"),
	}
}

func writeConfig(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAddListAndUse(t *testing.T) {
	store := newTestStore(t)
	source := filepath.Join(t.TempDir(), "dev.yaml")
	writeConfig(t, source, validConfig)

	if err := store.Add("dev", source); err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	configs, err := store.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(configs) != 1 || configs[0].Name != "dev" || configs[0].Current {
		t.Fatalf("List() = %#v, want one inactive dev config", configs)
	}

	if err := store.Use("dev"); err != nil {
		t.Fatalf("Use() error = %v", err)
	}
	current, err := store.Current()
	if err != nil || current.Name != "dev" || current.Context != "local" {
		t.Fatalf("Current() = %#v, %v; want dev/local", current, err)
	}

	info, err := os.Lstat(store.ActivePath)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("active config is not a symlink: %v", err)
	}
}

func TestUseBacksUpExistingRegularConfig(t *testing.T) {
	store := newTestStore(t)
	source := filepath.Join(t.TempDir(), "uat.yaml")
	writeConfig(t, source, validConfig)
	if err := store.Add("uat", source); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, store.ActivePath, "old configuration")

	if err := store.Use("uat"); err != nil {
		t.Fatalf("Use() error = %v", err)
	}
	entries, err := os.ReadDir(store.BackupDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("backup entries = %d, %v; want 1", len(entries), err)
	}
	backup, err := os.ReadFile(filepath.Join(store.BackupDir, entries[0].Name()))
	if err != nil || string(backup) != "old configuration" {
		t.Fatalf("backup = %q, %v", backup, err)
	}
}

func TestUseUnknownDoesNotReplaceActiveConfig(t *testing.T) {
	store := newTestStore(t)
	writeConfig(t, store.ActivePath, "keep me")

	err := store.Use("missing")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Use() error = %v, want ErrNotFound", err)
	}
	active, readErr := os.ReadFile(store.ActivePath)
	if readErr != nil || string(active) != "keep me" {
		t.Fatalf("active config = %q, %v", active, readErr)
	}
}

func TestAddRejectsUnsafeNameAndInvalidConfig(t *testing.T) {
	store := newTestStore(t)
	invalid := filepath.Join(t.TempDir(), "invalid.yaml")
	writeConfig(t, invalid, "not a kubeconfig")

	if err := store.Add("../prod", invalid); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("Add() error = %v, want ErrInvalidName", err)
	}
	if err := store.Add("prod", invalid); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("Add() error = %v, want ErrInvalidConfig", err)
	}
}

func TestRemoveCannotDeleteCurrentConfig(t *testing.T) {
	store := newTestStore(t)
	source := filepath.Join(t.TempDir(), "dev.yaml")
	writeConfig(t, source, validConfig)
	if err := store.Add("dev", source); err != nil {
		t.Fatal(err)
	}
	if err := store.Use("dev"); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove("dev"); !errors.Is(err, ErrCurrentConfig) {
		t.Fatalf("Remove() error = %v, want ErrCurrentConfig", err)
	}
}

func TestRemoveAndCurrentWithoutActiveConfig(t *testing.T) {
	store := newTestStore(t)
	source := filepath.Join(t.TempDir(), "uat.yaml")
	writeConfig(t, source, validConfig)
	if err := store.Add("uat", source); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove("uat"); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	if err := store.Remove("uat"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Remove() error = %v, want ErrNotFound", err)
	}
	if _, err := store.Current(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Current() error = %v, want ErrNotFound", err)
	}
}

func TestListEmptyAndUseInvalidName(t *testing.T) {
	store := newTestStore(t)
	configs, err := store.List()
	if err != nil || len(configs) != 0 {
		t.Fatalf("List() = %#v, %v; want empty list", configs, err)
	}
	if err := store.Use("../dev"); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("Use() error = %v, want ErrInvalidName", err)
	}
}

func TestExternalLinkIsNotManagedAndInvalidRemoveIsRejected(t *testing.T) {
	store := newTestStore(t)
	external := filepath.Join(t.TempDir(), "external.yaml")
	writeConfig(t, external, validConfig)
	if err := os.Symlink(external, store.ActivePath); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Current(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Current() error = %v, want ErrNotFound", err)
	}
	if err := store.Remove("../external"); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("Remove() error = %v, want ErrInvalidName", err)
	}
}

func TestSwitchingManagedConfigDoesNotCreateBackup(t *testing.T) {
	store := newTestStore(t)
	for _, name := range []string{"dev", "uat"} {
		source := filepath.Join(t.TempDir(), name+".yaml")
		writeConfig(t, source, validConfig)
		if err := store.Add(name, source); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Use("dev"); err != nil {
		t.Fatal(err)
	}
	if err := store.Use("uat"); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(store.BackupDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("backup entries = %d, want 0", len(entries))
	}
}

func TestAddFailsWhenDestinationIsDirectory(t *testing.T) {
	store := newTestStore(t)
	if err := os.MkdirAll(filepath.Join(store.ConfigDir, "dev.yaml"), 0o700); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "dev.yaml")
	writeConfig(t, source, validConfig)
	if err := store.Add("dev", source); err == nil {
		t.Fatal("Add() error = nil, want destination error")
	}
}

func TestUseRejectsNonRegularExistingConfig(t *testing.T) {
	store := newTestStore(t)
	source := filepath.Join(t.TempDir(), "dev.yaml")
	writeConfig(t, source, validConfig)
	if err := store.Add("dev", source); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(store.ActivePath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.Use("dev"); err == nil {
		t.Fatal("Use() error = nil, want existing directory error")
	}
}

func TestListHandlesConfigWithoutCurrentContext(t *testing.T) {
	store := newTestStore(t)
	source := filepath.Join(t.TempDir(), "dev.yaml")
	writeConfig(t, source, "apiVersion: v1\nkind: Config\nclusters:\n- name: local\n")
	if err := store.Add("dev", source); err != nil {
		t.Fatal(err)
	}
	configs, err := store.List()
	if err != nil || len(configs) != 1 || configs[0].Context != "" {
		t.Fatalf("List() = %#v, %v; want dev without context", configs, err)
	}
}

func TestCurrentReportsBrokenActiveLink(t *testing.T) {
	store := newTestStore(t)
	if err := os.Symlink(filepath.Join(t.TempDir(), "missing.yaml"), store.ActivePath); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Current(); err == nil {
		t.Fatal("Current() error = nil, want broken-link error")
	}
}
