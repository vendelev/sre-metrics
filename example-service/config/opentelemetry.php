<?php

declare(strict_types=1);

use Keepsuit\LaravelOpenTelemetry\Instrumentation;
use Keepsuit\LaravelOpenTelemetry\Support\ResourceAttributesParser;
use OpenTelemetry\SDK\Common\Configuration\Variables;

// Стандартный OTEL_TRACES_SAMPLER приходит из оркестратора; Keepsuit использует свои имена.
$standardSampler = (string) env(Variables::OTEL_TRACES_SAMPLER, '');
$parentBased = $standardSampler === '' || str_starts_with($standardSampler, 'parentbased_');
$samplerType = str_starts_with($standardSampler, 'parentbased_')
    ? substr($standardSampler, strlen('parentbased_'))
    : $standardSampler;
// Keepsuit использует null-driver там, где стандартный SDK принимает none.
$exporters = [];
foreach (
    [
        Variables::OTEL_TRACES_EXPORTER => 'otlp',
        Variables::OTEL_METRICS_EXPORTER => 'null',
        Variables::OTEL_LOGS_EXPORTER => 'null',
    ] as $variable => $default
) {
    $value = (string) env($variable, $default);
    $exporters[$variable] = $value === 'none' ? 'null' : $value;
}

return [
    'disabled' => ! filter_var(env('OTEL_ENABLED', true), FILTER_VALIDATE_BOOLEAN)
        || filter_var(env(Variables::OTEL_SDK_DISABLED, false), FILTER_VALIDATE_BOOLEAN),

    'service_name' => env(Variables::OTEL_SERVICE_NAME, 'example-service'),

    // Namespace стенда приходит из оркестратора как стандартные Resource-атрибуты.
    'resource_attributes' => ResourceAttributesParser::parse((string) env(Variables::OTEL_RESOURCE_ATTRIBUTES, '')),

    'propagators' => env(Variables::OTEL_PROPAGATORS, 'tracecontext'),

    'metrics' => [
        'exporter' => $exporters[Variables::OTEL_METRICS_EXPORTER],
    ],

    'traces' => [
        'exporter' => $exporters[Variables::OTEL_TRACES_EXPORTER],
        'sampler' => [
            'parent' => filter_var(env('OTEL_TRACES_SAMPLER_PARENT', $parentBased), FILTER_VALIDATE_BOOLEAN),
            'type' => env('OTEL_TRACES_SAMPLER_TYPE', $samplerType !== '' ? $samplerType : 'always_on'),
            'args' => [
                'ratio' => (float) env(
                    'OTEL_TRACES_SAMPLER_TRACEIDRATIO_RATIO',
                    env(Variables::OTEL_TRACES_SAMPLER_ARG, 0.05),
                ),
            ],
        ],
        'processors' => [],
    ],

    'logs' => [
        'exporter' => $exporters[Variables::OTEL_LOGS_EXPORTER],
        'inject_trace_id' => true,
        'trace_id_field' => 'traceid',
        'processors' => [],
    ],

    'exporters' => [
        'otlp' => [
            'driver' => 'otlp',
            'endpoint' => env(Variables::OTEL_EXPORTER_OTLP_ENDPOINT, 'http://sptr-otel-collector:4318'),
            'protocol' => env(Variables::OTEL_EXPORTER_OTLP_PROTOCOL, 'http/protobuf'),
            'max_retries' => env('OTEL_EXPORTER_OTLP_MAX_RETRIES', 3),
            'traces_timeout' => env(
                Variables::OTEL_EXPORTER_OTLP_TRACES_TIMEOUT,
                env(Variables::OTEL_EXPORTER_OTLP_TIMEOUT, 10000),
            ),
            'traces_headers' => (string) env(
                Variables::OTEL_EXPORTER_OTLP_TRACES_HEADERS,
                env(Variables::OTEL_EXPORTER_OTLP_HEADERS, ''),
            ),
            'traces_protocol' => env(Variables::OTEL_EXPORTER_OTLP_TRACES_PROTOCOL),
            'metrics_timeout' => env(
                Variables::OTEL_EXPORTER_OTLP_METRICS_TIMEOUT,
                env(Variables::OTEL_EXPORTER_OTLP_TIMEOUT, 10000),
            ),
            'metrics_headers' => (string) env(
                Variables::OTEL_EXPORTER_OTLP_METRICS_HEADERS,
                env(Variables::OTEL_EXPORTER_OTLP_HEADERS, ''),
            ),
            'metrics_protocol' => env(Variables::OTEL_EXPORTER_OTLP_METRICS_PROTOCOL),
            'metrics_temporality' => env(Variables::OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE),
            'logs_timeout' => env(
                Variables::OTEL_EXPORTER_OTLP_LOGS_TIMEOUT,
                env(Variables::OTEL_EXPORTER_OTLP_TIMEOUT, 10000),
            ),
            'logs_headers' => (string) env(
                Variables::OTEL_EXPORTER_OTLP_LOGS_HEADERS,
                env(Variables::OTEL_EXPORTER_OTLP_HEADERS, ''),
            ),
            'logs_protocol' => env(Variables::OTEL_EXPORTER_OTLP_LOGS_PROTOCOL),
        ],
    ],

    'instrumentation' => [
        Instrumentation\HttpServerInstrumentation::class => [
            'enabled' => env('OTEL_INSTRUMENTATION_HTTP_SERVER', true),
            'excluded_paths' => [
                '/service/b/healthcheck',
            ],
            'excluded_methods' => [
                'OPTIONS',
                'HEAD',
            ],
            'allowed_headers' => [
                'content-type',
                'accept',
                'x-request-id',
                'x-trace-id',
            ],
            'sensitive_headers' => [
                'authorization',
                'cookie',
            ],
        ],
        Instrumentation\HttpClientInstrumentation::class => [
            'enabled' => env('OTEL_INSTRUMENTATION_HTTP_CLIENT', true),
            'manual' => false,
            'allowed_headers' => [
                'content-type',
                'accept',
                'x-request-id',
                'x-trace-id',
            ],
            'sensitive_headers' => [
                'authorization',
                'cookie',
            ],
        ],
        Instrumentation\QueryInstrumentation::class => env('OTEL_INSTRUMENTATION_QUERY', true),
        Instrumentation\RedisInstrumentation::class => env('OTEL_INSTRUMENTATION_REDIS', true),
        Instrumentation\QueueInstrumentation::class => env('OTEL_INSTRUMENTATION_QUEUE', true),
        Instrumentation\CacheInstrumentation::class => env('OTEL_INSTRUMENTATION_CACHE', true),
        Instrumentation\EventInstrumentation::class => [
            'enabled' => env('OTEL_INSTRUMENTATION_EVENT', true),
            'ignored' => [],
        ],
        Instrumentation\ViewInstrumentation::class => env('OTEL_INSTRUMENTATION_VIEW', true),
        Instrumentation\LivewireInstrumentation::class => env('OTEL_INSTRUMENTATION_LIVEWIRE', true),
        Instrumentation\ConsoleInstrumentation::class => [
            'enabled' => env('OTEL_INSTRUMENTATION_CONSOLE', false),
            'excluded' => [],
        ],
    ],
];
