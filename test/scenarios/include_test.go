//go:build scenario

package scenarios

const includeMode = "mode: include\n"

var includeScenarios = []scenario{
	{
		group: "Include mode", title: "Back up only what is listed",
		what: "In include mode the include file is the whole selection: paths and wildcards, with comments.",
		why:  "For trees that are mostly noise, naming what matters beats excluding everything else.",
		run: func(s *S) {
			s.Files("apps/radarr/radarr.db", "apps/radarr/config.xml", "apps/radarr/logs/x.txt", "apps/plex/cache/blob")
			s.Config(includeMode)
			s.Write("includes.txt", "# the files worth keeping\n$WORK/apps/*/radarr.db\n$WORK/apps/radarr/config.xml\n")
			s.Show("includes.txt")
			s.Init()
			_, code := s.Run("backup")
			s.Exit(code, 0)
			s.Stored([]string{"apps/radarr/radarr.db", "apps/radarr/config.xml"}, []string{"apps/radarr/logs/x.txt", "apps/plex/cache/blob"})
		},
	},
	{
		group: "Include mode", title: "New wildcard matches keep the parent snapshot",
		what: "A file that appears later and matches a wildcard is picked up, and restic still compares against the previous snapshot.",
		why:  "Without grouping by host, every new match would make restic re-read everything.",
		run: func(s *S) {
			s.Files("apps/a.db")
			s.Config(includeMode)
			s.Write("includes.txt", "$WORK/apps/*.db\n")
			s.Show("includes.txt")
			s.Init()
			_, code := s.Run("backup")
			s.Exit(code, 0)
			s.Files("apps/new.db")
			out, code := s.Run("backup")
			s.Exit(code, 0)
			s.Has("second run", out, "using parent snapshot")
			s.Stored([]string{"apps/a.db", "apps/new.db"}, nil)
		},
	},
	{
		group: "Include mode", title: "Preview which files a backup would take",
		what: "backup -n -v lists every file without uploading anything.",
		why:  "You can check a new selection before the first real run.",
		run: func(s *S) {
			s.Files("apps/a/keep.db", "apps/b/skip.db")
			s.Config(includeMode)
			s.Write("includes.txt", "$WORK/apps/a\n")
			s.Show("includes.txt")
			s.Init()
			out, code := s.Run("backup", "-n", "-v")
			s.Exit(code, 0)
			s.Has("output", out, "apps/a/keep.db")
			s.Lacks("output", out, "skip.db")
			listing, _ := s.Restic("snapshots")
			s.Lacks("snapshots", listing, "testhost")
		},
	},
	{
		group: "Include mode", title: "Excludes filter inside a listed folder",
		what: "Exclude patterns and .nobackup markers still apply to what restic finds inside a listed folder.",
		why:  "You can include a whole app folder and still drop its logs.",
		run: func(s *S) {
			s.Files("apps/a/data", "apps/a/x.log", "apps/a/tmp/.nobackup", "apps/a/tmp/junk")
			s.Config(includeMode)
			s.Write("includes.txt", "$WORK/apps/a\n")
			s.Write("excludes.txt", "*.log\n")
			s.Show("includes.txt")
			s.Show("excludes.txt")
			s.Init()
			_, code := s.Run("backup")
			s.Exit(code, 0)
			s.Stored([]string{"apps/a/data"}, []string{"apps/a/x.log", "apps/a/tmp/junk"})
		},
	},
	{
		group: "Include mode", title: "A listed file wins over an exclude",
		what: "A file that is listed by name, or matched by a wildcard, is backed up even if an exclude pattern matches it.",
		why:  "This is how restic behaves, and it surprises people. check says so too.",
		run: func(s *S) {
			s.Files("apps/a.log")
			s.Config(includeMode)
			s.Write("includes.txt", "$WORK/apps/a.log\n")
			s.Write("excludes.txt", "*.log\n")
			s.Show("includes.txt")
			s.Show("excludes.txt")
			s.Init()
			_, code := s.Run("backup")
			s.Exit(code, 0)
			s.Stored([]string{"apps/a.log"}, nil)
			out, code := s.Run("check", "-c", "apps/a.log")
			s.Exit(code, 0)
			s.Has("check", out, "excludes do not apply")
		},
	},
	{
		group: "Include mode", title: "A line that matches nothing is reported",
		what: "restic names the line it skipped and backs up the rest, exiting successfully.",
		why:  "A renamed folder does not stop the backup, but the log says what is missing.",
		run: func(s *S) {
			s.Files("apps/here")
			s.Config(includeMode)
			s.Write("includes.txt", "$WORK/apps/here\n$WORK/apps/gone\n")
			s.Show("includes.txt")
			s.Init()
			out, code := s.Run("backup")
			s.Exit(code, 0)
			s.Has("output", out, "does not match any files")
			s.Stored([]string{"apps/here"}, nil)
		},
	},
	{
		group: "Include mode", title: "Missing include file", failure: true,
		what: "Include mode with no include file stops with an error.",
		why:  "A lost or mistyped file must not turn into an empty backup.",
		run: func(s *S) {
			s.Config(includeMode)
			out, code := s.Run("backup")
			s.Exit(code, 1)
			s.Has("output", out, "include file")
		},
	},
	{
		group: "Include mode", title: "Include file with only comments", failure: true,
		what: "An include file with no paths is refused.",
		why:  "Same reason: nothing selected is a mistake, not a backup.",
		run: func(s *S) {
			s.Config(includeMode)
			s.Write("includes.txt", "# nothing yet\n")
			s.Show("includes.txt")
			out, code := s.Run("backup")
			s.Exit(code, 1)
			s.Has("output", out, "no includes configured")
		},
	},
	{
		group: "Include mode", title: "Nothing listed exists", failure: true,
		what: "If every line matches nothing, resticle stops before touching the repository.",
		why:  "An unmounted disk shows up as a clear error.",
		run: func(s *S) {
			s.Config(includeMode)
			s.Write("includes.txt", "$WORK/unmounted/*\n")
			s.Show("includes.txt")
			out, code := s.Run("backup")
			s.Exit(code, 1)
			s.Has("output", out, "exists")
		},
	},
	{
		group: "Include mode", title: "Add and remove lines from the command line",
		what: "include adds paths and quoted wildcards once, escaping special characters; --remove takes them out and leaves comments alone.",
		why:  "Scriptable editing without hand-escaping.",
		run: func(s *S) {
			s.Files("apps/[old]/f")
			s.Config(includeMode)
			s.Write("includes.txt", "# hand written\n")
			_, code := s.Run("include", "apps/[old]", "apps/*/*.db")
			s.Exit(code, 0)
			body := s.Show("includes.txt")
			s.Has("include file", body, `$WORK/apps/\[old\]`)
			s.Has("include file", body, "$WORK/apps/*/*.db")
			out, code := s.Run("include", "apps/*/*.db")
			s.Exit(code, 0)
			s.Has("output", out, "already")
			_, code = s.Run("include", "--remove", "apps/*/*.db")
			s.Exit(code, 0)
			body = s.Show("includes.txt")
			s.Lacks("include file", body, "*.db")
			s.Has("include file", body, "# hand written")
		},
	},
	{
		group: "Include mode", title: "Exclude syntax in an include line", failure: true,
		what: "! has no meaning in an include list and is rejected with a pointer to the exclude file.",
		why:  "restic would silently skip the line.",
		run: func(s *S) {
			s.Config(includeMode)
			out, code := s.Run("include", "!apps/a")
			s.Exit(code, 1)
			s.Has("output", out, "not supported")
		},
	},
	{
		group: "Include mode", title: "Ask whether a path is included",
		what: "check answers include (exit 0) or exclude (exit 2) and says which line or pattern decided it.",
		why:  "Verify one important file without running a backup.",
		run: func(s *S) {
			s.Files("apps/a/db", "apps/b/db")
			s.Config(includeMode)
			s.Write("includes.txt", "$WORK/apps/a\n")
			s.Show("includes.txt")
			out, code := s.Run("check", "-c", "apps/a/db")
			s.Exit(code, 0)
			s.Has("output", out, "include: $WORK/apps/a")
			out, code = s.Run("check", "-c", "apps/b/db")
			s.Exit(code, 2)
			s.Has("output", out, "not included")
		},
	},
}
