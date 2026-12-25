package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/hr"
)

// departmentEntries turns Kingdee rows into entries. The same department can
// have one row in each organization using it, and other departments can have
// the same number in other organizations: rows become one entry only when
// number, name, parents and Beisen ID agree.
func departmentEntries(items []hr.Item) []*entry {
	type place struct{ org, number string }
	byPlace := map[place]hr.Item{}
	byNumber := map[string][]hr.Item{}
	for _, item := range items {
		number := fold(item.Number)
		byPlace[place{item.Org, number}] = item
		byNumber[number] = append(byNumber[number], item)
	}
	// parentOf prefers the item's own organization. Elsewhere the number must
	// mean one department.
	parentOf := func(item hr.Item) (hr.Item, bool) {
		number := fold(item.ParentNumber)
		if parent, ok := byPlace[place{item.Org, number}]; ok {
			return parent, true
		}
		found := byNumber[number]
		if len(found) == 0 || slices.ContainsFunc(found, func(other hr.Item) bool { return normalize(other.Name) != normalize(found[0].Name) }) {
			return hr.Item{}, false
		}
		return found[0], true
	}

	type group struct {
		first   hr.Item
		parents []string
		rows    []hr.Item
	}
	var groups []*group
	byKey := map[string][]*group{}
	for _, item := range items {
		var parents []string
		seen := map[place]bool{{item.Org, fold(item.Number)}: true}
		for at := item; at.ParentNumber != ""; {
			parent, ok := parentOf(at)
			if !ok {
				parents = append(parents, unknownParent(at.ParentNumber))
				break
			}
			if key := (place{parent.Org, fold(parent.Number)}); seen[key] {
				break
			} else {
				seen[key] = true
			}
			parents = append(parents, parent.Name)
			at = parent
		}
		slices.Reverse(parents)

		key := pathKey(append(slices.Clone(parents), item.Name, item.Number))
		i := slices.IndexFunc(byKey[key], func(g *group) bool {
			return g.first.SourceID == item.SourceID &&
				!slices.ContainsFunc(g.rows, func(row hr.Item) bool { return row.Org == item.Org })
		})
		if i >= 0 {
			byKey[key][i].rows = append(byKey[key][i].rows, item)
			continue
		}
		g := &group{first: item, parents: parents, rows: []hr.Item{item}}
		groups = append(groups, g)
		byKey[key] = append(byKey[key], g)
	}

	var entries []*entry
	for _, g := range groups {
		e := &entry{number: g.first.Number, name: g.first.Name, parents: g.parents, sourceID: g.first.SourceID}
		var closed []hr.Item
		shown := slices.DeleteFunc(slices.Clone(g.rows), func(row hr.Item) bool {
			if row.Disabled {
				closed = append(closed, row)
			}
			return row.Disabled
		})
		if len(shown) == 0 {
			shown, closed, e.disabled = closed, nil, true
		}
		var ids, orgs, notes []string
		for _, row := range shown {
			ids, orgs = append(ids, row.ID), append(orgs, row.Org)
		}
		e.id, e.organization = strings.Join(ids, "、"), strings.Join(orgs, "、")
		if len(shown) > 1 && e.sourceID == "" {
			notes = append(notes, fmt.Sprintf("金蝶 %d 个组织各有一条，请确认是同一个部门", len(shown)))
		}
		for _, row := range closed {
			notes = append(notes, fmt.Sprintf("另有已禁用的 %s（组织 %s）", row.ID, row.Org))
		}
		e.note = strings.Join(notes, "；")
		entries = append(entries, e)
	}
	return entries
}
