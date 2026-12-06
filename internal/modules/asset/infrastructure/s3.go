package infrastructure

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// S3 signs requests for the private object store.
type S3 struct {
	Endpoint       *url.URL
	Bucket, Region string
	Credentials    aws.Credentials
	PathStyle      bool
	Client         *http.Client
}

func (s S3) request(ctx context.Context, method, key, mime string, data []byte) (_ io.ReadCloser, err error) {
	ctx, span := otel.Tracer("teamup.providers").Start(ctx, "s3."+method, trace.WithSpanKind(trace.SpanKindClient))
	defer func() {
		if err != nil {
			span.SetStatus(codes.Error, "object_storage_failed")
		}
		span.End()
	}()
	u := *s.Endpoint
	if s.PathStyle {
		u.Path = strings.TrimRight(u.Path, "/") + "/" + s.Bucket + "/" + key
	} else {
		u.Host = s.Bucket + "." + u.Host
		u.Path = strings.TrimRight(u.Path, "/") + "/" + key
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if mime != "" {
		req.Header.Set("Content-Type", mime)
	}
	hash := sha256.Sum256(data)
	payloadHash := hex.EncodeToString(hash[:])
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	if err := v4.NewSigner().SignHTTP(ctx, s.Credentials, req, payloadHash, "s3", s.Region, time.Now(), func(o *v4.SignerOptions) { o.DisableURIPathEscaping = true }); err != nil {
		return nil, err
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp.Body, nil
	}
	resp.Body.Close()
	if resp.StatusCode == 404 && method == http.MethodDelete {
		return io.NopCloser(bytes.NewReader(nil)), nil
	}
	return nil, errors.New("object storage rejected request")
}

func (s S3) Put(ctx context.Context, key, mime string, data []byte) error {
	body, err := s.request(ctx, http.MethodPut, key, mime, data)
	if err != nil {
		return err
	}
	return body.Close()
}

func (s S3) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	return s.request(ctx, http.MethodGet, key, "", nil)
}

func (s S3) Delete(ctx context.Context, key string) error {
	body, err := s.request(ctx, http.MethodDelete, key, "", nil)
	if err != nil {
		return err
	}
	return body.Close()
}
