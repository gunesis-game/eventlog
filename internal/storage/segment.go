// docs/code/storage.md#segmentgo

package storage

type segment struct {
	id      uint64
	path    string
	size    int64
	refs    int
	retired bool
}
