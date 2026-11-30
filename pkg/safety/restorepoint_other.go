//go:build !windows

package safety

// CreateRestorePoint n'est disponible que sous Windows.
func CreateRestorePoint(string) RestorePoint {
	return RestorePoint{Error: "disponible uniquement sous Windows"}
}
