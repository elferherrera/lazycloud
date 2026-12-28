package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cloudreg "github.com/elferherrera/lazycloud/pkg/cloud"
)

// cloudTestDeps builds deps with the cloud seams stubbed, so no test
// path touches the real config file or env.
func cloudTestDeps(t *testing.T) (deps, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	t.Setenv("LAZYCLOUD_CLOUD", "")
	t.Setenv("HOME", t.TempDir())
	d, stdout, stderr := testDeps(t, Fetchers{})
	d.resolveCloud = func() (cloudreg.Resolved, error) {
		return cloudreg.Resolve("", "", "")
	}
	var saved []string
	d.saveConfiguredCloud = func(name string) error {
		saved = append(saved, name)
		return nil
	}
	t.Cleanup(func() { _ = saved })
	return d, stdout, stderr
}

func TestExecuteCloudListsClouds(t *testing.T) {
	d, stdout, stderr := cloudTestDeps(t)
	if code := ExecuteDeps([]string{"lazycloud", "cloud"}, stdout, stderr, d); code != exitOK {
		t.Fatalf("exit = %d; stderr: %s", code, stderr.String())
	}
	var got []map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout not JSON: %v\n%s", err, stdout.String())
	}
	if len(got) != len(cloudreg.Names()) {
		t.Fatalf("clouds = %d rows, want %d: %v", len(got), len(cloudreg.Names()), got)
	}
	// Names arrive sorted, gcp first.
	if got[0]["name"] != cloudreg.GCP {
		t.Errorf("first cloud = %v, want gcp", got[0]["name"])
	}
	if got[0]["active"] != true {
		t.Errorf("gcp active = %v, want true", got[0]["active"])
	}
	if !strings.HasSuffix(got[0]["cache"].(string), "cache.db") {
		t.Errorf("gcp cache = %v, want cache.db path", got[0]["cache"])
	}
	for _, c := range got[1:] {
		if c["active"] == true {
			t.Errorf("cloud %v must not be active", c["name"])
		}
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
}

func TestExecuteCloudListSameAsBare(t *testing.T) {
	d, stdout, _ := cloudTestDeps(t)
	if code := ExecuteDeps([]string{"lazycloud", "cloud", "list"}, stdout, new(bytes.Buffer), d); code != exitOK {
		t.Fatalf("exit = %d", code)
	}
	var got []map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout not JSON: %v", err)
	}
	if len(got) != len(cloudreg.Names()) {
		t.Fatalf("clouds = %d rows, want %d", len(got), len(cloudreg.Names()))
	}
}

func TestExecuteCloudActiveFollowsResolve(t *testing.T) {
	d, stdout, stderr := cloudTestDeps(t)
	d.resolveCloud = func() (cloudreg.Resolved, error) {
		return cloudreg.Resolve(cloudreg.Nebius, "", "")
	}
	if code := ExecuteDeps([]string{"lazycloud", "cloud"}, stdout, stderr, d); code != exitOK {
		t.Fatalf("exit = %d; stderr: %s", code, stderr.String())
	}
	var got []map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout not JSON: %v", err)
	}
	for _, c := range got {
		active := c["name"] == cloudreg.Nebius
		if c["active"].(bool) != active {
			t.Errorf("cloud %v active = %v", c["name"], c["active"])
		}
	}
}

