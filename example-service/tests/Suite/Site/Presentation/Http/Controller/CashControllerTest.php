<?php

declare(strict_types=1);

namespace Tests\Suite\Site\Presentation\Http\Controller;

use DateMalformedStringException;
use DateTimeImmutable;
use Illuminate\Database\DatabaseManager;
use Override;
use PHPUnit\Framework\Attributes\TestDox;
use Tests\AppTestCase;

final class CashControllerTest extends AppTestCase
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
            CREATE TEMPORARY TABLE cash_control_machine_task (
                ccm_task_id bigserial PRIMARY KEY,
                ccm_task_type varchar(50) NOT NULL,
                ccm_task_status varchar(50) NOT NULL,
                ccm_result_code integer,
                completed timestamp with time zone,
                created timestamp with time zone NOT NULL,
                deleted boolean NOT NULL DEFAULT false
            ) ON COMMIT DROP
            SQL);
    }

    /** @throws DateMalformedStringException */
    #[TestDox('Отправка чека создаёт новую задачу печати и возвращает на главную')]
    public function testSend(): void
    {
        $before = new DateTimeImmutable();
        $this->get('/cash/send')->assertRedirect('/');
        $after = new DateTimeImmutable();

        $connection = $this->service(DatabaseManager::class)->connection('pgsql');
        self::assertSame(1, $connection->table('cash_control_machine_task')->count());
        $row = $connection->table('cash_control_machine_task')->first();
        self::assertNotNull($row);
        self::assertSame('PRINT_CHECK', $row->ccm_task_type);
        self::assertSame('0', $row->ccm_task_status);
        self::assertNull($row->ccm_result_code);
        self::assertNull($row->completed);
        self::assertFalse($row->deleted);
        $created = new DateTimeImmutable($row->created);
        self::assertGreaterThanOrEqual($before->getTimestamp(), $created->getTimestamp());
        self::assertLessThanOrEqual($after->getTimestamp(), $created->getTimestamp());
    }
}
