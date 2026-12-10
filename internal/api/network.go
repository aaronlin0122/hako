package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aaronlin0122/hako/internal/publicnet"
)

// Network is the public address and its HTTPS certificate.
type Network struct {
	Host        string     `json:"host" doc:"The public host name, e.g. the router's DDNS name; empty while none is set"`
	ListenError string     `json:"listenError" doc:"Why the HTTPS port is not open; empty when it is"`
	CertExpires *time.Time `json:"certExpires,omitempty"`
	CertIssuer  string     `json:"certIssuer"`
	LastError   string     `json:"lastError" doc:"The latest failure to get a certificate"`
	LastErrorAt *time.Time `json:"lastErrorAt,omitempty"`
}

type networkOutput struct {
	Body Network
}

type setNetworkInput struct {
	Body struct {
		Host string `json:"host" maxLength:"253" doc:"Host name only, no scheme or path; empty turns the public address off"`
	}
}

// NetworkCheck is what a connection test found.
type NetworkCheck struct {
	Addresses    []string `json:"addresses" doc:"What the host name resolves to"`
	ResolveError string   `json:"resolveError"`
	Reached      bool     `json:"reached" doc:"A TLS connection with a valid certificate succeeded from this computer"`
	ConnectError string   `json:"connectError"`
}

type networkCheckOutput struct {
	Body NetworkCheck
}

func (s *server) network(ctx context.Context) Network {
	st := s.deps.Public.Status(ctx)
	n := Network{Host: st.Host, ListenError: st.ListenError, CertIssuer: st.CertIssuer, LastError: st.LastError}
	if !st.CertExpires.IsZero() {
		n.CertExpires = &st.CertExpires
	}
	if !st.LastErrorAt.IsZero() {
		n.LastErrorAt = &st.LastErrorAt
	}
	return n
}

// publicURL is the address friends use, or "" while there is none.
func (s *server) publicURL() string {
	if s.deps.Public == nil || s.deps.Public.Host() == "" {
		return ""
	}
	return "https://" + s.deps.Public.Host()
}

func (s *server) registerNetwork() {
	admin := huma.Middlewares{s.requireAdmin}
	tags := []string{"admin"}

	huma.Register(s.api, huma.Operation{
		OperationID: "getNetwork",
		Method:      http.MethodGet,
		Path:        "/admin/network",
		Summary:     "The public address and its HTTPS certificate",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*networkOutput, error) {
		return &networkOutput{Body: s.network(ctx)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "setNetwork",
		Method:      http.MethodPut,
		Path:        "/admin/network",
		Summary:     "Change the public host name; a certificate is requested in the background",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, in *setNetworkInput) (*networkOutput, error) {
		if err := s.deps.Public.SetHost(ctx, in.Body.Host); err != nil {
			if errors.Is(err, publicnet.ErrInvalidHost) {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			return nil, toHTTP(err)
		}
		return &networkOutput{Body: s.network(ctx)}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "testNetwork",
		Method:      http.MethodPost,
		Path:        "/admin/network/test",
		Summary:     "Resolve the public name and connect to it from this computer",
		Tags:        tags,
		Middlewares: admin,
	}, func(ctx context.Context, _ *struct{}) (*networkCheckOutput, error) {
		c := s.deps.Public.Test(ctx)
		out := &networkCheckOutput{Body: NetworkCheck{Addresses: c.Addresses, ResolveError: c.ResolveError,
			Reached: c.Reached, ConnectError: c.ConnectError}}
		if out.Body.Addresses == nil {
			out.Body.Addresses = []string{}
		}
		return out, nil
	})
}
