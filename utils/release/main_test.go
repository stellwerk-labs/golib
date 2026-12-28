package main

import (
	"os/exec"
	"strings"
	"testing"
)

func TestCalculateMatchesGoProxy(t *testing.T) {
	root := "../.."
	published := exec.Command("git", "-C", root, "rev-parse", "refs/tags/hvaultapi/v1.1.1^{commit}")
	revision, err := published.Output()
	if err != nil {
		t.Fatal("the release-utils test needs the public baseline tag hvaultapi/v1.1.1", err)
	}
	got, err := calculate(root, "hvaultapi", "v1.1.1", strings.TrimSpace(string(revision)))
	if err != nil || got.Sum != "h1:WXPMtQwdtnPRGfuuMVFd9RYNbPD3xSRu+l9DygviCXM=" ||
		got.GoModSum != "h1:AFoiZcR87zfbsuBR/j4qcxVUcb/qW1d4PtsDwl/9Bec=" {
		t.Fatalf("calculate = %+v, %v", got, err)
	}
	if _, err := calculate(root, "../hlogger", "v1.1.1", strings.TrimSpace(string(revision))); err == nil {
		t.Fatal("accepted an invalid module path")
	}
}
