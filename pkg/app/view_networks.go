package app

import (
	"fmt"
	"time"

	"github.com/elferherrera/lazycloud/pkg/cloud"
	"github.com/elferherrera/lazycloud/pkg/providers"
)

const (
	networkKindVPC    = "vpc"
	networkKindSubnet = "subnet"
)

func formatUpdatedAt(updatedAt string) string {
	if t, err := time.Parse(time.RFC3339, updatedAt); err == nil {
		return t.Local().Format("2006-01-02 15:04")
	}
	return updatedAt
}

func networkRows(networks []providers.Network, subnetworks []providers.Subnetwork) [][]string {
	rows := make([][]string, 0, len(networks)+len(subnetworks))
	for _, n := range networks {
		rows = append(rows, []string{
			networkKindVPC, n.Name, "", "", "", n.RoutingMode, "", formatUpdatedAt(n.UpdatedAt),
		})
	}
	for _, s := range subnetworks {
		rows = append(rows, []string{
			networkKindSubnet, s.Name, s.Region, s.Network, s.IPRange, "", s.Status, formatUpdatedAt(s.UpdatedAt),
		})
	}
	return rows
}

func networkRowsAll(networks []providers.Network, subnetworks []providers.Subnetwork) [][]string {
	rows := make([][]string, 0, len(networks)+len(subnetworks))
	for _, n := range networks {
		rows = append(rows, []string{
			networkKindVPC, n.Name, "", "", "", n.RoutingMode, "", formatUpdatedAt(n.UpdatedAt), n.ProjectID,
		})
	}
	for _, s := range subnetworks {
		rows = append(rows, []string{
			networkKindSubnet, s.Name, s.Region, s.Network, s.IPRange, "", s.Status, formatUpdatedAt(s.UpdatedAt), s.ProjectID,
		})
	}
	return rows
}

func networkResource(a *app, projectID, kind, region, name string) (any, error) {
	switch kind {
	case networkKindVPC:
		n, err := a.cache.GetNetwork(projectID, name)
		if err != nil {
			return nil, err
		}
		if n == nil {
			return nil, fmt.Errorf("network not found in cache")
		}
		return n, nil
	case networkKindSubnet:
		s, err := a.cache.GetSubnetwork(projectID, region, name)
		if err != nil {
			return nil, err
		}
		if s == nil {
			return nil, fmt.Errorf("subnetwork not found in cache")
		}
		return s, nil
	default:
		return nil, fmt.Errorf("unknown network kind %q", kind)
	}
}

func fetchProjectNetworks(a *app, projectID string) (int, string, error) {
	networks, err := listProjectNetworks(projectID)
	if err != nil {
		return 0, "", err
	}
	subnetworks, err := listProjectSubnetworks(projectID)
	if err != nil {
		return 0, "", err
	}
	if err := a.cache.SaveNetworks(projectID, networks, subnetworks); err != nil {
		return 0, "", err
	}
	a.logger.Update("networks", projectID, len(networks)+len(subnetworks))
	return len(networks), fmt.Sprintf("Fetched %d networks and %d subnetworks", len(networks), len(subnetworks)), nil
}

var networksView = viewDef{
	title:   "Networks",
	headers: []string{"Type", "Name", "Region", "Network", "IP Range", "Routing", "Status", "Updated"},
	load: func(a *app) ([][]string, error) {
		networks, err := a.cache.ListNetworks(appState.ProjectID)
		if err != nil {
			return nil, err
		}
		subnetworks, err := a.cache.ListSubnetworks(appState.ProjectID)
		if err != nil {
			return nil, err
		}
		return networkRows(networks, subnetworks), nil
	},
	refresh: projectRefresh(viewNetworks, "networks", fetchProjectNetworks),
	fetch:   fetchProjectNetworks,
	resource: func(a *app, row []string) (any, error) {
		return networkResource(a, appState.ProjectID, row[0], row[2], row[1])
	},
	samples: []any{providers.Network{}, providers.Subnetwork{}},
	consoleURL: func(a *app, row int) string {
		name := a.info.GetCell(row, 1).Text
		region := a.info.GetCell(row, 2).Text
		if a.info.GetCell(row, 0).Text == networkKindVPC {
			return consoleLink(cloud.ConsoleNetworks, cloud.ConsoleRef{ProjectID: appState.ProjectID, Name: name})
		}
		return consoleLink(cloud.ConsoleSubnets, cloud.ConsoleRef{ProjectID: appState.ProjectID, Region: region, Name: name})
	},
}

