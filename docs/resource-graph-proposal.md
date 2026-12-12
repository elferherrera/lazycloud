# Resource relations graph

From any focused resource (VM, disk, network, SA, LB, ...) open a related-resources view: the direct neighbors, or the full dependency graph, drawn as ASCII. Lazy: nothing is fetched or computed until the view is opened. Provider-agnostic relations interface on the provider registry, GCP implementation first, Nebius later.

Answers the three open questions from the investigation:

1. ASCII graph drawing is feasible. The repo already ships `mmaid-go` (MIT, zero deps, in go.mod): `renderMermaidArt` in `pkg/app/view_routes.go` renders a mermaid `graph TD` source to ASCII, `newArtOverlay` in `pkg/app/app.go` shows it in a scrollable bordered overlay. Source read confirms real layered layout: BFS longest-path layering, barycenter crossing reduction, compound subgraphs, edge routing. Good at 10-30 nodes. No alternative pure-Go library beats it (`goccy/go-graphviz` is a WASM blob without ASCII output, `dagre-go` is dead, `gonum` is image-only). No new dependency, no hand-rolled layout.

2. Yes, relations are vendor-dependent, so a per-provider implementation behind one interface is the right shape. The registry (`pkg/cloud/cloud.go`) is already struct-of-funcs per cloud (`Fetchers`), so relations becomes another capability field on `Provider`, filled by each cloud. Nothing about the interface is GCP-specific; GCP is only the first implementation.

3. Resolution strategy: compute relations client-side from the cache. Every link for the cached kinds is encoded in payloads the app already stores (VM `interfaces`/`disks`/`serviceAccounts`, disk `users`, firewall `network`/`targets`, forwarding rule chains, IAM `members`). Self-describing links are free; reverse links (which VMs use this SA) are a scan over cached lists. No new API calls, no Asset Inventory permission. Three known gaps: IG-to-VM membership needs a separate list call (on-demand only), workload-to-pods is an on-demand k8s call, SA keys are not cached (out of scope).

## Interface

```go
// pkg/providers/relations.go
type ResourceRef struct {
	Kind    string // "vm", "disk", "network", "subnet", "sa", "bucket", "cluster", ...
	Project string
	Name    string
	Region  string // "" when the kind is global
	Zone    string // "" when regional or global
}

type Relation struct {
	From   ResourceRef
	To     ResourceRef
	Label  string // "nic0", "disk", "uses SA", "member of", "backend"
}

type RelationsRequest struct {
	Focus ResourceRef
	Depth int // 1 = neighbors, 2+ = deeper (full graph = depth until cap)
}

// pkg/cloud/cloud.go, new field on Provider
type Provider struct {
	// ...
	Relations func(cache *providers.Cache, req RelationsRequest) ([]Relation, error)
}
```

`Relations` reads only from the cache (lazyload already happened by the time the user browses the resource; if a kind was never fetched, the resolver returns partial results and the UI names what is missing instead of guessing). The function is pure: same cache + same request, same graph, no hidden network.

Nebius plugs in later by filling the same field with its own kind names and edge labels; the UI renders whatever it gets.

## Resolver (GCP): pkg/providers/gcp/relations.go

One resolver per focus kind, a `switch` on `Focus.Kind` returning edges built from cached lists. Direction always flows from focus outward to keep the graph a tree-ish DAG for the layout.

| Focus kind | Edges out (field that encodes them) | Edges in (scan) |
|---|---|---|
| vm | subnet, network, boot/data disks, SAs (`interfaces`, `disks`, `serviceAccounts`) | instance group members (on-demand), template origin |
| disk | source image, source snapshot (`sourceImage`, `sourceSnapshot`) | VMs via `users` |
| network | subnets (`subnets` embedded in payload) | firewalls, routes, peerings, VPN GWs scanning their `network` field; capped fan-out |
| subnet | network | VMs scanning `interfaces[].subnetwork` |
| sa | roles via IAM + bucket-IAM `members[]` | VMs scanning `serviceAccounts[].email` |
| firewall | network, target tags/SAs (`network`, `targets`) | none |
| ip | forwarding rules (`users`) | VM NIC string match (existing `vmMatchesIP`) |
| lb | forwarding rule -> target proxy -> backend service -> instance groups/NEG (`targetURL`, `backendServices`, `backends[].group`), reusing `ResolveLoadBalancer` | |
| ig | template, subnet (`instanceTemplate`) | backend services scanning `backends[]` |
| template | source image/disk | instance groups scanning `instanceTemplate` |
| cluster | node pools (embedded `nodePools[]`), subnet | workloads scanning owner cluster |
| nodepool | cluster | VMs via gke name prefix match |
| workload | cluster | pods (on-demand, optional later) |
| dnszone | records (paired fetch already) | |
| dnsrecord | zone | target IP/LB string match against cached addresses |
| snapshot | source disk | |
| image | source disk/snapshot | |
| peering | network pair | |
| route | network, next hop | hop targets (existing `routeHopTargets` logic, hoisted here) |
| bucket | SA/roles via bucket IAM `members[]` | |
| reservation | commitment | VMs via `reservationAffinity` |
| vpn | network, tunnels | |

