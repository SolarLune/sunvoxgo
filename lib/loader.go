package lib

import (
	"os"
	"path/filepath"
)

type Library struct {
	Filepath string
}

func Load() Library {

	randFile, err := os.Create(filepath.Join(os.TempDir(), "sunvox_dll"+sunvox_ext))
	if err != nil {
		panic(err)
	}

	if _, err := randFile.Write(sunvox_lib); err != nil {
		panic(err)
	}

	if err := randFile.Close(); err != nil {
		panic(err)
	}

	return Library{
		Filepath: randFile.Name(),
	}

}

func (l Library) Unload() {
	os.Remove(l.Filepath)
}
