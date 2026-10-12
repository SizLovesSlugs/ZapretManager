package zapret

import "testing"

func TestAppliedFilterPortsPreferDesyncFilters(t *testing.T) {
	cmd := `C:\Zapret\bin\winws.exe --wf-tcp=80,443,12 --wf-udp=443,12 --filter-tcp=443 --filter-udp=27015,12 --new --filter-udp=88,7777`
	tcp, udp := appliedFilterPorts(cmd)
	if formatPortCSV(tcp) != "443" {
		t.Fatalf("tcp %s", formatPortCSV(tcp))
	}
	if got := formatPortCSV(udp); got != "88,7777,27015" {
		t.Fatalf("udp %s", got)
	}
}

func TestAppliedFilterPortsFallBackToWinDivert(t *testing.T) {
	tcp, udp := appliedFilterPorts(`winws.exe --wf-tcp=80,443 --wf-udp=12`)
	if formatPortCSV(tcp) != "80,443" {
		t.Fatalf("tcp %s", formatPortCSV(tcp))
	}
	if formatPortCSV(udp) != "" {
		t.Fatalf("dummy udp leaked: %s", formatPortCSV(udp))
	}
}

func TestObserveRemotePort(t *testing.T) {
	var udp portBits
	udp.fill(parsePortCSV("27000-27100,88"))
	port, ok := observePort(true, 50000, 27015, &udp)
	if !ok || port != 27015 {
		t.Fatalf("outbound %d %v", port, ok)
	}
	port, ok = observePort(false, 88, 64000, &udp)
	if !ok || port != 88 {
		t.Fatalf("inbound %d %v", port, ok)
	}
	if _, ok := observePort(true, 27015, 50000, &udp); ok {
		t.Fatal("local source must not be counted on outbound")
	}
}

func TestParsePacketPortsUDP(t *testing.T) {
	pkt := make([]byte, 28)
	pkt[0] = 0x45
	pkt[9] = 17
	pkt[20] = 0xC3
	pkt[21] = 0x50
	pkt[22] = 0x69
	pkt[23] = 0x87
	proto, src, dst, ok := parsePacketPorts(pkt)
	if !ok || proto != "udp" || src != 50000 || dst != 27015 {
		t.Fatalf("%s %d %d %v", proto, src, dst, ok)
	}
}

func TestAddrPacketFlags(t *testing.T) {
	addr := make([]byte, 16)
	addr[10] = 1 << 1
	out, loop, imp := addrPacketFlags(addr)
	if !out || loop || imp {
		t.Fatalf("outbound %v %v %v", out, loop, imp)
	}
	addr[10] = 1 << 2
	_, loop, _ = addrPacketFlags(addr)
	if !loop {
		t.Fatal("loopback")
	}
}
