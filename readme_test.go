package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The mg function in the README must work as printed, in bash and zsh. Fake
// programs stand in for himalaya and hglow, so no mailbox is touched.
func TestMgFunction(t *testing.T) {
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(readme), "<!-- mg:begin")
	_, rest, _ = strings.Cut(rest, "```sh\n")
	mg, _, ok := strings.Cut(rest, "```")
	if !ok || !strings.Contains(mg, "mg()") {
		t.Fatal("mg function not found in README.md")
	}
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq is not installed")
	}

	bin := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("himalaya", `#!/bin/sh
printf '<%s>' "$@" > "`+bin+`/args"
case "$5" in
1) printf '%s' '{"html":"<p>hi \\ there</p>","text":"no"}' ;;
2) printf '%s' '{"html":null,"text":"a <b> & c\nd"}' ;;
*) echo '{"error":"gone"}'; exit 1 ;;
esac
`)
	write("hglow", "#!/bin/sh\necho \"args $*\"\ncat\n")

	for _, shell := range []string{"bash", "zsh"} {
		if _, err := exec.LookPath(shell); err != nil {
			t.Logf("%s is not installed", shell)
			continue
		}
		for id, want := range map[string]string{
			"1": "args -p\n<p>hi \\ there</p>\n",
			"2": "args -p\n<div style=\"white-space:pre-wrap\">a &lt;b&gt; &amp; c\nd</div>\n",
			"3": "",
		} {
			cmd := exec.Command(shell, "-c", mg+"\nmg "+id+` -m "Folders/My Jobs"`)
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
			out, err := cmd.Output()
			if string(out) != want || (err != nil) != (id == "3") {
				t.Errorf("%s: mg %s printed %q (%v), want %q", shell, id, out, err, want)
			}
			args, _ := os.ReadFile(filepath.Join(bin, "args"))
			if want := "<message><read><--json><--seen><" + id + "><-m><Folders/My Jobs>"; string(args) != want {
				t.Errorf("%s: himalaya got %s, want %s", shell, args, want)
			}
		}
	}
}
