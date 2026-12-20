<?php

declare(strict_types=1);

namespace App\Core\Presentation\Http\Middleware;

use App\Core\Domain\CorrelationSetterInterface;
use Closure;
use Illuminate\Http\Request;
use Symfony\Component\HttpFoundation\Response;

final readonly class CorrelationContext
{
    public function __construct(private CorrelationSetterInterface $correlation)
    {
    }

    /**
     * Добавляет идентификатор корреляции в запрос и контекст логов.
     *
     * @param Closure(Request): Response $next
     */
    public function handle(Request $request, Closure $next): Response
    {
        $correlationId = $this->getCorrelationId($request);

        $this->correlation->set($request, $correlationId);

        return $next($request);
    }

    private function getCorrelationId(Request $request): ? string
    {
        $query = $request->query('correlation_id');

        if (!empty($query)) {
            return $query;
        }

        $header = $request->header('X-Correlation-Id');

        if (!empty($header)) {
            return $header;
        }

        return null;
    }
}
