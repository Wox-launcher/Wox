package pathquery

import (
	"os"
	"slices"
	"strings"
)

// IsHiddenChild applies the same dotfile convention to browsing and previews.
func IsHiddenChild(name string) bool {
	return strings.HasPrefix(name, ".") && name != "." && name != ".."
}

// SortChildren lists folders first and uses the original spelling to break case ties.
func SortChildren(entries []os.DirEntry) {
	slices.SortFunc(entries, func(left, right os.DirEntry) int {
		if left.IsDir() != right.IsDir() {
			if left.IsDir() {
				return -1
			}
			return 1
		}
		if order := strings.Compare(strings.ToLower(left.Name()), strings.ToLower(right.Name())); order != 0 {
			return order
		}
		return strings.Compare(left.Name(), right.Name())
	})
}
