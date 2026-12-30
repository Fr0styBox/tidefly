package podman

import (
	"archive/tar"
	"errors"
	"io"
	"path"
	"strings"
)

// A Dockerfile is small, more than this is not rewritten.
const maxDockerfileBytes = 1 << 20

// QualifyContext copies a build context and writes out the registry of short
// names in its Dockerfile.
func QualifyContext(context io.Reader, dockerfile string) io.ReadCloser {
	r, w := io.Pipe()
	go func() {
		_ = w.CloseWithError(rewriteContext(w, context, cleanName(dockerfile)))
	}()
	return r
}

func cleanName(name string) string { return strings.TrimPrefix(path.Clean("/"+name), "/") }

func rewriteContext(w io.Writer, context io.Reader, dockerfile string) error {
	in, out := tar.NewReader(context), tar.NewWriter(w)
	for {
		header, err := in.Next()
		if errors.Is(err, io.EOF) {
			return out.Close()
		}
		if err != nil {
			return err
		}
		var body io.Reader = in
		if header.Typeflag == tar.TypeReg && cleanName(header.Name) == dockerfile && header.Size <= maxDockerfileBytes {
			content, err := io.ReadAll(in)
			if err != nil {
				return err
			}
			qualified := qualifyDockerfile(string(content))
			header.Size = int64(len(qualified))
			body = strings.NewReader(qualified)
		}
		if err := out.WriteHeader(header); err != nil {
			return err
		}
		if _, err := io.Copy(out, body); err != nil {
			return err
		}
	}
}
