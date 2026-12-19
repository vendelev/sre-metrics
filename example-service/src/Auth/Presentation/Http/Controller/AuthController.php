<?php

declare(strict_types=1);

namespace App\Auth\Presentation\Http\Controller;

use App\Core\Domain\LoginEventSenderInterface;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Spatie\RouteAttributes\Attributes\Get;
use Spatie\RouteAttributes\Attributes\Post;

final readonly class AuthController
{
    public function __construct(private LoginEventSenderInterface $events)
    {
    }

    /**
     * Показывает учебную форму входа.
     */
    #[Get('/oauth2/auth')]
    public function auth(Request $request): string
    {
        $correlationId = $request->query('correlation_id');
        $correlationId = is_string($correlationId) ? htmlspecialchars($correlationId, ENT_QUOTES, 'UTF-8') : '';

        return <<<HTML
            <!DOCTYPE html>
            <html lang="ru">
            <head>
                <meta charset="utf-8">
                <title>Вход</title>
            </head>
            <body>
                <form action="/oauth2/index" method="post">
                    <input type="hidden" name="correlation_id" value="{$correlationId}">
                    <label for="login">Логин</label>
                    <input id="login" name="login" type="text" autocomplete="username" required>
                    <label for="password">Пароль</label>
                    <input id="password" name="password" type="password" autocomplete="current-password" required>
                    <button type="submit">Отправить</button>
                </form>
            </body>
            </html>
            HTML;
    }

    /**
     * Возвращает на главную страницу с учебной меткой времени.
     */
    #[Post('/oauth2/index')]
    public function index(Request $request): RedirectResponse
    {
        $code = number_format(microtime(true), 6, '.', '');
        $correlationId = $request->input('correlation_id');
        $query = ['code' => $code];
        if (is_string($correlationId) && $correlationId !== '') {
            $this->events->send($correlationId, 'auth', 'login_mode_determined', 'credentials');
            $query['correlation_id'] = $correlationId;
        }

        return new RedirectResponse('/?' . http_build_query($query));
    }

    /**
     * Возвращает учебный результат проверки кода.
     */
    #[Post('/oauth2/check_code')]
    public function checkCode(): JsonResponse
    {
        return response()->json(['status' => 'ok']);
    }
}
