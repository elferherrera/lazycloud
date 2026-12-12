package providers

// Relations model: the graph the relations view draws. Shared between
// clouds so the cache flow and the UI stay cloud-agnostic, same deal
// as the resource structs above.

// Kind names a resource shape for the relations graph. Each cloud owns
// its vocabulary; these constants are the GCP spellings and only the
// GCP resolver maps them. Shared code compares kinds for identity,
// never for meaning.
const (
	KindVM          = "vm"
	KindDisk        = "disk"
	KindNetwork     = "network"
	KindSubnet      = "subnet"
	KindSA          = "sa"
	KindRole        = "role"
	KindBucket      = "bucket"
	KindFirewall    = "firewall"
	KindIP          = "ip"
	KindLB          = "lb"
	KindIG          = "ig"
	KindTemplate    = "template"
	KindCluster     = "cluster"
	KindNodePool    = "nodepool"
	KindWorkload    = "workload"
	KindPod         = "pod"
	KindDNSZone     = "dnszone"
	KindDNSRecord   = "dnsrecord"
	KindSnapshot    = "snapshot"
	KindImage       = "image"
	KindPeering     = "peering"
	KindRoute       = "route"
	KindBucketIAM   = "bucket iam"
	KindIAM         = "iam binding"
	KindReservation = "reservation"
	KindVPN         = "vpn"
)

// ResourceRef identifies one node in the relations graph. Region and
// Zone are empty for the scopes a kind does not have.
type ResourceRef struct {
	Kind    string
	Project string
	Name    string
	Region  string
	Zone    string
}

// Relation is one labeled directed edge of the graph.
type Relation struct {
	From  ResourceRef
	To    ResourceRef
	Label string
}

// RelationsResult carries the edges plus what the resolver could not
// read, so the UI can say what is missing instead of guessing.
type RelationsResult struct {
	Edges        []Relation
	MissingKinds []string // kinds never fetched into the cache
	Truncated    bool     // node budget hit
}

// RelationsRequest names the focus resource and how deep to walk.
// Depth 1 is the neighbors view; the full-graph mode keeps walking
// until the node budget stops it.
type RelationsRequest struct {
	Focus      ResourceRef
	Depth      int
	NodeBudget int
}
