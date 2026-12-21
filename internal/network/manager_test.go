package network

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type fakeRunner struct {
	calls           []string
	outputs         map[string]string
	outputSequences map[string][]string
	runErrors       map[string]error
	outputErrs      map[string]error
	onRun           func(string)
}

func (f *fakeRunner) Run(name string, args ...string) error {
	key := commandKey(name, args...)
	f.calls = append(f.calls, key)
	if f.onRun != nil {
		f.onRun(key)
	}
	return f.runErrors[key]
}

func (f *fakeRunner) Output(name string, args ...string) (string, error) {
	key := commandKey(name, args...)
	f.calls = append(f.calls, key)
	if sequence := f.outputSequences[key]; len(sequence) > 0 {
		f.outputSequences[key] = sequence[1:]
		return sequence[0], nil
	}
	return f.outputs[key], f.outputErrs[key]
}

func commandKey(name string, args ...string) string {
	return strings.Join(append([]string{name}, args...), " ")
}

func newTestManager(t *testing.T) (*Manager, *fakeRunner) {
	t.Helper()
	dir := t.TempDir()
	networkSetup := filepath.Join(dir, "networksetup")
	routeCommand := filepath.Join(dir, "route")
	digCommand := filepath.Join(dir, "dig")
	curlCommand := filepath.Join(dir, "curl")
	digCall := commandKey(digCommand, connectivityDigArgs("172.16.40.2")...)
	curlCall := commandKey(curlCommand, connectivityCurlArgs("20.205.243.166")...)
	if err := os.WriteFile(networkSetup, []byte("test"), 0o700); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{
		outputs: map[string]string{
			commandKey(networkSetup, "-listallhardwareports"): `Hardware Port: Ethernet
Device: en0

Hardware Port: Wi-Fi
Device: en7
`,
			commandKey(networkSetup, "-listnetworkserviceorder"): `(1) Ethernet
(Hardware Port: Ethernet, Device: en0)
(2) Office Wireless
(Hardware Port: Wi-Fi, Device: en7)
`,
			commandKey(networkSetup, "-getinfo", "Office Wireless"): `DHCP Configuration
IP address: 172.16.40.100
Subnet mask: 255.255.248.0
Router: 172.16.40.1
`,
			commandKey(networkSetup, "-getdnsservers", "Office Wireless"): "172.16.40.2\n",
			commandKey(routeCommand, "-n", "get", "default"): `   route to: default
destination: default
       gateway: 172.16.40.2
     interface: en7
`,
			digCall:  "20.205.243.166\n",
			curlCall: "",
		},
		outputSequences: map[string][]string{},
		runErrors:       map[string]error{},
		outputErrs:      map[string]error{},
	}
	manualCall := "sudo " + networkSetup + " -setmanual Office Wireless 172.16.40.100 255.255.248.0 172.16.40.2"
	runner.onRun = func(call string) {
		if call == manualCall {
			runner.outputs[commandKey(networkSetup, "-getinfo", "Office Wireless")] = `Manual Configuration
IP address: 172.16.40.100
Subnet mask: 255.255.248.0
Router: 172.16.40.2
`
		}
	}
	return &Manager{
		ConfigDir:    dir,
		goos:         "darwin",
		networkSetup: networkSetup,
		routeCommand: routeCommand,
		digCommand:   digCommand,
		curlCommand:  curlCommand,
		sleep:        func(time.Duration) {},
		runner:       runner,
	}, runner
}

