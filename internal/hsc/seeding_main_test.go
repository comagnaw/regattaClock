package hsc

// Tests read layouts off their fixtures: unranked boats in entry-id order,
// RC's order, rather than by the random draw (TestDraw covers that).
func init() { unrankedKey = func(_ int64, id int) uint64 { return uint64(id) } }
