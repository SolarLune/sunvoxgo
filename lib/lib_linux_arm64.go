//go:build linux && arm64

package lib

import _ "embed"

var (
	//go:embed sunvox_lib/linux/lib_arm64/sunvox.so
	sunvox_lib []byte
	sunvox_ext = ".so"
)
