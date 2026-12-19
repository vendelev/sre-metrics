<?php

declare(strict_types=1);

use Illuminate\Foundation\Application;
use Illuminate\Foundation\Configuration\Exceptions;
use Illuminate\Foundation\Configuration\Middleware;

// Экземпляр обработчика исключений заполняется после его резолва в контейнере
// (хук withExceptions ниже) и используется при регистрации общего fallback.
$fallbackHandler = null;

$app = Application::configure(basePath: dirname(__DIR__))
    ->withRouting(
        health: '/service/b/healthcheck',
        apiPrefix: '',
    )
    ->withExceptions(function (Exceptions $exceptions): void {
        // Ловим все исключения и ошибки, и отдаём принудительно в json формате.
        $exceptions->render(static fn(Throwable $exception) => response()->json(
            ['message' => 'Операция завершилась ошибкой.'],
            $exception->getCode(),
            [],
            JSON_UNESCAPED_UNICODE
        ));
    })
    ->withMiddleware(function (Middleware $middleware): void {
        // тк у нас АПИ и своя архитектура, то удаляем все Middleware
        $middleware->group('web', []);
        $middleware->group('api', []);
    })
    ->create();

$app->useAppPath(base_path('src'));

return $app;