func TestApplyUsesBuiltinProfileAndRenamedWiFiService(t *testing.T) {
	manager, runner := newTestManager(t)
	result, err := manager.Apply("blacklake-proxy")
	if err != nil {
		t.Fatal(err)
	}
	if result.State.Device != "en7" || result.State.Service != "Office Wireless" {
		t.Fatalf("state = %+v", result.State)
	}
	if result.Live.Address != "172.16.40.100" || result.Live.DNS[0] != "172.16.40.2" {
		t.Fatalf("live = %+v", result.Live)
	}
	if result.Before.Mode != "DHCP Configuration" || result.Before.Gateway != "172.16.40.1" {
		t.Fatalf("before = %+v", result.Before)
	}
	if result.Checks.Gateway != "172.16.40.2" || result.Checks.DNS != "172.16.40.2" || result.Checks.Internet != connectivityHost {
		t.Fatalf("checks = %+v", result.Checks)
	}

	wantRuns := []string{
		"sudo -v",
		"sudo " + manager.networkSetup + " -setmanual Office Wireless 172.16.40.100 255.255.248.0 172.16.40.2",
		"sudo " + manager.networkSetup + " -setdnsservers Office Wireless 172.16.40.2",
	}
	for _, want := range wantRuns {
		if !contains(runner.calls, want) {
			t.Fatalf("missing call %q in %v", want, runner.calls)
		}
	}
	active, ok, err := ReadActive(manager.ConfigDir)
	if err != nil || !ok || active.Profile != "blacklake-proxy" {
		t.Fatalf("active = %+v, ok = %v, err = %v", active, ok, err)
	}
}

func TestApplyUserProfileUsesCurrentWiFiAddress(t *testing.T) {
	manager, runner := newTestManager(t)
	writeProfile(t, manager.ConfigDir, "blacklake-proxy", currentAddressProfileYAML)
	infoKey := commandKey(manager.networkSetup, "-getinfo", "Office Wireless")
	switchCall := "sudo " + manager.networkSetup + " -setairportnetwork en7 blacklake"
	runner.outputs[infoKey] = `DHCP Configuration
IP address: 172.16.40.141
Subnet mask: 255.255.255.0
Router: 172.16.40.1
`
	manualCall := "sudo " + manager.networkSetup + " -setmanual Office Wireless 172.16.40.141 255.255.255.0 172.16.40.2"
	runner.onRun = func(call string) {
		if call == manualCall {
			runner.outputs[infoKey] = `Manual Configuration
IP address: 172.16.40.141
Subnet mask: 255.255.255.0
Router: 172.16.40.2
`
		}
	}

	result, err := manager.Apply("blacklake-proxy")
	if err != nil {
		t.Fatal(err)
	}
	if result.State.IPv4.Address != "172.16.40.141" {
		t.Fatalf("address = %q", result.State.IPv4.Address)
	}
	if result.State.IPv4.SubnetMask != "255.255.255.0" {
		t.Fatalf("subnet mask = %q", result.State.IPv4.SubnetMask)
	}
	if !contains(runner.calls, manualCall) {
		t.Fatalf("missing call %q in %v", manualCall, runner.calls)
	}
	if contains(runner.calls, switchCall) {
		t.Fatalf("unexpected Wi-Fi switch: %v", runner.calls)
	}
}

func TestApplyBuiltinRejectsMissingCurrentWiFiAddress(t *testing.T) {
	manager, runner := newTestManager(t)
	runner.outputs[commandKey(manager.networkSetup, "-getinfo", "Office Wireless")] = "DHCP Configuration\n"

	_, err := manager.Apply("blacklake-proxy")
	if err == nil || !strings.Contains(err.Error(), "没有可用的 IPv4") || !strings.Contains(err.Error(), "手动连接") {
		t.Fatalf("err = %v", err)
	}
	for _, call := range runner.calls {
		if strings.Contains(call, " -setmanual ") || strings.Contains(call, " -setdnsservers ") {
			t.Fatalf("unexpected network configuration call: %s", call)
		}
	}
}

func TestApplyBuiltinRejectsUnexpectedSubnet(t *testing.T) {
	manager, runner := newTestManager(t)
	runner.outputs[commandKey(manager.networkSetup, "-getinfo", "Office Wireless")] = `DHCP Configuration
IP address: 192.168.101.143
Subnet mask: 255.255.255.0
Router: 192.168.101.1
`

	_, err := manager.Apply("blacklake-proxy")
	if err == nil || !strings.Contains(err.Error(), "无法访问 172.16.40.2 网关") || !strings.Contains(err.Error(), "手动连接") {
		t.Fatalf("err = %v", err)
	}
	for _, call := range runner.calls {
		if strings.HasPrefix(call, "sudo ") || strings.Contains(call, " -setairportnetwork ") {
			t.Fatalf("unexpected privileged or Wi-Fi switch call: %s", call)
		}
	}
}

