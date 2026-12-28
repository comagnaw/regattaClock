package hsc

// Tests read layouts off their fixtures: unranked boats in entry-id order,
// RC's order, rather than by the random draw (TestDraw covers that).
// Nor do they separate two boats of one school: the fixtures alternate two
// schools, and TestSeparateSchools covers it.
func init() {
	unrankedKey = func(_ int64, id int) uint64 { return uint64(id) }
	separate = func([]*Race, map[int]bool) {}
}
