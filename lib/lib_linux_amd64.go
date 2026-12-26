//go:build linux && amd64

package lib

import _ "embed"

var (
	//go:embed sunvox_lib/linux/lib_x86_64/sunvox.so
	sunvox_lib []byte
	sunvox_ext = ".so"
)
