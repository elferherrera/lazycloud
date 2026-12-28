package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/elferherrera/lazycloud/pkg/providers"
)

// addScopedNouns registers the resources scoped beyond the project:
// workloads and node pools per cluster, DNS records per zone, bucket
// IAM per bucket. Each registers only when its fetcher is filled.
func addScopedNouns(registry map[string]resourceDef, f Fetchers) {
	if f.ClusterWorkloads != nil {
		registry["workloads"] = resourceDef{
			all:          genericAll((*providers.Cache).ListAllWorkloads),
			scoped:       genericScoped((*providers.Cache).ListClusterWorkloads),
			scopeFlag:    "cluster",
			scopes:       clusterScopes,
			scopeOwner:   "clusters",
			get:          getWorkload,
			selectorHint: "project/cluster/kind/namespace/name",
			refresh:      refreshClusterScoped(f.ClusterWorkloads, saveWorkloads),
			headers:      []string{"Cluster", "Namespace", "Kind", "Name", "Replicas", "Images", "Updated"},
			row:          workloadRow,
			viewKind:     "workloads",
		}
	}
	if f.ClusterNodes != nil {
		registry["nodepools"] = resourceDef{
			all:          allNodePools,
			scoped:       scopedNodePools,
			scopeFlag:    "cluster",
			scopes:       clusterScopes,
			scopeOwner:   "clusters",
			get:          getNodePool,
			selectorHint: "project/cluster/name",
			refresh:      refreshClusterScoped(f.ClusterNodes, saveClusterNodes),
			headers:      []string{"Cluster", "Name", "Version", "Nodes"},
			row:          nodePoolRow,
			viewKind:     "nodepools",
		}
	}
	if f.ZoneDNSRecords != nil {
		registry["dns-records"] = resourceDef{
			all:          genericAll((*providers.Cache).ListAllDNSRecords),
			scoped:       genericScoped((*providers.Cache).ListZoneDNSRecords),
			scopeFlag:    "zone",
			scopes:       zoneScopes,
			scopeOwner:   "dns-zones",
			get:          getDNSRecord,
			selectorHint: "project/zone/name/type",
			refresh: func(c *providers.Cache, projectID, zone string) error {
				items, err := f.ZoneDNSRecords(projectID, zone)
				if err != nil {
					return err
				}
				return c.SaveDNSRecords(projectID, zone, items)
			},
			headers:  []string{"Zone", "Name", "Type", "TTL", "Data", "Updated"},
			row:      dnsRecordRow,
			viewKind: "dns-records",
		}
	}
	if f.BucketIAMBindings != nil {
		registry["bucket-iam"] = resourceDef{
			all:          genericAll((*providers.Cache).ListAllBucketIAMBindings),
			scoped:       genericScoped((*providers.Cache).ListBucketIAMBindings),
			scopeFlag:    "bucket",
			scopes:       bucketScopes,
			scopeOwner:   "buckets",
			get:          getBucketIAMBinding,
			selectorHint: "project/bucket/member/role (the role keeps its slashes)",
			refresh: func(c *providers.Cache, projectID, bucket string) error {
				items, err := f.BucketIAMBindings(projectID, bucket)
				if err != nil {
					return err
				}
				return c.SaveBucketIAMBindings(projectID, bucket, items)
			},
			headers:  []string{"Bucket", "Member", "Type", "Role", "Condition", "Updated"},
			row:      bucketIAMRow,
			viewKind: "bucket-iam",
		}
	}
}

// genericScoped adapts a typed scoped cache reader to the registry's
// []any shape.
func genericScoped[T any](list func(*providers.Cache, string, string) ([]T, error)) func(*providers.Cache, string, string) ([]any, error) {
	return func(c *providers.Cache, projectID, scope string) ([]any, error) {
		return toAny(list(c, projectID, scope))
	}
}

// refreshClusterScoped refreshes one cluster-scoped resource: the
// cluster's location is resolved from the cache first, the same
// resolution the TUI's per-cluster refresh does.
func refreshClusterScoped[T any](fetch func(projectID, location, cluster string) ([]T, error), save func(*providers.Cache, string, string, []T) error) func(*providers.Cache, string, string) error {
	return func(c *providers.Cache, projectID, cluster string) error {
		cl, err := c.GetCluster(projectID, cluster)
		if err != nil {
			return err
		}
		if cl == nil {
			return fmt.Errorf("cluster %s not found in cache, run: lazycloud list clusters --refresh", cluster)
		}
		items, err := fetch(projectID, cl.Location, cluster)
		if err != nil {
			return err
		}
		return save(c, projectID, cluster, items)
	}
}

func saveWorkloads(c *providers.Cache, projectID, cluster string, items []providers.Workload) error {
	return c.SaveWorkloads(projectID, cluster, items)
}

func saveClusterNodes(c *providers.Cache, projectID, cluster string, items []providers.ClusterNode) error {
	return c.SaveClusterNodes(projectID, cluster, items)
}

// clusterScopes lists the cached clusters a workload or node pool
// list and refresh cover, narrowed to one project when given.
func clusterScopes(c *providers.Cache, projectID string) ([]refreshTarget, error) {
	clusters, err := clustersInScope(c, projectID)
	if err != nil {
		return nil, err
	}
	targets := make([]refreshTarget, 0, len(clusters))
	for _, cl := range clusters {
		targets = append(targets, refreshTarget{project: cl.ProjectID, scope: cl.Name})
	}
	return targets, nil
}

