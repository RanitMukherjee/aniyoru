//go:build !unix

package graphics

// Detect reports no image support on platforms where it is not implemented.
func Detect() Terminal { return Terminal{} }
