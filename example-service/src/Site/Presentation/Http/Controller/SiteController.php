<?php

declare(strict_types=1);

namespace App\Site\Presentation\Http\Controller;

use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Http\Response;
use Illuminate\Http\Client\ConnectionException;
use Illuminate\Support\Facades\Http;
use Spatie\RouteAttributes\Attributes\Get;

final class SiteController
{
    /**
     * Показывает главную страницу.
     */
    #[Get('/')]
    public function index(Request $request): string|RedirectResponse|Response
    {
        if (!array_key_exists('code', $request->query())) {
            return new RedirectResponse('/oauth2/auth');
        }

        try {
            $result = Http::timeout(3)->post(
                rtrim(config('services.auth.url'), '/') . '/oauth2/check_code',
                ['code' => $request->query('code')]
            );
        } catch (ConnectionException) {
            return response('Error', 403);
        }

        if (!$result->successful() || $result->json('status') !== 'ok') {
            return response('Error', 403);
        }

        return <<<HTML
            <!DOCTYPE html>
            <html lang="ru">
            <head>
                <meta charset="utf-8">
            </head>
            <body>OK</body>
            </html>
            HTML;
    }
}
