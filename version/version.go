// Package version says which build of an app is running, for GET /api/version (README.md §6, §12):
// the git commit it was built from, the version of this module it uses and the Go it was built
// with.
package version

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/juanmonsalveg/homelab-go/auth"
	"github.com/juanmonsalveg/homelab-go/httpx"
)

// revision is the app's git commit, set when the binary is linked:
//
//	go build -ldflags "-X github.com/juanmonsalveg/homelab-go/version.revision=$GIT_SHA"
//
// It's the module's one package-level variable, an exception to the rule: only the linker writes
// it, never the program, so it's as constant as a build can make it.
var revision string

// modulePath is this module's path, which the build info lists among the app's dependencies.
const modulePath = "github.com/juanmonsalveg/homelab-go"

// Info is which build of an app is running.
type Info struct {
	// App is the app's name (app.Spec.Name).
	App string
	// Revision is the git commit the binary was built from: the linker's value, or else the one Go
	// stamps when it builds inside a git checkout, with "-dirty" when the checkout had changes.
	// Empty when neither is known.
	Revision string
	// HomelabGo is the version of this module the app uses, "(devel)" from a go.work or a
	// replace directive, and empty when unknown.
	HomelabGo string
	// Go is the Go version the binary was built with.
	Go string
}

// Read returns the running binary's Info.
func Read(app string) Info {
	bi, _ := debug.ReadBuildInfo()
	return read(app, revision, bi)
}

// read builds Info from the linker's revision and the build info, which is nil when the binary has
// none.
func read(app, linked string, bi *debug.BuildInfo) Info {
	info := Info{App: app, Revision: linked}
	if bi == nil {
		return info
	}
	info.Go = bi.GoVersion
	var vcsRevision string
	var modified bool
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			vcsRevision = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if info.Revision == "" && vcsRevision != "" {
		info.Revision = vcsRevision
		if modified {
			info.Revision += "-dirty"
		}
	}
	if bi.Main.Path == modulePath {
		info.HomelabGo = bi.Main.Version
	}
	for _, m := range bi.Deps {
		if m.Path != modulePath {
			continue
		}
		info.HomelabGo = m.Version
		if m.Replace != nil {
			info.HomelabGo = m.Replace.Version
			if info.HomelabGo == "" {
				info.HomelabGo = "(devel)"
			}
		}
	}
	return info
}

type infoJSON struct {
	App string `json:"app"`
	// Revision, HomelabGo and Go are null when unknown.
	Revision  *string `json:"revision"`
	HomelabGo *string `json:"homelabGo"`
	Go        *string `json:"go"`
}

// Handler answers GET /api/version with info: {"app","revision","homelabGo","go"}, each but app
// null when unknown. It runs behind auth, like every route but /healthz.
func Handler(info Info, logger *slog.Logger) http.HandlerFunc {
	body := infoJSON{App: info.App, Revision: orNull(info.Revision), HomelabGo: orNull(info.HomelabGo), Go: orNull(info.Go)}
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := auth.RequireUser(w, r, logger); !ok {
			return
		}
		httpx.WriteJSON(w, http.StatusOK, body)
	}
}

func orNull(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
