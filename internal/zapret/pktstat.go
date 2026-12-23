package zapret

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// PacketStats is a live view of packets on the ports of the running winws filters.
type PacketStats struct {
	Running   bool        `json:"running"`
	Error     string      `json:"error,omitempty"`
	Total     uint64      `json:"total"`
	TCP       uint64      `json:"tcp"`
	UDP       uint64      `json:"udp"`
	PerSec    float64     `json:"perSec"`
	FilterTCP string      `json:"filterTcp"`
	FilterUDP string      `json:"filterUdp"`
	Ports     []PortCount `json:"ports"`
}

// PortCount is one remote port that matched an applied filter.
type PortCount struct {
	Proto string `json:"proto"`
	Port  int    `json:"port"`
	Count uint64 `json:"count"`
}

type portBits [1024]uint64

func (b *portBits) set(port int) {
	if port < 1 || port > 65535 {
		return
	}
	b[port>>6] |= 1 << (uint(port) & 63)
}

func (b *portBits) has(port int) bool {
	if port < 1 || port > 65535 {
		return false
	}
	return b[port>>6]&(1<<(uint(port)&63)) != 0
}

func (b *portBits) fill(ranges []portRange) {
	for _, r := range ranges {
		from, to := r.from, r.to
		if from < 1 {
			from = 1
		}
		if to > 65535 {
			to = 65535
		}
		for p := from; p <= to; p++ {
			b.set(p)
		}
	}
}

type statKey struct {
	proto string
	port  int
}

type packetMonitor struct {
	mu        sync.Mutex
	on        bool
	cmdline   string
	root      string
	filterTCP string
	filterUDP string
	tcp       portBits
	udp       portBits
	counts    map[statKey]uint64
	total     uint64
	tcpN      uint64
	udpN      uint64
	perSec    float64
	rateTotal uint64
	rateAt    time.Time
	handle    uintptr
	cancel    func()
	done      chan struct{}
	err       string
}

var pktMon packetMonitor

func appliedFilterPorts(cmdline string) (tcp, udp []portRange) {
	var tcpF, udpF, tcpW, udpW []portRange
	for _, field := range strings.Fields(cmdline) {
		low := strings.ToLower(field)
		switch {
		case strings.HasPrefix(low, "--filter-tcp="):
			tcpF = append(tcpF, parsePortCSV(field[len("--filter-tcp="):])...)
		case strings.HasPrefix(low, "--filter-udp="):
			udpF = append(udpF, parsePortCSV(field[len("--filter-udp="):])...)
		case strings.HasPrefix(low, "--wf-tcp-out="):
			tcpW = append(tcpW, parsePortCSV(field[len("--wf-tcp-out="):])...)
		case strings.HasPrefix(low, "--wf-udp-out="):
			udpW = append(udpW, parsePortCSV(field[len("--wf-udp-out="):])...)
		case strings.HasPrefix(low, "--wf-tcp="):
			tcpW = append(tcpW, parsePortCSV(field[len("--wf-tcp="):])...)
		case strings.HasPrefix(low, "--wf-udp="):
			udpW = append(udpW, parsePortCSV(field[len("--wf-udp="):])...)
		}
	}
	if len(tcpF) == 0 {
		tcpF = tcpW
	}
	if len(udpF) == 0 {
		udpF = udpW
	}
	return compactRanges(stripDummyPorts(tcpF)), compactRanges(stripDummyPorts(udpF))
}

func observePort(outbound bool, src, dst int, bits *portBits) (int, bool) {
	port := dst
	if !outbound {
		port = src
	}
	if bits == nil || !bits.has(port) {
		return 0, false
	}
	return port, true
}

func parsePacketPorts(pkt []byte) (proto string, src, dst int, ok bool) {
	if len(pkt) < 1 {
		return "", 0, 0, false
	}
	switch pkt[0] >> 4 {
	case 4:
		return parseIPv4Ports(pkt)
	case 6:
		return parseIPv6Ports(pkt)
	default:
		return "", 0, 0, false
	}
}

func parseIPv4Ports(pkt []byte) (string, int, int, bool) {
	if len(pkt) < 20 {
		return "", 0, 0, false
	}
	ihl := int(pkt[0]&0x0f) * 4
	if ihl < 20 || len(pkt) < ihl+4 {
		return "", 0, 0, false
	}
	frag := int(pkt[6])<<8 | int(pkt[7])
	if frag&0x1FFF != 0 {
		return "", 0, 0, false
	}
	return portsAt(pkt[9], pkt[ihl:])
}

