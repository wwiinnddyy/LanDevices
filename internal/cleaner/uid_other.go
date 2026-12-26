//go:build !unix

package cleaner

import "os"

func ownedByCurrentUser(os.FileInfo) bool {
	return true
}
