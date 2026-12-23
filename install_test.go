// Copyright © 2020-2026 d0whc3r
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeCurl serves the files next to it, and fails like curl -f for the others.
const fakeCurl = `#!/bin/sh
for a in "$@"; do
  case "$a" in https://*) name=${a##*/} ;; esac
  out=$a
done
case "$name" in
  SHA256SUMS.txt) src="$FAKE_RELEASE/sums" ;;
  *) src="$FAKE_RELEASE/asset" ;;
esac
[ -f "$src" ] && cat "$src" > "$out" || exit 22
`

const fakeUname = `#!/bin/sh
case "$1" in -s) echo Linux ;; -m) echo x86_64 ;; esac
`

func TestInstallScriptVerifiesChecksum(t *testing.T) {
	const payload = "#!/bin/sh\necho fake gos3\n"
	const asset = "gos3_v9.9.9_linux-amd64"
	good := fmt.Sprintf("%x", sha256.Sum256([]byte(payload)))

	tests := []struct {
		name     string
		sums     string // empty: SHA256SUMS.txt is not published
		hashTool bool
		wantErr  string // empty: the install succeeds
	}{
		{"valid", good + "  " + asset + "\n", true, ""},
		{"sums file missing", "", true, "failed to download"},
		{"entry missing", good + "  other\n", true, "no checksum entry"},
		{"mismatch", strings.Repeat("0", 64) + "  " + asset + "\n", true, "checksum mismatch"},
		{"no hash tool", good + "  " + asset + "\n", false, "sha256sum or shasum is required"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// PATH holds only what the script needs, so a hash tool can be left out.
			bin, release, dest := t.TempDir(), t.TempDir(), t.TempDir()
			writeScript(t, filepath.Join(bin, "curl"), fakeCurl)
			writeScript(t, filepath.Join(bin, "uname"), fakeUname)
			for _, tool := range []string{"sh", "awk", "cat", "chmod", "mktemp", "mv", "rm", "tr"} {
				linkTool(t, bin, tool)
			}
			if tt.hashTool {
				hash := "sha256sum"
				if _, err := exec.LookPath(hash); err != nil {
					hash = "shasum"
				}
				linkTool(t, bin, hash)
			}

			writeScript(t, filepath.Join(release, "asset"), payload)
			if tt.sums != "" {
				writeScript(t, filepath.Join(release, "sums"), tt.sums)
			}

			cmd := exec.Command("/bin/sh", "install.sh")
			cmd.Env = []string{"PATH=" + bin, "FAKE_RELEASE=" + release, "INSTALL_DIR=" + dest, "VERSION=9.9.9"}
			out, err := cmd.CombinedOutput()

			_, statErr := os.Stat(filepath.Join(dest, "gos3"))
			installed := statErr == nil
			if tt.wantErr == "" {
				if err != nil || !installed {
					t.Fatalf("install failed: %v, installed=%v\n%s", err, installed, out)
				}
				return
			}
			if err == nil || installed || !strings.Contains(string(out), tt.wantErr) {
				t.Fatalf("want failure %q, got err=%v installed=%v\n%s", tt.wantErr, err, installed, out)
			}
		})
	}
}

func writeScript(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func linkTool(t *testing.T, dir, name string) {
	t.Helper()
	path, err := exec.LookPath(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
}
