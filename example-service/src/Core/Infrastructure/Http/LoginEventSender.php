<?php

declare(strict_types=1);

namespace App\Core\Infrastructure\Http;

use App\Core\Domain\LoginEventSenderInterface;
use DateTimeImmutable;
use DateTimeZone;
use Illuminate\Support\Facades\Http;
use OpenTelemetry\Context\Context;
use Psr\Log\LoggerInterface;
use Ramsey\Uuid\Uuid;
use Throwable;

use function Illuminate\Support\defer;

final readonly class LoginEventSender implements LoginEventSenderInterface
{
    public function __construct(private LoggerInterface $logger)
    {
    }

    /**
     * Фиксирует событие и откладывает отправку до завершения HTTP-ответа.
     */
    public function send(string $correlationId, string $source, string $type, ?string $mode = null): void
    {
        try {
            $event = [
                'event_id' => Uuid::uuid7()->toString(),
                'correlation_id' => $correlationId,
                'occurred_at' => new DateTimeImmutable('now', new DateTimeZone('UTC'))->format('Y-m-d\TH:i:s.v\Z'),
                'source' => $source,
                'type' => $type,
            ];
            if ($mode !== null) {
                $event['mode'] = $mode;
            }

            $context = Context::getCurrent();
            defer(function () use ($context, $event): void {
                $scope = $context->activate();
                try {
                    $this->deliver($event);
                } finally {
                    $scope->detach();
                }
            })->always();
        } catch (Throwable) {
            $this->logger->warning('Не удалось подготовить событие входа', ['type' => $type]);
        }
    }

    /**
     * @param array<string, string> $event
     */
    private function deliver(array $event): void
    {
        try {
            $response = Http::timeout(1)->withoutRedirecting()->post(
                rtrim(config('services.login_metrics.url'), '/') . '/metrics/b/user-login/events',
                $event
            );
            if ($response->status() !== 202) {
                $this->logger->warning('Событие входа не принято сборщиком метрик', [
                    'type' => $event['type'],
                    'http_status' => $response->status(),
                ]);
            }
        } catch (Throwable) {
            $this->logger->warning('Не удалось отправить событие входа сборщику метрик', ['type' => $event['type']]);
        }
    }
}
