package classapp

import "iter"

// PageInfo describes pagination state for a page of results.
type PageInfo struct {
	HasPreviousPage bool `json:"hasPreviousPage"`
	HasNextPage     bool `json:"hasNextPage"`
}

// pageSize returns limit, or def when limit is not set.
func pageSize(limit, def int) int {
	if limit <= 0 {
		return def
	}
	return limit
}

// paginate yields the items of every page from offset on, calling fetch for
// each page. It stops after the last page, after an empty one, or on the first
// error, which it yields with a zero item.
func paginate[T any](offset, limit int, fetch func(offset int) ([]T, PageInfo, error)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		for offset := offset; ; offset += limit {
			items, info, err := fetch(offset)
			if err != nil {
				var zero T
				yield(zero, err)
				return
			}
			for _, item := range items {
				if !yield(item, nil) {
					return
				}
			}
			if !info.HasNextPage || len(items) == 0 {
				return
			}
		}
	}
}