func parseIPv6Ports(pkt []byte) (string, int, int, bool) {
	if len(pkt) < 40 {
		return "", 0, 0, false
	}
	next := pkt[6]
	off := 40
	for hops := 0; hops < 8; hops++ {
		switch next {
		case 6, 17:
			if len(pkt) < off+4 {
				return "", 0, 0, false
			}
			return portsAt(next, pkt[off:])
		case 0, 43, 60:
			if len(pkt) < off+2 {
				return "", 0, 0, false
			}
			hdrLen := (int(pkt[off+1]) + 1) * 8
			if hdrLen < 8 || len(pkt) < off+hdrLen {
				return "", 0, 0, false
			}
			next = pkt[off]
			off += hdrLen
		case 44:
			if len(pkt) < off+8 {
				return "", 0, 0, false
			}
			fragOff := int(pkt[off+2])<<8 | int(pkt[off+3])
			if (fragOff >> 3) != 0 {
				return "", 0, 0, false
			}
			next = pkt[off]
			off += 8
		default:
			return "", 0, 0, false
		}
	}
	return "", 0, 0, false
}

func portsAt(ipProto byte, hdr []byte) (string, int, int, bool) {
	if len(hdr) < 4 {
		return "", 0, 0, false
	}
	src := int(hdr[0])<<8 | int(hdr[1])
	dst := int(hdr[2])<<8 | int(hdr[3])
	switch ipProto {
	case 6:
		return "tcp", src, dst, true
	case 17:
		return "udp", src, dst, true
	default:
		return "", 0, 0, false
	}
}

func addrPacketFlags(addr []byte) (outbound, loopback, impostor bool) {
	if len(addr) < 12 {
		return false, false, false
	}
	f := uint32(addr[8]) | uint32(addr[9])<<8 | uint32(addr[10])<<16 | uint32(addr[11])<<24
	outbound = f&(1<<17) != 0
	loopback = f&(1<<18) != 0
	impostor = f&(1<<19) != 0
	return outbound, loopback, impostor
}

func shortenPorts(csv string, n int) string {
	csv = strings.TrimSpace(csv)
	if len(csv) <= n {
		return csv
	}
	cut := csv[:n]
	if i := strings.LastIndex(cut, ","); i > 0 {
		cut = cut[:i]
	}
	return cut + "…"
}

// StartPacketMonitor begins counting packets on the ports of cmdline.
func StartPacketMonitor(root, cmdline string) PacketStats {
	tcpRanges, udpRanges := appliedFilterPorts(cmdline)
	if len(tcpRanges) == 0 && len(udpRanges) == 0 {
		StopPacketMonitor()
		const msg = "В запущенной стратегии нет портов фильтра"
		pktMon.mu.Lock()
		pktMon.err = msg
		pktMon.mu.Unlock()
		return PacketStats{Error: msg}
	}
	pktMon.mu.Lock()
	same := pktMon.on && pktMon.cmdline == cmdline && pktMon.root == root
	pktMon.mu.Unlock()
	if same {
		return PacketMonitorStats()
	}
	StopPacketMonitor()

	var tcpBits, udpBits portBits
	tcpBits.fill(tcpRanges)
	udpBits.fill(udpRanges)
	handle, err := openPacketSniffer(root)
	if err != nil {
		pktMon.mu.Lock()
		pktMon.on = false
		pktMon.err = err.Error()
		pktMon.mu.Unlock()
		return PacketStats{Error: err.Error()}
	}
	done := make(chan struct{})
	stop := make(chan struct{})
	pktMon.mu.Lock()
	pktMon.on = true
	pktMon.cmdline = cmdline
	pktMon.root = root
	pktMon.filterTCP = shortenPorts(formatPortCSV(tcpRanges), 96)
	pktMon.filterUDP = shortenPorts(formatPortCSV(udpRanges), 96)
	pktMon.tcp = tcpBits
	pktMon.udp = udpBits
	pktMon.counts = map[statKey]uint64{}
	pktMon.total = 0
	pktMon.tcpN = 0
	pktMon.udpN = 0
	pktMon.perSec = 0
	pktMon.rateTotal = 0
	pktMon.rateAt = time.Time{}
	pktMon.handle = handle
	pktMon.err = ""
	pktMon.done = done
	pktMon.cancel = func() { close(stop) }
	pktMon.mu.Unlock()

	go pktMon.loop(stop, handle, done)
	return PacketMonitorStats()
}

