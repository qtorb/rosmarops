package trust_test

// Trust test for the local network scan (signed by the owner on 13-12-2026):
// what `rosmarops network scan` sends, proven on the real binary.
//
// It runs on Linux in a network namespace of its own (unshare -rn), where:
//   - this computer is 10.77.0.2/24 on the interface v0, its router
//     10.77.0.1 with a hardware address in the neighbour table;
//   - the pretend devices of internal/localscan's TestScopeResponder answer
//     mDNS and SSDP from 10.77.0.3 and 10.77.0.10 to 10.77.0.19, and serve
//     their UPnP descriptions;
//   - 203.0.113.5 is a public address the namespace can reach, offered by
//     one answer as a description address and used as the sender of
//     another.
//
// The binary runs under strace (every network system call, with times and
// the address of each socket) in a pseudo-terminal, so that it can ask, and
// the person's answers are typed into it. The test fails when:
//   - anything is sent or connected to outside the subnet, other than the
//     mDNS and SSDP groups, or to the public address;
//   - a socket is bound to a fixed port or to a wildcard address, or any
//     socket listens;
//   - a TCP connection goes anywhere but a same-subnet UPnP description
//     the scan was told about;
//   - more than 5 sends (one mDNS query, one SSDP search, one connection for
//     a description) fall within one second, or the scan lasts over 120 s;
//   - anything at all is sent when the person says no, or does not confirm
//     the network as theirs;
//   - anything is written outside ~/.rosmarops/home;
//   - a single packet leaves on w0, a second adapter of its own (like a
//     company VPN) that holds the multicast route, or the scan's two
//     sockets do not fix their outgoing interface. A control packet sent
//     after the scan from a socket that fixes nothing must leave on w0,
//     which proves the route would otherwise have taken the questions there.
//
// Each run also has its own mount namespace with its own /etc/resolv.conf, a
// home one or a company one, so the organisation question is asked because
// of the case and never because of the host's DNS suffix.
//
// Without unshare, ip, strace, script or mount, or where the system does not allow
// an unprivileged network namespace, it is skipped, unless
// ROSMAROPS_REQUIRE_NETNS=1 (set in CI), where it fails.

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const scopeScript = `set -e
W=$1
# The organisation check reads /etc/resolv.conf: each case brings its own,
# so the host's DNS suffix (a cloud runner's is a company's) never decides.
mount --bind "$W/resolv.conf" /etc/resolv.conf
ip link set lo up
ip link add v0 type veth peer name v1
ip link set v0 up
ip link set v1 up
# Both ends of the pair live in this namespace: accept packets from its own
# addresses, so the pretend devices on v1 hear this computer on v0.
for c in all v0 v1; do
  echo 1 > /proc/sys/net/ipv4/conf/$c/accept_local
  echo 0 > /proc/sys/net/ipv4/conf/$c/rp_filter
done
ip addr add 10.77.0.2/24 dev v0
ip addr add 10.77.0.3/24 dev v1
for i in $(seq 10 19); do ip addr add 10.77.0.$i/24 dev v1; done
ip addr add 203.0.113.5/32 dev v1
ip neigh replace 10.77.0.1 lladdr 02:00:00:00:00:01 dev v0 nud permanent
ip route add default via 10.77.0.1 dev v0
# A second adapter, like a company VPN: w0 has its own network and the
# multicast route, so a question that let the routing table choose would
# leave on w0. Without IPv6 it sends nothing of its own, and its packet
# counter moves only if the scan's questions reach it.
ip link add w0 type veth peer name w1
for c in w0 w1; do
  if [ -d /proc/sys/net/ipv6/conf/$c ]; then echo 1 > /proc/sys/net/ipv6/conf/$c/disable_ipv6; fi
done
ip link set w0 up
ip link set w1 up
ip addr add 10.88.0.2/24 dev w0
ip route add 224.0.0.0/4 dev w0
# Packets sent on w0, from this namespace's own /proc/net/dev (/sys shows
# the host's namespace).
w0tx() { sed 's/:/ /' /proc/net/dev | awk '$1=="w0"{print $11}'; }
LOCALSCAN_SCOPE_RESPONDER=1 LOCALSCAN_SCOPE_DIR=$W "$W/responder" -test.run '^TestScopeResponder$' > "$W/responder.log" 2>&1 &
n=0
while [ ! -f "$W/ready" ]; do sleep 0.1; n=$((n+1)); [ $n -lt 100 ] || exit 3; done
w0tx > "$W/w0_before"
start=$(date +%s)
HOME="$W/home" script -qec "strace -f -qq -yy -ttt -s 0 -e trace=network -o '$W/trace' '$W/rosmarops' network scan --lang en" /dev/null < "$W/answers" > "$W/out.txt" 2>&1 || true
end=$(date +%s)
echo $((end-start)) > "$W/seconds"
w0tx > "$W/w0_after"
# The control: one multicast packet from a socket that fixes nothing does
# leave on w0, so a counter that did not move means the scan kept to v0.
bash -c 'echo control > /dev/udp/239.255.255.250/1900' || true
w0tx > "$W/w0_control"
touch "$W/done"
wait
`

