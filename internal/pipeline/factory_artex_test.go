package pipeline

import (
	"testing"

	"github.com/qtorb/rosmarops/internal/platform"
)

// ARTEX as it comes keeps its clone, its .env and its keys, and puts the
// four settings back; the scan given is not changed.
func TestFactoryArtex(t *testing.T) {
	in := platform.ArtexScan{Clones: []platform.ArtexClone{{Root: "/src/artex", Env: platform.ArtexEnv{
		Path: "/src/artex/.env", Status: platform.MCPSourceRead, Keys: []string{"POSTGRES_PASSWORD"},
		Sandbox: platform.ArtexSandboxOff, BoundaryOff: true, Bind: platform.ArtexBindAll, ExtraBinds: true,
	}}}}
	out := FactoryArtex(in)
	e := out.Clones[0].Env
	if e.Sandbox != platform.ArtexSandboxRequired || e.BoundaryOff || e.Bind != platform.ArtexBindLoopback || e.ExtraBinds {
		t.Errorf("factory: %+v", e)
	}
	if out.Clones[0].Root != "/src/artex" || e.Status != platform.MCPSourceRead || len(e.Keys) != 1 {
		t.Errorf("the clone or its keys changed: %+v", out.Clones[0])
	}
	if in.Clones[0].Env.Sandbox != platform.ArtexSandboxOff {
		t.Error("the scan given was changed")
	}
	if got := FactoryArtex(platform.ArtexScan{}); got.Clones != nil {
		t.Errorf("no clone: %+v", got)
	}
}
