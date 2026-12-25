<?php

declare(strict_types=1);

namespace Tests\Suite\Core\Presentation\Http\Middleware;

use App\Core\Presentation\Http\Middleware\CorrelationContext;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Log;
use Illuminate\Support\Facades\Route;
use Override;
use PHPUnit\Framework\Attributes\DataProvider;
use PHPUnit\Framework\Attributes\TestDox;
use Tests\AppTestCase;

final class CorrelationContextTest extends AppTestCase
{
    /** @var array<string> */
    #[Override]
    protected array $connectionsToTransact = [];

    /**
     * @see CorrelationContext::handle()
     */
    #[DataProvider('correlationIds')]
    #[TestDox('Middleware передаёт идентификатор корреляции в запрос и контекст логов')]
    public function testCorrelationContext(string $uri, ?string $header, ?string $expected): void
    {
        Route::get('/test-correlation-context', static fn(Request $request): array => [
            'attribute' => $request->attributes->get('correlationId'),
            'attributePresent' => $request->attributes->has('correlationId'),
            'context' => Log::sharedContext()['correlationId'] ?? null,
            'contextPresent' => array_key_exists('correlationId', Log::sharedContext()),
        ])->middleware(CorrelationContext::class);

        $headers = $header === null ? [] : ['X-Correlation-Id' => $header];

        $this->get($uri, $headers)
            ->assertOk()
            ->assertExactJson([
                'attribute' => $expected,
                'attributePresent' => true,
                'context' => $expected,
                'contextPresent' => true,
            ]);
    }

    /**
     * Наборы источников идентификатора корреляции.
     *
     * @return iterable<string, array{string, ?string, ?string}>
     */
    public static function correlationIds(): iterable
    {
        yield 'query без заголовка' => ['/test-correlation-context?correlation_id=query-id', null, 'query-id'];
        yield 'query имеет приоритет' => [
            '/test-correlation-context?correlation_id=query-id',
            'header-id',
            'query-id',
        ];
        yield 'только заголовок' => ['/test-correlation-context', 'header-id', 'header-id'];
        yield 'пустой query' => ['/test-correlation-context?correlation_id=', 'header-id', 'header-id'];
        yield 'нулевой query' => ['/test-correlation-context?correlation_id=0', 'header-id', 'header-id'];
        yield 'пустой заголовок' => ['/test-correlation-context', '', null];
        yield 'идентификатор отсутствует' => ['/test-correlation-context', null, null];
    }
}
