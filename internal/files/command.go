package files

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

type commandReader struct {
	io.ReadCloser
	cmd    *exec.Cmd
	stderr *bytes.Buffer
}

func (r *commandReader) Close() error {
	closeErr := r.ReadCloser.Close()
	waitErr := r.cmd.Wait()
	if waitErr != nil {
		if message := strings.TrimSpace(r.stderr.String()); message != "" {
			return fmt.Errorf("%w: %s", waitErr, message)
		}
		return waitErr
	}
	return closeErr
}

type commandWriter struct {
	io.WriteCloser
	cmd    *exec.Cmd
	stderr *bytes.Buffer
}

func (w *commandWriter) Close() error {
	closeErr := w.WriteCloser.Close()
	waitErr := w.cmd.Wait()
	if waitErr != nil {
		if message := strings.TrimSpace(w.stderr.String()); message != "" {
			return fmt.Errorf("%w: %s", waitErr, message)
		}
		return waitErr
	}
	return closeErr
}
