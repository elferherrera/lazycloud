package cloud

import (
	"strings"
	"testing"
)

func TestResolveDefaultIsGCP(t *testing.T) {
	r, err := Resolve("", "", "")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if r.Provider.Name != GCP {
		t.Fatalf("Resolve() name = %q, want %q", r.Provider.Name, GCP)
	}
	if r.Source != SourceDefault {
		t.Fatalf("Resolve() source = %q, want %q", r.Source, SourceDefault)
	}
}

func TestResolveFlagWins(t *testing.T) {
	r, err := Resolve(GCP, Nebius, Nebius)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if r.Provider.Name != GCP {
		t.Fatalf("flag must win: name = %q", r.Provider.Name)
	}
	if r.Source != SourceFlag {
		t.Fatalf("Resolve() source = %q, want %q", r.Source, SourceFlag)
	}
}

func TestResolveEnvBeatsConfig(t *testing.T) {
	r, err := Resolve("", Nebius, GCP)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if r.Provider.Name != Nebius {
		t.Fatalf("env must beat config: name = %q", r.Provider.Name)
	}
	if r.Source != SourceEnv {
		t.Fatalf("Resolve() source = %q, want %q", r.Source, SourceEnv)
	}
}

func TestResolveConfigBeatsDefault(t *testing.T) {
	r, err := Resolve("", "", Nebius)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if r.Provider.Name != Nebius {
		t.Fatalf("config must beat default: name = %q", r.Provider.Name)
	}
	if r.Source != SourceConfig {
		t.Fatalf("Resolve() source = %q, want %q", r.Source, SourceConfig)
	}
}

func TestResolveUnknownFlag(t *testing.T) {
	_, err := Resolve("azure", "", "")
	var uc *ErrUnknownCloud
	if !asType(err, &uc) {
		t.Fatalf("Resolve() error = %v, want ErrUnknownCloud", err)
	}
	if uc.Name != "azure" || uc.FromEnv {
		t.Fatalf("error = %+v, want Name azure, FromEnv false", uc)
	}
	if !strings.Contains(err.Error(), "unknown cloud") {
		t.Fatalf("message = %q", err.Error())
	}
}

func TestResolveUnknownEnvMarkedFromEnv(t *testing.T) {
	_, err := Resolve("", "azure", "")
	var uc *ErrUnknownCloud
	if !asType(err, &uc) {
		t.Fatalf("Resolve() error = %v, want ErrUnknownCloud", err)
	}
	if !uc.FromEnv {
		t.Fatal("env-sourced error must carry FromEnv")
	}
	if !strings.Contains(err.Error(), EnvCloud) {
		t.Fatalf("message must name %s: %q", EnvCloud, err.Error())
	}
}

func TestResolveUnknownConfigNamesConfigFile(t *testing.T) {
	_, err := Resolve("", "", "azure")
	var uc *ErrUnknownCloud
	if !asType(err, &uc) {
		t.Fatalf("Resolve() error = %v, want ErrUnknownCloud", err)
	}
	if !uc.FromConfig {
		t.Fatal("config-sourced error must carry FromConfig")
	}
	if !strings.Contains(err.Error(), "config.yaml") {
		t.Fatalf("message must name config.yaml: %q", err.Error())
	}
	if uc.FromEnv {
		t.Fatal("config-sourced error must not carry FromEnv")
	}
}

func asType(err error, target **ErrUnknownCloud) bool {
	if uc, ok := err.(*ErrUnknownCloud); ok {
		*target = uc
		return true
	}
	return false
}
