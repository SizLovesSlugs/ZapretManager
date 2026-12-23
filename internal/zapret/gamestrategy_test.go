package zapret

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestInjectGameStrategy(t *testing.T) {
	root := `C:\Zapret`
	args := []string{
		"--wf-tcp=80,443",
		"--wf-udp=443,50000-50100",
		"--filter-tcp=443",
		"--dpi-desync=fake",
	}
	g, ok := GameStrategyByID("siz-loves-dbd-1")
	if !ok {
		t.Fatal("missing dbd")
	}
	out := InjectGameStrategy(args, root, g)
	if !strings.Contains(out[1], "7771-8000") || !strings.Contains(out[1], "61456") {
		t.Fatalf("wf-udp not merged: %s", out[1])
	}
	joined := strings.Join(out, " ")
	if !strings.Contains(joined, "--filter-udp="+compactPortCSV(g.UDPPorts)) {
		t.Fatalf("missing filter-udp: %s", joined)
	}
	if strings.Contains(joined, "hopbyhop6") {
		t.Fatal("hopbyhop6 must not be used on winws")
	}
	fake := filepath.Join(BinDir(root), g.FakeUDP)
	if !strings.Contains(joined, fake) {
		t.Fatalf("missing fake udp path %s in %s", fake, joined)
	}
	if strings.Count(joined, "--new") < 1 {
		t.Fatal("expected --new block")
	}
}

func TestInjectGameStrategiesMultiple(t *testing.T) {
	root := `C:\Zapret`
	args := []string{"--wf-udp=443"}
	var games []GameStrategy
	for _, id := range []string{"siz-loves-dbd-1", "siz-loves-rocket-league-1"} {
		g, ok := GameStrategyByID(id)
		if !ok {
			t.Fatalf("missing %s", id)
		}
		games = append(games, g)
	}
	if len(games) < 2 {
		t.Fatal("expected at least two default-on game strategies")
	}
	out := InjectGameStrategies(args, root, games)
	joined := strings.Join(out, " ")
	if strings.Count(joined, "--new") != 1 {
		t.Fatalf("same desync should merge into one --new: %s", joined)
	}
	wf := strings.TrimPrefix(out[0], "--wf-udp=")
	if strings.Contains(wf, "3400-61457") || strings.Contains(wf, "1024-65535") {
		t.Fatalf("wf-udp must not span game-port gaps: %s", wf)
	}
	for _, port := range []int{443, 7777, 8500, 61456} {
		if !portCSVCovers(wf, port) {
			t.Fatalf("wf-udp %s does not cover %d", wf, port)
		}
	}
	var filter string
	for _, a := range out {
		if strings.HasPrefix(a, "--filter-udp=") {
			filter = strings.TrimPrefix(a, "--filter-udp=")
			break
		}
	}
	for _, port := range []int{3400, 7777, 8500, 12500, 27000, 61457} {
		if !portCSVCovers(filter, port) {
			t.Fatalf("filter-udp %s does not cover %d", filter, port)
		}
	}
	if strings.Contains(filter, "7700-8100") {
		t.Fatalf("overlapping 7700-8100 should be absorbed: %s", filter)
	}
	if !strings.Contains(joined, "--dpi-desync-autottl=6") || !strings.Contains(joined, "--dpi-desync-cutoff=n4") {
		t.Fatalf("merged profile should match DbD: %s", joined)
	}
}

func TestResolveEnabledDefaults(t *testing.T) {
	got := ResolveEnabled(nil)
	want := 0
	for _, g := range GameStrategies() {
		if g.DefaultOn {
			want++
		}
	}
	if len(got) != want {
		t.Fatalf("defaults: %d want %d", len(got), want)
	}
	got = ResolveEnabled(map[string]bool{got[0].ID: false})
	if len(got) != want-1 {
		t.Fatalf("one off: %d", len(got))
	}
}

func TestInjectDbDv1Profile(t *testing.T) {
	v1, ok := GameStrategyByID("siz-loves-dbd-1")
	if !ok {
		t.Fatal("missing v1")
	}
	if _, ok := GameStrategyByID("siz-loves-dbd-2"); ok {
		t.Fatal("v2 must be removed")
	}
	out := InjectGameStrategy([]string{"--wf-udp=443"}, `C:\Zapret`, v1)
	joined := strings.Join(out, " ")
	if !strings.Contains(joined, "quic_initial_www_google_com.bin") {
		t.Fatalf("missing v1 fake: %s", joined)
	}
	if strings.Contains(joined, "dbankcloud") {
		t.Fatal("v1 must keep the google QUIC fake")
	}
	if !strings.Contains(joined, "--dpi-desync-autottl=6") {
		t.Fatalf("missing autottl=6: %s", joined)
	}
	if !strings.Contains(joined, "--dpi-desync-repeats=12") {
		t.Fatalf("missing repeats=12: %s", joined)
	}
	if !strings.Contains(joined, "--dpi-desync-cutoff=n4") {
		t.Fatalf("missing cutoff=n4: %s", joined)
	}
	if strings.Contains(joined, "udplen") || strings.Contains(joined, "ipfrag") || strings.Contains(joined, "hopbyhop") {
		t.Fatalf("unexpected desync extras: %s", joined)
	}
}