Fan-out caps per kind (network is the mega-hub: every firewall, route, subnet, peering and VM NIC points at it, so never expand a network focus beyond depth 1 without a cap). Full-graph mode stops at a node budget (default 25, overridable) and marks truncation.

Node identity is `(project, kind, name, region, zone)`; edges dedupe on node identity so a shared SA referenced twice draws once.

## UI

Entry point: `g` shortcut on any resource view (visible when the view's `viewDef.resource` is non-nil, same predicate family as the existing per-view shortcuts) and `:graph` colon command. Both read the focused row through `def.resource(a, a.tableRowCells(row))`, build a `ResourceRef` from `appState`, and open the overlay.

Two modes inside one overlay:

- `g` opens neighbors (depth 1). Focus node in the center, labeled edges out.
- `G` (or `g` twice / `:graph full`) opens the full graph (depth until node budget) with collapsed supernodes: a network renders as one node with a `+N` badge instead of its subnet swarm.

Rendering reuses the mermaid path end to end:

```go
graph := gcpRelations(cache, req)     // []Relation
src := mermaidSource(graph, focus)   // "graph TD\n  vm[\"web-1\"] -->|disk| disk[...]\n"
art := renderMermaidArt(src)         // existing, mmaid.Render + COLUMNS pin
overlay, text := a.newArtOverlay(" Relations: web-1 ", art)
```

Differences from the route hop chart: render at overlay width instead of the hardcoded `COLUMNS=80` (keep the stdout-pipe pin trick, parameterize the width), and `SetWrap(false)` stays so TextView scroll pans the canvas. Zoom is a later nicety: re-render at another width. Esc closes, same as the other overlays (`a.pages.RemovePage`).

Interaction: a node table beside the art (tview Flex, art left, node list right). Arrow keys move the table selection, Enter jumps to that node's row view (`a.setView` with the kind + project preset in `appState`, mirroring the cluster -> node pools drill-down pattern). Optionally later: hit-testing on the art itself. The table is the primary interaction because it is real, keyboard-first, and testable, matching how the rest of the app behaves; clickable art is decoration by comparison.

Loading state: relations resolve from cache in microseconds, but the overlay render of a large graph can take tens of ms, so open the overlay with the existing loading row pattern (`panel_loading.go`) and swap in the art on `queueUpdateDraw`. Error state: resolver returns partial + missing-kinds list, rendered as a footer line ("not fetched: firewalls, routes"). Empty state: no edges found, message names the focus resource, no fake data.

Tests: resolver per focus kind against a seeded temp cache (the suite already builds caches with `NewCacheAt(t.TempDir())`), fan-out caps, truncation marking, mermaid source generation, and the UI shim (overlay opens, Esc closes, node table Enter jumps).

## Plan (4 PRs against main, stackable)

1. **PR 1: provider-agnostic relations interface.** `pkg/providers/relations.go` (types), `Relations` field on `cloud.Provider` + registry plumbing, GCP resolver for the 4 highest-value kinds first (vm, disk, network, sa) with unit tests. No UI. Small, reviewable contract.
2. **PR 2: full GCP resolver.** Remaining kinds (firewall, ip, lb, ig, template, cluster, nodepool, workload, dns, snapshot, image, peering, route, bucket, reservation, vpn), fan-out caps, node budget + truncation, `routeHopTargets`/`lbBackendsMermaid` logic hoisted out of `pkg/app/view_routes.go` into the resolver. Tests per kind.
3. **PR 3: graph overlay UI.** `g`/`:graph` entry, neighbors mode, `newArtOverlay` reuse with width fix, node table + Enter-to-jump, loading/empty/partial states, help + infobar entries (free via the `shortcuts` slice), shortcut remap config case. `renderMermaidArt` width parameterization.
4. **PR 4: full-graph mode.** `G` depth-until-budget, supernode collapsing for networks and instance groups, truncation badge, README section, skill doc update.

Estimated sizes: PR 1 ~150 lines, PR 2 ~600, PR 3 ~450, PR 4 ~250.

## Risks

- mmaid layout quality on wide fan-outs (LB chains 6 hops, multiplicative backends). Mitigation: node budget, supernodes, and the LB chain stays behind "expand chain" in depth-2 mode only.
- Cache staleness misleads the graph (deleted resource still drawn). Mitigation: overlay footer carries per-kind `updated_at` from `view_updates`, cheapest honest signal.
- Nebius payload differences (no projects-as-folders, different kind names). Mitigation: the interface never names GCP kinds in shared code; per-cloud resolver owns its kind vocabulary.
