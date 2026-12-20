<?php

declare(strict_types=1);

namespace App\Core\Domain;

use Illuminate\Http\Request;

interface CorrelationSetterInterface
{
    /**
     * Устанавливает идентификатор корреляции для запроса и логов.
     */
    public function set(Request $request, ?string $correlationId): void;
}