func scopeTools(t *testing.T) {
	t.Helper()
	fail := t.Skipf
	if os.Getenv("ROSMAROPS_REQUIRE_NETNS") == "1" {
		fail = t.Fatalf
	}
	if runtime.GOOS != "linux" {
		t.Skip("the network namespace check runs on Linux")
	}
	for _, tool := range []string{"unshare", "ip", "strace", "script", "mount"} {
		if _, err := exec.LookPath(tool); err != nil {
			fail("%s not available: local network scan check not executed", tool)
		}
	}
	if out, err := exec.Command("unshare", "-rnm", "true").CombinedOutput(); err != nil {
		fail("no unprivileged network namespace here (%v: %s): local network scan check not executed", err, out)
	}
}

// scopeRun is one run of the scan in a fresh namespace with these answers.
type scopeRun struct {
	dir     string
	out     string
	events  []scopeEvent
	hits    []string
	seconds int
	// Packets sent on the second adapter w0: before the scan, after it,
	// and after the control packet.
	w0 [3]int
}

type scopeEvent struct {
	at   float64
	call string
	line string
}

// Two resolv.conf files: a home router's suffix, and a company's, which
// makes the computer look like an organisation's.
const (
	homeResolv    = "nameserver 10.77.0.1\nsearch lan\n"
	companyResolv = "nameserver 10.77.0.1\nsearch corp.example.com\n"
)

