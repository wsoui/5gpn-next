package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTransactionScriptIsSyntacticallyValidAndContainsRealRollback(t *testing.T) {
	script := transactionScript(
		"/var/lib/5gpn-next/update-1/new binary",
		"/var/lib/5gpn-next/versions/5gpnd-v0.13.10",
		"v0.13.10", "v0.13.11",
		"/var/lib/5gpn-next/update-1",
	)
	path := filepath.Join(t.TempDir(), "transaction.sh")
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("/bin/bash", "-n", path).CombinedOutput(); err != nil {
		t.Fatalf("bash -n failed: %v: %s", err, out)
	}
	for _, want := range []string{
		"systemctl restart 5gpn-next.service",
		"install_one \"$FALLBACK\"",
		"write_result rolled_back",
		"version_ok \"$TO\"",
		"sleep 5",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("transaction script missing %q", want)
		}
	}
}

func TestShellQuoteHandlesSingleQuote(t *testing.T) {
	got := shellQuote("/tmp/a'b")
	if got != `'/tmp/a'\''b'` {
		t.Fatalf("shellQuote=%q", got)
	}
	cmd := exec.Command("/bin/bash", "-c", "printf %s "+got)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "/tmp/a'b" {
		t.Fatalf("round trip=%q", out)
	}
}

func TestVersionsSortSemantically(t *testing.T) {
	// Comparator regression: lexical reverse incorrectly put v0.9 above v0.13.
	in := []string{"v0.9.4", "v0.13.9", "v0.10.0", "v0.13.10"}
	for i := 0; i < len(in); i++ {
		for j := i + 1; j < len(in); j++ {
			if Newer(in[j], in[i]) {
				in[i], in[j] = in[j], in[i]
			}
		}
	}
	want := []string{"v0.13.10", "v0.13.9", "v0.10.0", "v0.9.4"}
	for i := range want {
		if in[i] != want[i] {
			t.Fatalf("order=%v, want %v", in, want)
		}
	}
}

func TestReleaseBuildMetadataDoesNotMakeSameReleaseNewer(t *testing.T) {
	for _, tc := range []struct{ candidate, current string }{
		{"v0.13.38-anytls", "v0.13.38-anytls+build.41ed949"},
		{"v0.13.38-anytls+other", "v0.13.38-anytls+build.41ed949"},
		{"v0.13.42", "v0.13.42+fix.07495cd738795"},
		{"v0.13.42+upstream.abc123", "v0.13.42+fix.07495cd738795"},
	} {
		if Newer(tc.candidate, tc.current) {
			t.Errorf("Newer(%q, %q)=true, same release build metadata must not affect precedence", tc.candidate, tc.current)
		}
	}
	if !Newer("v0.13.39", "v0.13.38-anytls+build.41ed949") {
		t.Fatal("a genuinely newer release should still compare newer")
	}
}

func TestProductionBuildTagDoesNotRepeatReleaseNotification(t *testing.T) {
	current := "v0.13.42+fix.07495cd738795"
	for _, candidate := range []string{"v0.13.42", "v0.13.42+upstream.abc123"} {
		if Newer(candidate, current) || Newer(current, candidate) {
			t.Errorf("same release should compare equal: Newer(%q,%q)=%v Newer(reverse)=%v", candidate, current, Newer(candidate, current), Newer(current, candidate))
		}
	}
	if !Newer("v0.13.43", current) {
		t.Fatal("new release must remain detectable")
	}
}