func TestApplyBuiltinRejectsUnmanagedManualConfiguration(t *testing.T) {
	manager, runner := newTestManager(t)
	runner.outputs[commandKey(manager.networkSetup, "-getinfo", "Office Wireless")] = `Manual Configuration
IP address: 172.16.40.141
Subnet mask: 255.255.255.0
Router: 172.16.40.2
`

	_, err := manager.Apply("blacklake-proxy")
	if err == nil || !strings.Contains(err.Error(), "不是 DHCP 模式") || !strings.Contains(err.Error(), "siti net reset") {
		t.Fatalf("err = %v", err)
	}
	for _, call := range runner.calls {
		if strings.HasPrefix(call, "sudo ") {
			t.Fatalf("unexpected privileged call: %s", call)
		}
	}
}

func TestApplyIsIdempotentWhenProfileMatches(t *testing.T) {
	manager, runner := newTestManager(t)
	if _, err := manager.Apply("blacklake-proxy"); err != nil {
		t.Fatal(err)
	}
	runner.calls = nil

	result, err := manager.Apply("blacklake-proxy")
	if err != nil {
		t.Fatal(err)
	}
	if !result.AlreadyApplied {
		t.Fatal("expected already applied")
	}
	for _, call := range runner.calls {
		if strings.HasPrefix(call, "sudo ") {
			t.Fatalf("unexpected privileged call: %s", call)
		}
	}
}

func TestResetRestoresDHCPAndAutomaticDNS(t *testing.T) {
	manager, runner := newTestManager(t)
	if _, err := manager.Apply("blacklake-proxy"); err != nil {
		t.Fatal(err)
	}
	runner.calls = nil
	runner.outputs[commandKey(manager.networkSetup, "-getinfo", "Office Wireless")] = `DHCP Configuration
IP address: 172.16.40.101
Subnet mask: 255.255.255.0
Router: 172.16.40.2
`
	runner.outputs[commandKey(manager.networkSetup, "-getdnsservers", "Office Wireless")] = "There aren't any DNS Servers set on Office Wireless.\n"

	result, err := manager.Reset()
	if err != nil {
		t.Fatal(err)
	}
	if result.Service != "Office Wireless" || result.Device != "en7" {
		t.Fatalf("result = %+v", result)
	}
	wantLive := LiveStatus{
		Mode:       "DHCP Configuration",
		Address:    "172.16.40.101",
		SubnetMask: "255.255.255.0",
		Gateway:    "172.16.40.2",
	}
	if !reflect.DeepEqual(result.Live, wantLive) {
		t.Fatalf("live = %+v, want %+v", result.Live, wantLive)
	}
	want := []string{
		"sudo -v",
		"sudo " + manager.networkSetup + " -setdhcp Office Wireless",
		"sudo " + manager.networkSetup + " -setdnsservers Office Wireless Empty",
	}
	for _, call := range want {
		if !contains(runner.calls, call) {
			t.Fatalf("missing call %q in %v", call, runner.calls)
		}
	}
	if _, active, err := ReadActive(manager.ConfigDir); err != nil || active {
		t.Fatalf("active = %v, err = %v", active, err)
	}
}

func TestApplyRollsBackWhenDNSFails(t *testing.T) {
	manager, runner := newTestManager(t)
	writeProfile(t, manager.ConfigDir, "blacklake-proxy", validProfileYAML)
	dnsCall := "sudo " + manager.networkSetup + " -setdnsservers Office Wireless 172.16.40.2"
	runner.runErrors[dnsCall] = errors.New("dns failed")
	runner.outputs[commandKey(manager.networkSetup, "-getinfo", "Office Wireless")] = "DHCP Configuration\n"
	runner.outputs[commandKey(manager.networkSetup, "-getdnsservers", "Office Wireless")] = "There aren't any DNS Servers set on Office Wireless.\n"

	_, err := manager.Apply("blacklake-proxy")
	if err == nil || !strings.Contains(err.Error(), "已恢复 DHCP") {
		t.Fatalf("err = %v", err)
	}
	if _, active, readErr := ReadActive(manager.ConfigDir); readErr != nil || active {
		t.Fatalf("active = %v, err = %v", active, readErr)
	}
}

