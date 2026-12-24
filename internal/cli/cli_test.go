package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akram-jemal/lynceus/internal/catalog"
	"github.com/akram-jemal/lynceus/internal/diagnose"
	"github.com/akram-jemal/lynceus/internal/report"
)

func lynceus(t *testing.T, args ...string) (code int, out, errOut string) {
	t.Helper()
	dir := t.TempDir()
	open := func(name string) *os.File {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	in, o, e := open("in"), open("out"), open("err")
	code = Main(args, in, o, e)
	read := func(f *os.File) string {
		data, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	return code, read(o), read(e)
}

func TestOfflineCommands(t *testing.T) {
	tests := []struct {
		args []string
		code int
		out  string
		err  string
	}{
		{nil, exitOK, "Usage:", ""},
		{[]string{"--help"}, exitOK, "popular, social", ""},
		{[]string{"help"}, exitOK, "Usage:", ""},
		{[]string{"--version"}, exitOK, "lynceus ", ""},
		{[]string{"--nope"}, exitUsage, "", "not defined"},
		{[]string{"scan"}, exitUsage, "", "name a group"},
		{[]string{"discord"}, exitUsage, "", "not a full website name"},
		{[]string{"-f", "missing.txt"}, exitUsage, "", "missing.txt"},
		{[]string{"compare", "one.json"}, exitUsage, "", "two saved reports"},
	}
	for _, tt := range tests {
		code, out, errOut := lynceus(t, tt.args...)
		if code != tt.code || !strings.Contains(out, tt.out) || !strings.Contains(errOut, tt.err) {
			t.Errorf("%v: code %d\nout: %s\nerr: %s", tt.args, code, out, errOut)
		}
	}
}

func TestOptionsWorkAnywhere(t *testing.T) {
	a := &app{}
	rest, err := a.parse([]string{"x.com", "--json", "y.com", "--label", "School", "-l"})
	if err != nil || strings.Join(rest, " ") != "x.com y.com" || !a.opts.json || !a.opts.learn || a.opts.label != "School" {
		t.Errorf("got %v, %+v, %v", rest, a.opts, err)
	}
}

func TestSitesFromGroupsAndFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sites.txt")
	if err := os.WriteFile(path, []byte("# mine\na.example  b.example # both\n\na.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := &app{opts: options{file: path}}
	targets, err := a.sites([]string{"Music"})
	music, _ := catalog.Find("music")
	if err != nil || len(targets) != len(music.Sites)+2 {
		t.Errorf("got %d targets, %v", len(targets), err)
	}
}

func TestCompareCommand(t *testing.T) {
	save := func(label string, code diagnose.Code) string {
		r := report.New("dev", label, diagnose.Baseline{}, []diagnose.Result{{Name: "a.example", Port: "443", Verdict: diagnose.Verdict{Code: code, Title: string(code)}}})
		_, data, err := r.Save(filepath.Join(t.TempDir(), label))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	code, out, _ := lynceus(t, "compare", save("Home", diagnose.Reachable), save("School", diagnose.NoAnswer))
	if code != exitOK || !strings.Contains(out, "Blocked on School") || strings.Contains(out, "\x1b[") {
		t.Errorf("code %d\n%s", code, out)
	}
}

func TestExitCodes(t *testing.T) {
	with := func(codes ...diagnose.Code) (rs []diagnose.Result) {
		for _, c := range codes {
			rs = append(rs, diagnose.Result{Verdict: diagnose.Verdict{Code: c}})
		}
		return rs
	}
	if exitCode(with(diagnose.Reachable, diagnose.LoginRequired)) != exitOK ||
		exitCode(with(diagnose.Reachable, diagnose.BlockedDNS)) != exitProblem ||
		exitCode(with(diagnose.BlockedDNS, diagnose.Offline)) != exitLocal {
		t.Error("wrong exit code")
	}
}
