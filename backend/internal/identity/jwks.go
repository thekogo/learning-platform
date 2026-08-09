package identity

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"sync"
	"time"
)

// A KeySet fetches and caches the authorization server's public keys.
//
// Keys are fetched lazily and cached. A token naming an unknown `kid` forces
// one refetch, rate-limited so that a stream of bogus tokens cannot be turned
// into a stream of outbound requests. This is the only network dependency in
// the request path, and it is deliberately small: swapping the authorization
// server means changing JWKS_URL, nothing else.
type KeySet struct {
	url    string
	client *http.Client

	// minRefreshInterval bounds how often an unknown kid may trigger a fetch.
	minRefreshInterval time.Duration
	// maxAge forces a periodic refresh even when every kid is known, so that
	// rotated-out keys eventually stop being accepted.
	maxAge time.Duration

	mu          sync.Mutex
	keys        map[string]crypto.PublicKey
	fetchedAt   time.Time
	lastAttempt time.Time
}

// NewKeySet returns a KeySet reading from url. It performs no I/O.
func NewKeySet(url string, client *http.Client) *KeySet {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	return &KeySet{
		url:                url,
		client:             client,
		minRefreshInterval: 30 * time.Second,
		maxAge:             10 * time.Minute,
	}
}

// ErrUnknownKey reports a `kid` the authorization server does not publish.
var ErrUnknownKey = errors.New("no public key for that key id")

// Key returns the public key for kid, refetching the key set if the kid is
// unknown or the cache is stale.
func (k *KeySet) Key(ctx context.Context, kid string) (crypto.PublicKey, error) {
	k.mu.Lock()
	key, ok := k.keys[kid]
	fresh := time.Since(k.fetchedAt) < k.maxAge
	canRefetch := time.Since(k.lastAttempt) >= k.minRefreshInterval
	k.mu.Unlock()

	if ok && fresh {
		return key, nil
	}
	if !canRefetch {
		if ok {
			return key, nil
		}
		return nil, ErrUnknownKey
	}
	if err := k.refresh(ctx); err != nil {
		if ok {
			return key, nil // serve the stale key rather than fail closed on a blip
		}
		return nil, err
	}

	k.mu.Lock()
	defer k.mu.Unlock()
	if key, ok := k.keys[kid]; ok {
		return key, nil
	}
	return nil, ErrUnknownKey
}

func (k *KeySet) refresh(ctx context.Context) error {
	k.mu.Lock()
	k.lastAttempt = time.Now()
	k.mu.Unlock()

	if k.url == "" {
		return errors.New("JWKS_URL is not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, k.url, nil)
	if err != nil {
		return err
	}
	resp, err := k.client.Do(req)
	if err != nil {
		return fmt.Errorf("fetching JWKS: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetching JWKS: unexpected status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("reading JWKS: %w", err)
	}
	keys, err := parseJWKS(body)
	if err != nil {
		return err
	}

	k.mu.Lock()
	defer k.mu.Unlock()
	k.keys = keys
	k.fetchedAt = time.Now()
	return nil
}

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

func parseJWKS(body []byte) (map[string]crypto.PublicKey, error) {
	var doc struct {
		Keys []jwk `json:"keys"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("parsing JWKS: %w", err)
	}
	out := make(map[string]crypto.PublicKey, len(doc.Keys))
	for _, key := range doc.Keys {
		if key.Use != "" && key.Use != "sig" {
			continue
		}
		pub, err := key.publicKey()
		if err != nil {
			continue // one unusable key must not poison the whole set
		}
		out[key.Kid] = pub
	}
	if len(out) == 0 {
		return nil, errors.New("JWKS contained no usable signing keys")
	}
	return out, nil
}

func (j jwk) publicKey() (crypto.PublicKey, error) {
	switch j.Kty {
	case "RSA":
		n, err := b64uint(j.N)
		if err != nil {
			return nil, err
		}
		e, err := b64uint(j.E)
		if err != nil {
			return nil, err
		}
		if !e.IsInt64() || e.Int64() > 1<<31 {
			return nil, errors.New("implausible RSA exponent")
		}
		return &rsa.PublicKey{N: n, E: int(e.Int64())}, nil
	case "EC":
		var curve elliptic.Curve
		switch j.Crv {
		case "P-256":
			curve = elliptic.P256()
		case "P-384":
			curve = elliptic.P384()
		case "P-521":
			curve = elliptic.P521()
		default:
			return nil, fmt.Errorf("unsupported curve %q", j.Crv)
		}
		x, err := b64uint(j.X)
		if err != nil {
			return nil, err
		}
		y, err := b64uint(j.Y)
		if err != nil {
			return nil, err
		}
		return &ecdsa.PublicKey{Curve: curve, X: x, Y: y}, nil
	default:
		return nil, fmt.Errorf("unsupported key type %q", j.Kty)
	}
}

func b64uint(s string) (*big.Int, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("decoding JWK field: %w", err)
	}
	return new(big.Int).SetBytes(raw), nil
}
