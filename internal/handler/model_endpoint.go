package handler

import (
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// normalizeModelEndpoint expands IP:port shorthand and routes loopback model
// addresses to the host when the deployment provides a Docker host alias.
// Callers must still apply the normal SSRF validation to the result.
func normalizeModelEndpoint(raw, provider string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return raw
	}
	shorthand := !strings.Contains(raw, "://")
	candidate := raw
	if shorthand {
		candidate = "http://" + raw
	}
	endpoint, err := url.Parse(candidate)
	if err != nil || endpoint.Hostname() == "" || endpoint.User != nil ||
		(endpoint.Scheme != "http" && endpoint.Scheme != "https") {
		return raw
	}
	host := endpoint.Hostname()
	ip, ipErr := netip.ParseAddr(host)
	localhost := strings.EqualFold(host, "localhost")
	if shorthand {
		port, portErr := strconv.ParseUint(endpoint.Port(), 10, 16)
		if (!localhost && ipErr != nil) || portErr != nil || port == 0 {
			return raw
		}
		switch strings.ToLower(provider) {
		case "", "generic", "openai":
			if endpoint.Path == "" || endpoint.Path == "/" {
				endpoint.Path = "/v1"
			}
		}
	}
	if dockerHost := os.Getenv("ZHISHU_MODEL_DOCKER_HOST"); dockerHost != "" &&
		(localhost || (ipErr == nil && ip.Unmap().IsLoopback())) {
		port := endpoint.Port()
		endpoint.Host = dockerHost
		if port != "" {
			endpoint.Host = net.JoinHostPort(dockerHost, port)
		}
	}
	return endpoint.String()
}
