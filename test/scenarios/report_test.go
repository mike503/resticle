//go:build scenario

package scenarios

import (
	_ "embed"
	"html/template"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

//go:embed report.html.tmpl
var reportTemplate string

type group struct {
	Name    string
	Results []*result
}

type report struct {
	Version, Restic, Platform, Commit, Generated string
	Passed, Failed, Skipped                      int
	Groups                                       []*group
}

func firstLine(name string, args ...string) string {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		return "unknown"
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return line
}

func writeReport(path string, results []*result) error {
	rep := report{
		Version:   firstLine(binPath, "-V"),
		Restic:    firstLine("restic", "version"),
		Platform:  runtime.GOOS + "/" + runtime.GOARCH,
		Commit:    firstLine("git", "describe", "--always", "--dirty=+uncommitted"),
		Generated: time.Now().UTC().Format("2006-01-02 15:04 UTC"),
	}
	byName := map[string]*group{}
	for _, r := range results {
		switch r.Status {
		case "pass":
			rep.Passed++
		case "fail":
			rep.Failed++
		default:
			rep.Skipped++
		}
		g := byName[r.Group]
		if g == nil {
			g = &group{Name: r.Group}
			byName[r.Group] = g
			rep.Groups = append(rep.Groups, g)
		}
		g.Results = append(g.Results, r)
	}
	t, err := template.New("report").Funcs(template.FuncMap{
		"ms": func(d time.Duration) string { return d.Round(time.Millisecond).String() },
	}).Parse(reportTemplate)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := t.Execute(f, rep); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
