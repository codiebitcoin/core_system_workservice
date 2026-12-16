package scheme

import (
	"fmt"
	"net/url"
)

// ValidateProxyEndpoint validates the public part of an HTTP forward proxy declaration.
func ValidateProxyEndpoint(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" ||
		(u.Scheme != "http" && u.Scheme != "https") || u.RawQuery != "" ||
		u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return fmt.Errorf("Provider type=proxy 需要有效的 HTTP(S) 代理地址")
	}
	return nil
}
