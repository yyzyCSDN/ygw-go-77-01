package load

import "github.com/cespare/xxhash/v2"

func slotFor(line string, slots int) int {
	if slots <= 0 {
		return 0
	}
	return int(xxhash.Sum64String(line) % uint64(slots))
}