func TestApplyRollsBackWhenConnectivityCheckFails(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*Manager, *fakeRunner)
		wantErr string
	}{
		{
			name: "default route",
			prepare: func(manager *Manager, runner *fakeRunner) {
				runner.outputs[commandKey(manager.routeCommand, "-n", "get", "default")] = "gateway: 172.16.40.1\ninterface: en7\n"
			},
			wantErr: "默认路由不正确",
		},
		{
			name: "DNS query",
			prepare: func(manager *Manager, runner *fakeRunner) {
				digCall := commandKey(manager.digCommand, connectivityDigArgs("172.16.40.2")...)
				runner.outputErrs[digCall] = errors.New("query timeout")
			},
			wantErr: "DNS 172.16.40.2 查询失败",
		},
		{
			name: "internet",
			prepare: func(manager *Manager, runner *fakeRunner) {
				curlCall := commandKey(manager.curlCommand, connectivityCurlArgs("20.205.243.166")...)
				runner.outputErrs[curlCall] = errors.New("connection timeout")
			},
			wantErr: "无法通过软路由访问 github.com",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			manager, runner := newTestManager(t)
			configureSuccessfulRollback(manager, runner)
			tt.prepare(manager, runner)

			_, err := manager.Apply("blacklake-proxy")
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) || !strings.Contains(err.Error(), "已恢复 DHCP") {
				t.Fatalf("err = %v", err)
			}
			if _, active, readErr := ReadActive(manager.ConfigDir); readErr != nil || active {
				t.Fatalf("active = %v, err = %v", active, readErr)
			}
		})
	}
}

func TestApplyWaitsForDefaultRoute(t *testing.T) {
	manager, runner := newTestManager(t)
	routeCall := commandKey(manager.routeCommand, "-n", "get", "default")
	runner.outputSequences[routeCall] = []string{
		"",
		"gateway: 172.16.40.1\ninterface: en7\n",
	}

	result, err := manager.Apply("blacklake-proxy")
	if err != nil {
		t.Fatal(err)
	}
	if result.Checks.Gateway != "172.16.40.2" {
		t.Fatalf("checks = %+v", result.Checks)
	}
	if got := countValue(runner.calls, routeCall); got != 3 {
		t.Fatalf("route checks = %d, calls = %v", got, runner.calls)
	}
}

func configureSuccessfulRollback(manager *Manager, runner *fakeRunner) {
	infoKey := commandKey(manager.networkSetup, "-getinfo", "Office Wireless")
	dnsKey := commandKey(manager.networkSetup, "-getdnsservers", "Office Wireless")
	dhcpCall := "sudo " + manager.networkSetup + " -setdhcp Office Wireless"
	dnsResetCall := "sudo " + manager.networkSetup + " -setdnsservers Office Wireless Empty"
	previousOnRun := runner.onRun
	runner.onRun = func(call string) {
		if previousOnRun != nil {
			previousOnRun(call)
		}
		if call == dhcpCall {
			runner.outputs[infoKey] = "DHCP Configuration\nIP address: 172.16.40.101\nSubnet mask: 255.255.240.0\nRouter: 172.16.40.1\n"
		}
		if call == dnsResetCall {
			runner.outputs[dnsKey] = "There aren't any DNS Servers set on Office Wireless.\n"
		}
	}
}

