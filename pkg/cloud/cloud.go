package cloud

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/elferherrera/lazycloud/pkg/providers"
)

// Cloud names select which provider backs an invocation. The empty
// string means the default (gcp), so callers that never learned about
// clouds keep their old behavior.
const (
	GCP    = "gcp"
	Nebius = "nebius"
)

// EnvCloud is the environment variable that fills --cloud when the
// flag is absent.
const EnvCloud = "LAZYCLOUD_CLOUD"

// ErrUnknownCloud reports a cloud name outside the registry. Its
// message carries the valid names and which source named the bad
// value, so flag, env, and config errors each point at their own
// input.
type ErrUnknownCloud struct {
	Name    string
	Valid   []string
	FromEnv bool
	// FromConfig marks a value that came from the config file, so the
	// error names config.yaml the same way the env case names
	// LAZYCLOUD_CLOUD.
	FromConfig bool
}

func (e *ErrUnknownCloud) Error() string {
	if e.FromEnv {
		return fmt.Sprintf("invalid %s %q, valid: %s", EnvCloud, e.Name, strings.Join(e.Valid, " "))
	}
	if e.FromConfig {
		return fmt.Sprintf("unknown cloud %q in config.yaml, valid: %s", e.Name, strings.Join(e.Valid, " "))
	}
	return fmt.Sprintf("unknown cloud %q, valid: %s", e.Name, strings.Join(e.Valid, " "))
}

// Fetchers is one cloud's read model over the shared resource nouns.
// The first block of fields is required: every cloud fills them, so
// the CLI, the MCP server, and the TUI can assume the eight nouns
// unconditionally. The blocks below are optional: a cloud leaves a
// field nil when it has no such resource, and the CLI and MCP
// registry skip that noun for the cloud, so `lazycloud resources`
// stays true per cloud. Every field has the same signature across
// clouds, so the registry, the cache flow, and the CLI treat each
// cloud identically.
type Fetchers struct {
	Projects        func() ([]providers.Project, error)
	VMs             func(string) ([]providers.VM, error)
	Disks           func(string) ([]providers.Disk, error)
	Clusters        func(string) ([]providers.Cluster, error)
	Networks        func(string) ([]providers.Network, error)
	Subnetworks     func(string) ([]providers.Subnetwork, error)
	Buckets         func(string) ([]providers.Bucket, error)
	ServiceAccounts func(string) ([]providers.ServiceAccount, error)
	IAMBindings     func(string) ([]providers.IAMBinding, error)

	// Optional per-project resources.
	IPAddresses        func(string) ([]providers.IPAddress, error)
	Peerings           func(string) ([]providers.NetworkPeering, error)
	Routes             func(string) ([]providers.Route, error)
	Firewalls          func(string) ([]providers.FirewallRule, error)
	ForwardingRules    func(string) ([]providers.ForwardingRule, error)
	TargetProxies      func(string) ([]providers.TargetProxy, error)
	URLMaps            func(string) ([]providers.URLMap, error)
	BackendServices    func(string) ([]providers.BackendService, error)
	DNSZones           func(string) ([]providers.DNSZone, error)
	CloudRouters       func(string) ([]providers.CloudRouter, error)
	ServiceAttachments func(string) ([]providers.ServiceAttachment, error)
	VPNGateways        func(string) ([]providers.VPNGateway, error)
	InstanceGroups     func(string) ([]providers.InstanceGroup, error)
	Reservations       func(string) ([]providers.Reservation, error)
	Images             func(string) ([]providers.Image, error)
	InstanceTemplates  func(string) ([]providers.InstanceTemplate, error)
	Snapshots          func(string) ([]providers.Snapshot, error)
	CustomRoles        func(string) ([]providers.CustomRole, error)

	// Optional scoped resources: the scope rides along with the
	// project. ClusterWorkloads and ClusterNodes take the cluster's
	// location, which the caller resolves from the cached cluster.
	ClusterWorkloads  func(projectID, location, cluster string) ([]providers.Workload, error)
	ClusterNodes      func(projectID, location, cluster string) ([]providers.ClusterNode, error)
	ZoneDNSRecords    func(projectID, zone string) ([]providers.DNSRecord, error)
	BucketIAMBindings func(projectID, bucket string) ([]providers.BucketIAMBinding, error)
}

