package cli

import (
	"fmt"
	"strings"
)

// helpText renders the --help output: the whole CLI surface on one
// screen, so agents discover the subcommands, flags, resources and
// selectors without reading the repo. resourceNouns stays the single
// source of truth for the resource list.
func helpText(version string) string {
	var b strings.Builder
	if version != "" {
		fmt.Fprintf(&b, "lazycloud %s: browse cloud resources in the terminal (gcp, nebius)\n", version)
	} else {
		b.WriteString("lazycloud: browse cloud resources in the terminal (gcp, nebius)\n")
	}
	b.WriteString(`
Usage:
  lazycloud                                 interactive TUI (no arguments)
  lazycloud --version                       print the version
  lazycloud --help                          show this help
  lazycloud resources                       list the resources the active cloud supports
  lazycloud projects [flags]                list projects
  lazycloud list <resource> [flags]         list a resource from the cache
  lazycloud get <resource> <selector> [flags]
                                            show one resource by selector
  lazycloud cloud [list]                    list clouds, active marked
  lazycloud cloud use <name>                persist the active cloud
  lazycloud mcp                             serve the resources as MCP tools over stdio

Flags:
  --cloud <name>     pick the cloud for this invocation (default: LAZYCLOUD_CLOUD, else config, else gcp)
  --project <id>     scope to one project (default: LAZYCLOUD_PROJECT, else all projects)
  --cluster <name>   scope workloads, nodepools to one cluster (needs --project)
  --zone <name>      scope dns-records to one zone (needs --project)
  --bucket <name>    scope bucket-iam to one bucket (needs --project)
  --refresh          re-fetch from the active cloud before printing (list only)
  --filter <terms>   keep rows matching the columns (list only): bare text matches
                     any column, column:text one column, & joins terms
  --json             JSON array, the default
  --ndjson           one JSON object per line
  --yaml             YAML
  --table            table with the TUI view's columns

Resources: `)
	b.WriteString(strings.Join(resourceNouns, ", "))
	b.WriteString(`
The set above is the union across clouds; "lazycloud resources" prints
the nouns the active cloud supports.
Aliases: the singular of every noun, plus sa for serviceaccounts.

Selectors: project (projects), project/name or project/zone/name (vms, disks),
project/name or project/region/name (networks: VPCs, subnets),
project/name (clusters, buckets, routes, firewalls, dns-zones, images, snapshots, roles),
project/email (serviceaccounts), project/member/role (iam; the role keeps its slashes),
project/name/address (ips), project/network/name (peerings),
project/region/name (lbs, cloud-routers, vpns, psc),
project/zone/name (instance-groups, reservations),
project/location/name (instance-templates),
project/cluster/kind/namespace/name (workloads), project/cluster/name (nodepools),
project/zone/name/type (dns-records),
project/bucket/member/role (the role keeps its slashes) (bucket-iam),
project/name (the owning public image project) (public-images).

stdout is data only, diagnostics go to stderr.
Exit codes: 0 ok, 1 usage, 2 not found, 3 infrastructure error.`)
	return b.String()
}