func TestAllGamesV1(t *testing.T) {
	if GameStrategies()[0].ID != AllGamesStrategyID {
		t.Fatal("all games must be the first game strategy")
	}
	g, ok := GameStrategyByID(AllGamesStrategyID)
	if !ok {
		t.Fatal("missing all games")
	}
	if g.Name != "Siz Loves all games v1" {
		t.Fatalf("name %q", g.Name)
	}
	for _, port := range []int{88, 1024, 2407, 2409, 3400, 3478, 4300, 4502, 7798, 7777, 8085, 12000, 19293, 19345, 27015, 50101, 61456, 65535} {
		if !portCSVCovers(g.UDPPorts, port) && !portCSVCovers(g.TCPPorts, port) {
			t.Fatalf("original strategy lost port %d udp=%s tcp=%s", port, g.UDPPorts, g.TCPPorts)
		}
	}
	for _, port := range []int{7798, 7777, 3400, 7000, 8500, 61456} {
		if !portCSVCovers(g.UDPPorts, port) {
			t.Fatalf("udp %s does not cover %d", g.UDPPorts, port)
		}
	}
	for _, port := range []int{2408, 4500, 4501, 19294, 50000, 50100} {
		if portCSVCovers(g.UDPPorts, port) {
			t.Fatalf("udp %s should keep original gap at %d", g.UDPPorts, port)
		}
	}
	for _, port := range []int{2099, 3478, 6000, 8000, 8085, 8100, 8903, 25565, 27015, 27036, 50001, 60442} {
		if !portCSVCovers(g.TCPPorts, port) {
			t.Fatalf("tcp %s does not cover %d", g.TCPPorts, port)
		}
	}

	root := `C:\Zapret`
	args := []string{
		"--wf-tcp=80,443",
		"--wf-udp=443,19294-19344,50000-50100",
	}
	out := InjectGameStrategy(args, root, g)
	joined := strings.Join(out, " ")
	if strings.Count(joined, "--new") != 2 {
		t.Fatalf("want udp and tcp blocks: %s", joined)
	}
	fake := filepath.Join(BinDir(root), "stun.bin")
	if strings.Count(joined, fake) != 2 {
		t.Fatalf("stun.bin path: %s", joined)
	}
	if strings.Contains(joined, "/opt/zapret") || strings.Contains(joined, "hopbyhop") {
		t.Fatalf("linux-only args: %s", joined)
	}
	if strings.Contains(joined, "quic_initial") {
		t.Fatalf("all games keeps stun.bin, not the quic fake: %s", joined)
	}
	for _, want := range []string{
		"--dpi-desync=fake",
		"--dpi-desync-autottl=6",
		"--dpi-desync-repeats=12",
		"--dpi-desync-cutoff=n4",
		"--dpi-desync-any-protocol=1",
		"--dpi-desync=multisplit",
		"--dpi-desync-cutoff=n5",
		"--dpi-desync-split-seqovl=582",
		"--dpi-desync-split-pos=1",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %s in %s", want, joined)
		}
	}
	wfUDP := argValue(out, "--wf-udp=")
	wfTCP := argValue(out, "--wf-tcp=")
	if estimateUDPFilterFragment(parsePortCSV(wfUDP)) > maxUDPFilterFragment {
		t.Fatalf("wf-udp too long: %s", wfUDP)
	}
	if estimateUDPFilterFragment(parsePortCSV(wfTCP)) > maxUDPFilterFragment {
		t.Fatalf("wf-tcp too long: %s", wfTCP)
	}
	for _, port := range []int{443, 88, 2000, 61458, 19300} {
		if !portCSVCovers(wfUDP, port) {
			t.Fatalf("wf-udp %s does not cover %d", wfUDP, port)
		}
	}
	for _, port := range []int{80, 443, 2099, 25565, 60442, 6000} {
		if !portCSVCovers(wfTCP, port) {
			t.Fatalf("wf-tcp %s does not cover %d", wfTCP, port)
		}
	}
}

