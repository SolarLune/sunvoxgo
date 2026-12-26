//go:build darwin && arm64

package lib

import _ "embed"

var (
	//go:embed sunvox_lib/macos/lib_arm64/sunvox.dylib
	sunvox_lib []byte
	sunvox_ext = ".dylib"
)
