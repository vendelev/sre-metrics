<?php

declare(strict_types=1);

namespace App\Site\Application\Command;

use DateTimeImmutable;
use Illuminate\Database\DatabaseManager;
use Random\RandomException;

final readonly class RecordPatientMessageCommand
{
    private const int STATUS_SUCCESS = 1;
    private const int STATUS_FAIL = 0;
    private const int STATUS_NOT_SEND = 2;
    private const string TYPE_SMS = 'sms';
    private const string TYPE_EMAIL = 'email';

    public function __construct(private DatabaseManager $database)
    {
    }

    /**
     * Записывает имитацию отправки SMS.
     *
     * @throws RandomException
     */
    public function recordSms(): void
    {
        $this->record(self::TYPE_SMS);
    }

    /**
     * Записывает имитацию отправки email.
     *
     * @throws RandomException
     */
    public function recordEmail(): void
    {
        $this->record(self::TYPE_EMAIL);
    }

    /** @throws RandomException */
    private function record(string $messageType): void
    {
        $now = new DateTimeImmutable();
        $statuses = [self::STATUS_SUCCESS, self::STATUS_FAIL, self::STATUS_NOT_SEND];
        $this->database->connection()->table('person_messages_log')->insert([
            'message_type' => $messageType,
            'message_status' => $statuses[random_int(0, count($statuses) - 1)],
            'date_send' => $now->format('Y-m-d H:i:sP'),
            'created' => $now->format('Y-m-d H:i:sP'),
            'deleted' => false,
        ]);
    }
}
