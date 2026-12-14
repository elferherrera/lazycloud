package cli

import (
	"encoding/json"
	"fmt"
	"io"

	cloudProviders "github.com/elferherrera/lazycloud/pkg/cloud"
	"github.com/elferherrera/lazycloud/pkg/providers"
)

// cloudInfo is one row of `cloud list`: the registered name, whether
// it is the cloud this invocation resolves to, and the db path its
// cache lives at. Keys are snake_case, matching the CLI's output
// contract.
type cloudInfo struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
	Source string `json:"source,omitempty"`
	Cache  string `json:"cache"`
}

// runCloud handles "lazycloud cloud [list|use <name>]": with no
// subcommand it lists the clouds and marks the active one; "list"
// prints the same JSON; "use <name>" persists the choice to the config
// file. The env var still wins over the saved choice at resolve time,
// so "use" warns when it is set: the written value only takes effect
// once LAZYCLOUD_CLOUD is gone.
func runCloud(args []string, stdout, stderr io.Writer, d deps) int {
	sub, rest := "", []string{}
	if len(args) > 2 {
		sub = args[2]
		rest = args[3:]
	}
	switch sub {
	case "":
		return cloudList(stdout, stderr, d)
	case "list":
		if len(rest) > 0 {
			return usageErr(stderr, "unexpected argument %q", rest[0])
		}
		return cloudList(stdout, stderr, d)
	case "use":
		if len(rest) == 0 {
			return usageErr(stderr, "usage: %s cloud use <name>", args[0])
		}
		if len(rest) > 1 {
			return usageErr(stderr, "unexpected argument %q", rest[1])
		}
		return cloudUse(args, rest[0], stdout, stderr, d)
	default:
		return usageErr(stderr, "unknown cloud subcommand %q, valid: list, use <name>", sub)
	}
}

// cloudList resolves the active cloud and prints one JSON object per
// registered cloud, names sorted. The cache path comes from the
// registry, so the listed path is the db the invocation would open.
func cloudList(stdout, stderr io.Writer, d deps) int {
	resolved, err := d.resolveCloud()
	if err != nil {
		return failErr(stderr, "resolving cloud: %v", err)
	}
	infos := make([]cloudInfo, 0, len(cloudProviders.Names()))
	for _, name := range cloudProviders.Names() {
		p, err := cloudProviders.Get(name)
		if err != nil {
			// The registry is frozen at init; a name that stopped
			// resolving between Names() and Get() cannot happen.
			continue
		}
		cachePath, err := cloudProviders.CacheFilePath(p)
		if err != nil {
			return failErr(stderr, "resolving cache path: %v", err)
		}
		info := cloudInfo{Name: name, Active: name == resolved.Provider.Name, Cache: cachePath}
		if info.Active {
			info.Source = string(resolved.Source)
		}
		infos = append(infos, info)
	}
	encoded, err := json.Marshal(infos)
	if err != nil {
		return failErr(stderr, "encoding clouds: %v", err)
	}
	fmt.Fprintln(stdout, string(encoded))
	return exitOK
}

// cloudUse validates the name against the registry, then writes the
// config. The write goes through even with the env var set, so the
// choice survives once the env is gone; the warning explains why the
// flag still sees the old cloud.
func cloudUse(args []string, name string, stdout, stderr io.Writer, d deps) int {
	if _, err := cloudProviders.Get(name); err != nil {
		return usageErr(stderr, "%v", err)
	}
	if err := d.saveConfiguredCloud(name); err != nil {
		return failErr(stderr, "saving config: %v", err)
	}
	if env := d.envCloud(); env != "" && env != name {
		fmt.Fprintf(stderr, "warning: %s=%s overrides the configured cloud until unset\n", cloudProviders.EnvCloud, env)
	}
	fmt.Fprintln(stdout, name)
	return exitOK
}

// wireCloudDeps returns deps with the cloud seams filled from the
// production wiring; tests stub the seams instead.
func wireCloudDeps(d deps) deps {
	if d.resolveCloud == nil {
		d.resolveCloud = defaultResolveCloud
	}
	if d.saveConfiguredCloud == nil {
		d.saveConfiguredCloud = providers.SaveConfiguredCloud
	}
	if d.envCloud == nil {
		d.envCloud = cloudProviders.FromEnv
	}
	return d
}

// CloudFlag extracts the --cloud value for the TUI path. It reuses
// splitCloudFlag's parsing but never errors: the TUI resolves through
// the registry and reports bad names itself, and a missing value
// pair simply leaves the flag unset so the boot chain can fall back
// to env, config, and the gcp default.
func CloudFlag(args []string) string {
	name, _, err := splitCloudFlag(args, "")
	if err != nil {
		return ""
	}
	return name
}

// defaultResolveCloud reads the env value and the configured value and
// defers to the registry: flag beats env beats config beats gcp.
func defaultResolveCloud() (cloudProviders.Resolved, error) {
	configured, err := providers.LoadConfiguredCloud()
	if err != nil {
		return cloudProviders.Resolved{}, err
	}
	return cloudProviders.Resolve("", cloudProviders.FromEnv(), configured)
}
