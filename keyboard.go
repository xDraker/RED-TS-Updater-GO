package main

import (
	"sort"
	"strings"
)

// Order follows the actual visual rows, not the historical creation order.
// Native labels are not focus targets; hidden/disabled controls are removed by
// the caller before selecting the next target.
func layoutFocusOrder(plan layoutPlan) []string {
	var ids []string
	for id := range plan.Rects {
		if id == "title" || id == "status" || id == "progress" || id == "rosterLabel" || id == "logLabel" || strings.HasPrefix(id, "label") {
			continue
		}
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := plan.Rects[ids[i]], plan.Rects[ids[j]]
		if a.Y != b.Y {
			return a.Y < b.Y
		}
		if a.X != b.X {
			return a.X < b.X
		}
		return ids[i] < ids[j]
	})
	return ids
}

func nextFocusIndex(count, current int, backward bool) int {
	if count <= 0 {
		return -1
	}
	if current < 0 || current >= count {
		if backward {
			return count - 1
		}
		return 0
	}
	if backward {
		return (current + count - 1) % count
	}
	return (current + 1) % count
}
