//go:build !(windows && amd64) && !(linux && amd64)

package av

func loadEmbeddedZavLib() (zavLib, error) {
	return nil, ErrNotAvailable
}
