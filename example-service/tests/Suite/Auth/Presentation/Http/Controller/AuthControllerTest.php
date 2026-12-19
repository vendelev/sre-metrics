<?php

declare(strict_types=1);

namespace Tests\Suite\Auth\Presentation\Http\Controller;

use PHPUnit\Framework\Attributes\TestDox;
use Tests\AppTestCase;

final class AuthControllerTest extends AppTestCase
{
    /** @var array<string> */
    protected array $connectionsToTransact = [];

    #[TestDox('Форма входа отправляет логин и пароль методом POST')]
    public function testAuth(): void
    {
        $response = $this->get('/oauth2/auth');

        $response->assertOk();
        $response->assertHeader('Content-Type', 'text/html; charset=utf-8');
        $response->assertSee('action="/oauth2/index" method="post"', false);
        $response->assertSee('name="login"', false);
        $response->assertSee('name="password" type="password"', false);
        $response->assertSeeText('Отправить');
    }

    #[TestDox('Отправка формы перенаправляет на главную с меткой времени')]
    public function testIndex(): void
    {
        $before = microtime(true);
        $response = $this->post('/oauth2/index', ['login' => 'example', 'password' => 'example']);
        $after = microtime(true);

        $response->assertStatus(302);
        $location = $response->headers->get('Location');
        self::assertIsString($location);
        self::assertMatchesRegularExpression('/^\/\?code=(\d+\.\d{6})$/', $location);
        $timestamp = (float) substr($location, strlen('/?code='));
        self::assertGreaterThanOrEqual($before - 0.000001, $timestamp);
        self::assertLessThanOrEqual($after + 0.000001, $timestamp);
    }

    #[TestDox('Учебная проверка любого кода возвращает status ok')]
    public function testCheckCode(): void
    {
        $this->postJson('/oauth2/check_code', ['code' => '123'])
            ->assertOk()
            ->assertExactJson(['status' => 'ok']);
        $this->postJson('/oauth2/check_code')->assertOk()->assertExactJson(['status' => 'ok']);
    }
}