// StopPacketMonitor releases the sniffer.
func StopPacketMonitor() {
	pktMon.mu.Lock()
	cancel := pktMon.cancel
	handle := pktMon.handle
	done := pktMon.done
	pktMon.cancel = nil
	pktMon.on = false
	pktMon.handle = 0
	pktMon.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if handle != 0 {
		shutdownPacketSniffer(handle)
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
}

// PacketMonitorStats is the current snapshot.
func PacketMonitorStats() PacketStats {
	if !anyWinwsRunning() {
		st := pktMon.snapshot()
		st.Running = false
		if st.Error == "" {
			st.Error = "Служба не запущена"
		}
		return st
	}
	pktMon.mu.Lock()
	cmd := pktMon.cmdline
	on := pktMon.on
	root := pktMon.root
	pktMon.mu.Unlock()
	if on {
		if cur := CurrentCmdLine(); cur != "" && cur != cmd {
			return StartPacketMonitor(root, cur)
		}
	}
	return pktMon.snapshot()
}

func (m *packetMonitor) loop(stop <-chan struct{}, handle uintptr, done chan struct{}) {
	defer close(done)
	defer closePacketSniffer(handle)
	defer func() {
		m.mu.Lock()
		if m.done == done {
			m.on = false
			m.handle = 0
			select {
			case <-stop:
			default:
				if m.err == "" {
					m.err = "Сниффер остановился"
				}
			}
		}
		m.mu.Unlock()
	}()
	buf := make([]byte, 0xFFFF)
	addr := make([]byte, 128)
	winwsUp := false
	checked := time.Time{}
	for {
		select {
		case <-stop:
			return
		default:
		}
		n, ok := readSniffedPacket(handle, buf, addr)
		if !ok {
			return
		}
		if time.Since(checked) > 300*time.Millisecond {
			winwsUp = anyWinwsRunning()
			checked = time.Now()
		}
		if !winwsUp {
			continue
		}
		m.feed(buf[:n], addr)
	}
}

func (m *packetMonitor) feed(pkt, addr []byte) {
	outbound, loopback, impostor := addrPacketFlags(addr)
	if loopback || impostor {
		return
	}
	proto, src, dst, ok := parsePacketPorts(pkt)
	if !ok {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var bits *portBits
	switch proto {
	case "tcp":
		bits = &m.tcp
	case "udp":
		bits = &m.udp
	default:
		return
	}
	port, hit := observePort(outbound, src, dst, bits)
	if !hit {
		return
	}
	if m.counts == nil {
		m.counts = map[statKey]uint64{}
	}
	m.counts[statKey{proto, port}]++
	m.total++
	if proto == "tcp" {
		m.tcpN++
	} else {
		m.udpN++
	}
}

func (m *packetMonitor) snapshot() PacketStats {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	if m.rateAt.IsZero() {
		m.rateAt = now
		m.rateTotal = m.total
	} else if dt := now.Sub(m.rateAt).Seconds(); dt >= 0.45 {
		m.perSec = float64(m.total-m.rateTotal) / dt
		m.rateTotal = m.total
		m.rateAt = now
	}
	ports := make([]PortCount, 0, len(m.counts))
	for k, n := range m.counts {
		if n == 0 {
			continue
		}
		label := "UDP"
		if k.proto == "tcp" {
			label = "TCP"
		}
		ports = append(ports, PortCount{Proto: label, Port: k.port, Count: n})
	}
	sort.Slice(ports, func(i, j int) bool {
		if ports[i].Count != ports[j].Count {
			return ports[i].Count > ports[j].Count
		}
		if ports[i].Proto != ports[j].Proto {
			return ports[i].Proto < ports[j].Proto
		}
		return ports[i].Port < ports[j].Port
	})
	const maxPorts = 60
	if len(ports) > maxPorts {
		ports = ports[:maxPorts]
	}
	return PacketStats{
		Running:   m.on,
		Error:     m.err,
		Total:     m.total,
		TCP:       m.tcpN,
		UDP:       m.udpN,
		PerSec:    m.perSec,
		FilterTCP: m.filterTCP,
		FilterUDP: m.filterUDP,
		Ports:     ports,
	}
}

func openPacketSniffer(root string) (uintptr, error) {
	return openDivertSniffer(root)
}

func shutdownPacketSniffer(handle uintptr) { shutdownDivert(handle) }
func closePacketSniffer(handle uintptr)    { closeDivert(handle) }
func readSniffedPacket(handle uintptr, buf, addr []byte) (int, bool) {
	return readDivertPacket(handle, buf, addr)
}

func sniffOpenError(err error) error {
	if err == nil {
		return fmt.Errorf("не удалось открыть сниффер пакетов")
	}
	return fmt.Errorf("не удалось открыть сниффер пакетов: %w", err)
}
