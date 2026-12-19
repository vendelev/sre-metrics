<?php

declare(strict_types=1);

namespace App\Site\Presentation\Http\Controller;

use App\Core\Domain\LoginEventSenderInterface;
use Illuminate\Cookie\Middleware\AddQueuedCookiesToResponse;
use Illuminate\Cookie\Middleware\EncryptCookies;
use Illuminate\Http\Client\ConnectionException;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Http\Response;
use Illuminate\Session\Middleware\StartSession;
use Illuminate\Support\Facades\Http;
use Ramsey\Uuid\Uuid;
use Spatie\RouteAttributes\Attributes\Get;

final readonly class SiteController
{
    public function __construct(private LoginEventSenderInterface $events)
    {
    }

    /**
     * Показывает главную страницу.
     */
    #[Get('/', middleware: [EncryptCookies::class, AddQueuedCookiesToResponse::class, StartSession::class])]
    public function index(Request $request): string|RedirectResponse|Response
    {
        if (!array_key_exists('code', $request->query())) {
            if ($request->session()->get('site_authenticated') === true) {
                $html = $this->page();
                $correlationId = $request->query('correlation_id');
                $pending = $request->session()->get('login_pending', []);
                if (is_string($correlationId) && isset($pending[$correlationId])) {
                    unset($pending[$correlationId]);
                    $request->session()->put('login_pending', $pending);
                    $this->events->send($correlationId, 'mis', 'login_succeeded');
                }

                return $html;
            }

            $correlationId = Uuid::uuid4()->toString();
            $this->events->send($correlationId, 'mis', 'login_started');

            return new RedirectResponse('/oauth2/auth?' . http_build_query(['correlation_id' => $correlationId]));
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

        $request->session()->regenerate();
        $request->session()->put('site_authenticated', true);
        $correlationId = $request->query('correlation_id');
        if (is_string($correlationId) && $correlationId !== '') {
            $pending = $request->session()->get('login_pending', []);
            $pending[$correlationId] = true;
            $request->session()->put('login_pending', $pending);

            return new RedirectResponse('/?' . http_build_query(['correlation_id' => $correlationId]));
        }

        return new RedirectResponse('/');
    }

    /**
     * Завершает учебную сессию Site.
     */
    #[Get('/logout', middleware: [EncryptCookies::class, AddQueuedCookiesToResponse::class, StartSession::class])]
    public function logout(Request $request): RedirectResponse
    {
        $request->session()->invalidate();

        return new RedirectResponse('/');
    }

    private function page(): string
    {
        return <<<HTML
            <!DOCTYPE html>
            <html lang="ru">
            <head>
                <meta charset="utf-8">
            </head>
            <body>
                OK
                <a href="/logout">Выйти</a>
            </body>
            </html>
            HTML;
    }
}
