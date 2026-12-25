<?php

declare(strict_types=1);

namespace App\Site\Application\Command;

use App\Site\Domain\CashTask;
use DateTimeImmutable;
use Illuminate\Database\DatabaseManager;
use Throwable;

final readonly class SendCashReceiptCommand
{
    private const int TEST_CCM_ID = 1;

    public function __construct(private DatabaseManager $database)
    {
    }

    /**
     * Создаёт счёт и задачу печати чека в одной транзакции.
     * @throws Throwable
     */
    public function send(): void
    {
        $connection = $this->database->connection();
        $connection->transaction(static function () use ($connection): void {
            $created = new DateTimeImmutable()->format('Y-m-d H:i:sP');
            $connection->table('person_bill')->insert([
                'created' => $created,
                'deleted' => false,
                'is_deleted' => false,
            ]);
            $connection->table('cash_control_machine_task')->insert([
                'ccm_task_type' => CashTask::TYPE_PRINT_CHECK,
                'ccm_task_status' => CashTask::STATUS_NEW,
                'ccm_result_code' => null,
                'reference_ccm_id' => self::TEST_CCM_ID,
                'completed' => null,
                'created' => $created,
                'deleted' => false,
            ]);
        });
    }
}
