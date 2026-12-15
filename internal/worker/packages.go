//go:build !windows

package worker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"takt.now/takt/internal/paths"
)

// withPackages returns image with takt.yml's packages installed on top. The
// result is built once per machine and kept: its tag hashes the base image's
// ID and the packages, so a new base image or another list builds it again.
func withPackages(ctx context.Context, image string, packages []string, out io.Writer) (string, error) {
	id, err := docker(ctx, "image", "inspect", "--format", "{{.Id}}", image)
	if err != nil {
		return "", fmt.Errorf("inspect %s: %w", image, err)
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%s\n", strings.TrimSpace(id), strings.Join(packages, " "))
	tag := "takt/packages:" + hex.EncodeToString(h.Sum(nil))[:16]

	unlock := lockFile(filepath.Join(paths.CacheDir(), "locks", "packages-"+tag[len("takt/packages:"):]+".lock"))
	defer unlock()
	if _, err := docker(ctx, "image", "inspect", "--format", "{{.Id}}", tag); err == nil {
		return tag, nil
	}
	fmt.Fprintf(out, "takt: installing %s in %s\n", strings.Join(packages, ", "), image)
	dockerfile := fmt.Sprintf("FROM %s\nUSER root\nRUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y "+
		"--no-install-recommends %s && rm -rf /var/lib/apt/lists/*\n", image, strings.Join(packages, " "))
	if user, _ := docker(ctx, "image", "inspect", "--format", "{{.Config.User}}", image); user != "" {
		dockerfile += "USER " + user + "\n"
	}
	start := time.Now()
	cmd := exec.CommandContext(ctx, dockerBin(), "build", "--progress=plain", "-t", tag, "--label", "takt.packages=true", "-")
	cmd.Env = dockerEnv()
	cmd.Stdin = strings.NewReader(dockerfile)
	log := &buildLog{}
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Run(); err != nil {
		_, _ = out.Write(log.Bytes())
		return "", fmt.Errorf("install packages: %w", err)
	}
	fmt.Fprintf(out, "takt: packages ready (%s)\n", time.Since(start).Round(100*time.Millisecond))
	return tag, nil
}
