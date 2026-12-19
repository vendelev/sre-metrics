<?php

declare(strict_types=1);

namespace App\Core\Presentation\Http\Middleware;

use Closure;
use Illuminate\Http\Request;
use Illuminate\Support\Sleep;
use Symfony\Component\HttpFoundation\Response;

final class RandomDelay
{
    public function handle(Request $request, Closure $next): Response
    {
        if (config('app.env') !== 'testing') {
            Sleep::for(mt_rand(50, 2000))->milliseconds();
        }

        return $next($request);
    }
}
