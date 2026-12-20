<?php

declare(strict_types=1);

namespace App\Site\Application\Command;

use DateTimeImmutable;
use Illuminate\Database\DatabaseManager;

final readonly class RecordPatientPassageCommand
{
    private const int ENTRY = 0;
    private const int EXIT = 1;

    public function __construct(private DatabaseManager $database)
    {
    }

    /**
     * Записывает вход пациента.
     */
    public function recordEntry(): void
    {
        $this->record(self::ENTRY);
    }

    /**
     * Записывает выход пациента.
     */
    public function recordExit(): void
    {
        $this->record(self::EXIT);
    }

    private function record(int $actionType): void
    {
        $now = new DateTimeImmutable();
        $this->database->connection()->table('skud_request')->insert([
            'action_date_time' => $now->format('Y-m-d H:i:s'),
            'action_type' => $actionType,
            'created_at' => $now->format('Y-m-d H:i:s'),
        ]);
    }
}
