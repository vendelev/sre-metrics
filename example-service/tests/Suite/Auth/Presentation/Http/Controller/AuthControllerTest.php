<?php

declare(strict_types=1);

namespace Tests\Suite\Auth\Presentation\Http\Controller;

use Illuminate\Http\Client\Request;
use Illuminate\Support\Facades\Http;
use PHPUnit\Framework\Attributes\TestDox;
use Tests\AppTestCase;

final class AuthControllerTest extends AppTestCase
{
    /** @var array<string> */
    protected array $connectionsToTransact = [];

    #[TestDox('Форма входа отправляет логин и пароль методом POST')]
    public function testAuth(): void
    {
        $response = $this->get('/oauth2/auth?correlation_id=123');

        $response->assertOk();
        $response->assertHeader('Content-Type', 'text/html; charset=utf-8');
        $response->assertSee('action="/oauth2/index" method="post"', false);
        $response->assertSee('name="login"', false);
        $response->assertSee('name="password" type="password"', false);
        $response->assertSee('name="correlation_id" value="123"', false);
        $response->assertSeeText('Отправить');
    }

    #[TestDox('Отправка формы перенаправляет на главную с меткой времени')]
    public function testIndex(): void
    {
        Http::fake(['http://user-login-metrics:8080/*' => Http::response(null, 202)]);
        $id = '019a0000-0000-7000-8000-000000000001';
        $before = microtime(true);
        $response = $this->post('/oauth2/index', [
            'login' => 'example',
            'password' => 'example',
            'correlation_id' => $id,
        ]);
        $after = microtime(true);

        $response->assertStatus(302);
        $location = $response->headers->get('Location');
        self::assertIsString($location);
        parse_str((string) parse_url($location, PHP_URL_QUERY), $query);
        self::assertIsString($query['code']);
        self::assertMatchesRegularExpression('/^\d+\.\d{6}$/', $query['code']);
        self::assertSame($id, $query['correlation_id']);
        $timestamp = (float) $query['code'];
        self::assertGreaterThanOrEqual($before - 0.000001, $timestamp);
        self::assertLessThanOrEqual($after + 0.000001, $timestamp);
        Http::assertSent(static fn(Request $request): bool =>
            $request['type'] === 'login_mode_determined'
            && $request['source'] === 'auth'
            && $request['mode'] === 'credentials'
            && $request['correlation_id'] === $id);
    }

    #[TestDox('Учебная проверка любого кода возвращает status ok')]
    public function testCheckCode(): void
    {
        $this->postJson('/oauth2/check_code', ['code' => '123'])
            ->assertOk()
            ->assertExactJson(['status' => 'ok']);
        $this->postJson('/oauth2/check_code')->assertOk()->assertExactJson(['status' => 'ok']);
    }

    #[TestDox('Идентификатор безопасно отображается в скрытом поле')]
    public function testAuthEscapesCorrelationId(): void
    {
        $this->get('/oauth2/auth?correlation_id=%22%3E%3Cscript%3E')
            ->assertOk()
            ->assertSee('value="&quot;&gt;&lt;script&gt;"', false)
            ->assertDontSee('<script>', false);
    }
}