func TestResetWithoutActiveProfileStillForcesAutomaticNetwork(t *testing.T) {
	manager, runner := newTestManager(t)
	configureSuccessfulRollback(manager, runner)
	infoKey := commandKey(manager.networkSetup, "-getinfo", "Office Wireless")
	dnsKey := commandKey(manager.networkSetup, "-getdnsservers", "Office Wireless")
	runner.outputs[infoKey] = `Manual Configuration
IP address: 172.16.40.100
Subnet mask: 255.255.248.0
Router: 172.16.40.2
`
	runner.outputs[dnsKey] = "172.16.40.2\n"
	runner.calls = nil

	result, err := manager.Reset()
	if err != nil {
		t.Fatal(err)
	}
	if result.Service != "Office Wireless" || result.Device != "en7" || result.Live.Mode != "DHCP Configuration" {
		t.Fatalf("result = %+v", result)
	}
	if result.Before.Mode != "Manual Configuration" || result.Before.Gateway != "172.16.40.2" || !reflect.DeepEqual(result.Before.DNS, []string{"172.16.40.2"}) {
		t.Fatalf("before = %+v", result.Before)
	}
	want := []string{
		"sudo -v",
		"sudo " + manager.networkSetup + " -setdhcp Office Wireless",
		"sudo " + manager.networkSetup + " -setdnsservers Office Wireless Empty",
	}
	for _, call := range want {
		if !contains(runner.calls, call) {
			t.Fatalf("missing call %q in %v", call, runner.calls)
		}
	}
}

func TestResetIgnoresCorruptActiveState(t *testing.T) {
	manager, runner := newTestManager(t)
	if err := os.MkdirAll(manager.ConfigDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(manager.ConfigDir, activeFileName), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	configureSuccessfulRollback(manager, runner)

	if _, err := manager.Reset(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(manager.ConfigDir, activeFileName)); !os.IsNotExist(err) {
		t.Fatalf("active state still exists: %v", err)
	}
}

func TestNetworkServiceDisabled(t *testing.T) {
	manager, runner := newTestManager(t)
	runner.outputs[commandKey(manager.networkSetup, "-listnetworkserviceorder")] = `(*) Office Wireless
(Hardware Port: Wi-Fi, Device: en7)
`
	_, err := manager.Apply("blacklake-proxy")
	if err == nil || !strings.Contains(err.Error(), "已被禁用") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseNetworkInfo(t *testing.T) {
	got := parseNetworkInfo("Manual Configuration\nIP address: 10.0.0.2\nSubnet mask: 255.255.255.0\nRouter: 10.0.0.1\n")
	want := LiveStatus{Mode: "Manual Configuration", Address: "10.0.0.2", SubnetMask: "255.255.255.0", Gateway: "10.0.0.1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestAddressSharesSubnet(t *testing.T) {
	if !addressSharesSubnet("172.16.40.229", "172.16.40.2", "255.255.248.0") {
		t.Fatal("expected addresses to share /21 subnet")
	}
	if addressSharesSubnet("192.168.101.143", "172.16.40.2", "255.255.248.0") {
		t.Fatal("unexpected subnet match")
	}
}

func TestParseDefaultRoute(t *testing.T) {
	gateway, device := parseDefaultRoute("   gateway: 172.16.40.2\n interface: en0\n")
	if gateway != "172.16.40.2" || device != "en0" {
		t.Fatalf("gateway = %q, device = %q", gateway, device)
	}
}

func TestFirstIPv4(t *testing.T) {
	if got := firstIPv4("github.com.\n20.205.243.166\n"); got != "20.205.243.166" {
		t.Fatalf("got %q", got)
	}
	if got := firstIPv4("github.com.\n"); got != "" {
		t.Fatalf("got %q", got)
	}
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func countValue(values []string, target string) int {
	count := 0
	for _, value := range values {
		if value == target {
			count++
		}
	}
	return count
}

func TestOfflineNetworkPlan(t *testing.T) {
	m, r := newTestManager(t)
	p, err := m.Plan("blacklake-proxy")
	if err != nil || p.Live.Address != p.Before.Address || p.Live.Gateway != "172.16.40.2" || p.Live.Mode != "Manual Configuration" {
		t.Fatal(p, err)
	}
	if _, err = m.PlanReset(); err != nil {
		t.Fatal(err)
	}
	for _, c := range r.calls {
		if strings.HasPrefix(c, "sudo") || strings.Contains(c, "curl") || strings.Contains(c, "dig ") {
			t.Fatal("unexpected call", c)
		}
	}
	if _, exists, e := ReadActive(m.ConfigDir); exists || e != nil {
		t.Fatal(exists, e)
	}
}
