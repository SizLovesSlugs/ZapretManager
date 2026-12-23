package zapret

import (
	"path/filepath"
	"strconv"
	"strings"
)

const defaultFakeUDP = "quic_initial_www_google_com.bin"

const (
	stunBin            = "stun.bin"
	AllGamesStrategyID = "siz-loves-all-games-1"
	allGamesUDP        = "88,1024-2407,2409-4499,4502-19293,19345-49999,50101-65535"
	allGamesTCP        = "2099,2802,2302,2502,3478-3480,3724,6000-8000,8085,8090,8100,8903,8904,25565,27015-27030,27036-27037,35500-35600,50001,60442"
)

// GameStrategy is injected into the main winws arg list as extra --new blocks.
type GameStrategy struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	UDPPorts  string `json:"udpPorts"`
	TCPPorts  string `json:"tcpPorts,omitempty"`
	DefaultOn bool   `json:"defaultOn"`
	// Exclusive turns every other game strategy off when this one is enabled.
	// Enabling any other strategy turns exclusive ones off.
	Exclusive bool   `json:"-"`
	FakeUDP   string `json:"-"` // filename under bin/
	Desync    string `json:"-"`
	AutoTTL   string `json:"-"`
	TTL       string `json:"-"`
	Repeats   int    `json:"-"`
	Cutoff    string `json:"-"`
	UDPLenInc int    `json:"-"`
	IPFragPos int    `json:"-"`
	// KeepProfile leaves zero Repeats and empty TTL/AutoTTL as specified.
	KeepProfile    bool   `json:"-"`
	TCPDesync      string `json:"-"`
	TCPCutoff      string `json:"-"`
	TCPAnyProtocol bool   `json:"-"`
	TCPSeqovl      int    `json:"-"`
	TCPSplitPos    int    `json:"-"`
	TCPPattern     string `json:"-"` // filename under bin/
}

var builtinGameStrategies = []GameStrategy{
	{
		ID:             AllGamesStrategyID,
		Name:           "Siz Loves all games v1",
		UDPPorts:       allGamesUDP,
		TCPPorts:       allGamesTCP,
		DefaultOn:      true,
		Exclusive:      true,
		FakeUDP:        stunBin,
		Desync:         "fake",
		AutoTTL:        "6",
		Repeats:        12,
		Cutoff:         "n4",
		KeepProfile:    true,
		TCPDesync:      "multisplit",
		TCPCutoff:      "n5",
		TCPAnyProtocol: true,
		TCPSeqovl:      582,
		TCPSplitPos:    1,
		TCPPattern:     stunBin,
	},
	{
		ID:        "siz-loves-dbd-1",
		Name:      "Siz Loves DbD v1",
		UDPPorts:  "7771-8000,61456,61457",
		DefaultOn: false,
		FakeUDP:   defaultFakeUDP,
		Desync:    "fake",
		AutoTTL:   "6",
		Repeats:   12,
		Cutoff:    "n4",
	},
	{
		ID:        "siz-loves-rocket-league-1",
		Name:      "Siz Loves Rocket League v1",
		UDPPorts:  "7700-8100,7000-9000,3400-3500,4300-4400,27000-27100,12000-13000",
		DefaultOn: false,
		FakeUDP:   defaultFakeUDP,
		Desync:    "fake",
		AutoTTL:   "6",
		Repeats:   12,
		Cutoff:    "n4",
	},
}

// ToggleGameStrategies flips id. The all-games strategy and the specific
// strategies cannot be on together: enabling one side disables the other.
func ToggleGameStrategies(enabled map[string]bool, id string) map[string]bool {
	g, ok := GameStrategyByID(id)
	if !ok {
		return enabled
	}
	cur := map[string]bool{}
	for _, s := range builtinGameStrategies {
		if on, ok := enabled[s.ID]; ok {
			cur[s.ID] = on
			continue
		}
		cur[s.ID] = s.DefaultOn
	}
	next := !cur[g.ID]
	cur[g.ID] = next
	if !next {
		return cur
	}
	if g.Exclusive {
		for _, s := range builtinGameStrategies {
			if s.ID != g.ID {
				cur[s.ID] = false
			}
		}
		return cur
	}
	for _, s := range builtinGameStrategies {
		if s.Exclusive {
			cur[s.ID] = false
		}
	}
	return cur
}