func TestExecuteCloudListResolveError(t *testing.T) {
	d, _, stderr := cloudTestDeps(t)
	d.resolveCloud = func() (cloudreg.Resolved, error) {
		return cloudreg.Resolved{}, errors.New("config unreadable")
	}
	if code := ExecuteDeps([]string{"lazycloud", "cloud"}, new(bytes.Buffer), stderr, d); code != exitError {
		t.Fatalf("exit = %d, want 3", code)
	}
	if !strings.Contains(stderr.String(), "config unreadable") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestExecuteCloudUsePersists(t *testing.T) {
	d, stdout, stderr := cloudTestDeps(t)
	var saved []string
	d.saveConfiguredCloud = func(name string) error {
		saved = append(saved, name)
		return nil
	}
	if code := ExecuteDeps([]string{"lazycloud", "cloud", "use", cloudreg.Nebius}, stdout, stderr, d); code != exitOK {
		t.Fatalf("exit = %d; stderr: %s", code, stderr.String())
	}
	if len(saved) != 1 || saved[0] != cloudreg.Nebius {
		t.Fatalf("saved = %v, want [nebius]", saved)
	}
	if strings.TrimSpace(stdout.String()) != cloudreg.Nebius {
		t.Errorf("stdout = %q, want nebius", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
}

func TestExecuteCloudUseRealConfigWritesKey(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	d, stdout, stderr := testDeps(t, Fetchers{})
	d.resolveCloud = func() (cloudreg.Resolved, error) { return cloudreg.Resolve("", "", "") }
	if code := ExecuteDeps([]string{"lazycloud", "cloud", "use", cloudreg.Nebius}, stdout, stderr, d); code != exitOK {
		t.Fatalf("exit = %d; stderr: %s", code, stderr.String())
	}
	path := filepath.Join(home, ".config", "lazycloud", "config.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading config: %v", err)
	}
	if !strings.Contains(string(data), "cloud: nebius") {
		t.Fatalf("config missing cloud key:\n%s", data)
	}
}

func TestExecuteCloudUseUnknownName(t *testing.T) {
	d, _, stderr := cloudTestDeps(t)
	if code := ExecuteDeps([]string{"lazycloud", "cloud", "use", "aws"}, new(bytes.Buffer), stderr, d); code != exitUsage {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "valid:") {
		t.Errorf("stderr should list valid clouds: %q", stderr.String())
	}
}

func TestExecuteCloudUseEnvWarning(t *testing.T) {
	d, stdout, stderr := cloudTestDeps(t)
	t.Setenv("LAZYCLOUD_CLOUD", cloudreg.GCP)
	d.envCloud = func() string { return cloudreg.GCP }
	if code := ExecuteDeps([]string{"lazycloud", "cloud", "use", cloudreg.Nebius}, stdout, stderr, d); code != exitOK {
		t.Fatalf("exit = %d; stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), cloudreg.EnvCloud) {
		t.Errorf("stderr should warn about the env override: %q", stderr.String())
	}
	if strings.TrimSpace(stdout.String()) != cloudreg.Nebius {
		t.Errorf("stdout = %q, want nebius", stdout.String())
	}
}

func TestExecuteCloudUseNoEnvWarningWhenUnset(t *testing.T) {
	d, stdout, stderr := cloudTestDeps(t)
	d.envCloud = func() string { return "" }
	if code := ExecuteDeps([]string{"lazycloud", "cloud", "use", cloudreg.Nebius}, stdout, stderr, d); code != exitOK {
		t.Fatalf("exit = %d", code)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty without env", stderr.String())
	}
}

func TestExecuteCloudUseMissingName(t *testing.T) {
	d, _, stderr := cloudTestDeps(t)
	if code := ExecuteDeps([]string{"lazycloud", "cloud", "use"}, new(bytes.Buffer), stderr, d); code != exitUsage {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "usage:") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestExecuteCloudUseExtraArg(t *testing.T) {
	d, _, stderr := cloudTestDeps(t)
	args := []string{"lazycloud", "cloud", "use", cloudreg.Nebius, "extra"}
	if code := ExecuteDeps(args, new(bytes.Buffer), stderr, d); code != exitUsage {
		t.Fatalf("exit = %d, want 1", code)
	}
}

func TestExecuteCloudListExtraArg(t *testing.T) {
	d, _, stderr := cloudTestDeps(t)
	if code := ExecuteDeps([]string{"lazycloud", "cloud", "list", "extra"}, new(bytes.Buffer), stderr, d); code != exitUsage {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "unexpected argument") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestExecuteCloudUnknownSubcommand(t *testing.T) {
	d, _, stderr := cloudTestDeps(t)
	if code := ExecuteDeps([]string{"lazycloud", "cloud", "frob"}, new(bytes.Buffer), stderr, d); code != exitUsage {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "valid: list, use") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestExecuteCloudUseSaveError(t *testing.T) {
	d, _, stderr := cloudTestDeps(t)
	d.saveConfiguredCloud = func(string) error { return errors.New("disk full") }
	if code := ExecuteDeps([]string{"lazycloud", "cloud", "use", cloudreg.Nebius}, new(bytes.Buffer), stderr, d); code != exitError {
		t.Fatalf("exit = %d, want 3", code)
	}
	if !strings.Contains(stderr.String(), "disk full") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

// TestExecuteCloudThroughProduction runs the production Execute: the
// real config path (HOME redirected) proves defaultDeps wires the
// seams without wireCloudDeps help.
func TestExecuteCloudThroughProduction(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LAZYCLOUD_CLOUD", "")
	stdout, stderr := new(bytes.Buffer), new(bytes.Buffer)
	if code := Execute([]string{"lazycloud", "cloud"}, stdout, stderr, "test"); code != exitOK {
		t.Fatalf("exit = %d; stderr: %s", code, stderr.String())
	}
	var got []map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("stdout not JSON: %v", err)
	}
	if len(got) < 2 {
		t.Fatalf("clouds = %d rows, want the registered clouds", len(got))
	}
}

func TestWireCloudDepsFillsNilSeams(t *testing.T) {
	d := wireCloudDeps(deps{})
	if d.resolveCloud == nil || d.saveConfiguredCloud == nil || d.envCloud == nil {
		t.Fatal("wireCloudDeps must fill resolveCloud, saveConfiguredCloud, envCloud")
	}
}

func TestDefaultResolveCloudConfigBeatsDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LAZYCLOUD_CLOUD", "")
	if err := os.MkdirAll(filepath.Join(home, ".config", "lazycloud"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".config", "lazycloud", "config.yaml")
	if err := os.WriteFile(path, []byte("cloud: nebius\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := defaultResolveCloud()
	if err != nil {
		t.Fatalf("defaultResolveCloud: %v", err)
	}
	if p.Provider.Name != cloudreg.Nebius {
		t.Fatalf("resolved = %q, want nebius", p.Provider.Name)
	}
	if p.Source != cloudreg.SourceConfig {
		t.Fatalf("source = %q, want config", p.Source)
	}
}
