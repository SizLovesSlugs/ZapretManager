package zapret

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func flowseal20Root(t *testing.T) string {
	t.Helper()
	root := filepath.Join(os.TempDir(), "zapret-2.0-inspect", "unpacked", "zapret-discord-youtube-2.0.0")
	if _, err := os.Stat(filepath.Join(root, "bin", "winws2.exe")); err != nil {
		t.Skip("Flowseal 2.0.0 tree is not unpacked")
	}
	return root
}

func TestInstallFlowseal20Zip(t *testing.T) {
	zipPath := filepath.Join(os.TempDir(), "zapret-2.0-inspect", "zapret-discord-youtube-2.0.0.zip")
	if _, err := os.Stat(zipPath); err != nil {
		t.Skip("Flowseal 2.0.0 zip is not downloaded")
	}
	dest := filepath.Join(t.TempDir(), "zapret")
	if err := InstallZip(zipPath, dest); err != nil {
		t.Fatal(err)
	}
	if !IsInstalled(dest) {
		t.Fatal("installed 2.0.0 was not detected")
	}
	if got := LocalVersion(dest); got != "2.0.0" {
		t.Fatalf("local version %q", got)
	}
	if _, err := os.Stat(filepath.Join(dest, "bin", "winws2.exe")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "lists", "list-general-user.txt")); err != nil {
		t.Fatal("user lists were not created")
	}
	strats, err := ListStrategies(dest)
	if err != nil {
		t.Fatal(err)
	}
	if PickDefault(strats) != "general (ALT11)" {
		t.Fatalf("default %q", PickDefault(strats))
	}
	args, err := ParseWinwsArgs(filepath.Join(dest, "general (ALT11).bat"), dest, DisabledGameFilter())
	if err != nil {
		t.Fatal(err)
	}
	if g, ok := GameStrategyByID(AllGamesStrategyID); ok {
		args = InjectGameStrategies(args, dest, []GameStrategy{g})
	}
	cmd := exec.Command(WinwsPath(dest), append([]string{"--dry-run"}, args...)...)
	cmd.Dir = BinDir(dest)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("installed 2.0.0 dry-run: %v\n%s", err, out)
	}
}

func TestFlowseal20StrategiesDryRun(t *testing.T) {
	root := flowseal20Root(t)
	if err := EnsureUserLists(root); err != nil {
		t.Fatal(err)
	}
	if got := LocalVersion(root); got != "2.0.0" {
		t.Fatalf("local version %q", got)
	}
	if !IsInstalled(root) {
		t.Fatal("winws2.exe must count as installed")
	}
	strats, err := ListStrategies(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(strats) < 10 {
		t.Fatalf("strategies=%d", len(strats))
	}
	if PickDefault(strats) != "general (ALT11)" {
		t.Fatalf("default %q", PickDefault(strats))
	}
	exe := WinwsPath(root)
	games := []GameStrategy{}
	if g, ok := GameStrategyByID(AllGamesStrategyID); ok {
		games = append(games, g)
	}
	for _, s := range strats {
		name := s.Name
		path := s.Path
		args, err := ParseWinwsArgs(path, root, DisabledGameFilter())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(args) == 0 || args[0] != "--chdir" {
			t.Fatalf("%s: no --chdir", name)
		}
		args = InjectGameStrategies(args, root, games)
		joined := strings.Join(args, " ")
		if strings.Contains(joined, "--dpi-desync") || strings.Contains(joined, "%") {
			t.Fatalf("%s left winws1 or unexpanded args: %s", name, joined)
		}
		cmd := exec.Command(exe, append([]string{"--dry-run"}, args...)...)
		cmd.Dir = BinDir(root)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s dry-run: %v\n%s", name, err, out)
		}
	}
}

func TestFlowseal110StrategyDryRun(t *testing.T) {
	root := filepath.Join(os.TempDir(), "zapret-1.10-inspect", "unpacked", "zapret-discord-youtube-1.10.4")
	if _, err := os.Stat(filepath.Join(root, "bin", "winws.exe")); err != nil {
		t.Skip("Flowseal 1.10.4 tree is not unpacked")
	}
	if err := EnsureUserLists(root); err != nil {
		t.Fatal(err)
	}
	if !IsInstalled(root) {
		t.Fatal("winws.exe must still count as installed")
	}
	if WinwsPath(root) != filepath.Join(root, "bin", "winws.exe") {
		t.Fatalf("1.x must keep winws.exe, got %s", WinwsPath(root))
	}
	args, err := ParseWinwsArgs(filepath.Join(root, "general (ALT11).bat"), root, DisabledGameFilter())
	if err != nil {
		t.Fatal(err)
	}
	if len(args) > 0 && args[0] == "--chdir" {
		t.Fatal("1.x must not get --chdir")
	}
	if g, ok := GameStrategyByID(AllGamesStrategyID); ok {
		args = InjectGameStrategies(args, root, []GameStrategy{g})
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--dpi-desync") || strings.Contains(joined, "--lua-desync") {
		t.Fatalf("1.x args: %s", joined)
	}
	cmd := exec.Command(WinwsPath(root), append([]string{"--dry-run"}, args...)...)
	cmd.Dir = BinDir(root)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("1.10.4 dry-run: %v\n%s", err, out)
	}
}

func TestFlowseal20WithoutGameStrategyDryRun(t *testing.T) {
	root := flowseal20Root(t)
	if err := EnsureUserLists(root); err != nil {
		t.Fatal(err)
	}
	args, err := ParseWinwsArgs(filepath.Join(root, "general (ALT11).bat"), root, DisabledGameFilter())
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(WinwsPath(root), append([]string{"--dry-run"}, args...)...)
	cmd.Dir = BinDir(root)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("dry-run: %v\n%s", err, out)
	}
}
