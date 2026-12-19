<?php

declare(strict_types=1);

namespace Core\Infrastructure\Http;

use App\Core\Infrastructure\Http\LoginEventSender;
use Illuminate\Foundation\Http\Middleware\InvokeDeferredCallbacks;
use Illuminate\Http\Client\Request;
use Illuminate\Http\Request as HttpRequest;
use Illuminate\Http\Response;
use Illuminate\Support\Facades\Http;
use Keepsuit\LaravelOpenTelemetry\Instrumentation\Support\Http\Client\GuzzleTraceMiddleware;
use Keepsuit\LaravelOpenTelemetry\Tracer;
use OpenTelemetry\API\Trace\Span;
use OpenTelemetry\API\Trace\SpanContext;
use OpenTelemetry\API\Trace\Propagation\TraceContextPropagator;
use OpenTelemetry\API\Trace\TraceFlags;
use OpenTelemetry\Context\Context;
use OpenTelemetry\SDK\Trace\TracerProvider;
use PHPUnit\Framework\Attributes\TestDox;
use Psr\Log\LoggerInterface;
use Ramsey\Uuid\Uuid;
use Tests\AppTestCase;

use function Illuminate\Support\defer;

final class LoginEventSenderTest extends AppTestCase
{
    /** @var array<string> */
    protected array $connectionsToTransact = [];

    #[TestDox('Отправитель формирует событие по контракту')]
    public function testSend(): void
    {
        Http::fake(['http://user-login-metrics:8080/*' => Http::response(null, 202)]);
        $id = '019a0000-0000-7000-8000-000000000001';
        $this->service(LoginEventSender::class)->send($id, 'auth', 'login_mode_determined', 'credentials');

        Http::assertNothingSent();
        defer()->invoke();
        Http::assertSentCount(1);
        Http::assertSent(static fn(Request $request): bool =>
            $request->method() === 'POST'
            && Uuid::isValid($request['event_id'])
            && $request['correlation_id'] === $id
            && preg_match('/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$/', $request['occurred_at']) === 1
            && $request['source'] === 'auth'
            && $request['type'] === 'login_mode_determined'
            && $request['mode'] === 'credentials');
    }

    #[TestDox('Неуспешный ответ сборщика логируется без повторной отправки')]
    public function testFailure(): void
    {
        Http::fake(['http://user-login-metrics:8080/*' => Http::response(['error' => 'overloaded'], 503)]);
        $logger = $this->createMock(LoggerInterface::class);
        $logger->expects($this->once())->method('warning');
        $this->instance(LoggerInterface::class, $logger);
        $this->service(LoginEventSender::class)->send('example', 'mis', 'login_started');

        Http::assertNothingSent();
        defer()->invoke();
        Http::assertSentCount(1);
    }

    #[TestDox('Ошибка соединения диагностируется без раскрытия её сообщения')]
    public function testConnectionFailureIsLogged(): void
    {
        Http::fake(['http://user-login-metrics:8080/*' => Http::failedConnection()]);
        $logger = $this->createMock(LoggerInterface::class);
        $logger->expects($this->once())->method('warning')->with(
            'Не удалось отправить событие входа сборщику метрик',
            ['type' => 'login_started'],
        );
        $this->instance(LoggerInterface::class, $logger);

        $this->service(LoginEventSender::class)->send('example', 'mis', 'login_started');
        defer()->invoke();

        Http::assertSentCount(1);
    }

    #[TestDox('Отложенная отправка выполняется и после ответа с ошибкой')]
    public function testDeferredEventAfterErrorResponse(): void
    {
        Http::fake(['http://user-login-metrics:8080/*' => Http::response(null, 202)]);
        $this->service(LoginEventSender::class)->send('example', 'mis', 'login_failed');
        Http::assertNothingSent();

        $this->service(InvokeDeferredCallbacks::class)->terminate(HttpRequest::create('/'), new Response('', 403));

        Http::assertSentCount(1);
    }

    #[TestDox('Отложенная отправка восстанавливает контекст события и возвращает прежний контекст')]
    public function testDeferredEventRestoresTraceContext(): void
    {
        $traceId = '1234567890abcdef1234567890abcdef';
        $spanId = '1234567890abcdef';
        $span = Span::wrap(SpanContext::create($traceId, $spanId, TraceFlags::SAMPLED));
        $observedTraceId = null;
        $observedSpanId = null;
        Http::fake(static function () use (&$observedTraceId, &$observedSpanId) {
            $context = Span::getCurrent()->getContext();
            $observedTraceId = $context->getTraceId();
            $observedSpanId = $context->getSpanId();

            return Http::response(null, 202);
        });

        $scope = $span->activate();
        try {
            $this->service(LoginEventSender::class)->send('example', 'mis', 'login_started');
        } finally {
            $scope->detach();
        }

        $previousContext = Context::getCurrent();
        defer()->invoke();

        self::assertSame($traceId, $observedTraceId);
        self::assertSame($spanId, $observedSpanId);
        self::assertSame($previousContext, Context::getCurrent());
        Http::assertSentCount(1);
    }

    #[TestDox('Инструментированный HTTP-клиент передаёт контекст отложенного события')]
    public function testDeferredEventPropagatesTraceparent(): void
    {
        $traceId = '1234567890abcdef1234567890abcdef';
        $spanId = '1234567890abcdef';
        $provider = new TracerProvider();
        $this->instance(Tracer::class, new Tracer(
            $provider->getTracer('login-event-test'),
            TraceContextPropagator::getInstance(),
        ));
        Http::globalMiddleware(GuzzleTraceMiddleware::make());
        Http::fake(['http://user-login-metrics:8080/*' => Http::response(null, 202)]);

        $scope = Span::wrap(SpanContext::create($traceId, $spanId, TraceFlags::SAMPLED))->activate();
        try {
            $this->service(LoginEventSender::class)->send('example', 'mis', 'login_started');
        } finally {
            $scope->detach();
        }

        defer()->invoke();

        Http::assertSent(static function (Request $request) use ($traceId, $spanId): bool {
            $headers = $request->header('traceparent');
            if (count($headers) !== 1) {
                return false;
            }

            return preg_match('/^00-' . $traceId . '-([0-9a-f]{16})-01$/', $headers[0], $matches) === 1
                && $matches[1] !== $spanId
                && $matches[1] !== '0000000000000000';
        });
        Http::assertSentCount(1);
    }
}