// zoneScopes lists the cached DNS zones a records list covers.
func zoneScopes(c *providers.Cache, projectID string) ([]refreshTarget, error) {
	zones, err := zonesInScope(c, projectID)
	if err != nil {
		return nil, err
	}
	targets := make([]refreshTarget, 0, len(zones))
	for _, z := range zones {
		targets = append(targets, refreshTarget{project: z.ProjectID, scope: z.Name})
	}
	return targets, nil
}

// bucketScopes lists the cached buckets a bucket IAM list covers.
func bucketScopes(c *providers.Cache, projectID string) ([]refreshTarget, error) {
	buckets, err := bucketsInScope(c, projectID)
	if err != nil {
		return nil, err
	}
	targets := make([]refreshTarget, 0, len(buckets))
	for _, b := range buckets {
		targets = append(targets, refreshTarget{project: b.ProjectID, scope: b.Name})
	}
	return targets, nil
}

func clustersInScope(c *providers.Cache, projectID string) ([]providers.Cluster, error) {
	if projectID != "" {
		return c.ListClusters(projectID)
	}
	return c.ListAllClusters()
}

func zonesInScope(c *providers.Cache, projectID string) ([]providers.DNSZone, error) {
	if projectID != "" {
		return c.ListDNSZones(projectID)
	}
	return c.ListAllDNSZones()
}

func bucketsInScope(c *providers.Cache, projectID string) ([]providers.Bucket, error) {
	if projectID != "" {
		return c.ListBuckets(projectID)
	}
	return c.ListAllBuckets()
}

func getWorkload(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 5 {
		return nil, errBadSelector
	}
	w, err := c.GetWorkload(sel[0], sel[1], sel[2], sel[3], sel[4])
	if err != nil || w == nil {
		return nil, err
	}
	return *w, nil
}

// scopedNodePool carries a node pool with the project and cluster it
// belongs to; the cache stores pools inside the cluster row, so the
// flat shape keeps the JSON and the Project column honest.
type scopedNodePool struct {
	ProjectID string
	Cluster   string
	Name      string
	Version   string
	NodeCount int64
}

// anySlice widens a typed slice to the registry's []any shape for
// values already in hand, the no-error twin of toAny.
func anySlice[T any](items []T) []any {
	out := make([]any, len(items))
	for i, item := range items {
		out[i] = item
	}
	return out
}

func getNodePool(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 3 {
		return nil, errBadSelector
	}
	pools, err := nodePoolsFor(c, sel[0], sel[1])
	if err != nil {
		return nil, err
	}
	for _, pool := range pools {
		if pool.Name == sel[2] {
			return pool, nil
		}
	}
	return nil, nil
}

func allNodePools(c *providers.Cache) ([]any, error) {
	clusters, err := c.ListAllClusters()
	if err != nil {
		return nil, err
	}
	out := make([]any, 0)
	for _, cl := range clusters {
		pools, err := nodePoolsFor(c, cl.ProjectID, cl.Name)
		if err != nil {
			return nil, err
		}
		out = append(out, anySlice(pools)...)
	}
	return out, nil
}

func scopedNodePools(c *providers.Cache, projectID, cluster string) ([]any, error) {
	pools, err := nodePoolsFor(c, projectID, cluster)
	if err != nil {
		return nil, err
	}
	return anySlice(pools), nil
}

// nodePoolsFor flattens one cached cluster's node pools into the
// registry's shape.
func nodePoolsFor(c *providers.Cache, projectID, cluster string) ([]scopedNodePool, error) {
	cl, err := c.GetCluster(projectID, cluster)
	if err != nil {
		return nil, err
	}
	if cl == nil {
		return nil, nil
	}
	pools := make([]scopedNodePool, 0, len(cl.NodePools))
	for _, np := range cl.NodePools {
		pools = append(pools, scopedNodePool{ProjectID: projectID, Cluster: cluster, Name: np.Name, Version: np.Version, NodeCount: np.NodeCount})
	}
	return pools, nil
}

func getDNSRecord(c *providers.Cache, sel []string) (any, error) {
	if len(sel) != 4 {
		return nil, errBadSelector
	}
	r, err := c.GetDNSRecord(sel[0], sel[1], sel[2], sel[3])
	if err != nil || r == nil {
		return nil, err
	}
	return *r, nil
}

// getBucketIAMBinding selects by project/bucket/member/role, where the
// role keeps its slashes, like the iam noun.
func getBucketIAMBinding(c *providers.Cache, sel []string) (any, error) {
	if len(sel) < 4 {
		return nil, errBadSelector
	}
	b, err := c.GetBucketIAMBinding(sel[0], sel[1], sel[2], strings.Join(sel[3:], "/"))
	if err != nil || b == nil {
		return nil, err
	}
	return *b, nil
}

func workloadRow(v any) []string {
	w := v.(providers.Workload)
	return []string{w.Cluster, w.Namespace, w.Kind, w.Name, w.Replicas, strings.Join(w.Images, ","), formatUpdatedAt(w.UpdatedAt)}
}

func nodePoolRow(v any) []string {
	p := v.(scopedNodePool)
	return []string{p.Cluster, p.Name, p.Version, strconv.FormatInt(p.NodeCount, 10)}
}

func dnsRecordRow(v any) []string {
	r := v.(providers.DNSRecord)
	return []string{r.Zone, r.Name, r.Type, strconv.FormatInt(r.TTL, 10), strings.Join(r.Data, ","), formatUpdatedAt(r.UpdatedAt)}
}

func bucketIAMRow(v any) []string {
	b := v.(providers.BucketIAMBinding)
	return []string{b.Bucket, b.Member, iamMemberType(b.Member), b.Role, b.Condition, formatUpdatedAt(b.UpdatedAt)}
}
