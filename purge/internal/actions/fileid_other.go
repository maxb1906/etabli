//go:build !windows

package actions

import "syscall"

// fileID renvoie le numéro d'inode (équivalent du numéro de fichier NTFS
// exporté par Cadastre sous Windows), sans suivre les liens.
func fileID(path string) (uint64, error) {
	var st syscall.Stat_t
	if err := syscall.Lstat(path, &st); err != nil {
		return 0, err
	}
	return st.Ino, nil
}
