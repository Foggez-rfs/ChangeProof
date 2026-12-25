//go:build windows

package filetx

// SyncDir на Windows не требуется: NTFS не поддерживает fsync каталогов,
// а rename там и так атомарен. Заглушка ради одинакового вызова на обеих ОС.
func SyncDir(directory string) error {
	return nil
}