func GameStrategies() []GameStrategy {
	return builtinGameStrategies
}

func DefaultGameStrategy() GameStrategy {
	return builtinGameStrategies[0]
}

func GameStrategyByID(id string) (GameStrategy, bool) {
	id = strings.TrimSpace(id)
	for _, g := range builtinGameStrategies {
		if strings.EqualFold(g.ID, id) || strings.EqualFold(g.Name, id) {
			return g, true
		}
	}
	return GameStrategy{}, false
}

func ResolveGameStrategy(id string) GameStrategy {
	if g, ok := GameStrategyByID(id); ok {
		return g
	}
	return DefaultGameStrategy()
}

// CoerceExclusive fills missing keys from DefaultOn, then keeps an enabled
// exclusive strategy from running together with any other game strategy.
func CoerceExclusive(enabled map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, g := range builtinGameStrategies {
		if on, ok := enabled[g.ID]; ok {
			out[g.ID] = on
			continue
		}
		out[g.ID] = g.DefaultOn
	}
	exclusiveOn := false
	for _, g := range builtinGameStrategies {
		if g.Exclusive && out[g.ID] {
			exclusiveOn = true
			break
		}
	}
	if !exclusiveOn {
		return out
	}
	for _, g := range builtinGameStrategies {
		if !g.Exclusive {
			out[g.ID] = false
		}
	}
	return out
}

// ResolveEnabled returns builtin strategies that are on in enabled.
// Missing keys fall back to DefaultOn.
func ResolveEnabled(enabled map[string]bool) []GameStrategy {
	var out []GameStrategy
	for _, g := range builtinGameStrategies {
		on, ok := enabled[g.ID]
		if !ok {
			on = g.DefaultOn
		}
		if on {
			out = append(out, g)
		}
	}
	return out
}

func InjectGameStrategies(args []string, root string, games []GameStrategy) []string {
	groups := mergeGameGroups(games)
	if len(groups) == 0 {
		return args
	}
	var out []string
	if usesWinws2(args) {
		out = mergeWfPorts(args, "--wf-udp-out=", joinGameUDP(groups))
		out = mergeWfPorts(out, "--wf-tcp-out=", joinGameTCP(groups))
	} else {
		out = mergeWfUDP(args, joinGameUDP(groups))
		out = mergeWfTCP(out, joinGameTCP(groups))
	}
	for _, g := range groups {
		out = appendGameDesync(out, root, g)
	}
	return out
}

// InjectGameStrategy merges game ports into --wf-udp/--wf-tcp and appends
// Windows-adapted --new blocks. OpenWRT paths become bin\, and hopbyhop6 is dropped.
func InjectGameStrategy(args []string, root string, g GameStrategy) []string {
	return InjectGameStrategies(args, root, []GameStrategy{g})
}

func (g GameStrategy) binFiles() []string {
	g = g.normalized()
	seen := map[string]bool{}
	var names []string
	add := func(name string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		names = append(names, name)
	}
	if g.UDPPorts != "" {
		add(g.FakeUDP)
	}
	if g.TCPPorts != "" {
		add(g.TCPPattern)
	}
	return names
}

func (g GameStrategy) normalized() GameStrategy {
	if g.FakeUDP == "" {
		g.FakeUDP = defaultFakeUDP
	}
	if g.Desync == "" {
		g.Desync = "fake"
	}
	if !g.KeepProfile {
		if g.Repeats <= 0 {
			g.Repeats = 12
		}
		if g.Cutoff == "" {
			g.Cutoff = "n2"
		}
		if g.AutoTTL == "" && g.TTL == "" {
			g.AutoTTL = "2"
		}
	}
	return g
}

func (g GameStrategy) profileKey() string {
	g = g.normalized()
	return strings.Join([]string{
		g.FakeUDP,
		g.Desync,
		g.AutoTTL,
		g.TTL,
		strconv.Itoa(g.Repeats),
		g.Cutoff,
		strconv.Itoa(g.UDPLenInc),
		strconv.Itoa(g.IPFragPos),
		g.TCPDesync,
		g.TCPCutoff,
		strconv.Itoa(g.TCPSeqovl),
		strconv.Itoa(g.TCPSplitPos),
		g.TCPPattern,
		strconv.FormatBool(g.TCPAnyProtocol),
		strconv.FormatBool(g.KeepProfile),
	}, "|")
}

