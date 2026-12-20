<?php

declare(strict_types=1);

namespace App\Site\Application\Command;

use App\Site\Domain\CashTask;
use DateTimeImmutable;
use Illuminate\Database\DatabaseManager;

final readonly class SendCashReceiptCommand
{
    public function __construct(private DatabaseManager $database)
    {
    }

    /**
     * Ставит задачу печати чека в работу.
     */
    public function send(): void
    {
        $now = new DateTimeImmutable();
        $this->database->connection()->table('cash_control_machine_task')->insert([
            'ccm_task_type' => CashTask::TYPE_PRINT_CHECK,
            'ccm_task_status' => CashTask::STATUS_NEW,
            'ccm_result_code' => null,
            'completed' => null,
            'created' => $now->format('Y-m-d H:i:sP'),
            'deleted' => false,
        ]);
    }
}
