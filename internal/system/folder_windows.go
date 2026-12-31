package system

// Folder calls entry for each folder and file directly in a folder.
func Folder(path string, entry func(name string, dir bool, f File)) error {
	return readFolder(path, entry)
}
