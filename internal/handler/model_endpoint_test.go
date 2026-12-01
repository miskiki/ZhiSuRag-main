package handler

import "testing"

func TestNormalizeModelEndpoint(t *testing.T) {
	for _, tc := range []struct {
		name, raw, provider, dockerHost, want string
	}{
		{"Docker IPv4 shorthand", " 127.0.0.1:8081 ", "generic", "host.docker.internal", "http://host.docker.internal:8081/v1"},
		{"Docker IPv6 shorthand", "[::1]:8082", "", "host.docker.internal", "http://host.docker.internal:8082/v1"},
		{"Docker explicit path", "http://localhost:8081/custom", "openai", "host.docker.internal", "http://host.docker.internal:8081/custom"},
		{"Native loopback", "127.0.0.1:8081", "openai", "", "http://127.0.0.1:8081/v1"},
		{"LAN shorthand", "192.168.1.5:8081", "generic", "host.docker.internal", "http://192.168.1.5:8081/v1"},
		{"Anthropic path", "192.168.1.5:8081", "anthropic", "", "http://192.168.1.5:8081"},
		{"Existing HTTPS", "https://api.example.com/v1", "generic", "host.docker.internal", "https://api.example.com/v1"},
		{"Invalid port", "127.0.0.1:99999", "generic", "host.docker.internal", "127.0.0.1:99999"},
		{"Empty", "", "", "host.docker.internal", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ZHISHU_MODEL_DOCKER_HOST", tc.dockerHost)
			if got := normalizeModelEndpoint(tc.raw, tc.provider); got != tc.want {
				t.Errorf("normalizeModelEndpoint(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}
