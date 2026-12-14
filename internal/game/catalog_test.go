package game

import "testing"

func TestCatalogIsConsistent(t *testing.T) {
	seen := map[string]bool{}
	defaults := map[string]int{}
	for _, it := range Catalog {
		if seen[it.ID] {
			t.Fatalf("duplicate item %s", it.ID)
		}
		seen[it.ID] = true
		if it.Default {
			defaults[it.Slot]++
		}
		if _, ok := DuplicateRefund[it.Rarity]; !ok {
			t.Fatalf("%s: unknown rarity %q", it.ID, it.Rarity)
		}
	}
	for _, slot := range []string{SlotSkin, SlotTheme, SlotTitle} {
		if defaults[slot] != 1 {
			t.Fatalf("slot %s has %d defaults", slot, defaults[slot])
		}
		if _, ok := ItemByID(DefaultFor(slot)); !ok {
			t.Fatalf("slot %s default missing", slot)
		}
	}
	ids := map[string]bool{}
	for _, g := range append(append([]Goal{}, Achievements...), Quests...) {
		if ids[g.ID] || g.Reward <= 0 {
			t.Fatalf("bad goal %s", g.ID)
		}
		ids[g.ID] = true
	}
}

func TestDropChancesSumTo100(t *testing.T) {
	var sum int64
	for _, v := range DropChances() {
		sum += v
	}
	if sum != 100 {
		t.Fatalf("chances sum to %d", sum)
	}
}

func TestRollNeverGivesDefaults(t *testing.T) {
	counts := map[Rarity]int{}
	for i := 0; i < 5000; i++ {
		it := Roll()
		if it.Default {
			t.Fatalf("rolled default item %s", it.ID)
		}
		counts[it.Rarity]++
	}
	if counts[Common] < counts[Rare] || counts[Rare] < counts[Epic] {
		t.Fatalf("rarity weights look wrong: %v", counts)
	}
}
