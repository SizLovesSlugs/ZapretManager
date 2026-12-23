package zapret

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type Strategy struct {
	Name      string `json:"name"`
	ShortName string `json:"shortName"`
	FileName  string `json:"fileName"`
	Path      string `json:"path"`
}

func ShortName(name string) string {
	const prefix, suffix = "general (", ")"
	if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, suffix) {
		return strings.TrimSuffix(strings.TrimPrefix(name, prefix), suffix)
	}
	return name
}

const DefaultShortName = "ALT11"

// PickDefault returns the ALT11 strategy when present, otherwise the first item.
func PickDefault(strats []Strategy) string {
	if len(strats) == 0 {
		return ""
	}
	for _, s := range strats {
		if strings.EqualFold(s.ShortName, DefaultShortName) || strings.EqualFold(s.Name, DefaultShortName) {
			return s.Name
		}
	}
	return strats[0].Name
}

var continuationRe = regexp.MustCompile(`\^\s*\n`)

func ListStrategies(root string) ([]Strategy, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var out []Strategy
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, ".bat") {
			continue
		}
		if strings.HasPrefix(lower, "service") {
			continue
		}
		full := strings.TrimSuffix(name, filepath.Ext(name))
		out = append(out, Strategy{
			Name:      full,
			ShortName: ShortName(full),
			FileName:  name,
			Path:      filepath.Join(root, name),
		})
	}
	sortStrategies(out)
	return out, nil
}

func ParseWinwsArgs(batPath, root string, gf GameFilter) ([]string, error) {
	data, err := os.ReadFile(batPath)
	if err != nil {
		return nil, err
	}
	return ParseWinwsArgsContent(string(data), root, gf)
}

func ParseWinwsArgsContent(content, root string, gf GameFilter) ([]string, error) {
	flat := flattenBat(content)
	flat = expandVars(flat, root, gf)
	cmd, v2 := extractWinwsTail(flat)
	if cmd == "" {
		return nil, fmt.Errorf("winws.exe arguments not found")
	}
	args := splitArgs(cmd)
	if len(args) == 0 {
		return nil, fmt.Errorf("empty winws.exe arguments")
	}
	// zapret2 loads blobs and lua relative to the executable directory.
	if v2 && !hasArg(args, "--chdir") {
		args = append([]string{"--chdir"}, args...)
	}
	return args, nil
}

func hasArg(args []string, name string) bool {
	for _, a := range args {
		if a == name || strings.HasPrefix(a, name+"=") {
			return true
		}
	}
	return false
}

func flattenBat(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return continuationRe.ReplaceAllString(s, " ")
}

func expandVars(s, root string, gf GameFilter) string {
	if gf.TCP == "" {
		gf = DisabledGameFilter()
	}
	rootSlash := TrailingSlash(root)
	bin := rootSlash + `bin\`
	lists := rootSlash + `lists\`
	lua := rootSlash + `lua\`
	ytOpts, ytProfile := youtubeWSArgs(root)
	r := strings.NewReplacer(
		`%~dp0`, rootSlash,
		`%BIN%`, bin,
		`%LISTS%`, lists,
		`%LUA%`, lua,
		`%GameFilterTCP%`, gf.TCP,
		`%GameFilterUDP%`, gf.UDP,
		`%GameFilter%`, firstNonEmpty(gf.TCP, gf.UDP, "12"),
		`%YoutubeWSOptions%`, ytOpts,
		`%YoutubeWSProfile%`, ytProfile,
	)
	return r.Replace(s)
}

func extractWinwsTail(s string) (string, bool) {
	lower := strings.ToLower(s)
	if idx := strings.LastIndex(lower, "winws2.exe"); idx >= 0 {
		return trimExeTail(s[idx+len("winws2.exe"):]), true
	}
	if idx := strings.LastIndex(lower, "winws.exe"); idx >= 0 {
		return trimExeTail(s[idx+len("winws.exe"):]), false
	}
	return "", false
}

func trimExeTail(rest string) string {
	rest = strings.TrimLeft(rest, `"`)
	return strings.TrimSpace(rest)
}

func splitArgs(s string) []string {
	var args []string
	var b strings.Builder
	inQuote := false
	flush := func() {
		if b.Len() == 0 {
			return
		}
		args = append(args, b.String())
		b.Reset()
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"':
			inQuote = !inQuote
		case (c == ' ' || c == '\t' || c == '\n') && !inQuote:
			flush()
		default:
			b.WriteByte(c)
		}
	}
	flush()
	return args
}

func sortStrategies(items []Strategy) {
	sort.Slice(items, func(i, j int) bool {
		return naturalLess(items[i].Name, items[j].Name)
	})
}

func naturalLess(a, b string) bool {
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		ca, cb := rune(a[ia]), rune(b[ib])
		if unicode.IsDigit(ca) && unicode.IsDigit(cb) {
			na, naLen := readNum(a[ia:])
			nb, nbLen := readNum(b[ib:])
			if na != nb {
				return na < nb
			}
			ia += naLen
			ib += nbLen
			continue
		}
		la, lb := unicode.ToLower(ca), unicode.ToLower(cb)
		if la != lb {
			return la < lb
		}
		ia++
		ib++
	}
	return len(a) < len(b)
}

func readNum(s string) (int, int) {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	v, _ := strconv.Atoi(s[:n])
	return v, n
}

func youtubeWSArgs(root string) (options, profile string) {
	mode := "ws-disorder"
	if data, err := os.ReadFile(filepath.Join(UtilsDir(root), "youtube_ws.enabled")); err == nil {
		mode = youtubeWSMode(string(data))
	}
	if strings.EqualFold(mode, "disabled") || mode == "" {
		return "", ""
	}
	lua := TrailingSlash(filepath.Join(root, "lua"))
	options = `--wf-tcp-empty=1 --ipcache-hostname=1 --lua-init=@"` + lua + `wssize-compensate.lua" --lua-init=@"` + lua + `wssize-retry.lua"`
	actions := ""
	switch strings.ToLower(mode) {
	case "ws-fake":
		options += " --blob=gz:0x00000000"
		actions = "--lua-desync=fake:blob=gz:tcp_seq=-10000:tcp_ack=-66000:ip_id=zero:repeats=5 --lua-desync=multidisorder:pos=1,midsld:ip_id=zero"
	case "ws-disorder2":
		actions = "--lua-desync=multidisorder:pos=1,sld+2,midsld+2,endhost-3:ip_id=zero"
	default:
		actions = "--lua-desync=multidisorder:pos=1,midsld-1:ip_id=zero"
	}
	profile = "--name=GooglevideoWS --filter-tcp=443 --hostlist-domains=googlevideo.com --payload=all --in-range=-s1 --lua-desync=wssize_first_retry --lua-desync=wssize_compensate --in-range=x --lua-desync=wssize:wsize=1:scale=1 --payload=tls_client_hello " + actions + " --new"
	return options, profile
}

func youtubeWSMode(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if strings.HasPrefix(strings.ToLower(line), "mode=") {
			return strings.TrimSpace(line[len("mode="):])
		}
	}
	line := strings.TrimSpace(text)
	if line == "" {
		return "ws-disorder"
	}
	return line
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
