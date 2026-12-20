<?php

declare(strict_types=1);

namespace App\Core\Infrastructure\Http;

use App\Core\Domain\CorrelationSetterInterface;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Log;

final class CorrelationSetter implements CorrelationSetterInterface
{
    /**
     * @inheritDoc
     */
    public function set(Request $request, ?string $correlationId): void
    {
        $request->attributes->set('correlationId', $correlationId);
        Log::shareContext(['correlationId' => $correlationId]);
    }
}
