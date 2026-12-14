package cloud

// Source names where the resolved cloud came from, so the UI can say
// why the active cloud is what it is: a flag the user typed this run,
// the env default, the config file, or the built-in fallback.
type Source string

const (
	SourceFlag    Source = "flag"
	SourceEnv     Source = "env"
	SourceConfig  Source = "config"
	SourceDefault Source = "default"
)

// Resolved carries the active provider plus the source its name came
// from. Callers that only need the provider can use Get.
type Resolved struct {
	Provider Provider
	Source   Source
}

// Resolve picks the active cloud: flag wins, then the env value the
// caller read, then the configured value, then the gcp default. The
// caller owns which inputs it passes, so the TUI hands it env plus
// config and the CLI hands it all three. An unknown name that came
// from the env carries FromEnv, so the error names LAZYCLOUD_CLOUD
// instead of blaming a flag the user never typed.
func Resolve(flag, env, configured string) (Resolved, error) {
	name := flag
	source := SourceFlag
	if name == "" {
		name = env
		source = SourceEnv
	}
	if name == "" {
		name = configured
		source = SourceConfig
	}
	if name == "" {
		name = GCP
		source = SourceDefault
	}
	p, err := Get(name)
	if err != nil {
		if uc, ok := err.(*ErrUnknownCloud); ok {
			if source == SourceEnv {
				uc.FromEnv = true
			}
			if source == SourceConfig {
				uc.FromConfig = true
			}
		}
		return Resolved{}, err
	}
	return Resolved{Provider: p, Source: source}, nil
}
