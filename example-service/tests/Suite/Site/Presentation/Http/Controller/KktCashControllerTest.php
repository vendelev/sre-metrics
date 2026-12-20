<?php

declare(strict_types=1);

namespace Site\Presentation\Http\Controller;

use DateMalformedStringException;
use DateTimeImmutable;
use Illuminate\Database\DatabaseManager;
use Override;
use PHPUnit\Framework\Attributes\TestDox;
use Tests\AppTestCase;

final class KktCashControllerTest extends AppTestCase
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
    #[TestDox('Печать завершает только самую раннюю подходящую задачу')]
    public function testPrintOldestTask(): void
    {
        $connection = $this->service(DatabaseManager::class)->connection('pgsql');
        $connection->table('cash_control_machine_task')->insert([
            [
                'ccm_task_type' => 'PRINT_CHECK', 'ccm_task_status' => '0',
                'created' => '2025-01-03 00:00:00+00', 'deleted' => false,
            ],
            [
                'ccm_task_type' => 'PRINT_CHECK', 'ccm_task_status' => '0',
                'created' => '2025-01-02 00:00:00+00', 'deleted' => false,
            ],
            [
                'ccm_task_type' => 'PRINT_CHECK', 'ccm_task_status' => '0',
                'created' => '2025-01-01 00:00:00+00', 'deleted' => true,
            ],
            [
                'ccm_task_type' => 'OPEN_SHIFT', 'ccm_task_status' => '0',
                'created' => '2025-01-01 00:00:00+00', 'deleted' => false,
            ],
            [
                'ccm_task_type' => 'PRINT_CHECK', 'ccm_task_status' => '1',
                'created' => '2025-01-01 00:00:00+00', 'deleted' => false,
            ],
        ]);

        $before = new DateTimeImmutable();
        $this->get('/cash/print')->assertRedirect('/');
        $after = new DateTimeImmutable();

        $rows = $connection->table('cash_control_machine_task')->orderBy('ccm_task_id')->get();
        self::assertCount(5, $rows);
        self::assertSame('0', $rows[0]->ccm_task_status);
        self::assertSame('2', $rows[1]->ccm_task_status);
        self::assertSame(0, $rows[1]->ccm_result_code);
        self::assertNotNull($rows[1]->completed);
        $completed = new DateTimeImmutable($rows[1]->completed);
        self::assertGreaterThanOrEqual($before->getTimestamp(), $completed->getTimestamp());
        self::assertLessThanOrEqual($after->getTimestamp(), $completed->getTimestamp());
        self::assertSame('0', $rows[2]->ccm_task_status);
        self::assertSame('0', $rows[3]->ccm_task_status);
        self::assertSame('1', $rows[4]->ccm_task_status);
        self::assertNull($rows[4]->completed);
    }

    #[TestDox('Печать без ожидающих задач возвращает на главную без изменений')]
    public function testPrintWithoutTasks(): void
    {
        $this->get('/cash/print')->assertRedirect('/');

        $connection = $this->service(DatabaseManager::class)->connection('pgsql');
        self::assertSame(0, $connection->table('cash_control_machine_task')->count());
    }

    #[TestDox('Задачу из сайта можно передать на печать ККТ')]
    public function testSendAndPrint(): void
    {
        $this->get('/cash/send')->assertRedirect('/');
        $this->get('/cash/print')->assertRedirect('/');

        $connection = $this->service(DatabaseManager::class)->connection('pgsql');
        $row = $connection->table('cash_control_machine_task')->first();
        self::assertNotNull($row);
        self::assertSame('PRINT_CHECK', $row->ccm_task_type);
        self::assertSame('2', $row->ccm_task_status);
        self::assertSame(0, $row->ccm_result_code);
        self::assertNotNull($row->completed);
    }
}
