//go:build !darwin

package translatefeature

func readSystemProxy() SystemProxyConfig {
	return SystemProxyConfig{}
}
