<?php

declare(strict_types=1);

namespace App\Site\Application\Query;

use App\Site\Domain\CashTask;
use Illuminate\Database\DatabaseManager;

final readonly class PendingCashTaskQuery
{
    public function __construct(private DatabaseManager $database)
    {
    }

    /**
     * Возвращает идентификатор самой ранней ожидающей задачи печати.
     */
    public function firstId(): ?int
    {
        $id = $this->database->connection()->table('cash_control_machine_task')
            ->where('ccm_task_type', CashTask::TYPE_PRINT_CHECK)
            ->where('ccm_task_status', CashTask::STATUS_NEW)
            ->where('deleted', false)
            ->orderBy('created')
            ->orderBy('ccm_task_id')
            ->value('ccm_task_id');

        return $id === null ? null : (int)$id;
    }
}
