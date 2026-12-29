package cli

import (
	"fmt"
	"strings"
)

// filterTerm is one --filter term: bare text matches any column,
// column:text matches one column. Terms join with &.
type filterTerm struct {
	column string
	text   string
}

// parseFilter splits a filter string into terms on &. Empty segments
// are ignored so a trailing & or a doubled && is not an error, and
// whitespace around each term and after the column colon is trimmed.
// A term with a colon is provisionally a column term; whether the
// column is real is decided against the headers at apply time.
func parseFilter(s string) []filterTerm {
	var terms []filterTerm
	for _, part := range strings.Split(s, "&") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if i := strings.Index(part, ":"); i > 0 {
			terms = append(terms, filterTerm{
				column: strings.TrimSpace(part[:i]),
				text:   strings.TrimSpace(part[i+1:]),
			})
			continue
		}
		terms = append(terms, filterTerm{text: part})
	}
	return terms
}

// filterColumnIndex resolves a term's column against the list's
// headers: case-insensitive, with the snake_case form of the header
// accepted too ("machine type" and machine_type are the same column).
// -1 means the head is not a column of this list.
func filterColumnIndex(name string, headers []string) int {
	want := strings.ToLower(strings.TrimSpace(name))
	wantSnake := strings.ReplaceAll(want, " ", "_")
	for i, header := range headers {
		lower := strings.ToLower(header)
		if lower == want || strings.ReplaceAll(lower, " ", "_") == wantSnake {
			return i
		}
	}
	return -1
}

// compiledTerm is a filterTerm resolved against a header set: column
// -1 keeps the free-text behaviour of matching any cell.
type compiledTerm struct {
	column int
	text   string
}

// compileFilter resolves each term's column against the headers. A
// column head that is not a real column keeps the whole term as free
// text, so values that merely contain a colon (IAM members, URLs,
// IP:port) still filter as typed.
func compileFilter(terms []filterTerm, headers []string) []compiledTerm {
	compiled := make([]compiledTerm, 0, len(terms))
	for _, term := range terms {
		column := -1
		if term.column != "" {
			column = filterColumnIndex(term.column, headers)
		}
		compiled = append(compiled, compiledTerm{column: column, text: strings.ToLower(term.text)})
	}
	return compiled
}

// applyFilter keeps the items whose rendered cells match every term,
// the substring-any-cell logic of the TUI's / mode. Terms combine
// with AND; a column term matches only its column, an empty column
// term text matches every row of that column.
func applyFilter(items []any, terms []filterTerm, headers []string, row func(any) []string) []any {
	if len(terms) == 0 {
		return items
	}
	compiled := compileFilter(terms, headers)
	out := make([]any, 0, len(items))
	for _, item := range items {
		cells := row(item)
		if filterRowMatches(cells, compiled) {
			out = append(out, item)
		}
	}
	return out
}

// filterRowMatches reports whether the rendered cells satisfy every
// compiled term.
func filterRowMatches(cells []string, terms []compiledTerm) bool {
	for _, term := range terms {
		if !filterCellMatches(cells, term) {
			return false
		}
	}
	return true
}

// filterCellMatches applies one term to one row's cells: the named
// column when resolved, any cell otherwise. Matching is a
// case-insensitive substring test, like the TUI's / filter; an empty
// term text matches every row.
func filterCellMatches(cells []string, term compiledTerm) bool {
	if term.column >= 0 && term.column < len(cells) {
		return strings.Contains(strings.ToLower(cells[term.column]), term.text)
	}
	for _, cell := range cells {
		if strings.Contains(strings.ToLower(cell), term.text) {
			return true
		}
	}
	return false
}

// listColumns picks the columns a list renders and filters on: the
// all-projects set (Project column appended) for unscoped per-project
// and scoped lists, the resource's own set otherwise.
func listColumns(def resourceDef, opts Options) resourceDef {
	if opts.Project == "" && (def.project != nil || def.scoped != nil) {
		return resourceDef{headers: def.headersAll, row: def.rowAll}
	}
	return def
}

// filterListItems applies the filter terms to listed items against
// the columns listColumns picks — the same cells the list prints — so
// the CLI and the MCP tools filter identically.
func filterListItems(items []any, def resourceDef, opts Options, noun string) ([]any, error) {
	if opts.Filter == "" {
		return items, nil
	}
	listDef := listColumns(def, opts)
	if listDef.row == nil {
		return nil, fmt.Errorf("%s has no columns to filter", noun)
	}
	return applyFilter(items, parseFilter(opts.Filter), listDef.headers, listDef.row), nil
}