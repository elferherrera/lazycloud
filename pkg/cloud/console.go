package cloud

// Console kinds are the resource nouns the views can deep-link. One
// constant per view family keeps the view closures from hand-writing
// provider-specific strings.
const (
	ConsoleProjects        = "projects"
	ConsoleVMs             = "vms"
	ConsoleDisks           = "disks"
	ConsoleClusters        = "clusters"
	ConsoleNetworks        = "networks"
	ConsoleSubnets         = "subnets"
	ConsoleBuckets         = "buckets"
	ConsoleServiceAccounts = "service-accounts"
	ConsoleIAM             = "iam"
	ConsoleAddresses       = "addresses"
)

// ConsoleRef is the row data a console link needs. Region carries the
// zone, region or location depending on the kind, empty for global
// resources.
type ConsoleRef struct {
	ProjectID string
	Region    string
	Name      string
}

// Console is one cloud's web console. Home is the console landing
// page, Label the human name used in status text. A nil builder
// means the cloud has no deep link for that kind.
type Console struct {
	Home            string
	Label           string
	Projects        func(ConsoleRef) string
	VMs             func(ConsoleRef) string
	Disks           func(ConsoleRef) string
	Clusters        func(ConsoleRef) string
	Networks        func(ConsoleRef) string
	Subnets         func(ConsoleRef) string
	Buckets         func(ConsoleRef) string
	ServiceAccounts func(ConsoleRef) string
	IAM             func(ConsoleRef) string
	Addresses       func(ConsoleRef) string
}

// Link resolves the deep link for a kind. A cloud without a builder
// for the kind, or one whose builder yields nothing, falls back to
// Home so the shortcut still opens somewhere useful; no Home means
// no console at all and the caller reports the gap.
func (c Console) Link(kind string, ref ConsoleRef) string {
	var build func(ConsoleRef) string
	switch kind {
	case ConsoleProjects:
		build = c.Projects
	case ConsoleVMs:
		build = c.VMs
	case ConsoleDisks:
		build = c.Disks
	case ConsoleClusters:
		build = c.Clusters
	case ConsoleNetworks:
		build = c.Networks
	case ConsoleSubnets:
		build = c.Subnets
	case ConsoleBuckets:
		build = c.Buckets
	case ConsoleServiceAccounts:
		build = c.ServiceAccounts
	case ConsoleIAM:
		build = c.IAM
	case ConsoleAddresses:
		build = c.Addresses
	}
	if build != nil {
		if link := build(ref); link != "" {
			return link
		}
	}
	return c.Home
}
