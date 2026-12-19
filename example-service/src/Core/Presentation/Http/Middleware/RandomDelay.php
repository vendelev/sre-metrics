<?php

declare(strict_types=1);

namespace App\Core\Presentation\Http\Middleware;

use Closure;
use Illuminate\Http\Request;
use Illuminate\Support\Sleep;
use Random\RandomException;
use Symfony\Component\HttpFoundation\Response;

final class RandomDelay
{
    /**
     * @throws RandomException
     */
    public function handle(Request $request, Closure $next): Response
    {
        if (config('app.env') !== 'testing') {
            Sleep::for(random_int(50, 2000))->milliseconds();
        }

        return $next($request);
    }
}
