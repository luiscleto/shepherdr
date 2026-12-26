package shares

import "os"

// SideSmall makes the small picture of a file, for the comparison.
func SideSmall(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return encodeThumbnail(file)
}
