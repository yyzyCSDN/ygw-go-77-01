package load

import (
	"sort"

	"campusmicrogrid/internal/dispatch"
)

type RankItem struct {
	Line    string
	PowerKW float64
	Share   float64
}

type Ranker struct{}

func NewRanker() *Ranker {
	return &Ranker{}
}

func (r *Ranker) Top(view dispatch.LoadView, limit int) []RankItem {
	lines := view.AllLines()
	total := 0.0
	for _, entry := range lines {
		if entry != nil {
			total += entry.PowerKW
		}
	}
	items := make([]RankItem, 0, len(lines))
	for _, entry := range lines {
		if entry == nil || entry.PowerKW <= 0 {
			continue
		}
		share := 0.0
		if total > 0 {
			share = entry.PowerKW / total * 100
		}
		items = append(items, RankItem{
			Line:    entry.Line,
			PowerKW: entry.PowerKW,
			Share:   share,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].PowerKW > items[j].PowerKW
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items
}
