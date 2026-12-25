<?php

declare(strict_types=1);

namespace Tests\Suite\Site\Presentation\Http\Controller;

use Illuminate\Http\Client\Request;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Log;
use Override;
use PHPUnit\Framework\Attributes\TestDox;
use Ramsey\Uuid\Uuid;
use Tests\AppTestCase;

final class SiteControllerTest extends AppTestCase
{
    /** @var array<string> */
    #[Override]
    protected array $connectionsToTransact = [];

    #[TestDox('Новая цепочка отправляет начало и передаёт correlation_id в Auth')]
    public function testIndexWithoutCode(): void
    {
        $this->withoutExceptionHandling();
        Http::fake(['http://user-login-metrics:8080/*' => Http::response(null, 202)]);
        $response = $this->get('/');
        $response->assertRedirect();

        $location = $response->headers->get('Location');
        self::assertIsString($location);
        parse_str((string) parse_url($location, PHP_URL_QUERY), $query);
        self::assertIsString($query['correlation_id']);
        self::assertTrue(Uuid::isValid($query['correlation_id']));
        self::assertStringStartsWith('/oauth2/auth?', $location);
        self::assertSame($query['correlation_id'], Log::sharedContext()['correlationId']);
        Http::assertSent(static fn(Request $request): bool =>
            $request->url() === 'http://user-login-metrics:8080/metrics/b/user-login/events'
            && $request['type'] === 'login_started'
            && $request['source'] === 'mis'
            && $request['correlation_id'] === $query['correlation_id']
            && $request->header('X-Correlation-Id') === [$query['correlation_id']]);
    }

    #[TestDox('Новая попытка входа получает собственный идентификатор даже при наличии заголовка')]
    public function testIndexWithCorrelationIdFromHeader(): void
    {
        Http::fake(['http://user-login-metrics:8080/*' => Http::response(null, 202)]);
        $id = '019a0000-0000-7000-8000-000000000001';

        $response = $this->get('/', ['X-Correlation-Id' => $id]);
        $newId = Log::sharedContext()['correlationId'];
        self::assertIsString($newId);
        self::assertTrue(Uuid::isValid($newId));
        self::assertNotSame($id, $newId);
        $response->assertRedirect('/oauth2/auth?correlation_id=' . $newId);
        Http::assertSent(static fn(Request $request): bool =>
            $request['type'] === 'login_started'
            && $request['source'] === 'mis'
            && $request['correlation_id'] === $newId);
    }

    #[TestDox('Callback сохраняет сессию, а следующий запрос учитывает успех')]
    public function testLoginAndProtectedPage(): void
    {
        Http::fake([
            'http://auth/oauth2/check_code' => Http::response(['status' => 'ok']),
            'http://user-login-metrics:8080/*' => Http::response(null, 202),
        ]);
        $id = '019a0000-0000-7000-8000-000000000001';
        $this->get('/?code=123&correlation_id=' . $id)->assertRedirect('/?correlation_id=' . $id);
        Http::assertSentCount(1);
        $this->get('/?correlation_id=' . $id)->assertOk()->assertSeeText('Авторизация успешна');
        Http::assertSent(static fn(Request $request): bool =>
            $request->url() === 'http://user-login-metrics:8080/metrics/b/user-login/events'
            && $request['type'] === 'login_succeeded'
            && $request['source'] === 'mis'
            && $request['correlation_id'] === $id);
        $this->get('/?correlation_id=' . $id)->assertOk()->assertSeeText('Авторизация успешна');
        Http::assertSentCount(2);
    }

    #[TestDox('Callback и завершение входа используют идентификатор из заголовка')]
    public function testLoginWithCorrelationIdFromHeader(): void
    {
        Http::fake([
            'http://auth/oauth2/check_code' => Http::response(['status' => 'ok']),
            'http://user-login-metrics:8080/*' => Http::response(null, 202),
        ]);
        $id = '019a0000-0000-7000-8000-000000000001';
        $headers = ['X-Correlation-Id' => $id];

        $this->get('/?code=123', $headers)->assertRedirect('/?correlation_id=' . $id);
        Http::assertSent(static fn(Request $request): bool =>
            $request->url() === 'http://auth/oauth2/check_code'
            && $request->header('X-Correlation-Id') === [$id]);

        $this->get('/', $headers)->assertOk()->assertSeeText('Авторизация успешна');
        Http::assertSent(static fn(Request $request): bool =>
            $request->url() === 'http://user-login-metrics:8080/metrics/b/user-login/events'
            && $request['type'] === 'login_succeeded'
            && $request['source'] === 'mis'
            && $request['correlation_id'] === $id);
    }

    #[TestDox('Ошибка проверки кода возвращает 403 без события успеха')]
    public function testIndexWithFailedCheck(): void
    {
        Http::fake(['http://auth/oauth2/check_code' => Http::response(['status' => 'error'])]);
        $this->get('/?code=123')->assertForbidden()->assertSeeText('Error');
        Http::assertSentCount(1);
    }

    #[TestDox('Недоступность сборщика не препятствует перенаправлению на вход')]
    public function testMetricsUnavailable(): void
    {
        Http::fake(['http://user-login-metrics:8080/*' => Http::failedConnection()]);
        $this->get('/')->assertRedirect();
        Http::assertSentCount(1);
    }

    #[TestDox('Независимые цепочки получают разные correlation_id')]
    public function testIndependentAttempts(): void
    {
        Http::fake(['http://user-login-metrics:8080/*' => Http::response(null, 202)]);
        $first = $this->get('/')->headers->get('Location');
        $second = $this->get('/')->headers->get('Location');

        self::assertIsString($first);
        self::assertIsString($second);
        self::assertNotSame($first, $second);
        Http::assertSentCount(2);
    }

    #[TestDox('Выход завершает сессию и позволяет начать новый вход')]
    public function testLogout(): void
    {
        Http::fake(['http://user-login-metrics:8080/*' => Http::response(null, 202)]);
        $this->withSession([
            'site_authenticated' => true,
            'login_pending' => ['previous' => true],
        ]);
        $this->get('/')->assertOk()->assertSeeHtml('href="/logout"')->assertSeeText('Выйти');
        $this->get('/logout')
            ->assertRedirect('/')
            ->assertSessionMissing('site_authenticated')
            ->assertSessionMissing('login_pending');

        $location = $this->get('/')->headers->get('Location');
        self::assertIsString($location);
        self::assertStringStartsWith('/oauth2/auth?correlation_id=', $location);
        Http::assertSentCount(1);
    }
}
