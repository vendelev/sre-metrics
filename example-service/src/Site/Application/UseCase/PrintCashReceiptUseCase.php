<?php

declare(strict_types=1);

namespace App\Site\Application\UseCase;

use App\Site\Application\Command\CompleteCashTaskCommand;
use App\Site\Application\Query\PendingCashTaskQuery;
use Illuminate\Database\DatabaseManager;
use Throwable;

final readonly class PrintCashReceiptUseCase
{
    public function __construct(
        private DatabaseManager $database,
        private PendingCashTaskQuery $tasks,
        private CompleteCashTaskCommand $command,
    ) {
    }

    /**
     * Имитирует печать одной ожидающей задачи, если она существует.
     * @throws Throwable
     */
    public function print(): void
    {
        do {
            $retry = $this->database->connection()->transaction(function (): bool {
                $id = $this->tasks->firstId();
                if ($id === null) {
                    return false;
                }

                if (!$this->command->setLockForUpdate($id)) {
                    return true;
                }

                $this->command->complete($id);

                return false;
            });
        } while ($retry);
    }
}
