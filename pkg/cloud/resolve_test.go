package cloud

import (
	"strings"
	"testing"
)

func TestResolveDefaultIsGCP(t *testing.T) {
	p, err := Resolve("", "", "")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if p.Name != GCP {
		t.Fatalf("Resolve() name = %q, want %q", p.Name, GCP)
	}
}

func TestResolveFlagWins(t *testing.T) {
	p, err := Resolve(GCP, Nebius, Nebius)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if p.Name != GCP {
		t.Fatalf("flag must win: name = %q", p.Name)
	}
}

func TestResolveEnvBeatsConfig(t *testing.T) {
	p, err := Resolve("", Nebius, GCP)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if p.Name != Nebius {
		t.Fatalf("env must beat config: name = %q", p.Name)
	}
}

func TestResolveConfigBeatsDefault(t *testing.T) {
	p, err := Resolve("", "", Nebius)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if p.Name != Nebius {
		t.Fatalf("config must beat default: name = %q", p.Name)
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

func TestResolveUnknownConfigNotFromEnv(t *testing.T) {
	_, err := Resolve("", "", "azure")
	var uc *ErrUnknownCloud
	if !asType(err, &uc) {
		t.Fatalf("Resolve() error = %v, want ErrUnknownCloud", err)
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
