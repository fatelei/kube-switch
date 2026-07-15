package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fatelei/kube-switch/kubeconfig"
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

func testStore(t *testing.T) kubeconfig.Store {
	t.Helper()
	root := t.TempDir()
	return kubeconfig.Store{
		ConfigDir:  filepath.Join(root, "configs"),
		ActivePath: filepath.Join(root, "config"),
		BackupDir:  filepath.Join(root, "backups"),
	}
}

func TestRunAddUseCurrentAndList(t *testing.T) {
	store := testStore(t)
	source := filepath.Join(t.TempDir(), "dev.yaml")
	if err := os.WriteFile(source, []byte(validConfig), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{{"add", "dev", source}, {"use", "dev"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr, store); code != 0 {
			t.Fatalf("run(%q) = %d, stderr = %s", args, code, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"current"}, &stdout, &stderr, store); code != 0 {
		t.Fatalf("current exit = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "dev") || !strings.Contains(stdout.String(), "local") {
		t.Fatalf("current output = %q", stdout.String())
	}

	stdout.Reset()
	if code := run([]string{"list"}, &stdout, &stderr, store); code != 0 {
		t.Fatalf("list exit = %d, stderr = %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "* dev") {
		t.Fatalf("list output = %q", stdout.String())
	}
}

func TestRunReportsUsageForInvalidCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"wat"}, &stdout, &stderr, testStore(t)); code != 2 {
		t.Fatalf("run() = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "Usage:") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunHelpRemoveAndCommandErrors(t *testing.T) {
	store := testStore(t)
	source := filepath.Join(t.TempDir(), "uat.yaml")
	if err := os.WriteFile(source, []byte(validConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"help"}, &stdout, &stderr, store); code != 0 || !strings.Contains(stdout.String(), "kcfg use") {
		t.Fatalf("help = %d, %q", code, stdout.String())
	}
	stdout.Reset()
	if code := run([]string{"add", "uat", source}, &stdout, &stderr, store); code != 0 {
		t.Fatalf("add = %d, %s", code, stderr.String())
	}
	if code := run([]string{"remove", "uat"}, &stdout, &stderr, store); code != 0 {
		t.Fatalf("remove = %d, %s", code, stderr.String())
	}
	stderr.Reset()
	if code := run([]string{"use", "missing"}, &stdout, &stderr, store); code != 1 || !strings.Contains(stderr.String(), "not found") {
		t.Fatalf("missing use = %d, %q", code, stderr.String())
	}
	stderr.Reset()
	if code := run([]string{"add", "dev"}, &stdout, &stderr, store); code != 2 || !strings.Contains(stderr.String(), "Usage:") {
		t.Fatalf("bad add = %d, %q", code, stderr.String())
	}
}

func TestMainUsesDefaultStore(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	oldArgs, oldExit := os.Args, exit
	t.Cleanup(func() {
		os.Args = oldArgs
		exit = oldExit
	})
	os.Args = []string{"kcfg", "help"}
	code := -1
	exit = func(value int) { code = value }
	main()
	if code != 0 {
		t.Fatalf("main exit = %d, want 0", code)
	}
	store := defaultStore()
	if !strings.HasSuffix(store.ActivePath, ".kube/config") {
		t.Fatalf("default active path = %q", store.ActivePath)
	}
}