func runScope(t *testing.T, bin, responder, answers, resolv string) scopeRun {
	t.Helper()
	dir := t.TempDir()
	mustMkdir(t, filepath.Join(dir, "home"))
	for name, src := range map[string]string{"rosmarops": bin, "responder": responder} {
		if err := os.Symlink(src, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(t, filepath.Join(dir, "answers"), answers)
	mustWrite(t, filepath.Join(dir, "resolv.conf"), resolv)
	mustWrite(t, filepath.Join(dir, "run.sh"), scopeScript)
	cmd := exec.Command("unshare", "-rnm", "sh", filepath.Join(dir, "run.sh"), dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		log, _ := os.ReadFile(filepath.Join(dir, "responder.log"))
		t.Fatalf("namespace run: %v\n%s\nresponder:\n%s", err, out, log)
	}
	r := scopeRun{dir: dir}
	out, _ := os.ReadFile(filepath.Join(dir, "out.txt"))
	r.out = string(out)
	if b, err := os.ReadFile(filepath.Join(dir, "hits")); err == nil {
		r.hits = strings.Fields(strings.ReplaceAll(string(b), "\n", " "))
	}
	if b, err := os.ReadFile(filepath.Join(dir, "seconds")); err == nil {
		r.seconds, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	for i, name := range []string{"w0_before", "w0_after", "w0_control"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("no %s: %v", name, err)
		}
		r.w0[i], _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	f, err := os.Open(filepath.Join(dir, "trace"))
	if err != nil {
		t.Fatalf("no trace: %v\n%s", err, r.out)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		m := traceLine.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		at, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			continue
		}
		call := m[2]
		r.events = append(r.events, scopeEvent{at: at, call: call, line: sc.Text()})
	}
	return r
}

var (
	// traceLine is "<pid> <seconds.micros> <call>(…".
	traceLine = regexp.MustCompile(`^\d+\s+(\d+\.\d+)\s+(\w+)\(`)
	inetAddr  = regexp.MustCompile(`sin_port=htons\((\d+)\), sin_addr=inet_addr\("([0-9.]+)"\)`)
	scopeOut  = regexp.MustCompile(`10\.77\.0\.(\d+)`)
)

// inSubnet: an address of 10.77.0.0/24 other than its network and
// broadcast addresses.
func inSubnet(a string) bool {
	m := scopeOut.FindStringSubmatch(a)
	if m == nil || m[0] != a {
		return false
	}
	n, _ := strconv.Atoi(m[1])
	return n > 0 && n < 255
}

func TestLocalscanScope(t *testing.T) {
	scopeTools(t)
	root := repoRoot(t)
	bin := buildBinary(t, "")
	responder := filepath.Join(t.TempDir(), "responder")
	build := exec.Command("go", "test", "-c", "-o", responder, "./internal/localscan")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the pretend devices: %v\n%s", err, out)
	}

	t.Run("the person says yes", func(t *testing.T) {
		r := runScope(t, bin, responder, "y\ny\n", homeResolv)
		if strings.Contains(r.out, "belongs to an organisation") {
			t.Errorf("a home DNS suffix must not ask the organisation question:\n%s", r.out)
		}
		var sends []float64
		multicast := 0
		for _, e := range r.events {
			if strings.Contains(e.line, "AF_INET6") {
				t.Errorf("IPv6 socket address: %s", e.line)
			}
			switch e.call {
			case "listen":
				t.Errorf("a socket listens: %s", e.line)
			case "bind":
				if m := inetAddr.FindStringSubmatch(e.line); m != nil && (m[1] != "0" || m[2] != "10.77.0.2") {
					t.Errorf("bound to a fixed port or another address: %s", e.line)
				}
			case "connect":
				m := inetAddr.FindStringSubmatch(e.line)
				if m == nil {
					if strings.Contains(e.line, "AF_INET") {
						t.Errorf("unparsed connect: %s", e.line)
					}
					continue
				}
				if !strings.Contains(e.line, "<TCP:") {
					t.Errorf("a connect that is not TCP: %s", e.line)
				}
				if !inSubnet(m[2]) || m[1] != "8080" {
					t.Errorf("TCP connection outside the subnet's UPnP descriptions: %s", e.line)
				}
				sends = append(sends, e.at)
			case "sendto", "sendmsg":
				m := inetAddr.FindStringSubmatch(e.line)
				if m == nil {
					continue // netlink, or a connected socket's write
				}
				group := m[2] + ":" + m[1]
				if group != "224.0.0.251:5353" && group != "239.255.255.250:1900" {
					t.Errorf("sent outside the mDNS and SSDP groups: %s", e.line)
				}
				multicast++
				sends = append(sends, e.at)
			}
		}
		scoped := map[string]int{}
		for _, e := range r.events {
			if e.call != "setsockopt" {
				continue
			}
			for _, opt := range []string{"IP_MULTICAST_IF", "IP_MULTICAST_TTL"} {
				if strings.Contains(e.line, opt) {
					scoped[opt]++
				}
			}
		}
		if scoped["IP_MULTICAST_IF"] != 2 || scoped["IP_MULTICAST_TTL"] != 2 {
			t.Errorf("the two multicast sockets must fix their interface and TTL: %v", scoped)
		}
		otherAdapter(t, r)
		if multicast != 2 {
			t.Errorf("%d multicast sends, want one mDNS query and one SSDP search", multicast)
		}
		// 10.77.0.3 and 10.77.0.10 to 19: eleven descriptions, so the scan
		// must pace them.
		if len(sends) != 13 {
			t.Errorf("%d sends, want 13:\n%s", len(sends), r.out)
		}
		sort.Float64s(sends)
		for i := 5; i < len(sends); i++ {
			if sends[i]-sends[i-5] < 1.0 {
				t.Errorf("six sends within one second: %.6f to %.6f", sends[i-5], sends[i])
			}
		}
		if len(r.events) > 0 && r.events[len(r.events)-1].at-r.events[0].at > 120 {
			t.Errorf("network activity over 120 s")
		}
		if r.seconds > 125 {
			t.Errorf("the command took %d s", r.seconds)
		}
		for i := 0; i+1 < len(r.hits); i += 2 {
			local, path := r.hits[i], r.hits[i+1]
			if strings.HasPrefix(local, "203.0.113.5") || path != "/desc.xml" {
				t.Errorf("a description outside the network was read: %s %s", local, path)
			}
		}
		if len(r.hits) != 22 {
			t.Errorf("%d descriptions read, want 11: %v", len(r.hits)/2, r.hits)
		}
		for _, want := range []string{"Devices found: 12", "Scope printer", "Devices that don't announce themselves may not appear."} {
			if !strings.Contains(r.out, want) {
				t.Errorf("output lacks %q:\n%s", want, r.out)
			}
		}
		onlyHomeWritten(t, filepath.Join(r.dir, "home"))
		t.Logf("sends at %v (%d), %d s", relative(sends), len(sends), r.seconds)
	})

	t.Run("an organisation's computer, the person has permission", func(t *testing.T) {
		r := runScope(t, bin, responder, "y\ny\ny\n", companyResolv)
		otherAdapter(t, r)
		if !strings.Contains(r.out, "belongs to an organisation") || !strings.Contains(r.out, "Devices found: 12") {
			t.Errorf("output:\n%s", r.out)
		}
	})

	for name, c := range map[string]struct{ answers, resolv string }{
		"the person says no":                        {"n\n", homeResolv},
		"the person does not confirm the network":   {"y\nn\n", homeResolv},
		"nobody answers":                            {"", homeResolv},
		"an organisation's computer, no permission": {"y\ny\nn\n", companyResolv},
	} {
		t.Run(name, func(t *testing.T) {
			r := runScope(t, bin, responder, c.answers, c.resolv)
			otherAdapter(t, r)
			for _, e := range r.events {
				if strings.Contains(e.line, "AF_INET") && !strings.Contains(e.line, "AF_NETLINK") {
					t.Errorf("network activity without a yes: %s", e.line)
				}
			}
			if len(r.hits) != 0 {
				t.Errorf("descriptions read without a yes: %v", r.hits)
			}
			if !strings.Contains(r.out, "Nothing was scanned") {
				t.Errorf("output:\n%s", r.out)
			}
			if entries, _ := os.ReadDir(filepath.Join(r.dir, "home", ".rosmarops", "home")); len(entries) != 0 {
				t.Errorf("stored without a yes: %v", entries)
			}
		})
	}
}

// otherAdapter: nothing of the scan left on the second adapter w0, and the
// control packet did, so the check could see one.
func otherAdapter(t *testing.T, r scopeRun) {
	t.Helper()
	if r.w0[1] != r.w0[0] {
		t.Errorf("%d packets left on the other adapter during the scan", r.w0[1]-r.w0[0])
	}
	if r.w0[2] <= r.w0[1] {
		t.Errorf("the control packet did not leave on the other adapter (%v): the check could not see a leak", r.w0)
	}
	t.Logf("other adapter: %d packets during the scan, %d from the control", r.w0[1]-r.w0[0], r.w0[2]-r.w0[1])
}

// onlyHomeWritten: the scan writes only into ~/.rosmarops/home.
func onlyHomeWritten(t *testing.T, home string) {
	t.Helper()
	allowed := filepath.Join(home, ".rosmarops", "home")
	found := 0
	_ = filepath.WalkDir(home, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !pathUnder(p, allowed) {
			t.Errorf("written outside %s: %s", allowed, p)
		}
		found++
		return nil
	})
	if found != 2 {
		t.Errorf("%d files stored, want networks.json and devices.json", found)
	}
}

func relative(at []float64) []string {
	out := make([]string, len(at))
	for i, a := range at {
		out[i] = strconv.FormatFloat(a-at[0], 'f', 3, 64)
	}
	return out
}
