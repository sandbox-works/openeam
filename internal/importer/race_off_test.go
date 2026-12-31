//go:build !race

package importer

// allocFactor: without the race detector the memory limit applies as it is.
const allocFactor = 1
