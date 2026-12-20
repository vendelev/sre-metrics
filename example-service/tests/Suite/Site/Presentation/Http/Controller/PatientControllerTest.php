<?php

declare(strict_types=1);

namespace Site\Presentation\Http\Controller;

use DateMalformedStringException;
use DateTimeImmutable;
use Illuminate\Database\DatabaseManager;
use Override;
use PHPUnit\Framework\Attributes\TestDox;
use Tests\AppTestCase;

final class PatientControllerTest extends AppTestCase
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
            CREATE TEMPORARY TABLE skud_request (
                id bigserial PRIMARY KEY,
                action_date_time timestamp(0) NOT NULL,
                action_type smallint NOT NULL,
                created_at timestamp(0) NOT NULL
            ) ON COMMIT DROP
            SQL);
        $connection->statement(<<<'SQL'
            CREATE TEMPORARY TABLE person_messages_log (
                person_messages_log_id bigserial PRIMARY KEY,
                message_type varchar(10),
                message_status integer,
                date_send timestamp with time zone NOT NULL,
                created timestamp with time zone NOT NULL,
                deleted boolean NOT NULL DEFAULT false
            ) ON COMMIT DROP
            SQL);
    }

    /** @throws DateMalformedStringException */
    #[TestDox('Вход создаёт запись СКУД с типом 0')]
    public function testEnter(): void
    {
        $this->assertPassage('/patient/enter', 0);
    }

    /** @throws DateMalformedStringException */
    #[TestDox('Выход создаёт запись СКУД с типом 1')]
    public function testExit(): void
    {
        $this->assertPassage('/patient/exit', 1);
    }

    /** @throws DateMalformedStringException */
    #[TestDox('SMS создаёт запись с допустимым статусом')]
    public function testSms(): void
    {
        $this->assertMessage('/patient/sms', 'sms');
    }

    /** @throws DateMalformedStringException */
    #[TestDox('Email создаёт запись с допустимым статусом')]
    public function testEmail(): void
    {
        $this->assertMessage('/patient/email', 'email');
    }

    /** @throws DateMalformedStringException */
    private function assertPassage(string $path, int $actionType): void
    {
        $before = new DateTimeImmutable();
        $this->get($path)->assertRedirect('/');
        $after = new DateTimeImmutable();

        $connection = $this->service(DatabaseManager::class)->connection('pgsql');
        self::assertSame(1, $connection->table('skud_request')->count());
        self::assertSame(0, $connection->table('person_messages_log')->count());
        $row = $connection->table('skud_request')->first();
        self::assertNotNull($row);
        self::assertSame($actionType, $row->action_type);
        self::assertSame($row->action_date_time, $row->created_at);
        $timestamp = new DateTimeImmutable($row->action_date_time);
        self::assertGreaterThanOrEqual($before->getTimestamp(), $timestamp->getTimestamp());
        self::assertLessThanOrEqual($after->getTimestamp(), $timestamp->getTimestamp());
    }

    /** @throws DateMalformedStringException */
    private function assertMessage(string $path, string $type): void
    {
        $before = new DateTimeImmutable();
        $this->get($path)->assertRedirect('/');
        $after = new DateTimeImmutable();

        $connection = $this->service(DatabaseManager::class)->connection('pgsql');
        self::assertSame(0, $connection->table('skud_request')->count());
        self::assertSame(1, $connection->table('person_messages_log')->count());
        $row = $connection->table('person_messages_log')->first();
        self::assertNotNull($row);
        self::assertSame($type, $row->message_type);
        self::assertContains($row->message_status, [0, 1, 2]);
        self::assertFalse($row->deleted);
        self::assertSame($row->date_send, $row->created);
        $timestamp = new DateTimeImmutable($row->date_send);
        self::assertGreaterThanOrEqual($before->getTimestamp(), $timestamp->getTimestamp());
        self::assertLessThanOrEqual($after->getTimestamp(), $timestamp->getTimestamp());
    }
}
