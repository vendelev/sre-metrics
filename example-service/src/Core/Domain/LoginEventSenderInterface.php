<?php

declare(strict_types=1);

namespace App\Core\Domain;

interface LoginEventSenderInterface
{
    /**
     * Фиксирует факт и планирует отправку после HTTP-ответа.
     */
    public function send(string $correlationId, string $source, string $type, ?string $mode = null): void;
}