func mergeGameGroups(games []GameStrategy) []GameStrategy {
	type acc struct {
		g   GameStrategy
		udp []string
		tcp []string
	}
	order := make([]string, 0, len(games))
	byProfile := map[string]*acc{}
	for _, g := range games {
		udp := compactPortCSV(g.UDPPorts)
		tcp := compactPortCSV(g.TCPPorts)
		if udp == "" && tcp == "" {
			continue
		}
		g = g.normalized()
		key := g.profileKey()
		if cur, ok := byProfile[key]; ok {
			if udp != "" {
				cur.udp = append(cur.udp, udp)
			}
			if tcp != "" {
				cur.tcp = append(cur.tcp, tcp)
			}
			continue
		}
		var udpPorts, tcpPorts []string
		if udp != "" {
			udpPorts = []string{udp}
		}
		if tcp != "" {
			tcpPorts = []string{tcp}
		}
		byProfile[key] = &acc{g: g, udp: udpPorts, tcp: tcpPorts}
		order = append(order, key)
	}
	out := make([]GameStrategy, 0, len(order))
	for _, key := range order {
		cur := byProfile[key]
		cur.g.UDPPorts = compactPortCSV(strings.Join(cur.udp, ","))
		cur.g.TCPPorts = compactPortCSV(strings.Join(cur.tcp, ","))
		out = append(out, cur.g)
	}
	return out
}

func usesWinws2(args []string) bool {
	for _, a := range args {
		if strings.HasPrefix(a, "--wf-tcp-out=") || strings.HasPrefix(a, "--wf-udp-out=") || strings.HasPrefix(a, "--lua-desync=") || a == "--chdir" {
			return true
		}
	}
	return false
}

func appendGameDesync(args []string, root string, g GameStrategy) []string {
	g = g.normalized()
	if usesWinws2(args) {
		if g.UDPPorts != "" {
			args = appendWinws2UDP(args, g)
		}
		if g.TCPPorts != "" {
			args = appendWinws2TCP(args, g)
		}
		return args
	}
	if g.UDPPorts != "" {
		if g.KeepProfile {
			args = appendExplicitUDP(args, root, g)
		} else {
			args = appendLegacyUDP(args, root, g)
		}
	}
	if g.TCPPorts != "" {
		args = appendExplicitTCP(args, root, g)
	}
	return args
}

func appendLegacyUDP(args []string, root string, g GameStrategy) []string {
	fakePath := filepath.Join(BinDir(root), g.FakeUDP)
	out := append(args,
		"--new",
		"--filter-udp="+g.UDPPorts,
		"--dpi-desync="+g.Desync,
	)
	if g.TTL != "" {
		out = append(out, "--dpi-desync-ttl="+g.TTL)
	}
	if g.AutoTTL != "" {
		out = append(out, "--dpi-desync-autottl="+g.AutoTTL)
	}
	out = append(out,
		"--dpi-desync-repeats="+strconv.Itoa(g.Repeats),
		"--dpi-desync-any-protocol=1",
	)
	if g.UDPLenInc > 0 {
		out = append(out, "--dpi-desync-udplen-increment="+strconv.Itoa(g.UDPLenInc))
	}
	if g.IPFragPos > 0 {
		out = append(out, "--dpi-desync-ipfrag-pos-udp="+strconv.Itoa(g.IPFragPos))
	}
	return append(out,
		"--dpi-desync-fake-unknown-udp="+fakePath,
		"--dpi-desync-cutoff="+g.Cutoff,
	)
}

func appendExplicitUDP(args []string, root string, g GameStrategy) []string {
	out := append(args,
		"--new",
		"--filter-udp="+g.UDPPorts,
		"--dpi-desync="+g.Desync,
	)
	if g.TTL != "" {
		out = append(out, "--dpi-desync-ttl="+g.TTL)
	}
	if g.AutoTTL != "" {
		out = append(out, "--dpi-desync-autottl="+g.AutoTTL)
	}
	if g.Repeats > 0 {
		out = append(out, "--dpi-desync-repeats="+strconv.Itoa(g.Repeats))
	}
	if g.Cutoff != "" {
		out = append(out, "--dpi-desync-cutoff="+g.Cutoff)
	}
	out = append(out, "--dpi-desync-any-protocol=1")
	if g.FakeUDP != "" {
		out = append(out, "--dpi-desync-fake-unknown-udp="+filepath.Join(BinDir(root), g.FakeUDP))
	}
	return out
}

