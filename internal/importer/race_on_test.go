//go:build race

package importer

// allocFactor: the race detector allocates more for the same work (measured
// up to 6.4 MiB instead of less than 4), so the memory limit of the tests is
// doubled with -race. An unpacked bomb of 8 MiB still costs more than that.
const allocFactor = 2
