package xlsx

// Delete removes every {name} token from a workbook, in place.
func Delete(path, name string) error {
	return Rename(path, name, "")
}
