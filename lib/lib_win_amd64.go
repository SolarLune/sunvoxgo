//go:build windows && amd64

package lib

import _ "embed"

var (
	//go:embed sunvox_lib/windows/lib_x86_64/sunvox.dll
	sunvox_lib []byte
	sunvox_ext = ".dll"
)
