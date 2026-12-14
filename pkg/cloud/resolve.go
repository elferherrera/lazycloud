package cloud

// Resolve picks the active cloud: flag wins, then the env value the
// caller read, then the configured value, then the gcp default. The
// caller owns which inputs it passes, so the TUI hands it env plus
// config and the CLI hands it all three. An unknown name that came
// from the env carries FromEnv, so the error names LAZYCLOUD_CLOUD
// instead of blaming a flag the user never typed.
func Resolve(flag, env, configured string) (Provider, error) {
	name := flag
	fromEnv := false
	if name == "" {
		name = env
		fromEnv = name != ""
	}
	if name == "" {
		name = configured
	}
	p, err := Get(name)
	if err != nil {
		if uc, ok := err.(*ErrUnknownCloud); ok && fromEnv {
			uc.FromEnv = true
		}
		return p, err
	}
	return p, nil
}
