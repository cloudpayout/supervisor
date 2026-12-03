package integration

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"
)

func screenshotOnce(t *testing.T, bin string, env []string, dir, id string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "screenshot", id)
	cmd.Env = env
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("screenshot: %v", err)
	}
	name := strings.TrimSpace(string(out))
	pattern := regexp.MustCompile(`^screenshot-` + regexp.QuoteMeta(id) + `-\d{8}-\d{6}(-\d+)?\.png$`)
	if !pattern.MatchString(name) {
		t.Fatalf("stdout %q", name)
	}
	return name
}

func pixelIs(t *testing.T, path string, r, g, b uint32) bool {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("%s is not a PNG", path)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	bounds := img.Bounds()
	c := img.At(bounds.Min.X+bounds.Dx()/2, bounds.Min.Y+bounds.Dy()/2)
	rr, gg, bb, _ := c.RGBA()
	return rr>>8 == r && gg>>8 == g && bb>>8 == b
}
