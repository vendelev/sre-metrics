<?php

declare(strict_types=1);

namespace App\Site\Presentation\Http\Controller;

use App\Core\Domain\CorrelationSetterInterface;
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
    public function __construct(
        private LoginEventSenderInterface $events,
        private CorrelationSetterInterface $correlationContext,
    ) {
    }

    /**
     * Показывает главную страницу.
     */
    #[Get('/', middleware: [EncryptCookies::class, AddQueuedCookiesToResponse::class, StartSession::class])]
    public function index(Request $request): string|RedirectResponse|Response
    {
        $correlationId = $request->attributes->get('correlationId');

        if (!array_key_exists('code', $request->query())) {
            if ($request->session()->get('site_authenticated') === true) {
                $html = $this->page();
                $pending = $request->session()->get('login_pending', []);
                if (isset($pending[$correlationId])) {
                    unset($pending[$correlationId]);
                    $request->session()->put('login_pending', $pending);
                    $this->events->send($correlationId, 'mis', 'login_succeeded');
                }

                return $html;
            }

            $correlationId = Uuid::uuid7()->toString();
            $this->correlationContext->set($request, $correlationId);
            $this->events->send($correlationId, 'mis', 'login_started');

            return new RedirectResponse('/oauth2/auth?' . http_build_query(['correlation_id' => $correlationId]));
        }

        try {
            $result = Http::timeout(1.5)
                ->post(
                    rtrim(config('services.auth.url'), '/') . '/oauth2/check_code',
                    ['code' => $request->query('code')]
                );
        } catch (ConnectionException) {
            return response('Error timeout', 500);
        }

        if (!$result->successful() || $result->json('status') !== 'ok') {
            return response('Error status', 403);
        }

        $request->session()->regenerate();
        $request->session()->put('site_authenticated', true);

        $pending = $request->session()->get('login_pending', []);
        $pending[$correlationId] = true;
        $request->session()->put('login_pending', $pending);

        return new RedirectResponse('/?' . http_build_query(['correlation_id' => $correlationId]));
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
