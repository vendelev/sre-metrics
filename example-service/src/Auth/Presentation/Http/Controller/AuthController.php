<?php

declare(strict_types=1);

namespace App\Auth\Presentation\Http\Controller;

use Illuminate\Http\JsonResponse;
use Illuminate\Http\RedirectResponse;
use Spatie\RouteAttributes\Attributes\Get;
use Spatie\RouteAttributes\Attributes\Post;

final class AuthController
{
    /**
     * Показывает учебную форму входа.
     */
    #[Get('/oauth2/auth')]
    public function auth(): string
    {
        return <<<HTML
            <!DOCTYPE html>
            <html lang="ru">
            <head>
                <meta charset="utf-8">
                <title>Вход</title>
            </head>
            <body>
                <form action="/oauth2/index" method="post">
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
    public function index(): RedirectResponse
    {
        $code = number_format(microtime(true), 6, '.', '');

        return new RedirectResponse('/?code=' . $code);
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
