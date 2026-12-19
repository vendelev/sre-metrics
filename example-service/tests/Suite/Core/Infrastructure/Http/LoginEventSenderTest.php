<?php

declare(strict_types=1);

namespace Core\Infrastructure\Http;

use App\Core\Infrastructure\Http\LoginEventSender;
use Illuminate\Foundation\Http\Middleware\InvokeDeferredCallbacks;
use Illuminate\Http\Client\Request;
use Illuminate\Http\Request as HttpRequest;
use Illuminate\Http\Response;
use Illuminate\Support\Facades\Http;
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

    #[TestDox('Отложенная отправка выполняется и после ответа с ошибкой')]
    public function testDeferredEventAfterErrorResponse(): void
    {
        Http::fake(['http://user-login-metrics:8080/*' => Http::response(null, 202)]);
        $this->service(LoginEventSender::class)->send('example', 'mis', 'login_failed');
        Http::assertNothingSent();

        $this->service(InvokeDeferredCallbacks::class)->terminate(HttpRequest::create('/'), new Response('', 403));

        Http::assertSentCount(1);
    }
}