func appendWinws2UDP(args []string, g GameStrategy) []string {
	out := append(args,
		"--new",
		"--filter-udp="+g.UDPPorts,
	)
	if g.Cutoff != "" {
		out = append(out, "--out-range=-"+g.Cutoff)
	}
	out = append(out, "--payload=all", "--lua-desync="+winws2Fake(g))
	return out
}

func appendWinws2TCP(args []string, g GameStrategy) []string {
	out := append(args, "--new", "--filter-tcp="+g.TCPPorts)
	if g.TCPCutoff != "" {
		out = append(out, "--out-range=-"+g.TCPCutoff)
	}
	out = append(out, "--payload=all")
	desync := "multisplit"
	if g.TCPDesync != "" && g.TCPDesync != "multisplit" {
		desync = g.TCPDesync
	}
	if g.TCPSplitPos > 0 {
		desync += ":pos=" + strconv.Itoa(g.TCPSplitPos)
	}
	if g.TCPSeqovl > 0 {
		desync += ":seqovl=" + strconv.Itoa(g.TCPSeqovl)
	}
	if g.TCPPattern != "" {
		desync += ":seqovl_pattern=" + blobName(g.TCPPattern)
	}
	return append(out, "--lua-desync="+desync)
}

func winws2Fake(g GameStrategy) string {
	desync := "fake:blob=" + blobName(g.FakeUDP)
	if g.Repeats > 0 {
		desync += ":repeats=" + strconv.Itoa(g.Repeats)
	}
	if g.AutoTTL != "" {
		attl := winws2AutoTTL(g.AutoTTL)
		desync += ":ip_autottl=" + attl + ":ip6_autottl=" + attl
	}
	if g.TTL != "" {
		desync += ":ip_ttl=" + g.TTL + ":ip6_ttl=" + g.TTL
	}
	return desync + ":payload=all"
}

// winws2 requires autottl as delta,min-max. A bare winws1 value such as "6" is delta 6.
func winws2AutoTTL(v string) string {
	v = strings.TrimSpace(v)
	if strings.Contains(v, ",") || strings.Contains(v, ":") {
		return strings.ReplaceAll(v, ":", ",")
	}
	return v + ",1-32"
}

func blobName(file string) string {
	switch strings.ToLower(filepath.Base(file)) {
	case "stun.bin":
		return "stun"
	case "stun2.bin":
		return "stun2"
	case "quic_initial_www_google_com.bin":
		return "quic_google"
	case "quic_initial_www_google_com_2.bin":
		return "quic_google2"
	case "quic_initial_www_google_com_3.bin":
		return "quic_google3"
	case "tls_clienthello_www_google_com.bin":
		return "tls_google"
	case "tls_clienthello_www_google_com_2.bin":
		return "tls_google2"
	case "tls_clienthello_www_google_com_3.bin":
		return "tls_google3"
	case "tls_clienthello_max_ru.bin":
		return "tls_onetrust"
	case "tls_clienthello_www_sferum_ru.bin":
		return "tls_sferum"
	case "active_game_udp.bin":
		return "ACTIVE_GAME"
	case "active_discord_udp.bin":
		return "ACTIVE_DISCORD"
	default:
		name := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
		if name == "" {
			return "stun"
		}
		return name
	}
}

func appendExplicitTCP(args []string, root string, g GameStrategy) []string {
	out := append(args,
		"--new",
		"--filter-tcp="+g.TCPPorts,
	)
	if g.TCPAnyProtocol {
		out = append(out, "--dpi-desync-any-protocol=1")
	}
	if g.TCPCutoff != "" {
		out = append(out, "--dpi-desync-cutoff="+g.TCPCutoff)
	}
	if g.TCPDesync != "" {
		out = append(out, "--dpi-desync="+g.TCPDesync)
	}
	if g.TCPSeqovl > 0 {
		out = append(out, "--dpi-desync-split-seqovl="+strconv.Itoa(g.TCPSeqovl))
	}
	if g.TCPSplitPos > 0 {
		out = append(out, "--dpi-desync-split-pos="+strconv.Itoa(g.TCPSplitPos))
	}
	if g.TCPPattern != "" {
		out = append(out, "--dpi-desync-split-seqovl-pattern="+filepath.Join(BinDir(root), g.TCPPattern))
	}
	return out
}
