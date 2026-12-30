package provider

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Bound only the TCP connection to a loopback embedding or reranking server.
// A process holding its port before listen() can otherwise delay every graph
// publication for the OS retransmit window. Inference keeps its normal budget.
const localConnectLimit = time.Second

func loopbackHost(host string) bool {
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

type dialContextFunc func(context.Context, string, string) (net.Conn, error)

func localDial(dial dialContextFunc) dialContextFunc {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		if host, _, err := net.SplitHostPort(address); err == nil && loopbackHost(host) && (network == "tcp" || network == "tcp4" || network == "tcp6") {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, localConnectLimit)
			defer cancel()
		}
		return dial(ctx, network, address)
	}
}

func retrievalClient(baseURL string, timeout time.Duration) *http.Client {
	c := &http.Client{Timeout: timeout}
	u, err := url.Parse(baseURL)
	if err != nil || !loopbackHost(u.Hostname()) {
		return c
	}
	t, ok := http.DefaultTransport.(*http.Transport)
	if !ok || t.DialContext == nil {
		return c
	}
	tr := t.Clone()
	tr.DialContext = localDial(t.DialContext)
	c.Transport = tr
	return c
}
