<?php

declare(strict_types=1);

namespace Tests;

use Illuminate\Contracts\Container\BindingResolutionException;
use Illuminate\Foundation\Testing\DatabaseTransactions;
use Illuminate\Foundation\Testing\TestCase as BaseTestCase;
use Override;

abstract class AppTestCase extends BaseTestCase
{
    use DatabaseTransactions;

    /**
     * Список подключений к БД, для которых используются транзакции в тестах.
     * Все изменения в этих БД будут автоматически откатываться после каждого теста.
     *
     * @var array<string>
     */
    protected array $connectionsToTransact = ['pgsql'];

    #[Override]
    protected function setUp(): void
    {
        parent::setUp();
    }

    /**
     * @template TObject
     *
     * @param class-string<TObject> $className
     * @param array<string, mixed> $parameters
     *
     * @return TObject
     * @throws BindingResolutionException
     */
    protected function service(string $className, array $parameters = []): mixed
    {
        return $this->app->makeWith($className, $parameters);
    }
}