var networksAllView = viewDef{
	title:   "Networks",
	headers: []string{"Type", "Name", "Region", "Network", "IP Range", "Routing", "Status", "Updated", "Project"},
	load: func(a *app) ([][]string, error) {
		networks, err := a.cache.ListAllNetworks()
		if err != nil {
			return nil, err
		}
		subnetworks, err := a.cache.ListAllSubnetworks()
		if err != nil {
			return nil, err
		}
		return networkRowsAll(networks, subnetworks), nil
	},
	refresh: func(a *app) {
		a.statusProgress("Fetching networks for all projects...")
		a.goBackground(func() {
			projects, err := a.cache.ListProjects()
			if err != nil {
				a.reportError("networks", "all", "Failed to list projects", err)
				return
			}
			prog := newProgress(len(projects))
			stop := a.startProgressTicker(prog)
			defer stop()
			totalNetworks, totalSubnets := 0, 0
			failed := 0
			for _, p := range projects {
				prog.advance(fmt.Sprintf("Fetching networks for %s...", p.ProjectID))
				a.queueUpdateDraw(func() {
					if cur, ok := prog.current(); ok {
						a.statusProgress(cur)
					}
				})
				networks, err := listProjectNetworks(p.ProjectID)
				if err != nil {
					a.reportError("networks", p.ProjectID, "Failed to fetch networks for "+p.ProjectID, err)
					failed++
					continue
				}
				subnetworks, err := listProjectSubnetworks(p.ProjectID)
				if err != nil {
					a.reportError("networks", p.ProjectID, "Failed to fetch subnetworks for "+p.ProjectID, err)
					failed++
					continue
				}
				if err := a.cache.SaveNetworks(p.ProjectID, networks, subnetworks); err != nil {
					a.reportError("networks", p.ProjectID, "Failed to update cache", err)
					failed++
					continue
				}
				a.logger.Update("networks", p.ProjectID, len(networks)+len(subnetworks))
				totalNetworks += len(networks)
				totalSubnets += len(subnetworks)
			}
			prog.finish()
			a.markViewUpdated(viewNetworksAll, appState.ProjectID)
			a.queueUpdateDraw(func() {
				a.setView(viewNetworksAll)
				status := fmt.Sprintf("[green]Fetched %d networks and %d subnetworks across %d projects[-]",
					totalNetworks, totalSubnets, len(projects))
				if failed > 0 {
					status += fmt.Sprintf(" [red](%d projects failed, see log)[-]", failed)
				}
				a.statusText(status)
			})
		})
	},
	resource: func(a *app, row []string) (any, error) {
		return networkResource(a, row[8], row[0], row[2], row[1])
	},
	samples: []any{providers.Network{}, providers.Subnetwork{}},
	consoleURL: func(a *app, row int) string {
		projectID := a.info.GetCell(row, 8).Text
		name := a.info.GetCell(row, 1).Text
		region := a.info.GetCell(row, 2).Text
		if a.info.GetCell(row, 0).Text == networkKindVPC {
			return consoleLink(cloud.ConsoleNetworks, cloud.ConsoleRef{ProjectID: projectID, Name: name})
		}
		return consoleLink(cloud.ConsoleSubnets, cloud.ConsoleRef{ProjectID: projectID, Region: region, Name: name})
	},
}