func TestInjectAllGamesWinws2(t *testing.T) {
	g, ok := GameStrategyByID(AllGamesStrategyID)
	if !ok {
		t.Fatal("missing all games")
	}
	args := []string{
		"--chdir",
		"--wf-tcp-out=80,443",
		"--wf-udp-out=443,19294-19344,50000-50100",
		"--lua-desync=multisplit:pos=1",
	}
	out := InjectGameStrategy(args, `C:\Zapret`, g)
	joined := strings.Join(out, " ")
	if strings.Contains(joined, "--wf-udp=") || strings.Contains(joined, "--dpi-desync") {
		t.Fatalf("winws2 must not get winws1 flags: %s", joined)
	}
	for _, want := range []string{
		"--wf-udp-out=",
		"--wf-tcp-out=",
		"--filter-udp=" + allGamesUDP,
		"--filter-tcp=",
		"8903-8904",
		"--out-range=-n4",
		"--out-range=-n5",
		"--lua-desync=fake:blob=stun:repeats=12:ip_autottl=6,1-32:ip6_autottl=6,1-32:payload=all",
		"--lua-desync=multisplit:pos=1:seqovl=582:seqovl_pattern=stun",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %s in %s", want, joined)
		}
	}
	if !portCSVCovers(argValue(out, "--wf-udp-out="), 7798) {
		t.Fatalf("wf-udp-out lost game port: %s", argValue(out, "--wf-udp-out="))
	}
}

func TestCoerceExclusiveTurnsOffSpecificGames(t *testing.T) {
	got := CoerceExclusive(map[string]bool{
		AllGamesStrategyID:          true,
		"siz-loves-dbd-1":           true,
		"siz-loves-rocket-league-1": true,
	})
	if !got[AllGamesStrategyID] || got["siz-loves-dbd-1"] || got["siz-loves-rocket-league-1"] {
		t.Fatalf("%v", got)
	}
	got = CoerceExclusive(map[string]bool{
		AllGamesStrategyID:          false,
		"siz-loves-dbd-1":           true,
		"siz-loves-rocket-league-1": true,
	})
	if got[AllGamesStrategyID] || !got["siz-loves-dbd-1"] || !got["siz-loves-rocket-league-1"] {
		t.Fatalf("specific games should stay: %v", got)
	}
}

func TestToggleAllGamesExclusive(t *testing.T) {
	enabled := map[string]bool{
		AllGamesStrategyID:          true,
		"siz-loves-dbd-1":           false,
		"siz-loves-rocket-league-1": false,
	}
	got := ToggleGameStrategies(enabled, "siz-loves-dbd-1")
	if !got["siz-loves-dbd-1"] || got[AllGamesStrategyID] || got["siz-loves-rocket-league-1"] {
		t.Fatalf("dbd on: %v", got)
	}
	got = ToggleGameStrategies(got, AllGamesStrategyID)
	if !got[AllGamesStrategyID] || got["siz-loves-dbd-1"] || got["siz-loves-rocket-league-1"] {
		t.Fatalf("all games on: %v", got)
	}
	got = ToggleGameStrategies(got, "siz-loves-rocket-league-1")
	if !got["siz-loves-rocket-league-1"] || got[AllGamesStrategyID] {
		t.Fatalf("rocket league on: %v", got)
	}
	got = ToggleGameStrategies(got, "siz-loves-dbd-1")
	if !got["siz-loves-dbd-1"] || !got["siz-loves-rocket-league-1"] || got[AllGamesStrategyID] {
		t.Fatalf("specific strategies together: %v", got)
	}
}

func argValue(args []string, prefix string) string {
	for _, a := range args {
		if strings.HasPrefix(a, prefix) {
			return strings.TrimPrefix(a, prefix)
		}
	}
	return ""
}

func TestCompactPortCSV(t *testing.T) {
	got := compactPortCSV("7700-8100,7000-9000,3400-3500,7771-8000,61456,61457")
	want := "3400-3500,7000-9000,61456-61457"
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestMergeUDPPortCSVFitsBudget(t *testing.T) {
	existing := "12,443,19294-19344,50000-50100"
	extra := "7700-8100,7000-9000,3400-3500,4300-4400,27000-27100,12000-13000,7771-8000,61456,61457"
	got := mergeUDPPortCSV(existing, extra, maxUDPFilterFragment)
	if estimateUDPFilterFragment(parsePortCSV(got)) > maxUDPFilterFragment {
		t.Fatalf("filter too long: %s (%d)", got, estimateUDPFilterFragment(parsePortCSV(got)))
	}
	if strings.Contains(got, "3400-61457") || strings.Contains(got, "1024-65535") {
		t.Fatalf("must not span gaps: %s", got)
	}
	if portCSVCovers(got, 12) {
		t.Fatalf("dummy GameFilter port 12 leaked into wf-udp: %s", got)
	}
	for _, port := range []int{443, 8000, 19300, 50050, 61456} {
		if !portCSVCovers(got, port) {
			t.Fatalf("%s does not cover %d", got, port)
		}
	}
}

func TestMergeUDPAlreadyCovered(t *testing.T) {
	got := mergeUDPPortCSV("443,1024-65535", "7000-9000,61456", maxUDPFilterFragment)
	if got != "443,1024-65535" {
		t.Fatalf("got %s", got)
	}
}
