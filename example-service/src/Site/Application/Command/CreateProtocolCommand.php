<?php

declare(strict_types=1);

namespace App\Site\Application\Command;

use DateTimeImmutable;
use Illuminate\Database\DatabaseManager;
use Random\RandomException;

final readonly class CreateProtocolCommand
{
    public function __construct(private DatabaseManager $database)
    {
    }

    /**
     * Создаёт учебную запись протокола.
     *
     * @throws RandomException
     */
    public function create(): void
    {
        $now = new DateTimeImmutable();
        $this->database->connection()->table('protocol')->insert([
            'protocol_type_id' => random_int(1, 5),
            'created' => $now->format('Y-m-d H:i:sP'),
            'deleted' => false,
        ]);
    }
}
