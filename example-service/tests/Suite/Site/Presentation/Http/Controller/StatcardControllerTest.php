<?php

declare(strict_types=1);

namespace Tests\Suite\Site\Presentation\Http\Controller;

use DateMalformedStringException;
use DateTimeImmutable;
use Illuminate\Database\DatabaseManager;
use Override;
use PHPUnit\Framework\Attributes\TestDox;
use Tests\AppTestCase;

final class StatcardControllerTest extends AppTestCase
{
    /** @var array<string> */
    protected array $connectionsToTransact = ['pgsql'];

    #[Override]
    protected function setUp(): void
    {
        parent::setUp();

        $this->app['config']->set('database.default', 'pgsql');
        $connection = $this->service(DatabaseManager::class)->connection('pgsql');
        $connection->statement(<<<'SQL'
            CREATE TEMPORARY TABLE protocol (
                protocol_id bigserial PRIMARY KEY,
                protocol_type_id integer,
                created timestamp with time zone NOT NULL,
                deleted boolean NOT NULL DEFAULT false
            ) ON COMMIT DROP
            SQL);
    }

    /** @throws DateMalformedStringException */
    #[TestDox('Создание протокола добавляет запись и возвращает на главную')]
    public function testCreateProtocol(): void
    {
        $before = new DateTimeImmutable();
        $this->get('/statcard/protocol')->assertRedirect('/');
        $after = new DateTimeImmutable();

        $connection = $this->service(DatabaseManager::class)->connection('pgsql');
        self::assertSame(1, $connection->table('protocol')->count());
        $row = $connection->table('protocol')->first();
        self::assertNotNull($row);
        self::assertContains($row->protocol_type_id, [1, 2, 3, 4, 5]);
        self::assertFalse($row->deleted);
        $created = new DateTimeImmutable($row->created);
        self::assertGreaterThanOrEqual($before->getTimestamp(), $created->getTimestamp());
        self::assertLessThanOrEqual($after->getTimestamp(), $created->getTimestamp());
    }
}
