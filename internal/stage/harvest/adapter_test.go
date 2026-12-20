package harvest

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/huseyinonalcom/hoc-backbone/protocol"
)

func testHarvestReq(t *testing.T) protocol.HarvestRequest {
	return protocol.HarvestRequest{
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
			recs, err := harvestAdapter(context.Background(), exe, "go", testHarvestReq(t), tc.timeout)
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
	good := &protocol.Describe{Protocol: 2, Language: "go", Toolchain: &protocol.Toolchain{Name: "go", Version: "go1"}}
	if got := checkDescribe(good, nil, "go"); got != describeOK {
		t.Fatalf("good: %s", got)
	}
	noTc := &protocol.Describe{Protocol: 2, Language: "go"}
	if got := checkDescribe(noTc, nil, "go"); got != describeMissing {
		t.Fatalf("no toolchain: %s", got)
	}
	badProto := &protocol.Describe{Protocol: 1, Language: "go", Toolchain: &protocol.Toolchain{Name: "go", Version: "x"}}
	if got := checkDescribe(badProto, nil, "go"); got != describeIncompatible {
		t.Fatalf("protocol: %s", got)
	}
	if got := checkDescribe(nil, fmt.Errorf("boom"), "go"); got != describeIncompatible {
		t.Fatalf("err: %s", got)
	}
}

// A timeout kills the payload a bridge spawned too: the child holds
// the bridge's stdout, so killing only the bridge would block the read
// until the child exits.
func TestTimeoutKillsPayloadChild(t *testing.T) {
	exe := buildFakeAdapter(t, "bridge")
	start := time.Now()
	_, err := harvestAdapter(context.Background(), exe, "go", testHarvestReq(t), 1)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err %v, want timeout", err)
	}
	if d := time.Since(start); d > 15*time.Second {
		t.Fatalf("harvest returned after %s; the payload child kept the pipe open", d)
	}
}

// buildFakeAdapter compiles a tiny standalone fake adapter binary in
// the given mode (good | unordered | crash | slow | bridge).
func buildFakeAdapter(t *testing.T, mode string) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "fake.go")
	body := "package main\n\nimport (\n\"encoding/json\"\n\"fmt\"\n\"os\"\n\"os/exec\"\n\"time\"\n)\n" +
		"type Req struct {\nEmit []string `json:\"emit\"`\n}\n" +
		"func main() {\n" +
		"mode := " + fmt.Sprintf("%q", mode) + "\n" +
		"if os.Args[len(os.Args)-1] == \"child\" { time.Sleep(30 * time.Second); return }\n" +
		"if mode == \"bridge\" { c := exec.Command(os.Args[0], \"child\"); c.Stdin = os.Stdin; c.Stdout = os.Stdout; _ = c.Run(); return }\n" +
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
