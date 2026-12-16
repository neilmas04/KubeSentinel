package recovery

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"time"
)

const (
	core   = "/api/v1/namespaces/" + ns
	apps   = "/apis/apps/v1/namespaces/" + ns
	pdb    = "/apis/policy/v1/namespaces/" + ns + "/poddisruptionbudgets/" + app
	filter = "?labelSelector=app%3D" + app
)

// The host fallback supports reads only. Only a scoped client has a POST path.
type Client struct {
	get   func(context.Context, string, any) error
	evict func(context.Context, Identity) (int, error)
}

func Reader() Client {
	return Client{get: func(ctx context.Context, path string, dst any) error {
		data, err := exec.CommandContext(ctx, "kubectl.exe", "--context", "kind-microservices-lab", "-n", ns, "get", "--raw", path).Output()
		if err != nil {
			return err
		}
		return json.Unmarshal(data, dst)
	}}
}

// Scoped reads endpoint, CA and short-lived TokenRequest credential from a pipe.
// Kubernetes validates the signature. Pin the expected subject to catch operator mistakes.
func Scoped(in io.Reader) (Client, error) {
	var server, ca, token string
	bad := errors.New("invalid lab runtime configuration")
	if _, err := fmt.Fscan(in, &server, &ca, &token); err != nil {
		return Client{}, bad
	}
	u, err := url.Parse(server)
	if err != nil || u.Scheme != "https" || u.Hostname() != "127.0.0.1" || u.Path != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return Client{}, bad
	}
	roots := x509.NewCertPool()
	pem, err := base64.StdEncoding.DecodeString(ca)
	if err != nil || !roots.AppendCertsFromPEM(pem) {
		return Client{}, bad
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Client{}, bad
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	var claims struct {
		Sub string
		Exp int64
	}
	if err != nil || json.Unmarshal(payload, &claims) != nil || claims.Sub != "system:serviceaccount:"+ns+":kubesentinel" || claims.Exp <= time.Now().Unix() {
		return Client{}, bad
	}
	h := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request := func(ctx context.Context, method, path string, body io.Reader, dst any) (int, error) {
		req, err := http.NewRequestWithContext(ctx, method, server+path, body)
		if err != nil {
			return 0, bad
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := h.Do(req)
		if err != nil {
			return 0, errors.New("API unavailable")
		}
		defer resp.Body.Close()
		if resp.StatusCode/100 != 2 {
			return resp.StatusCode, fmt.Errorf("API status %d", resp.StatusCode)
		}
		if dst != nil {
			err = json.NewDecoder(resp.Body).Decode(dst)
		}
		return resp.StatusCode, err
	}
	return Client{
		get: func(ctx context.Context, path string, dst any) error {
			_, err := request(ctx, "GET", path, nil, dst)
			return err
		},
		evict: func(ctx context.Context, id Identity) (int, error) {
			path, data, err := eviction(id)
			if err != nil {
				return 0, err
			}
			return request(ctx, "POST", path, bytes.NewReader(data), nil)
		},
	}, nil
}

func eviction(id Identity) (string, []byte, error) {
	if id.Namespace != ns || id.Deployment != app || id.UID == "" || !strings.HasPrefix(id.Pod, app+"-") || url.PathEscape(id.Pod) != id.Pod {
		return "", nil, invalid
	}
	data, err := json.Marshal(map[string]any{
		"apiVersion": "policy/v1", "kind": "Eviction",
		"metadata":      map[string]string{"namespace": ns, "name": id.Pod},
		"deleteOptions": map[string]any{"preconditions": map[string]string{"uid": id.UID}},
	})
	return core + "/pods/" + id.Pod + "/eviction", data, err
}

type snapshot struct {
	deployment, budget resource
	sets, pods         inventory
	metrics            matrix
}

func (c Client) inventory(ctx context.Context, s *snapshot) error {
	if c.get(ctx, apps+"/deployments/"+app, &s.deployment) != nil ||
		c.get(ctx, apps+"/replicasets"+filter, &s.sets) != nil ||
		c.get(ctx, core+"/pods"+filter, &s.pods) != nil {
		return errors.New("lab inventory unavailable")
	}
	for i := range s.sets.Items {
		s.sets.Items[i].Kind = "ReplicaSet"
	}
	for i := range s.pods.Items {
		s.pods.Items[i].Kind = "Pod"
	}
	return nil
}

func (c Client) Read(ctx context.Context) ([]Sample, error) {
	var s snapshot
	return read(func(dst any, args ...string) error {
		switch v := dst.(type) {
		case *matrix:
			return c.get(ctx, args[1], v)
		case *inventory:
			if err := c.inventory(ctx, &s); err != nil {
				return err
			}
			v.Items = append([]resource{s.deployment}, s.sets.Items...)
			v.Items = append(v.Items, s.pods.Items...)
			return nil
		}
		return invalid
	})
}

func (c Client) check(ctx context.Context) (snapshot, error) {
	var s snapshot
	if err := c.get(ctx, pdb, &s.budget); err != nil {
		return s, errors.New("pdb_unavailable")
	}
	if err := c.inventory(ctx, &s); err != nil {
		return s, err
	}
	if c.get(ctx, proxy+url.QueryEscape(selector), &s.metrics) != nil || !s.metrics.valid() {
		return s, invalid
	}
	return s, nil
}
