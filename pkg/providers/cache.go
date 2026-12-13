package providers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Cache struct {
	db *sql.DB
}

func NewCache() (*Cache, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return NewCacheAt(filepath.Join(home, ".config", "lazycloud", "cache.db"))
}

func NewCacheAt(path string) (*Cache, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	// Readers can poll while a background fetch commits; without a busy
	// timeout SQLite returns SQLITE_BUSY immediately instead of waiting.
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS projects (
		project_id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		project_number TEXT NOT NULL
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureIPAddressesPrimaryKey(db); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS ip_addresses (
		project_id TEXT NOT NULL,
		name TEXT NOT NULL,
		address TEXT NOT NULL,
		address_type TEXT NOT NULL,
		status TEXT NOT NULL,
		region TEXT NOT NULL,
		subnetwork TEXT NOT NULL DEFAULT '',
		network TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, name, address, subnetwork, network)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	for _, col := range []struct{ name, definition string }{
		{"subnetwork", "TEXT NOT NULL DEFAULT ''"},
		{"network", "TEXT NOT NULL DEFAULT ''"},
		{"updated_at", "TEXT NOT NULL DEFAULT ''"},
	} {
		if err := ensureColumn(db, "ip_addresses", col.name, col.definition); err != nil {
			db.Close()
			return nil, err
		}
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS deleted_projects (
		project_id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		project_number TEXT NOT NULL,
		deleted_at TEXT NOT NULL
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS networks (
		project_id TEXT NOT NULL,
		kind TEXT NOT NULL,
		name TEXT NOT NULL,
		region TEXT NOT NULL DEFAULT '',
		network TEXT NOT NULL DEFAULT '',
		ip_range TEXT NOT NULL DEFAULT '',
		secondary_ranges TEXT NOT NULL DEFAULT '',
		private_ip_google_access INTEGER NOT NULL DEFAULT 0,
		purpose TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT '',
		routing_mode TEXT NOT NULL DEFAULT '',
		auto_create_subnets INTEGER NOT NULL DEFAULT 0,
		mtu INTEGER NOT NULL DEFAULT 0,
		description TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, kind, name, region)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS network_peerings (
		project_id TEXT NOT NULL,
		network TEXT NOT NULL,
		name TEXT NOT NULL,
		peer_network TEXT NOT NULL DEFAULT '',
		peer_project TEXT NOT NULL DEFAULT '',
		state TEXT NOT NULL DEFAULT '',
		state_details TEXT NOT NULL DEFAULT '',
		auto_create_routes INTEGER NOT NULL DEFAULT 0,
		exchange_subnet_routes INTEGER NOT NULL DEFAULT 0,
		export_custom_routes INTEGER NOT NULL DEFAULT 0,
		import_custom_routes INTEGER NOT NULL DEFAULT 0,
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, network, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "network_peerings", "peer_project", "TEXT NOT NULL DEFAULT ''"); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS routes (
		project_id TEXT NOT NULL,
		name TEXT NOT NULL,
		network TEXT NOT NULL DEFAULT '',
		dest_range TEXT NOT NULL DEFAULT '',
		priority INTEGER NOT NULL DEFAULT 0,
		next_hop_kind TEXT NOT NULL DEFAULT '',
		next_hop TEXT NOT NULL DEFAULT '',
		description TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS firewall_rules (
		project_id TEXT NOT NULL,
		name TEXT NOT NULL,
		network TEXT NOT NULL DEFAULT '',
		direction TEXT NOT NULL DEFAULT '',
		priority INTEGER NOT NULL DEFAULT 0,
		action TEXT NOT NULL DEFAULT '',
		source TEXT NOT NULL DEFAULT '',
		targets TEXT NOT NULL DEFAULT '',
		disabled INTEGER NOT NULL DEFAULT 0,
		description TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS service_accounts (
		project_id TEXT NOT NULL,
		email TEXT NOT NULL,
		display_name TEXT NOT NULL DEFAULT '',
		unique_id TEXT NOT NULL DEFAULT '',
		description TEXT NOT NULL DEFAULT '',
		disabled INTEGER NOT NULL DEFAULT 0,
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, email)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS vms (
		project_id TEXT NOT NULL,
		name TEXT NOT NULL,
		instance_id TEXT NOT NULL DEFAULT '',
		zone TEXT NOT NULL,
		machine_type TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT '',
		labels TEXT NOT NULL DEFAULT '{}',
		network_tags TEXT NOT NULL DEFAULT '',
		service_accounts TEXT NOT NULL DEFAULT '[]',
		instance_template TEXT NOT NULL DEFAULT '',
		interfaces TEXT NOT NULL DEFAULT '[]',
		boot_disk TEXT NOT NULL DEFAULT 'null',
		data_disks TEXT NOT NULL DEFAULT '[]',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, name, zone)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "vms", "instance_id", "TEXT NOT NULL DEFAULT ''"); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "vms", "labels", "TEXT NOT NULL DEFAULT '{}'"); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "vms", "network_tags", "TEXT NOT NULL DEFAULT ''"); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "vms", "service_accounts", "TEXT NOT NULL DEFAULT '[]'"); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "vms", "instance_template", "TEXT NOT NULL DEFAULT ''"); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS disks (
		project_id TEXT NOT NULL,
		name TEXT NOT NULL,
		zone TEXT NOT NULL,
		size_gb INTEGER NOT NULL DEFAULT 0,
		type TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT '',
		source_image TEXT NOT NULL DEFAULT '',
		users TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, name, zone)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS snapshots (
		project_id TEXT NOT NULL,
		name TEXT NOT NULL,
		description TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT '',
		source_disk TEXT NOT NULL DEFAULT '',
		size_gb INTEGER NOT NULL DEFAULT 0,
		storage_bytes INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL DEFAULT '',
		storage_location TEXT NOT NULL DEFAULT '',
		labels TEXT NOT NULL DEFAULT '{}',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS buckets (
		project_id TEXT NOT NULL,
		name TEXT NOT NULL,
		location TEXT NOT NULL DEFAULT '',
		storage_class TEXT NOT NULL DEFAULT '',
		versioning INTEGER NOT NULL DEFAULT 0,
		uniform_access INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS forwarding_rules (
		project_id TEXT NOT NULL,
		region TEXT NOT NULL,
		name TEXT NOT NULL,
		ip_address TEXT NOT NULL DEFAULT '',
		port_range TEXT NOT NULL DEFAULT '',
		protocol TEXT NOT NULL DEFAULT '',
		scheme TEXT NOT NULL DEFAULT '',
		target_kind TEXT NOT NULL DEFAULT '',
		target TEXT NOT NULL DEFAULT '',
		target_url TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, region, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "forwarding_rules", "target_url", "TEXT NOT NULL DEFAULT ''"); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS target_proxies (
		project_id TEXT NOT NULL,
		name TEXT NOT NULL,
		kind TEXT NOT NULL DEFAULT '',
		url_map TEXT NOT NULL DEFAULT '',
		backend_service TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS url_maps (
		project_id TEXT NOT NULL,
		name TEXT NOT NULL,
		default_service TEXT NOT NULL DEFAULT '',
		path_rules TEXT NOT NULL DEFAULT '[]',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS backend_services (
		project_id TEXT NOT NULL,
		region TEXT NOT NULL,
		name TEXT NOT NULL,
		protocol TEXT NOT NULL DEFAULT '',
		port_name TEXT NOT NULL DEFAULT '',
		backends TEXT NOT NULL DEFAULT '[]',
		health_checks TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, region, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS clusters (
		project_id TEXT NOT NULL,
		name TEXT NOT NULL,
		location TEXT NOT NULL DEFAULT '',
		description TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT '',
		version TEXT NOT NULL DEFAULT '',
		endpoint TEXT NOT NULL DEFAULT '',
		labels TEXT NOT NULL DEFAULT '{}',
		node_pools TEXT NOT NULL DEFAULT '[]',
		created_at TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "clusters", "labels", "TEXT NOT NULL DEFAULT '{}'"); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS workloads (
		project_id TEXT NOT NULL,
		cluster TEXT NOT NULL,
		kind TEXT NOT NULL,
		namespace TEXT NOT NULL,
		name TEXT NOT NULL,
		replicas TEXT NOT NULL DEFAULT '',
		images TEXT NOT NULL DEFAULT '',
		pods TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, cluster, kind, namespace, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "workloads", "pods", "TEXT NOT NULL DEFAULT ''"); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS cluster_nodes (
		project_id TEXT NOT NULL,
		cluster TEXT NOT NULL,
		name TEXT NOT NULL,
		node_pool TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT '',
		internal_ip TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, cluster, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS dns_zones (
		project_id TEXT NOT NULL,
		name TEXT NOT NULL,
		dns_name TEXT NOT NULL DEFAULT '',
		visibility TEXT NOT NULL DEFAULT '',
		description TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS dns_records (
		project_id TEXT NOT NULL,
		zone TEXT NOT NULL,
		name TEXT NOT NULL,
		type TEXT NOT NULL,
		ttl INTEGER NOT NULL DEFAULT 0,
		data TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, zone, name, type)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS cloud_routers (
		project_id TEXT NOT NULL,
		region TEXT NOT NULL,
		name TEXT NOT NULL,
		network TEXT NOT NULL DEFAULT '',
		description TEXT NOT NULL DEFAULT '',
		bgp_asn INTEGER NOT NULL DEFAULT 0,
		peers TEXT NOT NULL DEFAULT '[]',
		nats TEXT NOT NULL DEFAULT '[]',
		created_at TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, region, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS vpn_gateways (
		project_id TEXT NOT NULL,
		region TEXT NOT NULL,
		name TEXT NOT NULL,
		type TEXT NOT NULL DEFAULT '',
		network TEXT NOT NULL DEFAULT '',
		ips TEXT NOT NULL DEFAULT '[]',
		description TEXT NOT NULL DEFAULT '',
		tunnels TEXT NOT NULL DEFAULT '[]',
		created_at TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, region, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS instance_groups (
		project_id TEXT NOT NULL,
		zone TEXT NOT NULL,
		name TEXT NOT NULL,
		type TEXT NOT NULL DEFAULT '',
		size INTEGER NOT NULL DEFAULT 0,
		network TEXT NOT NULL DEFAULT '',
		subnetwork TEXT NOT NULL DEFAULT '',
		template TEXT NOT NULL DEFAULT '',
		description TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, zone, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS service_attachments (
		project_id TEXT NOT NULL,
		region TEXT NOT NULL,
		name TEXT NOT NULL,
		target_service TEXT NOT NULL DEFAULT '',
		preference TEXT NOT NULL DEFAULT '',
		description TEXT NOT NULL DEFAULT '',
		connections TEXT NOT NULL DEFAULT '[]',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, region, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS reservations (
		project_id TEXT NOT NULL,
		zone TEXT NOT NULL,
		name TEXT NOT NULL,
		machine_type TEXT NOT NULL DEFAULT '',
		count INTEGER NOT NULL DEFAULT 0,
		in_use_count INTEGER NOT NULL DEFAULT 0,
		share_type TEXT NOT NULL DEFAULT '',
		required INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL DEFAULT '',
		description TEXT NOT NULL DEFAULT '',
		commitment TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, zone, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS images (
		project_id TEXT NOT NULL,
		name TEXT NOT NULL,
		family TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT '',
		size_gb INTEGER NOT NULL DEFAULT 0,
		storage_location TEXT NOT NULL DEFAULT '',
		source TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT '',
		description TEXT NOT NULL DEFAULT '',
		deprecated TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS instance_templates (
		project_id TEXT NOT NULL,
		location TEXT NOT NULL,
		name TEXT NOT NULL,
		machine_type TEXT NOT NULL DEFAULT '',
		disks TEXT NOT NULL DEFAULT '[]',
		interfaces TEXT NOT NULL DEFAULT '[]',
		labels TEXT NOT NULL DEFAULT '{}',
		description TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, location, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS iam_bindings (
		project_id TEXT NOT NULL,
		member TEXT NOT NULL,
		role TEXT NOT NULL,
		condition TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, member, role, condition)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS bucket_iam_bindings (
		project_id TEXT NOT NULL,
		bucket TEXT NOT NULL,
		member TEXT NOT NULL,
		role TEXT NOT NULL,
		condition TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, bucket, member, role, condition)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS custom_roles (
		project_id TEXT NOT NULL,
		name TEXT NOT NULL,
		title TEXT NOT NULL DEFAULT '',
		description TEXT NOT NULL DEFAULT '',
		stage TEXT NOT NULL DEFAULT '',
		permissions TEXT NOT NULL DEFAULT '[]',
		deleted INTEGER NOT NULL DEFAULT 0,
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, name)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS view_updates (
		view TEXT NOT NULL,
		project_id TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (view, project_id)
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "view_updates", "project_id", "TEXT NOT NULL DEFAULT ''"); err != nil {
		db.Close()
		return nil, err
	}
	if err := ensureViewUpdatesPrimaryKey(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Cache{db: db}, nil
}

func ensureViewUpdatesPrimaryKey(db *sql.DB) error {
	rows, err := db.Query("PRAGMA table_info(view_updates)")
	if err != nil {
		return err
	}
	defer rows.Close()
	positions := map[int]string{}
	found := false
	for rows.Next() {
		var cid, notNull, pk int
		var name, columnType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &pk); err != nil {
			return err
		}
		found = true
		if pk > 0 {
			positions[pk] = name
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !found {
		return nil
	}
	current := make([]string, 0, len(positions))
	for i := 1; ; i++ {
		name, ok := positions[i]
		if !ok {
			break
		}
		current = append(current, name)
	}
	if slices.Equal(current, []string{"view", "project_id"}) {
		return nil
	}
	if _, err := db.Exec("ALTER TABLE view_updates RENAME TO view_updates_old"); err != nil {
		return err
	}
	if _, err := db.Exec(`CREATE TABLE view_updates (
		view TEXT NOT NULL,
		project_id TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (view, project_id)
	)`); err != nil {
		return err
	}
	if _, err := db.Exec(`INSERT INTO view_updates (view, project_id, updated_at)
		SELECT view, project_id, updated_at FROM view_updates_old`); err != nil {
		return err
	}
	_, err = db.Exec("DROP TABLE view_updates_old")
	return err
}

func ensureIPAddressesPrimaryKey(db *sql.DB) error {
	rows, err := db.Query("PRAGMA table_info(ip_addresses)")
	if err != nil {
		return err
	}
	defer rows.Close()
	positions := map[int]string{}
	found := false
	for rows.Next() {
		var cid, notNull, pk int
		var name, columnType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &pk); err != nil {
			return err
		}
		found = true
		if pk > 0 {
			positions[pk] = name
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !found {
		return nil
	}
	current := make([]string, 0, len(positions))
	for i := 1; ; i++ {
		name, ok := positions[i]
		if !ok {
			break
		}
		current = append(current, name)
	}
	desired := []string{"project_id", "name", "address", "subnetwork", "network"}
	if slices.Equal(current, desired) {
		return nil
	}
	_, err = db.Exec("DROP TABLE ip_addresses")
	return err
}

func ensureColumn(db *sql.DB, table, column, definition string) error {
	rows, err := db.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, columnType string
		var notNull int
		var defaultValue any
		var pk int
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	_, err = db.Exec("ALTER TABLE " + table + " ADD COLUMN " + column + " " + definition)
	return err
}

func (c *Cache) SaveProjects(projects []Project) error {
	deleted, err := c.ListDeletedProjects()
	if err != nil {
		return err
	}
	deletedIDs := make(map[string]bool, len(deleted))
	for _, d := range deleted {
		deletedIDs[d.ProjectID] = true
	}
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM projects"); err != nil {
		return err
	}
	for _, p := range projects {
		if deletedIDs[p.ProjectID] {
			continue
		}
		if _, err := tx.Exec("INSERT INTO projects (project_id, name, project_number) VALUES (?, ?, ?)",
			p.ProjectID, p.Name, p.ProjectNumber); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (c *Cache) ListProjects() ([]Project, error) {
	rows, err := c.db.Query("SELECT project_id, name, project_number FROM projects ORDER BY project_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var projects []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ProjectID, &p.Name, &p.ProjectNumber); err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}
	return projects, rows.Err()
}

func (c *Cache) SaveIPAddresses(projectID string, addresses []IPAddress) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM ip_addresses WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, a := range addresses {
		if _, err := tx.Exec(`INSERT INTO ip_addresses
			(project_id, name, address, address_type, status, region, subnetwork, network, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (project_id, name, address, subnetwork, network) DO UPDATE SET
			address_type = excluded.address_type,
			status = excluded.status,
			region = excluded.region,
			updated_at = excluded.updated_at`,
			projectID, a.Name, a.Address, a.AddressType, a.Status, a.Region, a.Subnetwork, a.Network, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (c *Cache) ListIPAddresses(projectID string) ([]IPAddress, error) {
	rows, err := c.db.Query("SELECT project_id, name, address, address_type, status, region, subnetwork, network, updated_at FROM ip_addresses WHERE project_id = ? ORDER BY name", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var addresses []IPAddress
	for rows.Next() {
		var a IPAddress
		if err := rows.Scan(&a.ProjectID, &a.Name, &a.Address, &a.AddressType, &a.Status, &a.Region, &a.Subnetwork, &a.Network, &a.UpdatedAt); err != nil {
			return nil, err
		}
		addresses = append(addresses, a)
	}
	return addresses, rows.Err()
}

func (c *Cache) ListAllIPAddresses() ([]IPAddress, error) {
	rows, err := c.db.Query("SELECT project_id, name, address, address_type, status, region, subnetwork, network, updated_at FROM ip_addresses ORDER BY project_id, name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var addresses []IPAddress
	for rows.Next() {
		var a IPAddress
		if err := rows.Scan(&a.ProjectID, &a.Name, &a.Address, &a.AddressType, &a.Status, &a.Region, &a.Subnetwork, &a.Network, &a.UpdatedAt); err != nil {
			return nil, err
		}
		addresses = append(addresses, a)
	}
	return addresses, rows.Err()
}

func (c *Cache) GetProject(projectID string) (*Project, error) {
	row := c.db.QueryRow("SELECT project_id, name, project_number FROM projects WHERE project_id = ?", projectID)
	var p Project
	if err := row.Scan(&p.ProjectID, &p.Name, &p.ProjectNumber); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

func (c *Cache) GetIPAddresses(projectID, name, address string) ([]IPAddress, error) {
	rows, err := c.db.Query("SELECT project_id, name, address, address_type, status, region, subnetwork, network, updated_at FROM ip_addresses WHERE project_id = ? AND name = ? AND address = ?", projectID, name, address)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var addresses []IPAddress
	for rows.Next() {
		var a IPAddress
		if err := rows.Scan(&a.ProjectID, &a.Name, &a.Address, &a.AddressType, &a.Status, &a.Region, &a.Subnetwork, &a.Network, &a.UpdatedAt); err != nil {
			return nil, err
		}
		addresses = append(addresses, a)
	}
	return addresses, rows.Err()
}

func (c *Cache) SaveNetworks(projectID string, networks []Network, subnetworks []Subnetwork) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM networks WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, n := range networks {
		if _, err := tx.Exec(`INSERT INTO networks
			(project_id, kind, name, routing_mode, auto_create_subnets, mtu, description, updated_at)
			VALUES (?, 'vpc', ?, ?, ?, ?, ?, ?)`,
			projectID, n.Name, n.RoutingMode, n.AutoCreateSubnetworks, n.MTU, n.Description, updatedAt); err != nil {
			return err
		}
	}
	for _, s := range subnetworks {
		if _, err := tx.Exec(`INSERT INTO networks
			(project_id, kind, name, region, network, ip_range, secondary_ranges, private_ip_google_access, purpose, status, description, updated_at)
			VALUES (?, 'subnet', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, s.Name, s.Region, s.Network, s.IPRange, strings.Join(s.SecondaryRanges, ","),
			s.PrivateIPGoogleAccess, s.Purpose, s.Status, s.Description, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (c *Cache) ListNetworks(projectID string) ([]Network, error) {
	rows, err := c.db.Query(`SELECT project_id, name, routing_mode, auto_create_subnets, mtu, description, updated_at
		FROM networks WHERE project_id = ? AND kind = 'vpc' ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var networks []Network
	for rows.Next() {
		var n Network
		var autoCreate int
		if err := rows.Scan(&n.ProjectID, &n.Name, &n.RoutingMode, &autoCreate, &n.MTU, &n.Description, &n.UpdatedAt); err != nil {
			return nil, err
		}
		n.AutoCreateSubnetworks = autoCreate != 0
		networks = append(networks, n)
	}
	return networks, rows.Err()
}

func (c *Cache) ListSubnetworks(projectID string) ([]Subnetwork, error) {
	rows, err := c.db.Query(`SELECT project_id, name, region, network, ip_range, secondary_ranges, private_ip_google_access, purpose, status, updated_at
		FROM networks WHERE project_id = ? AND kind = 'subnet' ORDER BY region, name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var subnetworks []Subnetwork
	for rows.Next() {
		var s Subnetwork
		var privateAccess int
		var secondary string
		if err := rows.Scan(&s.ProjectID, &s.Name, &s.Region, &s.Network, &s.IPRange, &secondary,
			&privateAccess, &s.Purpose, &s.Status, &s.UpdatedAt); err != nil {
			return nil, err
		}
		s.PrivateIPGoogleAccess = privateAccess != 0
		if secondary != "" {
			s.SecondaryRanges = strings.Split(secondary, ",")
		}
		subnetworks = append(subnetworks, s)
	}
	return subnetworks, rows.Err()
}

func (c *Cache) ListAllNetworks() ([]Network, error) {
	rows, err := c.db.Query(`SELECT project_id, name, routing_mode, auto_create_subnets, mtu, description, updated_at
		FROM networks WHERE kind = 'vpc' ORDER BY project_id, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var networks []Network
	for rows.Next() {
		var n Network
		var autoCreate int
		if err := rows.Scan(&n.ProjectID, &n.Name, &n.RoutingMode, &autoCreate, &n.MTU, &n.Description, &n.UpdatedAt); err != nil {
			return nil, err
		}
		n.AutoCreateSubnetworks = autoCreate != 0
		networks = append(networks, n)
	}
	return networks, rows.Err()
}

func (c *Cache) ListAllSubnetworks() ([]Subnetwork, error) {
	rows, err := c.db.Query(`SELECT project_id, name, region, network, ip_range, secondary_ranges, private_ip_google_access, purpose, status, updated_at
		FROM networks WHERE kind = 'subnet' ORDER BY project_id, region, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var subnetworks []Subnetwork
	for rows.Next() {
		var s Subnetwork
		var privateAccess int
		var secondary string
		if err := rows.Scan(&s.ProjectID, &s.Name, &s.Region, &s.Network, &s.IPRange, &secondary,
			&privateAccess, &s.Purpose, &s.Status, &s.UpdatedAt); err != nil {
			return nil, err
		}
		s.PrivateIPGoogleAccess = privateAccess != 0
		if secondary != "" {
			s.SecondaryRanges = strings.Split(secondary, ",")
		}
		subnetworks = append(subnetworks, s)
	}
	return subnetworks, rows.Err()
}

func (c *Cache) GetNetwork(projectID, name string) (*Network, error) {
	row := c.db.QueryRow(`SELECT project_id, name, routing_mode, auto_create_subnets, mtu, description, updated_at
		FROM networks WHERE project_id = ? AND kind = 'vpc' AND name = ?`, projectID, name)
	var n Network
	var autoCreate int
	if err := row.Scan(&n.ProjectID, &n.Name, &n.RoutingMode, &autoCreate, &n.MTU, &n.Description, &n.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	n.AutoCreateSubnetworks = autoCreate != 0
	return &n, nil
}

func (c *Cache) GetSubnetwork(projectID, region, name string) (*Subnetwork, error) {
	row := c.db.QueryRow(`SELECT project_id, name, region, network, ip_range, secondary_ranges, private_ip_google_access, purpose, status, updated_at
		FROM networks WHERE project_id = ? AND kind = 'subnet' AND name = ? AND region = ?`, projectID, name, region)
	var s Subnetwork
	var privateAccess int
	var secondary string
	if err := row.Scan(&s.ProjectID, &s.Name, &s.Region, &s.Network, &s.IPRange, &secondary,
		&privateAccess, &s.Purpose, &s.Status, &s.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	s.PrivateIPGoogleAccess = privateAccess != 0
	if secondary != "" {
		s.SecondaryRanges = strings.Split(secondary, ",")
	}
	return &s, nil
}

func (c *Cache) SaveNetworkPeerings(projectID string, peerings []NetworkPeering) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM network_peerings WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, p := range peerings {
		if _, err := tx.Exec(`INSERT INTO network_peerings
			(project_id, network, name, peer_network, peer_project, state, state_details, auto_create_routes, exchange_subnet_routes, export_custom_routes, import_custom_routes, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, p.Network, p.Name, p.PeerNetwork, p.PeerProject, p.State, p.StateDetails,
			p.AutoCreateRoutes, p.ExchangeSubnetRoutes, p.ExportCustomRoutes, p.ImportCustomRoutes, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (c *Cache) listNetworkPeerings(query string, args ...any) ([]NetworkPeering, error) {
	rows, err := c.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var peerings []NetworkPeering
	for rows.Next() {
		var p NetworkPeering
		var autoCreate, exchange, export, imPort int
		if err := rows.Scan(&p.ProjectID, &p.Network, &p.Name, &p.PeerNetwork, &p.PeerProject, &p.State, &p.StateDetails,
			&autoCreate, &exchange, &export, &imPort, &p.UpdatedAt); err != nil {
			return nil, err
		}
		p.AutoCreateRoutes = autoCreate != 0
		p.ExchangeSubnetRoutes = exchange != 0
		p.ExportCustomRoutes = export != 0
		p.ImportCustomRoutes = imPort != 0
		peerings = append(peerings, p)
	}
	return peerings, rows.Err()
}

func (c *Cache) ListNetworkPeerings(projectID string) ([]NetworkPeering, error) {
	return c.listNetworkPeerings(`SELECT project_id, network, name, peer_network, peer_project, state, state_details, auto_create_routes, exchange_subnet_routes, export_custom_routes, import_custom_routes, updated_at
		FROM network_peerings WHERE project_id = ? ORDER BY network, name`, projectID)
}

func (c *Cache) ListAllNetworkPeerings() ([]NetworkPeering, error) {
	return c.listNetworkPeerings(`SELECT project_id, network, name, peer_network, peer_project, state, state_details, auto_create_routes, exchange_subnet_routes, export_custom_routes, import_custom_routes, updated_at
		FROM network_peerings ORDER BY project_id, network, name`)
}

func (c *Cache) GetNetworkPeering(projectID, network, name string) (*NetworkPeering, error) {
	rows, err := c.listNetworkPeerings(`SELECT project_id, network, name, peer_network, peer_project, state, state_details, auto_create_routes, exchange_subnet_routes, export_custom_routes, import_custom_routes, updated_at
		FROM network_peerings WHERE project_id = ? AND network = ? AND name = ?`, projectID, network, name)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func (c *Cache) SaveRoutes(projectID string, routes []Route) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM routes WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, r := range routes {
		if _, err := tx.Exec(`INSERT INTO routes
			(project_id, name, network, dest_range, priority, next_hop_kind, next_hop, description, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, r.Name, r.Network, r.DestRange, r.Priority, r.NextHopKind, r.NextHop, r.Description, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanRoutes(rows *sql.Rows) ([]Route, error) {
	defer rows.Close()
	var routes []Route
	for rows.Next() {
		var r Route
		if err := rows.Scan(&r.ProjectID, &r.Name, &r.Network, &r.DestRange, &r.Priority,
			&r.NextHopKind, &r.NextHop, &r.Description, &r.UpdatedAt); err != nil {
			return nil, err
		}
		routes = append(routes, r)
	}
	return routes, rows.Err()
}

func (c *Cache) ListRoutes(projectID string) ([]Route, error) {
	rows, err := c.db.Query(`SELECT project_id, name, network, dest_range, priority, next_hop_kind, next_hop, description, updated_at
		FROM routes WHERE project_id = ? ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	return scanRoutes(rows)
}

func (c *Cache) ListAllRoutes() ([]Route, error) {
	rows, err := c.db.Query(`SELECT project_id, name, network, dest_range, priority, next_hop_kind, next_hop, description, updated_at
		FROM routes ORDER BY project_id, name`)
	if err != nil {
		return nil, err
	}
	return scanRoutes(rows)
}

func (c *Cache) GetRoute(projectID, name string) (*Route, error) {
	row := c.db.QueryRow(`SELECT project_id, name, network, dest_range, priority, next_hop_kind, next_hop, description, updated_at
		FROM routes WHERE project_id = ? AND name = ?`, projectID, name)
	var r Route
	if err := row.Scan(&r.ProjectID, &r.Name, &r.Network, &r.DestRange, &r.Priority,
		&r.NextHopKind, &r.NextHop, &r.Description, &r.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &r, nil
}

func (c *Cache) SaveFirewallRules(projectID string, rules []FirewallRule) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM firewall_rules WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, r := range rules {
		if _, err := tx.Exec(`INSERT INTO firewall_rules
			(project_id, name, network, direction, priority, action, source, targets, disabled, description, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, r.Name, r.Network, r.Direction, r.Priority, r.Action, r.Source, r.Targets,
			r.Disabled, r.Description, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanFirewallRules(rows *sql.Rows) ([]FirewallRule, error) {
	defer rows.Close()
	var rules []FirewallRule
	for rows.Next() {
		var r FirewallRule
		var disabled int
		if err := rows.Scan(&r.ProjectID, &r.Name, &r.Network, &r.Direction, &r.Priority,
			&r.Action, &r.Source, &r.Targets, &disabled, &r.Description, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.Disabled = disabled != 0
		rules = append(rules, r)
	}
	return rules, rows.Err()
}

func (c *Cache) ListFirewallRules(projectID string) ([]FirewallRule, error) {
	rows, err := c.db.Query(`SELECT project_id, name, network, direction, priority, action, source, targets, disabled, description, updated_at
		FROM firewall_rules WHERE project_id = ? ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	return scanFirewallRules(rows)
}

func (c *Cache) ListAllFirewallRules() ([]FirewallRule, error) {
	rows, err := c.db.Query(`SELECT project_id, name, network, direction, priority, action, source, targets, disabled, description, updated_at
		FROM firewall_rules ORDER BY project_id, name`)
	if err != nil {
		return nil, err
	}
	return scanFirewallRules(rows)
}

func (c *Cache) GetFirewallRule(projectID, name string) (*FirewallRule, error) {
	row := c.db.QueryRow(`SELECT project_id, name, network, direction, priority, action, source, targets, disabled, description, updated_at
		FROM firewall_rules WHERE project_id = ? AND name = ?`, projectID, name)
	var r FirewallRule
	var disabled int
	if err := row.Scan(&r.ProjectID, &r.Name, &r.Network, &r.Direction, &r.Priority,
		&r.Action, &r.Source, &r.Targets, &disabled, &r.Description, &r.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	r.Disabled = disabled != 0
	return &r, nil
}

func (c *Cache) DeleteProject(projectID string) (*Project, error) {
	tx, err := c.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var p Project
	if err := tx.QueryRow("SELECT project_id, name, project_number FROM projects WHERE project_id = ?", projectID).
		Scan(&p.ProjectID, &p.Name, &p.ProjectNumber); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	for _, table := range []string{"projects", "ip_addresses", "networks", "routes", "firewall_rules", "service_accounts", "vms", "disks", "snapshots", "buckets", "forwarding_rules", "target_proxies", "url_maps", "backend_services", "clusters", "workloads", "cluster_nodes", "dns_zones", "dns_records", "cloud_routers", "vpn_gateways", "instance_groups", "reservations", "images", "instance_templates", "iam_bindings", "bucket_iam_bindings", "custom_roles"} {
		if _, err := tx.Exec("DELETE FROM "+table+" WHERE project_id = ?", projectID); err != nil {
			return nil, err
		}
	}
	deletedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec(`INSERT INTO deleted_projects (project_id, name, project_number, deleted_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT (project_id) DO UPDATE SET
		name = excluded.name,
		project_number = excluded.project_number,
		deleted_at = excluded.deleted_at`,
		p.ProjectID, p.Name, p.ProjectNumber, deletedAt); err != nil {
		return nil, err
	}
	return &p, tx.Commit()
}

func (c *Cache) RestoreProject() (*Project, error) {
	tx, err := c.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var p Project
	if err := tx.QueryRow("SELECT project_id, name, project_number FROM deleted_projects ORDER BY deleted_at DESC LIMIT 1").
		Scan(&p.ProjectID, &p.Name, &p.ProjectNumber); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if _, err := tx.Exec("DELETE FROM deleted_projects WHERE project_id = ?", p.ProjectID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO projects (project_id, name, project_number) VALUES (?, ?, ?)
		ON CONFLICT (project_id) DO UPDATE SET
		name = excluded.name,
		project_number = excluded.project_number`,
		p.ProjectID, p.Name, p.ProjectNumber); err != nil {
		return nil, err
	}
	return &p, tx.Commit()
}

func (c *Cache) ListDeletedProjects() ([]Project, error) {
	rows, err := c.db.Query("SELECT project_id, name, project_number FROM deleted_projects ORDER BY project_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var projects []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ProjectID, &p.Name, &p.ProjectNumber); err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}
	return projects, rows.Err()
}

func (c *Cache) SaveServiceAccounts(projectID string, accounts []ServiceAccount) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM service_accounts WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, sa := range accounts {
		if _, err := tx.Exec(`INSERT INTO service_accounts
			(project_id, email, display_name, unique_id, description, disabled, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			projectID, sa.Email, sa.DisplayName, sa.UniqueID, sa.Description, sa.Disabled, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (c *Cache) ListServiceAccounts(projectID string) ([]ServiceAccount, error) {
	rows, err := c.db.Query(`SELECT project_id, email, display_name, unique_id, description, disabled, updated_at
		FROM service_accounts WHERE project_id = ? ORDER BY email`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var accounts []ServiceAccount
	for rows.Next() {
		var sa ServiceAccount
		var disabled int
		if err := rows.Scan(&sa.ProjectID, &sa.Email, &sa.DisplayName, &sa.UniqueID, &sa.Description, &disabled, &sa.UpdatedAt); err != nil {
			return nil, err
		}
		sa.Disabled = disabled != 0
		accounts = append(accounts, sa)
	}
	return accounts, rows.Err()
}

func (c *Cache) ListAllServiceAccounts() ([]ServiceAccount, error) {
	rows, err := c.db.Query(`SELECT project_id, email, display_name, unique_id, description, disabled, updated_at
		FROM service_accounts ORDER BY project_id, email`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var accounts []ServiceAccount
	for rows.Next() {
		var sa ServiceAccount
		var disabled int
		if err := rows.Scan(&sa.ProjectID, &sa.Email, &sa.DisplayName, &sa.UniqueID, &sa.Description, &disabled, &sa.UpdatedAt); err != nil {
			return nil, err
		}
		sa.Disabled = disabled != 0
		accounts = append(accounts, sa)
	}
	return accounts, rows.Err()
}

func (c *Cache) GetServiceAccount(projectID, email string) (*ServiceAccount, error) {
	row := c.db.QueryRow(`SELECT project_id, email, display_name, unique_id, description, disabled, updated_at
		FROM service_accounts WHERE project_id = ? AND email = ?`, projectID, email)
	var sa ServiceAccount
	var disabled int
	if err := row.Scan(&sa.ProjectID, &sa.Email, &sa.DisplayName, &sa.UniqueID, &sa.Description, &disabled, &sa.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	sa.Disabled = disabled != 0
	return &sa, nil
}

func (c *Cache) SaveVMs(projectID string, vms []VM) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM vms WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, vm := range vms {
		interfaces, err := json.Marshal(vm.Interfaces)
		if err != nil {
			return err
		}
		bootDisk, err := json.Marshal(vm.BootDisk)
		if err != nil {
			return err
		}
		dataDisks, err := json.Marshal(vm.DataDisks)
		if err != nil {
			return err
		}
		labels, err := json.Marshal(vm.Labels)
		if err != nil {
			return err
		}
		serviceAccounts, err := json.Marshal(vm.ServiceAccounts)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO vms
			(project_id, name, instance_id, zone, machine_type, status, labels, network_tags, service_accounts, instance_template, interfaces, boot_disk, data_disks, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, vm.Name, vm.InstanceID, vm.Zone, vm.MachineType, vm.Status,
			string(labels), strings.Join(vm.NetworkTags, ","), string(serviceAccounts), vm.InstanceTemplate,
			string(interfaces), string(bootDisk), string(dataDisks), updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanVMs(rows *sql.Rows) ([]VM, error) {
	var vms []VM
	for rows.Next() {
		var vm VM
		var interfaces, bootDisk, dataDisks, labels, networkTags, serviceAccounts string
		if err := rows.Scan(&vm.ProjectID, &vm.Name, &vm.InstanceID, &vm.Zone, &vm.MachineType, &vm.Status,
			&labels, &networkTags, &serviceAccounts, &vm.InstanceTemplate,
			&interfaces, &bootDisk, &dataDisks, &vm.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(labels), &vm.Labels); err != nil {
			return nil, err
		}
		if networkTags != "" {
			vm.NetworkTags = strings.Split(networkTags, ",")
		}
		if err := json.Unmarshal([]byte(serviceAccounts), &vm.ServiceAccounts); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(interfaces), &vm.Interfaces); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(bootDisk), &vm.BootDisk); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(dataDisks), &vm.DataDisks); err != nil {
			return nil, err
		}
		vms = append(vms, vm)
	}
	return vms, rows.Err()
}

func (c *Cache) ListVMs(projectID string) ([]VM, error) {
	rows, err := c.db.Query(`SELECT project_id, name, instance_id, zone, machine_type, status, labels, network_tags, service_accounts, instance_template, interfaces, boot_disk, data_disks, updated_at
		FROM vms WHERE project_id = ? ORDER BY zone, name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanVMs(rows)
}

func (c *Cache) ListAllVMs() ([]VM, error) {
	rows, err := c.db.Query(`SELECT project_id, name, instance_id, zone, machine_type, status, labels, network_tags, service_accounts, instance_template, interfaces, boot_disk, data_disks, updated_at
		FROM vms ORDER BY project_id, zone, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanVMs(rows)
}

// GetVM selects one VM by project, name, and zone when the cloud has
// zones. An empty zone matches any zone, so zone-less clouds (Nebius)
// resolve by project/name alone.
func (c *Cache) GetVM(projectID, zone, name string) (*VM, error) {
	where := " WHERE project_id = ? AND name = ?"
	args := []any{projectID, name}
	if zone != "" {
		where += " AND zone = ?"
		args = append(args, zone)
	}
	rows, err := c.db.Query(`SELECT project_id, name, instance_id, zone, machine_type, status, labels, network_tags, service_accounts, instance_template, interfaces, boot_disk, data_disks, updated_at
		FROM vms` + where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	vms, err := scanVMs(rows)
	if err != nil {
		return nil, err
	}
	if len(vms) == 0 {
		return nil, nil
	}
	return &vms[0], nil
}

func (c *Cache) SaveDisks(projectID string, disks []Disk) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM disks WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, d := range disks {
		if _, err := tx.Exec(`INSERT INTO disks
			(project_id, name, zone, size_gb, type, status, source_image, users, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, d.Name, d.Zone, d.SizeGB, d.Type, d.Status, d.SourceImage,
			strings.Join(d.Users, ","), updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanDisks(rows *sql.Rows) ([]Disk, error) {
	var disks []Disk
	for rows.Next() {
		var d Disk
		var users string
		if err := rows.Scan(&d.ProjectID, &d.Name, &d.Zone, &d.SizeGB, &d.Type, &d.Status, &d.SourceImage, &users, &d.UpdatedAt); err != nil {
			return nil, err
		}
		if users != "" {
			d.Users = strings.Split(users, ",")
		}
		disks = append(disks, d)
	}
	return disks, rows.Err()
}

func (c *Cache) ListDisks(projectID string) ([]Disk, error) {
	rows, err := c.db.Query(`SELECT project_id, name, zone, size_gb, type, status, source_image, users, updated_at
		FROM disks WHERE project_id = ? ORDER BY zone, name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDisks(rows)
}

func (c *Cache) ListAllDisks() ([]Disk, error) {
	rows, err := c.db.Query(`SELECT project_id, name, zone, size_gb, type, status, source_image, users, updated_at
		FROM disks ORDER BY project_id, zone, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanDisks(rows)
}

// GetDisk selects one disk like GetVM: zone narrows the match when
// present, empty means any zone.
func (c *Cache) GetDisk(projectID, zone, name string) (*Disk, error) {
	where := " WHERE project_id = ? AND name = ?"
	args := []any{projectID, name}
	if zone != "" {
		where += " AND zone = ?"
		args = append(args, zone)
	}
	rows, err := c.db.Query(`SELECT project_id, name, zone, size_gb, type, status, source_image, users, updated_at
		FROM disks` + where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	disks, err := scanDisks(rows)
	if err != nil {
		return nil, err
	}
	if len(disks) == 0 {
		return nil, nil
	}
	return &disks[0], nil
}

func (c *Cache) SaveSnapshots(projectID string, snapshots []Snapshot) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM snapshots WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, s := range snapshots {
		labels, err := json.Marshal(s.Labels)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO snapshots
			(project_id, name, description, status, source_disk, size_gb, storage_bytes, created_at, storage_location, labels, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, s.Name, s.Description, s.Status, s.SourceDisk, s.SizeGB, s.StorageBytes,
			s.CreatedAt, s.StorageLocation, string(labels), updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanSnapshots(rows *sql.Rows) ([]Snapshot, error) {
	defer rows.Close()
	var snapshots []Snapshot
	for rows.Next() {
		var s Snapshot
		var labels string
		if err := rows.Scan(&s.ProjectID, &s.Name, &s.Description, &s.Status, &s.SourceDisk,
			&s.SizeGB, &s.StorageBytes, &s.CreatedAt, &s.StorageLocation, &labels, &s.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(labels), &s.Labels); err != nil {
			return nil, err
		}
		snapshots = append(snapshots, s)
	}
	return snapshots, rows.Err()
}

func (c *Cache) ListSnapshots(projectID string) ([]Snapshot, error) {
	rows, err := c.db.Query(`SELECT project_id, name, description, status, source_disk, size_gb, storage_bytes, created_at, storage_location, labels, updated_at
		FROM snapshots WHERE project_id = ? ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	return scanSnapshots(rows)
}

func (c *Cache) ListAllSnapshots() ([]Snapshot, error) {
	rows, err := c.db.Query(`SELECT project_id, name, description, status, source_disk, size_gb, storage_bytes, created_at, storage_location, labels, updated_at
		FROM snapshots ORDER BY project_id, name`)
	if err != nil {
		return nil, err
	}
	return scanSnapshots(rows)
}

func (c *Cache) GetSnapshot(projectID, name string) (*Snapshot, error) {
	rows, err := c.db.Query(`SELECT project_id, name, description, status, source_disk, size_gb, storage_bytes, created_at, storage_location, labels, updated_at
		FROM snapshots WHERE project_id = ? AND name = ?`, projectID, name)
	if err != nil {
		return nil, err
	}
	snapshots, err := scanSnapshots(rows)
	if err != nil {
		return nil, err
	}
	if len(snapshots) == 0 {
		return nil, nil
	}
	return &snapshots[0], nil
}

func (c *Cache) SaveBuckets(projectID string, buckets []Bucket) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM buckets WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, b := range buckets {
		if _, err := tx.Exec(`INSERT INTO buckets
			(project_id, name, location, storage_class, versioning, uniform_access, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, b.Name, b.Location, b.StorageClass, b.Versioning, b.UniformAccess, b.CreatedAt, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanBuckets(rows *sql.Rows) ([]Bucket, error) {
	var buckets []Bucket
	for rows.Next() {
		var b Bucket
		var versioning, uniform int
		if err := rows.Scan(&b.ProjectID, &b.Name, &b.Location, &b.StorageClass, &versioning, &uniform, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, err
		}
		b.Versioning = versioning != 0
		b.UniformAccess = uniform != 0
		buckets = append(buckets, b)
	}
	return buckets, rows.Err()
}

func (c *Cache) ListBuckets(projectID string) ([]Bucket, error) {
	rows, err := c.db.Query(`SELECT project_id, name, location, storage_class, versioning, uniform_access, created_at, updated_at
		FROM buckets WHERE project_id = ? ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanBuckets(rows)
}

func (c *Cache) ListAllBuckets() ([]Bucket, error) {
	rows, err := c.db.Query(`SELECT project_id, name, location, storage_class, versioning, uniform_access, created_at, updated_at
		FROM buckets ORDER BY project_id, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanBuckets(rows)
}

func (c *Cache) GetBucket(projectID, name string) (*Bucket, error) {
	rows, err := c.db.Query(`SELECT project_id, name, location, storage_class, versioning, uniform_access, created_at, updated_at
		FROM buckets WHERE project_id = ? AND name = ?`, projectID, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	buckets, err := scanBuckets(rows)
	if err != nil {
		return nil, err
	}
	if len(buckets) == 0 {
		return nil, nil
	}
	return &buckets[0], nil
}

func (c *Cache) SaveForwardingRules(projectID string, rules []ForwardingRule) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM forwarding_rules WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, r := range rules {
		if _, err := tx.Exec(`INSERT INTO forwarding_rules
			(project_id, region, name, ip_address, port_range, protocol, scheme, target_kind, target, target_url, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, r.Region, r.Name, r.IPAddress, r.PortRange, r.Protocol, r.Scheme, r.TargetKind, r.Target, r.TargetURL, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanForwardingRules(rows *sql.Rows) ([]ForwardingRule, error) {
	var rules []ForwardingRule
	for rows.Next() {
		var r ForwardingRule
		if err := rows.Scan(&r.ProjectID, &r.Region, &r.Name, &r.IPAddress, &r.PortRange, &r.Protocol, &r.Scheme, &r.TargetKind, &r.Target, &r.TargetURL, &r.UpdatedAt); err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	return rules, rows.Err()
}

func (c *Cache) ListForwardingRules(projectID string) ([]ForwardingRule, error) {
	rows, err := c.db.Query(`SELECT project_id, region, name, ip_address, port_range, protocol, scheme, target_kind, target, target_url, updated_at
		FROM forwarding_rules WHERE project_id = ? ORDER BY region, name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanForwardingRules(rows)
}

func (c *Cache) ListAllForwardingRules() ([]ForwardingRule, error) {
	rows, err := c.db.Query(`SELECT project_id, region, name, ip_address, port_range, protocol, scheme, target_kind, target, target_url, updated_at
		FROM forwarding_rules ORDER BY project_id, region, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanForwardingRules(rows)
}

func (c *Cache) GetForwardingRule(projectID, region, name string) (*ForwardingRule, error) {
	rows, err := c.db.Query(`SELECT project_id, region, name, ip_address, port_range, protocol, scheme, target_kind, target, target_url, updated_at
		FROM forwarding_rules WHERE project_id = ? AND region = ? AND name = ?`, projectID, region, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules, err := scanForwardingRules(rows)
	if err != nil {
		return nil, err
	}
	if len(rules) == 0 {
		return nil, nil
	}
	return &rules[0], nil
}

func (c *Cache) SaveTargetProxies(projectID string, proxies []TargetProxy) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM target_proxies WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, p := range proxies {
		if _, err := tx.Exec(`INSERT INTO target_proxies
			(project_id, name, kind, url_map, backend_service, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			projectID, p.Name, p.Kind, p.URLMap, p.BackendService, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanTargetProxies(rows *sql.Rows) ([]TargetProxy, error) {
	var proxies []TargetProxy
	for rows.Next() {
		var p TargetProxy
		if err := rows.Scan(&p.ProjectID, &p.Name, &p.Kind, &p.URLMap, &p.BackendService, &p.UpdatedAt); err != nil {
			return nil, err
		}
		proxies = append(proxies, p)
	}
	return proxies, rows.Err()
}

func (c *Cache) ListTargetProxies(projectID string) ([]TargetProxy, error) {
	rows, err := c.db.Query(`SELECT project_id, name, kind, url_map, backend_service, updated_at
		FROM target_proxies WHERE project_id = ? ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTargetProxies(rows)
}

func (c *Cache) ListAllTargetProxies() ([]TargetProxy, error) {
	rows, err := c.db.Query(`SELECT project_id, name, kind, url_map, backend_service, updated_at
		FROM target_proxies ORDER BY project_id, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTargetProxies(rows)
}

func (c *Cache) GetTargetProxy(projectID, name string) (*TargetProxy, error) {
	rows, err := c.db.Query(`SELECT project_id, name, kind, url_map, backend_service, updated_at
		FROM target_proxies WHERE project_id = ? AND name = ?`, projectID, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	proxies, err := scanTargetProxies(rows)
	if err != nil {
		return nil, err
	}
	if len(proxies) == 0 {
		return nil, nil
	}
	return &proxies[0], nil
}

func (c *Cache) SaveURLMaps(projectID string, maps []URLMap) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM url_maps WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, m := range maps {
		pathRules, err := json.Marshal(m.PathRules)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO url_maps
			(project_id, name, default_service, path_rules, updated_at)
			VALUES (?, ?, ?, ?, ?)`,
			projectID, m.Name, m.DefaultService, string(pathRules), updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanURLMaps(rows *sql.Rows) ([]URLMap, error) {
	var maps []URLMap
	for rows.Next() {
		var m URLMap
		var pathRules string
		if err := rows.Scan(&m.ProjectID, &m.Name, &m.DefaultService, &pathRules, &m.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(pathRules), &m.PathRules); err != nil {
			return nil, err
		}
		maps = append(maps, m)
	}
	return maps, rows.Err()
}

func (c *Cache) ListURLMaps(projectID string) ([]URLMap, error) {
	rows, err := c.db.Query(`SELECT project_id, name, default_service, path_rules, updated_at
		FROM url_maps WHERE project_id = ? ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanURLMaps(rows)
}

func (c *Cache) ListAllURLMaps() ([]URLMap, error) {
	rows, err := c.db.Query(`SELECT project_id, name, default_service, path_rules, updated_at
		FROM url_maps ORDER BY project_id, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanURLMaps(rows)
}

func (c *Cache) GetURLMap(projectID, name string) (*URLMap, error) {
	rows, err := c.db.Query(`SELECT project_id, name, default_service, path_rules, updated_at
		FROM url_maps WHERE project_id = ? AND name = ?`, projectID, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	maps, err := scanURLMaps(rows)
	if err != nil {
		return nil, err
	}
	if len(maps) == 0 {
		return nil, nil
	}
	return &maps[0], nil
}

func (c *Cache) SaveBackendServices(projectID string, services []BackendService) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM backend_services WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, s := range services {
		backends, err := json.Marshal(s.Backends)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO backend_services
			(project_id, region, name, protocol, port_name, backends, health_checks, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, s.Region, s.Name, s.Protocol, s.PortName, string(backends), strings.Join(s.HealthChecks, ","), updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanBackendServices(rows *sql.Rows) ([]BackendService, error) {
	var services []BackendService
	for rows.Next() {
		var s BackendService
		var backends, healthChecks string
		if err := rows.Scan(&s.ProjectID, &s.Region, &s.Name, &s.Protocol, &s.PortName, &backends, &healthChecks, &s.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(backends), &s.Backends); err != nil {
			return nil, err
		}
		if healthChecks != "" {
			s.HealthChecks = strings.Split(healthChecks, ",")
		}
		services = append(services, s)
	}
	return services, rows.Err()
}

func (c *Cache) ListBackendServices(projectID string) ([]BackendService, error) {
	rows, err := c.db.Query(`SELECT project_id, region, name, protocol, port_name, backends, health_checks, updated_at
		FROM backend_services WHERE project_id = ? ORDER BY region, name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanBackendServices(rows)
}

func (c *Cache) ListAllBackendServices() ([]BackendService, error) {
	rows, err := c.db.Query(`SELECT project_id, region, name, protocol, port_name, backends, health_checks, updated_at
		FROM backend_services ORDER BY project_id, region, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanBackendServices(rows)
}

func (c *Cache) GetBackendService(projectID, region, name string) (*BackendService, error) {
	rows, err := c.db.Query(`SELECT project_id, region, name, protocol, port_name, backends, health_checks, updated_at
		FROM backend_services WHERE project_id = ? AND region = ? AND name = ?`, projectID, region, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	services, err := scanBackendServices(rows)
	if err != nil {
		return nil, err
	}
	if len(services) == 0 {
		return nil, nil
	}
	return &services[0], nil
}

type LoadBalancer struct {
	Rule            ForwardingRule
	Proxy           *TargetProxy
	URLMap          *URLMap
	BackendServices []BackendService
}

func (c *Cache) ResolveLoadBalancer(projectID, region, name string) (*LoadBalancer, error) {
	rule, err := c.GetForwardingRule(projectID, region, name)
	if err != nil {
		return nil, err
	}
	if rule == nil {
		return nil, nil
	}
	lb := &LoadBalancer{Rule: *rule}
	var serviceNames []string
	switch rule.TargetKind {
	case "backendServices":
		serviceNames = append(serviceNames, rule.Target)
	case "targetHttpProxies", "targetHttpsProxies", "targetTcpProxies", "targetSslProxies", "targetGrpcProxies":
		proxy, err := c.GetTargetProxy(projectID, rule.Target)
		if err != nil {
			return nil, err
		}
		if proxy != nil {
			lb.Proxy = proxy
			switch {
			case proxy.BackendService != "":
				serviceNames = append(serviceNames, proxy.BackendService)
			case proxy.URLMap != "":
				urlMap, err := c.GetURLMap(projectID, proxy.URLMap)
				if err != nil {
					return nil, err
				}
				if urlMap != nil {
					lb.URLMap = urlMap
					serviceNames = append(serviceNames, urlMap.DefaultService)
					for _, pr := range urlMap.PathRules {
						if pr.Service != "" && !slices.Contains(serviceNames, pr.Service) {
							serviceNames = append(serviceNames, pr.Service)
						}
					}
				}
			}
		}
	}
	regions := []string{region}
	if region != "global" {
		regions = append(regions, "global")
	}
	for _, serviceName := range serviceNames {
		if serviceName == "" {
			continue
		}
		svc, err := c.getBackendServiceAnyRegion(projectID, regions, serviceName)
		if err != nil {
			return nil, err
		}
		if svc != nil {
			lb.BackendServices = append(lb.BackendServices, *svc)
		}
	}
	return lb, nil
}

func (c *Cache) getBackendServiceAnyRegion(projectID string, regions []string, name string) (*BackendService, error) {
	for _, region := range regions {
		svc, err := c.GetBackendService(projectID, region, name)
		if err != nil {
			return nil, err
		}
		if svc != nil {
			return svc, nil
		}
	}
	return nil, nil
}

func (c *Cache) SaveClusters(projectID string, clusters []Cluster) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM clusters WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, cl := range clusters {
		nodePools, err := json.Marshal(cl.NodePools)
		if err != nil {
			return err
		}
		labels, err := json.Marshal(cl.Labels)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO clusters
			(project_id, name, location, description, status, version, endpoint, labels, node_pools, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, cl.Name, cl.Location, cl.Description, cl.Status, cl.Version, cl.Endpoint, string(labels), string(nodePools), cl.CreatedAt, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanClusters(rows *sql.Rows) ([]Cluster, error) {
	var clusters []Cluster
	for rows.Next() {
		var cl Cluster
		var nodePools, labels string
		if err := rows.Scan(&cl.ProjectID, &cl.Name, &cl.Location, &cl.Description, &cl.Status, &cl.Version, &cl.Endpoint, &labels, &nodePools, &cl.CreatedAt, &cl.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(nodePools), &cl.NodePools); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(labels), &cl.Labels); err != nil {
			return nil, err
		}
		clusters = append(clusters, cl)
	}
	return clusters, rows.Err()
}

func (c *Cache) ListClusters(projectID string) ([]Cluster, error) {
	rows, err := c.db.Query(`SELECT project_id, name, location, description, status, version, endpoint, labels, node_pools, created_at, updated_at
		FROM clusters WHERE project_id = ? ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanClusters(rows)
}

func (c *Cache) ListAllClusters() ([]Cluster, error) {
	rows, err := c.db.Query(`SELECT project_id, name, location, description, status, version, endpoint, labels, node_pools, created_at, updated_at
		FROM clusters ORDER BY project_id, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanClusters(rows)
}

func (c *Cache) GetCluster(projectID, name string) (*Cluster, error) {
	rows, err := c.db.Query(`SELECT project_id, name, location, description, status, version, endpoint, labels, node_pools, created_at, updated_at
		FROM clusters WHERE project_id = ? AND name = ?`, projectID, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	clusters, err := scanClusters(rows)
	if err != nil {
		return nil, err
	}
	if len(clusters) == 0 {
		return nil, nil
	}
	return &clusters[0], nil
}

func (c *Cache) SaveWorkloads(projectID, cluster string, workloads []Workload) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM workloads WHERE project_id = ? AND cluster = ?", projectID, cluster); err != nil {
		return err
	}
	for _, w := range workloads {
		if _, err := tx.Exec(`INSERT INTO workloads
			(project_id, cluster, kind, namespace, name, replicas, images, pods, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, cluster, w.Kind, w.Namespace, w.Name, w.Replicas, strings.Join(w.Images, ","), strings.Join(w.Pods, ","), updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanWorkloads(rows *sql.Rows) ([]Workload, error) {
	var workloads []Workload
	for rows.Next() {
		var w Workload
		var images, pods string
		if err := rows.Scan(&w.ProjectID, &w.Cluster, &w.Kind, &w.Namespace, &w.Name, &w.Replicas, &images, &pods, &w.UpdatedAt); err != nil {
			return nil, err
		}
		if images != "" {
			w.Images = strings.Split(images, ",")
		}
		if pods != "" {
			w.Pods = strings.Split(pods, ",")
		}
		workloads = append(workloads, w)
	}
	return workloads, rows.Err()
}

func (c *Cache) ListClusterWorkloads(projectID, cluster string) ([]Workload, error) {
	rows, err := c.db.Query(`SELECT project_id, cluster, kind, namespace, name, replicas, images, pods, updated_at
		FROM workloads WHERE project_id = ? AND cluster = ? ORDER BY namespace, kind, name`, projectID, cluster)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanWorkloads(rows)
}

func (c *Cache) ListAllWorkloads() ([]Workload, error) {
	rows, err := c.db.Query(`SELECT project_id, cluster, kind, namespace, name, replicas, images, pods, updated_at
		FROM workloads ORDER BY project_id, cluster, namespace, kind, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanWorkloads(rows)
}

func (c *Cache) GetWorkload(projectID, cluster, kind, namespace, name string) (*Workload, error) {
	rows, err := c.db.Query(`SELECT project_id, cluster, kind, namespace, name, replicas, images, pods, updated_at
		FROM workloads WHERE project_id = ? AND cluster = ? AND kind = ? AND namespace = ? AND name = ?`,
		projectID, cluster, kind, namespace, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	workloads, err := scanWorkloads(rows)
	if err != nil {
		return nil, err
	}
	if len(workloads) == 0 {
		return nil, nil
	}
	return &workloads[0], nil
}

func (c *Cache) SaveClusterNodes(projectID, cluster string, nodes []ClusterNode) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM cluster_nodes WHERE project_id = ? AND cluster = ?", projectID, cluster); err != nil {
		return err
	}
	for _, n := range nodes {
		if _, err := tx.Exec(`INSERT INTO cluster_nodes
			(project_id, cluster, name, node_pool, status, internal_ip, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			projectID, cluster, n.Name, n.NodePool, n.Status, n.InternalIP, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanClusterNodes(rows *sql.Rows) ([]ClusterNode, error) {
	var nodes []ClusterNode
	for rows.Next() {
		var n ClusterNode
		if err := rows.Scan(&n.ProjectID, &n.Cluster, &n.Name, &n.NodePool, &n.Status, &n.InternalIP, &n.UpdatedAt); err != nil {
			return nil, err
		}
		nodes = append(nodes, n)
	}
	return nodes, rows.Err()
}

func (c *Cache) ListClusterNodes(projectID, cluster string) ([]ClusterNode, error) {
	rows, err := c.db.Query(`SELECT project_id, cluster, name, node_pool, status, internal_ip, updated_at
		FROM cluster_nodes WHERE project_id = ? AND cluster = ? ORDER BY node_pool, name`, projectID, cluster)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanClusterNodes(rows)
}

func (c *Cache) Close() error {
	return c.db.Close()
}

func (c *Cache) SaveDNSZones(projectID string, zones []DNSZone) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM dns_zones WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, z := range zones {
		if _, err := tx.Exec(`INSERT INTO dns_zones
			(project_id, name, dns_name, visibility, description, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			projectID, z.Name, z.DNSName, z.Visibility, z.Description, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanDNSZones(rows *sql.Rows) ([]DNSZone, error) {
	defer rows.Close()
	var zones []DNSZone
	for rows.Next() {
		var z DNSZone
		if err := rows.Scan(&z.ProjectID, &z.Name, &z.DNSName, &z.Visibility, &z.Description, &z.UpdatedAt); err != nil {
			return nil, err
		}
		zones = append(zones, z)
	}
	return zones, rows.Err()
}

func (c *Cache) ListDNSZones(projectID string) ([]DNSZone, error) {
	rows, err := c.db.Query(`SELECT project_id, name, dns_name, visibility, description, updated_at
		FROM dns_zones WHERE project_id = ? ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	return scanDNSZones(rows)
}

func (c *Cache) ListAllDNSZones() ([]DNSZone, error) {
	rows, err := c.db.Query(`SELECT project_id, name, dns_name, visibility, description, updated_at
		FROM dns_zones ORDER BY project_id, name`)
	if err != nil {
		return nil, err
	}
	return scanDNSZones(rows)
}

func (c *Cache) GetDNSZone(projectID, name string) (*DNSZone, error) {
	rows, err := c.db.Query(`SELECT project_id, name, dns_name, visibility, description, updated_at
		FROM dns_zones WHERE project_id = ? AND name = ?`, projectID, name)
	if err != nil {
		return nil, err
	}
	zones, err := scanDNSZones(rows)
	if err != nil {
		return nil, err
	}
	if len(zones) == 0 {
		return nil, nil
	}
	return &zones[0], nil
}

func (c *Cache) SaveDNSRecords(projectID, zone string, records []DNSRecord) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM dns_records WHERE project_id = ? AND zone = ?", projectID, zone); err != nil {
		return err
	}
	for _, r := range records {
		if _, err := tx.Exec(`INSERT INTO dns_records
			(project_id, zone, name, type, ttl, data, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			projectID, zone, r.Name, r.Type, r.TTL, strings.Join(r.Data, ","), updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanDNSRecords(rows *sql.Rows) ([]DNSRecord, error) {
	defer rows.Close()
	var records []DNSRecord
	for rows.Next() {
		var r DNSRecord
		var data string
		if err := rows.Scan(&r.ProjectID, &r.Zone, &r.Name, &r.Type, &r.TTL, &data, &r.UpdatedAt); err != nil {
			return nil, err
		}
		if data != "" {
			r.Data = strings.Split(data, ",")
		}
		records = append(records, r)
	}
	return records, rows.Err()
}

func (c *Cache) ListZoneDNSRecords(projectID, zone string) ([]DNSRecord, error) {
	rows, err := c.db.Query(`SELECT project_id, zone, name, type, ttl, data, updated_at
		FROM dns_records WHERE project_id = ? AND zone = ? ORDER BY name, type`, projectID, zone)
	if err != nil {
		return nil, err
	}
	return scanDNSRecords(rows)
}

func (c *Cache) ListAllDNSRecords() ([]DNSRecord, error) {
	rows, err := c.db.Query(`SELECT project_id, zone, name, type, ttl, data, updated_at
		FROM dns_records ORDER BY project_id, zone, name, type`)
	if err != nil {
		return nil, err
	}
	return scanDNSRecords(rows)
}

func (c *Cache) GetDNSRecord(projectID, zone, name, recordType string) (*DNSRecord, error) {
	rows, err := c.db.Query(`SELECT project_id, zone, name, type, ttl, data, updated_at
		FROM dns_records WHERE project_id = ? AND zone = ? AND name = ? AND type = ?`,
		projectID, zone, name, recordType)
	if err != nil {
		return nil, err
	}
	records, err := scanDNSRecords(rows)
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, nil
	}
	return &records[0], nil
}

func (c *Cache) SaveCloudRouters(projectID string, routers []CloudRouter) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM cloud_routers WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, r := range routers {
		peers, err := json.Marshal(r.Peers)
		if err != nil {
			return err
		}
		nats, err := json.Marshal(r.NATs)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO cloud_routers
			(project_id, region, name, network, description, bgp_asn, peers, nats, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, r.Region, r.Name, r.Network, r.Description, r.BGPASN, string(peers), string(nats), r.CreatedAt, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanCloudRouters(rows *sql.Rows) ([]CloudRouter, error) {
	defer rows.Close()
	var routers []CloudRouter
	for rows.Next() {
		var r CloudRouter
		var peers, nats string
		if err := rows.Scan(&r.ProjectID, &r.Region, &r.Name, &r.Network, &r.Description, &r.BGPASN, &peers, &nats, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(peers), &r.Peers); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(nats), &r.NATs); err != nil {
			return nil, err
		}
		routers = append(routers, r)
	}
	return routers, rows.Err()
}

func (c *Cache) ListCloudRouters(projectID string) ([]CloudRouter, error) {
	rows, err := c.db.Query(`SELECT project_id, region, name, network, description, bgp_asn, peers, nats, created_at, updated_at
		FROM cloud_routers WHERE project_id = ? ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	return scanCloudRouters(rows)
}

func (c *Cache) ListAllCloudRouters() ([]CloudRouter, error) {
	rows, err := c.db.Query(`SELECT project_id, region, name, network, description, bgp_asn, peers, nats, created_at, updated_at
		FROM cloud_routers ORDER BY project_id, name`)
	if err != nil {
		return nil, err
	}
	return scanCloudRouters(rows)
}

func (c *Cache) GetCloudRouter(projectID, region, name string) (*CloudRouter, error) {
	rows, err := c.db.Query(`SELECT project_id, region, name, network, description, bgp_asn, peers, nats, created_at, updated_at
		FROM cloud_routers WHERE project_id = ? AND region = ? AND name = ?`, projectID, region, name)
	if err != nil {
		return nil, err
	}
	routers, err := scanCloudRouters(rows)
	if err != nil {
		return nil, err
	}
	if len(routers) == 0 {
		return nil, nil
	}
	return &routers[0], nil
}

func (c *Cache) SaveServiceAttachments(projectID string, attachments []ServiceAttachment) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM service_attachments WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, sa := range attachments {
		conns, err := json.Marshal(sa.Connections)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO service_attachments
			(project_id, region, name, target_service, preference, description, connections, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, sa.Region, sa.Name, sa.TargetService, sa.Preference, sa.Description, string(conns), updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanServiceAttachments(rows *sql.Rows) ([]ServiceAttachment, error) {
	defer rows.Close()
	var attachments []ServiceAttachment
	for rows.Next() {
		var sa ServiceAttachment
		var conns string
		if err := rows.Scan(&sa.ProjectID, &sa.Region, &sa.Name, &sa.TargetService, &sa.Preference, &sa.Description, &conns, &sa.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(conns), &sa.Connections); err != nil {
			return nil, err
		}
		attachments = append(attachments, sa)
	}
	return attachments, rows.Err()
}

func (c *Cache) ListServiceAttachments(projectID string) ([]ServiceAttachment, error) {
	rows, err := c.db.Query(`SELECT project_id, region, name, target_service, preference, description, connections, updated_at
		FROM service_attachments WHERE project_id = ? ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	return scanServiceAttachments(rows)
}

func (c *Cache) ListAllServiceAttachments() ([]ServiceAttachment, error) {
	rows, err := c.db.Query(`SELECT project_id, region, name, target_service, preference, description, connections, updated_at
		FROM service_attachments ORDER BY project_id, name`)
	if err != nil {
		return nil, err
	}
	return scanServiceAttachments(rows)
}

func (c *Cache) GetServiceAttachment(projectID, region, name string) (*ServiceAttachment, error) {
	rows, err := c.db.Query(`SELECT project_id, region, name, target_service, preference, description, connections, updated_at
		FROM service_attachments WHERE project_id = ? AND region = ? AND name = ?`, projectID, region, name)
	if err != nil {
		return nil, err
	}
	attachments, err := scanServiceAttachments(rows)
	if err != nil {
		return nil, err
	}
	if len(attachments) == 0 {
		return nil, nil
	}
	return &attachments[0], nil
}

func (c *Cache) SaveVPNGateways(projectID string, gateways []VPNGateway) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM vpn_gateways WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, g := range gateways {
		ips, err := json.Marshal(g.IPs)
		if err != nil {
			return err
		}
		tunnels, err := json.Marshal(g.Tunnels)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO vpn_gateways
			(project_id, region, name, type, network, ips, description, tunnels, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, g.Region, g.Name, g.Type, g.Network, string(ips), g.Description, string(tunnels), g.CreatedAt, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanVPNGateways(rows *sql.Rows) ([]VPNGateway, error) {
	defer rows.Close()
	var gateways []VPNGateway
	for rows.Next() {
		var g VPNGateway
		var ips, tunnels string
		if err := rows.Scan(&g.ProjectID, &g.Region, &g.Name, &g.Type, &g.Network, &ips, &g.Description, &tunnels, &g.CreatedAt, &g.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(ips), &g.IPs); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(tunnels), &g.Tunnels); err != nil {
			return nil, err
		}
		gateways = append(gateways, g)
	}
	return gateways, rows.Err()
}

func (c *Cache) ListVPNGateways(projectID string) ([]VPNGateway, error) {
	rows, err := c.db.Query(`SELECT project_id, region, name, type, network, ips, description, tunnels, created_at, updated_at
		FROM vpn_gateways WHERE project_id = ? ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	return scanVPNGateways(rows)
}

func (c *Cache) ListAllVPNGateways() ([]VPNGateway, error) {
	rows, err := c.db.Query(`SELECT project_id, region, name, type, network, ips, description, tunnels, created_at, updated_at
		FROM vpn_gateways ORDER BY project_id, name`)
	if err != nil {
		return nil, err
	}
	return scanVPNGateways(rows)
}

func (c *Cache) GetVPNGateway(projectID, region, name string) (*VPNGateway, error) {
	rows, err := c.db.Query(`SELECT project_id, region, name, type, network, ips, description, tunnels, created_at, updated_at
		FROM vpn_gateways WHERE project_id = ? AND region = ? AND name = ?`, projectID, region, name)
	if err != nil {
		return nil, err
	}
	gateways, err := scanVPNGateways(rows)
	if err != nil {
		return nil, err
	}
	if len(gateways) == 0 {
		return nil, nil
	}
	return &gateways[0], nil
}

func (c *Cache) SaveInstanceGroups(projectID string, groups []InstanceGroup) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM instance_groups WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, g := range groups {
		if _, err := tx.Exec(`INSERT INTO instance_groups
			(project_id, zone, name, type, size, network, subnetwork, template, description, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, g.Zone, g.Name, g.Type, g.Size, g.Network, g.Subnetwork, g.Template, g.Description, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanInstanceGroups(rows *sql.Rows) ([]InstanceGroup, error) {
	defer rows.Close()
	var groups []InstanceGroup
	for rows.Next() {
		var g InstanceGroup
		if err := rows.Scan(&g.ProjectID, &g.Zone, &g.Name, &g.Type, &g.Size, &g.Network, &g.Subnetwork, &g.Template, &g.Description, &g.UpdatedAt); err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	return groups, rows.Err()
}

func (c *Cache) ListInstanceGroups(projectID string) ([]InstanceGroup, error) {
	rows, err := c.db.Query(`SELECT project_id, zone, name, type, size, network, subnetwork, template, description, updated_at
		FROM instance_groups WHERE project_id = ? ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	return scanInstanceGroups(rows)
}

func (c *Cache) ListAllInstanceGroups() ([]InstanceGroup, error) {
	rows, err := c.db.Query(`SELECT project_id, zone, name, type, size, network, subnetwork, template, description, updated_at
		FROM instance_groups ORDER BY project_id, name`)
	if err != nil {
		return nil, err
	}
	return scanInstanceGroups(rows)
}

func (c *Cache) GetInstanceGroup(projectID, zone, name string) (*InstanceGroup, error) {
	rows, err := c.db.Query(`SELECT project_id, zone, name, type, size, network, subnetwork, template, description, updated_at
		FROM instance_groups WHERE project_id = ? AND zone = ? AND name = ?`, projectID, zone, name)
	if err != nil {
		return nil, err
	}
	groups, err := scanInstanceGroups(rows)
	if err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return nil, nil
	}
	return &groups[0], nil
}

func (c *Cache) SaveReservations(projectID string, reservations []Reservation) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM reservations WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, r := range reservations {
		if _, err := tx.Exec(`INSERT INTO reservations
			(project_id, zone, name, machine_type, count, in_use_count, share_type, required, status, description, commitment, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, r.Zone, r.Name, r.MachineType, r.Count, r.InUseCount, r.ShareType, r.Required, r.Status, r.Description, r.Commitment, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanReservations(rows *sql.Rows) ([]Reservation, error) {
	defer rows.Close()
	var reservations []Reservation
	for rows.Next() {
		var r Reservation
		if err := rows.Scan(&r.ProjectID, &r.Zone, &r.Name, &r.MachineType, &r.Count, &r.InUseCount, &r.ShareType, &r.Required, &r.Status, &r.Description, &r.Commitment, &r.UpdatedAt); err != nil {
			return nil, err
		}
		reservations = append(reservations, r)
	}
	return reservations, rows.Err()
}

func (c *Cache) ListReservations(projectID string) ([]Reservation, error) {
	rows, err := c.db.Query(`SELECT project_id, zone, name, machine_type, count, in_use_count, share_type, required, status, description, commitment, updated_at
		FROM reservations WHERE project_id = ? ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	return scanReservations(rows)
}

func (c *Cache) ListAllReservations() ([]Reservation, error) {
	rows, err := c.db.Query(`SELECT project_id, zone, name, machine_type, count, in_use_count, share_type, required, status, description, commitment, updated_at
		FROM reservations ORDER BY project_id, name`)
	if err != nil {
		return nil, err
	}
	return scanReservations(rows)
}

func (c *Cache) GetReservation(projectID, zone, name string) (*Reservation, error) {
	rows, err := c.db.Query(`SELECT project_id, zone, name, machine_type, count, in_use_count, share_type, required, status, description, commitment, updated_at
		FROM reservations WHERE project_id = ? AND zone = ? AND name = ?`, projectID, zone, name)
	if err != nil {
		return nil, err
	}
	reservations, err := scanReservations(rows)
	if err != nil {
		return nil, err
	}
	if len(reservations) == 0 {
		return nil, nil
	}
	return &reservations[0], nil
}

func (c *Cache) SaveImages(projectID string, images []Image) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM images WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, i := range images {
		if _, err := tx.Exec(`INSERT INTO images
			(project_id, name, family, status, size_gb, storage_location, source, created_at, description, deprecated, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, i.Name, i.Family, i.Status, i.SizeGB, i.StorageLocation, i.Source, i.CreatedAt, i.Description, i.Deprecated, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanImages(rows *sql.Rows) ([]Image, error) {
	defer rows.Close()
	var images []Image
	for rows.Next() {
		var i Image
		if err := rows.Scan(&i.ProjectID, &i.Name, &i.Family, &i.Status, &i.SizeGB, &i.StorageLocation, &i.Source, &i.CreatedAt, &i.Description, &i.Deprecated, &i.UpdatedAt); err != nil {
			return nil, err
		}
		images = append(images, i)
	}
	return images, rows.Err()
}

func (c *Cache) ListImages(projectID string) ([]Image, error) {
	rows, err := c.db.Query(`SELECT project_id, name, family, status, size_gb, storage_location, source, created_at, description, deprecated, updated_at
		FROM images WHERE project_id = ? ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	return scanImages(rows)
}

func publicImageProjectsClause() (string, []any) {
	placeholders := make([]string, 0, len(PublicImageProjects))
	args := make([]any, 0, len(PublicImageProjects))
	for _, p := range PublicImageProjects {
		placeholders = append(placeholders, "?")
		args = append(args, p)
	}
	return strings.Join(placeholders, ","), args
}

func (c *Cache) ListAllImages() ([]Image, error) {
	clause, args := publicImageProjectsClause()
	rows, err := c.db.Query(`SELECT project_id, name, family, status, size_gb, storage_location, source, created_at, description, deprecated, updated_at
		FROM images WHERE project_id NOT IN (`+clause+`) ORDER BY project_id, name`, args...)
	if err != nil {
		return nil, err
	}
	return scanImages(rows)
}

func (c *Cache) ListPublicImages() ([]Image, error) {
	clause, args := publicImageProjectsClause()
	rows, err := c.db.Query(`SELECT project_id, name, family, status, size_gb, storage_location, source, created_at, description, deprecated, updated_at
		FROM images WHERE project_id IN (`+clause+`) ORDER BY project_id, name`, args...)
	if err != nil {
		return nil, err
	}
	return scanImages(rows)
}

func (c *Cache) GetImage(projectID, name string) (*Image, error) {
	rows, err := c.db.Query(`SELECT project_id, name, family, status, size_gb, storage_location, source, created_at, description, deprecated, updated_at
		FROM images WHERE project_id = ? AND name = ?`, projectID, name)
	if err != nil {
		return nil, err
	}
	images, err := scanImages(rows)
	if err != nil {
		return nil, err
	}
	if len(images) == 0 {
		return nil, nil
	}
	return &images[0], nil
}

func (c *Cache) SaveInstanceTemplates(projectID string, templates []InstanceTemplate) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM instance_templates WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, t := range templates {
		disks, err := json.Marshal(t.Disks)
		if err != nil {
			return err
		}
		interfaces, err := json.Marshal(t.Interfaces)
		if err != nil {
			return err
		}
		labels, err := json.Marshal(t.Labels)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO instance_templates
			(project_id, location, name, machine_type, disks, interfaces, labels, description, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, t.Location, t.Name, t.MachineType, string(disks), string(interfaces), string(labels), t.Description, t.CreatedAt, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanInstanceTemplates(rows *sql.Rows) ([]InstanceTemplate, error) {
	defer rows.Close()
	var templates []InstanceTemplate
	for rows.Next() {
		var t InstanceTemplate
		var disks, interfaces, labels string
		if err := rows.Scan(&t.ProjectID, &t.Location, &t.Name, &t.MachineType,
			&disks, &interfaces, &labels, &t.Description, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(disks), &t.Disks); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(interfaces), &t.Interfaces); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(labels), &t.Labels); err != nil {
			return nil, err
		}
		templates = append(templates, t)
	}
	return templates, rows.Err()
}

func (c *Cache) ListInstanceTemplates(projectID string) ([]InstanceTemplate, error) {
	rows, err := c.db.Query(`SELECT project_id, location, name, machine_type, disks, interfaces, labels, description, created_at, updated_at
		FROM instance_templates WHERE project_id = ? ORDER BY location, name`, projectID)
	if err != nil {
		return nil, err
	}
	return scanInstanceTemplates(rows)
}

func (c *Cache) ListAllInstanceTemplates() ([]InstanceTemplate, error) {
	rows, err := c.db.Query(`SELECT project_id, location, name, machine_type, disks, interfaces, labels, description, created_at, updated_at
		FROM instance_templates ORDER BY project_id, location, name`)
	if err != nil {
		return nil, err
	}
	return scanInstanceTemplates(rows)
}

func (c *Cache) GetInstanceTemplate(projectID, location, name string) (*InstanceTemplate, error) {
	rows, err := c.db.Query(`SELECT project_id, location, name, machine_type, disks, interfaces, labels, description, created_at, updated_at
		FROM instance_templates WHERE project_id = ? AND location = ? AND name = ?`, projectID, location, name)
	if err != nil {
		return nil, err
	}
	templates, err := scanInstanceTemplates(rows)
	if err != nil {
		return nil, err
	}
	if len(templates) == 0 {
		return nil, nil
	}
	return &templates[0], nil
}

func (c *Cache) SaveIAMBindings(projectID string, bindings []IAMBinding) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM iam_bindings WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, b := range bindings {
		if _, err := tx.Exec(`INSERT INTO iam_bindings
			(project_id, member, role, condition, updated_at)
			VALUES (?, ?, ?, ?, ?)`,
			projectID, b.Member, b.Role, b.Condition, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanIAMBindings(rows *sql.Rows) ([]IAMBinding, error) {
	defer rows.Close()
	var bindings []IAMBinding
	for rows.Next() {
		var b IAMBinding
		if err := rows.Scan(&b.ProjectID, &b.Member, &b.Role, &b.Condition, &b.UpdatedAt); err != nil {
			return nil, err
		}
		bindings = append(bindings, b)
	}
	return bindings, rows.Err()
}

func (c *Cache) ListIAMBindings(projectID string) ([]IAMBinding, error) {
	rows, err := c.db.Query(`SELECT project_id, member, role, condition, updated_at
		FROM iam_bindings WHERE project_id = ? ORDER BY member, role`, projectID)
	if err != nil {
		return nil, err
	}
	return scanIAMBindings(rows)
}

func (c *Cache) ListAllIAMBindings() ([]IAMBinding, error) {
	rows, err := c.db.Query(`SELECT project_id, member, role, condition, updated_at
		FROM iam_bindings ORDER BY project_id, member, role`)
	if err != nil {
		return nil, err
	}
	return scanIAMBindings(rows)
}

func (c *Cache) GetIAMBinding(projectID, member, role string) (*IAMBinding, error) {
	rows, err := c.db.Query(`SELECT project_id, member, role, condition, updated_at
		FROM iam_bindings WHERE project_id = ? AND member = ? AND role = ?`, projectID, member, role)
	if err != nil {
		return nil, err
	}
	bindings, err := scanIAMBindings(rows)
	if err != nil {
		return nil, err
	}
	if len(bindings) == 0 {
		return nil, nil
	}
	return &bindings[0], nil
}

func (c *Cache) SaveBucketIAMBindings(projectID, bucket string, bindings []BucketIAMBinding) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM bucket_iam_bindings WHERE project_id = ? AND bucket = ?", projectID, bucket); err != nil {
		return err
	}
	for _, b := range bindings {
		if _, err := tx.Exec(`INSERT INTO bucket_iam_bindings
			(project_id, bucket, member, role, condition, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			projectID, bucket, b.Member, b.Role, b.Condition, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanBucketIAMBindings(rows *sql.Rows) ([]BucketIAMBinding, error) {
	defer rows.Close()
	var bindings []BucketIAMBinding
	for rows.Next() {
		var b BucketIAMBinding
		if err := rows.Scan(&b.ProjectID, &b.Bucket, &b.Member, &b.Role, &b.Condition, &b.UpdatedAt); err != nil {
			return nil, err
		}
		bindings = append(bindings, b)
	}
	return bindings, rows.Err()
}

func (c *Cache) ListBucketIAMBindings(projectID, bucket string) ([]BucketIAMBinding, error) {
	rows, err := c.db.Query(`SELECT project_id, bucket, member, role, condition, updated_at
		FROM bucket_iam_bindings WHERE project_id = ? AND bucket = ? ORDER BY member, role`, projectID, bucket)
	if err != nil {
		return nil, err
	}
	return scanBucketIAMBindings(rows)
}

func (c *Cache) ListAllBucketIAMBindings() ([]BucketIAMBinding, error) {
	rows, err := c.db.Query(`SELECT project_id, bucket, member, role, condition, updated_at
		FROM bucket_iam_bindings ORDER BY project_id, bucket, member, role`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanBucketIAMBindings(rows)
}

func (c *Cache) GetBucketIAMBinding(projectID, bucket, member, role string) (*BucketIAMBinding, error) {
	rows, err := c.db.Query(`SELECT project_id, bucket, member, role, condition, updated_at
		FROM bucket_iam_bindings WHERE project_id = ? AND bucket = ? AND member = ? AND role = ?`,
		projectID, bucket, member, role)
	if err != nil {
		return nil, err
	}
	bindings, err := scanBucketIAMBindings(rows)
	if err != nil {
		return nil, err
	}
	if len(bindings) == 0 {
		return nil, nil
	}
	return &bindings[0], nil
}

func (c *Cache) SaveCustomRoles(projectID string, roles []CustomRole) error {
	tx, err := c.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.Exec("DELETE FROM custom_roles WHERE project_id = ?", projectID); err != nil {
		return err
	}
	for _, r := range roles {
		permissions, err := json.Marshal(r.Permissions)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO custom_roles
			(project_id, name, title, description, stage, permissions, deleted, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			projectID, r.Name, r.Title, r.Description, r.Stage, string(permissions), r.Deleted, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanCustomRoles(rows *sql.Rows) ([]CustomRole, error) {
	defer rows.Close()
	var roles []CustomRole
	for rows.Next() {
		var r CustomRole
		var permissions string
		var deleted int
		if err := rows.Scan(&r.ProjectID, &r.Name, &r.Title, &r.Description, &r.Stage,
			&permissions, &deleted, &r.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(permissions), &r.Permissions); err != nil {
			return nil, err
		}
		r.Deleted = deleted != 0
		roles = append(roles, r)
	}
	return roles, rows.Err()
}

func (c *Cache) ListCustomRoles(projectID string) ([]CustomRole, error) {
	rows, err := c.db.Query(`SELECT project_id, name, title, description, stage, permissions, deleted, updated_at
		FROM custom_roles WHERE project_id = ? ORDER BY name`, projectID)
	if err != nil {
		return nil, err
	}
	return scanCustomRoles(rows)
}

func (c *Cache) ListAllCustomRoles() ([]CustomRole, error) {
	rows, err := c.db.Query(`SELECT project_id, name, title, description, stage, permissions, deleted, updated_at
		FROM custom_roles ORDER BY project_id, name`)
	if err != nil {
		return nil, err
	}
	return scanCustomRoles(rows)
}

func (c *Cache) GetCustomRole(projectID, name string) (*CustomRole, error) {
	rows, err := c.db.Query(`SELECT project_id, name, title, description, stage, permissions, deleted, updated_at
		FROM custom_roles WHERE project_id = ? AND name = ?`, projectID, name)
	if err != nil {
		return nil, err
	}
	roles, err := scanCustomRoles(rows)
	if err != nil {
		return nil, err
	}
	if len(roles) == 0 {
		return nil, nil
	}
	return &roles[0], nil
}

func (c *Cache) SeedViewUpdates(views []string) error {
	for _, view := range views {
		if _, err := c.db.Exec(`INSERT INTO view_updates (view, project_id, updated_at) VALUES (?, '', '') ON CONFLICT(view, project_id) DO NOTHING`, view); err != nil {
			return err
		}
	}
	return nil
}

func (c *Cache) SaveViewUpdate(view, projectID string) error {
	updatedAt := time.Now().UTC().Format(time.RFC3339)
	_, err := c.db.Exec(`INSERT INTO view_updates (view, project_id, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(view, project_id) DO UPDATE SET updated_at = excluded.updated_at`, view, projectID, updatedAt)
	return err
}

func (c *Cache) GetViewUpdate(view, projectID string) (string, error) {
	var updatedAt string
	err := c.db.QueryRow(`SELECT updated_at FROM view_updates WHERE view = ? AND project_id = ?`, view, projectID).Scan(&updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return updatedAt, err
}
