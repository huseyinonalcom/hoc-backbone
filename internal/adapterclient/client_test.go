package adapterclient

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func testReq(t *testing.T) HarvestRequest {
	return HarvestRequest{
		Protocol: 2, Op: "harvest", RepoRoot: t.TempDir(), Language: "go",
		Scope: []string{"a.go", "b.go"}, Emit: []string{"a.go", "b.go"},
		Settings: map[string]any{},
	}
}

func TestHarvestModes(t *testing.T) {
	for _, tc := range []struct {
		mode    string
		wantErr string
		wantRec int
		timeout int
	}{
		{"good", "", 4, 10},
		{"unordered", "out of order", 3, 10},
		{"crash", "exited", 1, 10},
		{"slow", "timed out", -1, 1},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			exe := buildFakeAdapter(t, tc.mode)
			recs, err := Harvest(exe, "go", testReq(t), tc.timeout)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("err %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err %v, want substring %q", err, tc.wantErr)
			}
			if tc.wantRec >= 0 && len(recs) != tc.wantRec {
				t.Fatalf("records %d want %d", len(recs), tc.wantRec)
			}
		})
	}
}

func TestCheckDescribe(t *testing.T) {
	good := &Describe{Protocol: 2, Language: "go", Toolchain: &Toolchain{Name: "go", Version: "go1"}}
	if got := CheckDescribe(good, nil, "go"); got != DescribeOK {
		t.Fatalf("good: %s", got)
	}
	noTc := &Describe{Protocol: 2, Language: "go"}
	if got := CheckDescribe(noTc, nil, "go"); got != DescribeMissing {
		t.Fatalf("no toolchain: %s", got)
	}
	badProto := &Describe{Protocol: 1, Language: "go", Toolchain: &Toolchain{Name: "go", Version: "x"}}
	if got := CheckDescribe(badProto, nil, "go"); got != DescribeIncompatible {
		t.Fatalf("protocol: %s", got)
	}
	if got := CheckDescribe(nil, fmt.Errorf("boom"), "go"); got != DescribeIncompatible {
		t.Fatalf("err: %s", got)
	}
}

func TestLocateOrder(t *testing.T) {
	dir := t.TempDir()
	kernelExe := filepath.Join(dir, "backbone")
	name := bridgeExeName()
	cand := filepath.Join(dir, name)
	if err := os.WriteFile(cand, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, tried := LocateBridge(kernelExe, []string{"PATH="})
	if got != cand {
		t.Fatalf("got %q want %q (tried %v)", got, cand, tried)
	}
}

// buildFakeAdapter compiles a tiny standalone fake adapter binary in
// the given mode (good | unordered | crash | slow).
func buildFakeAdapter(t *testing.T, mode string) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "fake.go")
	body := "package main\n\nimport (\n\"encoding/json\"\n\"fmt\"\n\"os\"\n\"time\"\n)\n" +
		"type Req struct {\nEmit []string `json:\"emit\"`\n}\n" +
		"func main() {\n" +
		"mode := " + fmt.Sprintf("%q", mode) + "\n" +
		"if os.Args[len(os.Args)-1] == \"--describe\" { fmt.Println(`{\"adapter\":\"backbone-adapter-go\",\"adapterVersion\":\"9.9.9\",\"protocol\":2,\"language\":\"go\",\"toolchain\":{\"name\":\"fake\",\"version\":\"1\"}}`); return }\n" +
		"var req Req\n_ = json.NewDecoder(os.Stdin).Decode(&req)\n" +
		"emit := func(s string) { fmt.Println(s) }\n" +
		"switch mode {\n" +
		"case \"good\":\n" +
		"b, _ := json.Marshal(req.Emit)\n" +
		"emit(`{\"record\":\"unit\",\"members\":` + string(b) + `}`)\n" +
		"for _, f := range req.Emit { fb, _ := json.Marshal(f); emit(`{\"record\":\"file\",\"path\":` + string(fb) + `,\"contentHash\":\"sha256:x\"}`) }\n" +
		"emit(fmt.Sprintf(`{\"record\":\"end\",\"files\":%d}`, len(req.Emit)))\n" +
		"case \"unordered\":\n" +
		"fb, _ := json.Marshal(req.Emit[0])\n" +
		"emit(`{\"record\":\"file\",\"path\":` + string(fb) + `,\"contentHash\":\"sha256:x\"}`)\n" +
		"b, _ := json.Marshal(req.Emit)\n" +
		"emit(`{\"record\":\"unit\",\"members\":` + string(b) + `}`)\n" +
		"emit(`{\"record\":\"end\",\"files\":1}`)\n" +
		"case \"crash\":\n" +
		"fb, _ := json.Marshal(req.Emit[0])\n" +
		"emit(`{\"record\":\"file\",\"path\":` + string(fb) + `,\"contentHash\":\"sha256:x\"}`)\n" +
		"fmt.Fprintln(os.Stderr, \"boom\")\n" +
		"os.Exit(3)\n" +
		"case \"slow\":\n" +
		"time.Sleep(30 * time.Second)\n" +
		"}\n}\n"
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "backbone-adapter-go.exe")
	cmd := exec.Command("go", "build", "-o", out, src)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake: %v\n%s", err, b)
	}
	return out
}
