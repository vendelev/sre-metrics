<?php

declare(strict_types=1);

namespace Tests\Suite\Site\Presentation\Http\Controller;

use Illuminate\Http\Client\Request;
use Illuminate\Support\Facades\Http;
use PHPUnit\Framework\Attributes\TestDox;
use Tests\AppTestCase;

final class SiteControllerTest extends AppTestCase
{
    /** @var array<string> */
    protected array $connectionsToTransact = [];

    #[TestDox('Главная страница без code перенаправляет на форму входа')]
    public function testIndexWithoutCode(): void
    {
        Http::fake();
        $this->get('/')->assertRedirect('/oauth2/auth');
        Http::assertNothingSent();
    }

    #[TestDox('Главная страница с code возвращает HTML с текстом OK')]
    public function testIndex(): void
    {
        Http::fake(['http://auth/oauth2/check_code' => Http::response(['status' => 'ok'])]);
        $response = $this->get('/?code=123');

        $response->assertOk();
        $response->assertHeader('Content-Type', 'text/html; charset=utf-8');
        $response->assertSeeText('OK');
        Http::assertSent(static fn(Request $request): bool =>
            $request->url() === 'http://auth/oauth2/check_code'
            && $request->method() === 'POST'
            && $request['code'] === '123');
    }

    #[TestDox('Пустой code считается присутствующим')]
    public function testIndexWithEmptyCode(): void
    {
        Http::fake(['http://auth/oauth2/check_code' => Http::response(['status' => 'ok'])]);
        $this->get('/?code=')->assertOk()->assertSeeText('OK');
    }

    #[TestDox('Отказ проверки и недоступность Auth возвращают 403')]
    public function testIndexWithFailedCheck(): void
    {
        foreach (
            [
                Http::response(['status' => 'error']),
                Http::response(['status' => 'ok'], 500),
                Http::response('not json'),
                Http::failedConnection(),
            ] as $result
        ) {
            Http::fake(['http://auth/oauth2/check_code' => $result]);
            $this->get('/?code=123')->assertForbidden()->assertSeeText('Error');
        }
    }
}
