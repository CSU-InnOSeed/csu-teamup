package platform

import (
	"context"
	"crypto/tls"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdk "go.opentelemetry.io/otel/sdk/trace"
)

func Telemetry(ctx context.Context, cfg TraceConfig) (func(context.Context) error, error) {
	opts := []sdk.TracerProviderOption{sdk.WithResource(resource.NewSchemaless(attribute.String("service.name", "csu-teamup")))}
	if cfg.Enabled {
		out, err := otlptracehttp.New(ctx,
			otlptracehttp.WithEndpointURL(cfg.Endpoint),
			otlptracehttp.WithHeaders(cfg.Headers),
			otlptracehttp.WithTimeout(10*time.Second),
			otlptracehttp.WithCompression(otlptracehttp.NoCompression),
			otlptracehttp.WithTLSClientConfig(&tls.Config{}),
		)
		if err != nil {
			return nil, err
		}
		opts = append(opts, sdk.WithBatcher(out))
	}
	provider := sdk.NewTracerProvider(opts...)
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	return provider.Shutdown, nil
}
