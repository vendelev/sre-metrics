<?php

declare(strict_types=1);

namespace Tests;

use ClickHouseDB\Client;
use Dwteam\XMis\Packages\Database\Factories\AclControllerPermitFactory;
use Dwteam\XMis\Packages\Database\Factories\AclRoleListFactory;
use Dwteam\XMis\Packages\Database\Factories\UserFactory;
use Illuminate\Contracts\Container\BindingResolutionException;
use Illuminate\Database\ConnectionInterface;
use Illuminate\Database\DatabaseManager;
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
    protected array $connectionsToTransact = ['pgsql', 'mis_pgsql'];

    /**
     * Подключение к реплике базы сервиса, с которого читаются данные приложения.
     */
    private const string PGSQL_READ_CONNECTION = 'pgsql_read';

    /**
     * Подключение к реплике МИС, с которого читается каталог услуг.
     */
    private const string MIS_READ_CONNECTION = 'mis_read';

    #[Override]
    protected function setUp(): void
    {
        parent::setUp();

        $this->aliasReadConnection(self::PGSQL_READ_CONNECTION, 'pgsql');
        $this->aliasReadConnection(self::MIS_READ_CONNECTION, 'mis_pgsql');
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

    /**
     * @return array{Authorization: string}
     */
    protected function createRoleAuthHeader(string $controllerId, string $action): array
    {
        AclControllerPermitFactory::new()->connection('mis_pgsql')->create([
            'controller_id' => $controllerId,
            'action_id' => $action,
            'state_vector' => 16777216,
        ]);
        AclRoleListFactory::new()->connection('mis_pgsql')->create([
            'role_id' => 'admin',
            'role_permissions' => 30615520
        ]);
        UserFactory::new()->connection('mis_pgsql')->create([
            'user_id' => 4295000000,
            'role_id' => 'admin',
            'user_assist' => false,
            'auth_service_identity_id' => 35486,
        ]);

        return $this->getAdminAuthHeader();
    }

    /**
     * @return array{Authorization: string}
     */
    protected function getAdminAuthHeader(): array
    {
        return ['Authorization' => $this->getAdminToken()];
    }

    protected function getAdminToken(): string
    {
        return (string)file_get_contents(base_path() . '/tests/Stub/jwt/id-4295000000.token');
    }

    /**
     * Нет необходимости проверять, что пользовательские логи записались в КХ
     */
    protected function mockLogUserAction(): void
    {
        $stub = $this->createMock(Client::class);
        $stub->expects($this->once())->method('insertAssocBulk');
        $this->instance(Client::class, $stub);
    }

    /**
     * Подменяет подключение к реплике основным подключением к той же базе.
     *
     * Фабрики создают данные внутри незавершённой транзакции DatabaseTransactions.
     * Чтобы запросы на чтение видели эти данные, они должны выполняться в той же сессии PostgreSQL.
     */
    private function aliasReadConnection(string $readConnection, string $writeConnection): void
    {
        /** @var DatabaseManager $database */
        $database = $this->app->make('db');

        if ($database->getDefaultConnection() === $readConnection) {
            return;
        }

        $database->purge($readConnection);
        $database->extend(
            $readConnection,
            static fn(): ConnectionInterface => $database->connection($writeConnection)
        );
    }
}
