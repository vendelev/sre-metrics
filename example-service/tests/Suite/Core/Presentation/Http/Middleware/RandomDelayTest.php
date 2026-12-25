<?php

declare(strict_types=1);

namespace Tests\Suite\Core\Presentation\Http\Middleware;

use Carbon\CarbonInterval;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Sleep;
use Override;
use PHPUnit\Framework\Attributes\TestDox;
use Tests\AppTestCase;

final class RandomDelayTest extends AppTestCase
{
    /** @var array<string> */
    #[Override]
    protected array $connectionsToTransact = [];

    #[TestDox('Все учебные маршруты добавляют задержку от 50 до 2000 мс')]
    public function testDelayOnEachRoute(): void
    {
        config(['app.env' => 'local']);
        Sleep::fake();
        Http::fake(['*' => Http::response(null, 202)]);

        $this->get('/')->assertRedirect();
        $this->get('/logout')->assertRedirect();
        $this->get('/oauth2/auth')->assertOk();
        $this->post('/oauth2/index')->assertRedirect();
        $this->post('/oauth2/check_code')->assertOk();

        Sleep::assertSleptTimes(5);
        Sleep::assertSlept(
            static fn(CarbonInterval $duration): bool =>
                $duration->totalMilliseconds >= 50 && $duration->totalMilliseconds <= 2000,
            times: 5,
        );
    }

    #[TestDox('В тестовом окружении задержка отключена')]
    public function testDelayIsDisabledInTesting(): void
    {
        Sleep::fake();

        $this->get('/oauth2/auth')->assertOk();

        Sleep::assertNeverSlept();
    }
}
