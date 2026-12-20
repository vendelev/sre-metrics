<?php

declare(strict_types=1);

namespace App\Site\Application\Command;

use App\Site\Domain\CashTask;
use DateTimeImmutable;
use Illuminate\Database\DatabaseManager;

final readonly class CompleteCashTaskCommand
{
    public function __construct(private DatabaseManager $database)
    {
    }

    /**
     * Блокирует ожидающую неудалённую задачу печати до завершения транзакции.
     */
    public function setLockForUpdate(int $id): bool
    {
        return $this->database->connection()->table('cash_control_machine_task')
            ->where('ccm_task_id', $id)
            ->where('ccm_task_type', CashTask::TYPE_PRINT_CHECK)
            ->where('ccm_task_status', CashTask::STATUS_NEW)
            ->where('deleted', false)
            ->lockForUpdate()
            ->first(['ccm_task_id']) !== null;
    }

    /**
     * Отмечает заблокированную задачу как успешно выполненную.
     */
    public function complete(int $id): void
    {
        $now = new DateTimeImmutable();
        $this->database->connection()->table('cash_control_machine_task')
            ->where('ccm_task_id', $id)
            ->update([
                'ccm_task_status' => CashTask::STATUS_COMPLETED,
                'ccm_result_code' => CashTask::RESULT_SUCCESS,
                'completed' => $now->format('Y-m-d H:i:sP'),
            ]);
    }
}
