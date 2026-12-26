//go:build darwin && amd64

package lib

import _ "embed"

var (
	//go:embed sunvox_lib/macos/lib_x86_64/sunvox.dylib
	sunvox_lib []byte
	sunvox_ext = ".dylib"
)
