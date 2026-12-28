//go:build scenario

package scenarios

var backupScenarios = []scenario{
	{
		group: "Backup", title: "Back up the configured sources",
		what: "With the default mode, resticle backs up everything under sources except what the exclude file names.",
		why:  "This is the normal nightly run. If it is wrong, nothing else matters.",
		run: func(s *S) {
			s.Files("data/photos/cat.jpg", "data/notes.txt", "data/debug.log")
			s.Config("sources:\n  - $WORK/data\n")
			s.Write("excludes.txt", "*.log\n")
			s.Show("excludes.txt")
			s.Init()
			_, code := s.Run("backup")
			s.Exit(code, 0)
			s.Stored([]string{"data/photos/cat.jpg", "data/notes.txt"}, []string{"data/debug.log"})
			out, _ := s.Restic("dump", "latest", s.Path("data/notes.txt"))
			s.Has("the restored file", out, "content of data/notes.txt")
		},
	},
	{
		group: "Backup", title: "Refuse to run with nothing to back up", failure: true,
		what: "A config with no sources in exclude mode stops before restic is started.",
		why:  "A backup that silently does nothing is worse than an error.",
		run: func(s *S) {
			s.Config("")
			out, code := s.Run("backup")
			s.Exit(code, 1)
			s.Has("output", out, "no sources configured")
		},
	},
	{
		group: "Backup", title: "A .nobackup file skips a folder",
		what: "Any folder containing a .nobackup file has its contents left out. Only the marker itself is kept.",
		why:  "You can exclude a folder from where it lives, without editing any config.",
		run: func(s *S) {
			s.Files("data/keep/a", "data/scratch/.nobackup", "data/scratch/big.bin")
			s.Config("sources:\n  - $WORK/data\n")
			s.Init()
			_, code := s.Run("backup")
			s.Exit(code, 0)
			s.Stored([]string{"data/keep/a", "data/scratch/.nobackup"}, []string{"data/scratch/big.bin"})
		},
	},
	{
		group: "Backup", title: "Dry run stores nothing",
		what: "backup --dry-run shows what would happen and writes no snapshot.",
		why:  "Lets you try a new selection before trusting it.",
		run: func(s *S) {
			s.Files("data/a")
			s.Config("sources:\n  - $WORK/data\n")
			s.Init()
			_, code := s.Run("backup", "--dry-run")
			s.Exit(code, 0)
			out, _ := s.Restic("snapshots", "--json")
			s.Check("no snapshot exists", out == "[]\n", out)
		},
	},
	{
		group: "Backup", title: "Wrong repository password", failure: true,
		what: "restic rejects the password and resticle passes its exit status (12) through.",
		why:  "Schedulers and monitoring can tell a bad password from other failures.",
		run: func(s *S) {
			s.Files("data/a")
			s.Init()
			s.Write("config.yml", "resticle:\n  auto_update: false\nrestic:\n  auto_update: false\nrepositories:\n  main:\n    location: $WORK/repo\n    password: wrong\nsources:\n  - $WORK/data\n")
			s.Show("config.yml")
			out, code := s.Run("backup")
			s.Exit(code, 12)
			s.Has("output", out, "wrong password")
		},
	},
	{
		group: "Backup", title: "Back up to two repositories",
		what: "Each configured repository gets its own restic run and snapshot.",
		why:  "A local copy and an offsite copy from one command.",
		run: func(s *S) {
			s.Files("data/a")
			s.Write("config.yml", "resticle:\n  auto_update: false\nrestic:\n  auto_update: false\nrepositories:\n  local:\n    location: $WORK/repo\n    password: demo-password\n  offsite:\n    location: $WORK/repo2\n    password: demo-password\nsources:\n  - $WORK/data\n")
			s.Show("config.yml")
			_, code := s.Run("init")
			s.Exit(code, 0)
			out, code := s.Run("backup")
			s.Exit(code, 0)
			s.Has("output", out, "repo=local")
			s.Has("output", out, "repo=offsite")
			out, _ = s.Restic("-r", s.Path("repo2"), "snapshots")
			s.Has("the second repository", out, "1 snapshots")
		},
	},
	{
		group: "Backup", title: "Machine-readable output",
		what: "--output json prints one JSON object per line, including a closing summary.",
		why:  "Scripts can act on results without scraping text.",
		run: func(s *S) {
			s.Files("data/a")
			s.Config("sources:\n  - $WORK/data\n")
			s.Init()
			out, code := s.Run("--output", "json", "backup")
			s.Exit(code, 0)
			s.Has("output", out, `"event":"repo_start"`)
			s.Has("output", out, `"event":"summary"`)
		},
	},
}