// RelationsFunc resolves the relations graph around a focus resource
// from the cache the cloud's fetchers fill. It never fetches: kinds
// missing from the cache land in MissingKinds so the UI can name the
// gap instead of inventing edges.
type RelationsFunc func(cache *providers.Cache, req providers.RelationsRequest) (providers.RelationsResult, error)

// Provider is everything lazycloud needs from one cloud: its name, the
// fetchers behind the shared nouns, and the cache file that stores
// them. Cache and fetchers travel together so an invocation never
// mixes one cloud's cache with another's fetchers.
type Provider struct {
	// Name is the --cloud value and the registry key.
	Name string
	// Fetchers backs the shared resource nouns.
	Fetchers Fetchers
	// Relations resolves the resource graph around a focus resource
	// from the cache. Empty for clouds that do not map relations yet;
	// the UI hides the graph entry for those instead of erroring.
	Relations RelationsFunc
	// TableHeaders overrides the --table columns for a noun. Keys are
	// resource nouns ("projects"); absent means the standard columns,
	// so a cloud only overrides what its data actually reshapes.
	TableHeaders map[string][]string
	// Console is the web console behind the g shortcut.
	Console Console
	// CacheFileSuffix distinguishes the cloud's cache db under
	// ~/.config/lazycloud/. Empty means the original cache.db, so
	// existing GCP users keep their data with no migration.
	CacheFileSuffix string
	// NewCache opens the cloud's cache db.
	NewCache func() (*providers.Cache, error)
}

// Register adds a provider. It panics on an empty name or a duplicate
// registration, because both are programming errors caught at startup,
// not runtime conditions to handle gracefully. The registry is frozen
// once init() ran: runtime Register calls from goroutines would race
// on the map, so registration stays an init-time affair.
func Register(p Provider) {
	if p.Name == "" {
		panic("cloud.Register: empty provider name")
	}
	if _, dup := providersByName[p.Name]; dup {
		panic("cloud.Register: duplicate provider " + p.Name)
	}
	providersByName[p.Name] = p
}

var providersByName = map[string]Provider{}

func init() {
	Register(Provider{
		Name:      GCP,
		Fetchers:  gcpFetchers(),
		Relations: gcpRelations(),
		Console:   gcpConsole(),
		NewCache:  providers.NewCache,
	})
}

// Names returns the registered cloud names sorted, for error messages
// and help text.
func Names() []string {
	names := make([]string, 0, len(providersByName))
	for name := range providersByName {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Get resolves a cloud name to its provider. The empty name resolves
// to the default (gcp); any other unregistered name returns
// *ErrUnknownCloud with the valid names inside.
func Get(name string) (Provider, error) {
	if name == "" {
		name = GCP
	}
	p, ok := providersByName[name]
	if !ok {
		return Provider{}, &ErrUnknownCloud{Name: name, Valid: Names()}
	}
	return p, nil
}

// FromEnv reads the LAZYCLOUD_CLOUD default the flag layer applies
// when --cloud is absent. An invalid env value is an *ErrUnknownCloud
// marked FromEnv so the error names LAZYCLOUD_CLOUD.
func FromEnv() string {
	return os.Getenv(EnvCloud)
}

// DefaultCacheDir is where all cache dbs live, exported for
// constructors that place a new cloud's db next to the existing ones.
func DefaultCacheDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "lazycloud"), nil
}

// CacheFilePath derives the db path a provider's cache lives at from
// the same registry suffix NewCache opens, so callers can name the
// path without opening the db.
func CacheFilePath(p Provider) (string, error) {
	dir, err := DefaultCacheDir()
	if err != nil {
		return "", err
	}
	file := "cache.db"
	if p.CacheFileSuffix != "" {
		file = "cache-" + p.CacheFileSuffix + ".db"
	}
	return filepath.Join(dir, file), nil
}
