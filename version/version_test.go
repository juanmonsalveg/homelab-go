package version

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime/debug"
	"testing"

	"github.com/google/uuid"

	"github.com/juanmonsalveg/homelab-go/auth"
)

func buildInfo(settings map[string]string, deps ...*debug.Module) *debug.BuildInfo {
	bi := &debug.BuildInfo{GoVersion: "go1.27.4", Main: debug.Module{Path: "github.com/example/app", Version: "(devel)"}, Deps: deps}
	for k, v := range settings {
		bi.Settings = append(bi.Settings, debug.BuildSetting{Key: k, Value: v})
	}
	return bi
}

func TestRead(t *testing.T) {
	module := &debug.Module{Path: modulePath, Version: "v0.2.0"}
	tests := []struct {
		name   string
		linked string
		bi     *debug.BuildInfo
		want   Info
	}{
		{"the linker's revision", "0123abc", buildInfo(nil, module),
			Info{App: "app", Revision: "0123abc", HomelabGo: "v0.2.0", Go: "go1.27.4"}},
		{"the linker's revision wins over Go's stamp", "0123abc", buildInfo(map[string]string{"vcs.revision": "fedcba9", "vcs.modified": "true"}, module),
			Info{App: "app", Revision: "0123abc", HomelabGo: "v0.2.0", Go: "go1.27.4"}},
		{"Go's stamp without the linker's", "", buildInfo(map[string]string{"vcs.revision": "fedcba9", "vcs.modified": "false"}, module),
			Info{App: "app", Revision: "fedcba9", HomelabGo: "v0.2.0", Go: "go1.27.4"}},
		{"a checkout with changes", "", buildInfo(map[string]string{"vcs.revision": "fedcba9", "vcs.modified": "true"}, module),
			Info{App: "app", Revision: "fedcba9-dirty", HomelabGo: "v0.2.0", Go: "go1.27.4"}},
		{"neither", "", buildInfo(nil, module),
			Info{App: "app", HomelabGo: "v0.2.0", Go: "go1.27.4"}},
		{"the module from a go.work or a local replace", "", buildInfo(nil, &debug.Module{Path: modulePath, Version: "v0.2.0", Replace: &debug.Module{Path: "../homelab-go"}}),
			Info{App: "app", HomelabGo: "(devel)", Go: "go1.27.4"}},
		{"the module replaced by another version", "", buildInfo(nil, &debug.Module{Path: modulePath, Version: "v0.2.0", Replace: &debug.Module{Path: "example.com/fork", Version: "v0.2.1"}}),
			Info{App: "app", HomelabGo: "v0.2.1", Go: "go1.27.4"}},
		{"other dependencies only", "", buildInfo(nil, &debug.Module{Path: "github.com/jackc/pgx/v5", Version: "v5.13.0"}),
			Info{App: "app", Go: "go1.27.4"}},
		{"no build info", "0123abc", nil, Info{App: "app", Revision: "0123abc"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := read("app", tt.linked, tt.bi); got != tt.want {
				t.Errorf("read = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestReadThisModule(t *testing.T) {
	bi := &debug.BuildInfo{GoVersion: "go1.27.4", Main: debug.Module{Path: modulePath, Version: "v0.2.0"}}
	if got := read("app", "", bi).HomelabGo; got != "v0.2.0" {
		t.Errorf("HomelabGo = %q, want the main module's version", got)
	}
}

func TestHandler(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	user := auth.User{ID: uuid.MustParse("019a6b1e-0000-7000-8000-000000000001"), Username: "ana"}
	tests := []struct {
		name string
		info Info
		want string
	}{
		{"everything known", Info{App: "app", Revision: "0123abc", HomelabGo: "v0.2.0", Go: "go1.27.4"},
			`{"app":"app","revision":"0123abc","homelabGo":"v0.2.0","go":"go1.27.4"}`},
		{"nothing known", Info{App: "app"}, `{"app":"app","revision":null,"homelabGo":null,"go":null}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/version", nil)
			req = req.WithContext(auth.NewContext(req.Context(), user))
			rec := httptest.NewRecorder()
			Handler(tt.info, logger)(rec, req)
			if rec.Code != http.StatusOK || rec.Body.String() != tt.want+"\n" {
				t.Errorf("response = %d %s, want 200 %s", rec.Code, rec.Body, tt.want)
			}
		})
	}

	// Mounted outside auth by mistake: a logged 500, as for any handler that needs the user.
	rec := httptest.NewRecorder()
	Handler(Info{App: "app"}, logger)(rec, httptest.NewRequest(http.MethodGet, "/api/version", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("without a user: status = %d, want 500", rec.Code)
	}
}
