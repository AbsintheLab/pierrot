package utils

import "os"

func CreateFile(filename, path string, template []byte) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}

	_, err = file.Write(template)
	if err != nil {
		return err
	}

	defer file.Close()
	return nil
}
