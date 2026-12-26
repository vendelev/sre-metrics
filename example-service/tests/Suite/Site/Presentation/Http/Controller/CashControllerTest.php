<?php

declare(strict_types=1);

namespace Tests\Suite\Site\Presentation\Http\Controller;

use DateMalformedStringException;
use DateTimeImmutable;
use Illuminate\Contracts\Container\BindingResolutionException;
use Illuminate\Database\ConnectionInterface;
use Illuminate\Database\DatabaseManager;
use Illuminate\Database\QueryException;
use Override;
use PHPUnit\Framework\Attributes\TestDox;
use Tests\AppTestCase;

final class CashControllerTest extends AppTestCase
{
    private ConnectionInterface $connection;

    /** @throws BindingResolutionException */
    #[Override]
    protected function setUp(): void
    {
        parent::setUp();

        $this->app['config']->set('database.default', 'pgsql');
        $this->connection = $this->service(DatabaseManager::class)->connection('pgsql');
        $this->connection->statement(<<<'SQL'
            CREATE TEMPORARY TABLE person_bill (
                created timestamp with time zone NOT NULL,
                deleted boolean NOT NULL,
                is_deleted boolean NOT NULL
            ) ON COMMIT DROP
            SQL);
        $this->connection->statement(<<<'SQL'
            CREATE TEMPORARY TABLE cash_control_machine_task (
                ccm_task_id bigserial PRIMARY KEY,
                ccm_task_type varchar(50) NOT NULL,
                ccm_task_status varchar(50) NOT NULL,
                ccm_result_code integer,
                reference_ccm_id integer,
                completed timestamp with time zone,
                created timestamp with time zone NOT NULL,
                deleted boolean NOT NULL DEFAULT false
            ) ON COMMIT DROP
            SQL);
    }

    /** @throws DateMalformedStringException */
    #[TestDox('Отправка чека создаёт счёт и задачу печати и возвращает на главную')]
    public function testSend(): void
    {
        $before = new DateTimeImmutable();
        $this->get('/cash/send')->assertRedirect('/');
        $after = new DateTimeImmutable();

        self::assertSame(1, $this->connection->table('cash_control_machine_task')->count());
        $row = $this->connection->table('cash_control_machine_task')->first();
        self::assertNotNull($row);
        self::assertSame('PRINT_CHECK', $row->ccm_task_type);
        self::assertSame('0', $row->ccm_task_status);
        self::assertContains($row->reference_ccm_id, [1, 2]);
        self::assertNull($row->ccm_result_code);
        self::assertNull($row->completed);
        self::assertFalse($row->deleted);
        $created = new DateTimeImmutable($row->created);
        self::assertGreaterThanOrEqual($before->getTimestamp(), $created->getTimestamp());
        self::assertLessThanOrEqual($after->getTimestamp(), $created->getTimestamp());

        self::assertSame(1, $this->connection->table('person_bill')->count());
        $bill = $this->connection->table('person_bill')->first();
        self::assertNotNull($bill);
        self::assertSame($row->created, $bill->created);
        self::assertFalse($bill->deleted);
        self::assertFalse($bill->is_deleted);
    }

    #[TestDox('Ошибка создания задачи печати отменяет создание счёта')]
    public function testSendRollsBackBill(): void
    {
        $this->connection->statement('ALTER TABLE pg_temp.cash_control_machine_task ADD CHECK (false)');

        try {
            $this->withoutExceptionHandling()->get('/cash/send');
            self::fail('Ожидалась ошибка создания задачи печати');
        } catch (QueryException $exception) {
            self::assertSame('23514', $exception->getCode());
            self::assertSame(0, $this->connection->table('person_bill')->count());
        }
    }

    #[TestDox('Задачу из сайта можно передать на печать ККТ')]
    public function testSendAndPrint(): void
    {
        $this->get('/cash/send')->assertRedirect('/');
        $this->get('/cash/print')->assertRedirect('/');

        $row = $this->connection->table('cash_control_machine_task')->first();
        self::assertNotNull($row);
        self::assertSame('PRINT_CHECK', $row->ccm_task_type);
        self::assertSame('2', $row->ccm_task_status);
        self::assertSame(0, $row->ccm_result_code);
        self::assertNotNull($row->completed);
    }
}
