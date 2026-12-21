package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

var ipCmd = &cobra.Command{
	Use: "ip", Short: "显示内网和公网 IP 地址", Args: cobra.NoArgs,
	RunE: func(c *cobra.Command, _ []string) error {
		addrs, err := net.InterfaceAddrs()
		if err != nil {
			return err
		}
		local := localIPs(addrs)
		report := struct {
			LAN     []string `json:"lan"`
			WAN     string   `json:"wan,omitempty"`
			Checked bool     `json:"wan_checked"`
		}{LAN: local, Checked: !flagOn(c, "local")}
		if len(local) == 0 {
			err = fmt.Errorf("没有可用的本地接口地址")
		}
		if report.Checked {
			client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			report.WAN = lookupPublicIP(c.Context(), client, []string{"https://api.ipify.org", "https://ifconfig.me/ip", "https://ipinfo.io/ip"})
			if report.WAN == "" {
				err = errors.Join(err, fmt.Errorf("未能获取公网 IP 地址"))
			}
		}
		if wantsJSON(c) {
			return errors.Join(err, writeJSON(c, report))
		}
		fmt.Fprintln(c.OutOrStdout(), "LAN:", strings.Join(report.LAN, ", "))
		if report.WAN != "" {
			fmt.Fprintln(c.OutOrStdout(), "WAN:", report.WAN)
		}
		return err
	},
}

func localIPs(addrs []net.Addr) []string {
	result := []string{}
	for _, addr := range addrs {
		p, err := netip.ParsePrefix(addr.String())
		if err == nil && p.Addr().Unmap().IsGlobalUnicast() {
			result = append(result, p.Addr().Unmap().String())
		}
	}
	slices.Sort(result)
	return slices.Compact(result)
}

func lookupPublicIP(ctx context.Context, client *http.Client, endpoints []string) string {
	for _, u := range endpoints {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			continue
		}
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 65))
		resp.Body.Close()
		if resp.StatusCode/100 != 2 || readErr != nil || len(body) > 64 {
			continue
		}
		ip, err := netip.ParseAddr(strings.TrimSpace(string(body)))
		if err == nil && ip.Zone() == "" && ip.Unmap().IsGlobalUnicast() && !ip.Unmap().IsPrivate() {
			return ip.Unmap().String()
		}
	}
	return ""
}

func init() {
	ipCmd.Flags().Bool("local", false, "只列出本地地址，不联网")
	addJSON(ipCmd)
	rootCmd.AddCommand(ipCmd)
}
